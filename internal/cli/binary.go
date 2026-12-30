package cli

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"

	"github.com/ryanjoneil/ap"
)

// The binary input format, an alternative to JSON for callers that already
// hold their problem as arrays. All values are little-endian:
//
//	bytes 0-3    magic: 0x00 'A' 'P' 'B' (0x00 can't begin a JSON value)
//	bytes 4-5    version, uint16: 1
//	bytes 6-7    kind, uint16: one of the kinds below
//	bytes 8-31   rows, columns and edges, uint64 each (edges is 0 if dense)
//	bytes 32-    the problem
//
// A dense problem is its entries row by row: int64 costs, or one byte, 0 or 1,
// per entry of a graph. A sparse problem is every edge's row, then every
// edge's column, then, for costs, every edge's cost, all int64.
//
// A quadratic assignment problem is two or three dense int64 matrices, A, B and
// optionally C, one after the other. The edges field holds their number.
const (
	magic      = "\x00APB"
	version    = 1
	headerSize = 32

	kindDenseCosts  = 1
	kindSparseCosts = 2
	kindDenseGraph  = 3
	kindSparseGraph = 4
	kindQAP         = 5
)

// chunk is the number of values read at a time. The header's sizes aren't
// trusted, so nothing larger than this is allocated before its input arrives.
const chunk = 1 << 16

var errBinaryScale = errors.New("-scale applies only to JSON input")

type header struct {
	kind              uint16
	rows, cols, edges int
}

// readCostsBinary reads a cost matrix in the binary format. A sparse problem
// must be square unless rect is set.
func readCostsBinary(r io.Reader, scale float64, rect bool) (Costs, error) {
	if scale != 0 {
		return Costs{}, errBinaryScale
	}
	h, err := readHeader(r, kindDenseCosts, kindSparseCosts)
	if err != nil {
		return Costs{}, err
	}
	br := binaryReader{r: r}
	c := Costs{N: h.rows, NV: h.cols}
	if h.kind == kindDenseCosts {
		if c.Dense, err = br.matrix(h.rows, h.cols); err != nil {
			return Costs{}, err
		}
		return c, br.end()
	}

	if !rect && h.rows != h.cols {
		return Costs{}, fmt.Errorf("costs must be square: got %d rows and %d columns", h.rows, h.cols)
	}
	us, vs, err := br.endpoints(h.edges)
	if err != nil {
		return Costs{}, err
	}
	costs, err := br.ints(h.edges)
	if err != nil {
		return Costs{}, err
	}
	c.Edges = make([]ap.Edge[int64], h.edges)
	for i := range c.Edges {
		c.Edges[i] = ap.Edge[int64]{U: int(us[i]), V: int(vs[i]), Cost: costs[i]}
	}
	return c, br.end()
}

// readPairsBinary reads a bipartite graph in the binary format.
func readPairsBinary(r io.Reader) (Pairs, error) {
	h, err := readHeader(r, kindDenseGraph, kindSparseGraph)
	if err != nil {
		return Pairs{}, err
	}
	br := binaryReader{r: r}
	p := Pairs{NU: h.rows, NV: h.cols}
	if h.kind == kindDenseGraph {
		p.Dense = make([][]bool, 0, min(h.rows, chunk))
		for range h.rows {
			row, err := br.bools(h.cols)
			if err != nil {
				return Pairs{}, err
			}
			p.Dense = append(p.Dense, row)
		}
		return p, br.end()
	}

	us, vs, err := br.endpoints(h.edges)
	if err != nil {
		return Pairs{}, err
	}
	p.Edges = make([]ap.Pair, h.edges)
	for i := range p.Edges {
		p.Edges[i] = ap.Pair{U: int(us[i]), V: int(vs[i])}
	}
	return p, br.end()
}

// readQAPBinary reads a quadratic assignment problem in the binary format.
func readQAPBinary(r io.Reader, scale float64) (QAP, error) {
	if scale != 0 {
		return QAP{}, errBinaryScale
	}
	h, err := readHeader(r, kindQAP)
	if err != nil {
		return QAP{}, err
	}
	var p QAP
	br := binaryReader{r: r}
	for _, m := range []*[][]int64{&p.A, &p.B, &p.C}[:h.edges] {
		if *m, err = br.matrix(h.rows, h.cols); err != nil {
			return QAP{}, err
		}
	}
	return p, br.end()
}

// readHeader reads and checks the header. The problem must be of one of the
// given kinds.
func readHeader(r io.Reader, kinds ...uint16) (header, error) {
	var b [headerSize]byte
	if _, err := io.ReadFull(r, b[:]); err != nil {
		return header{}, truncated(err)
	}
	if string(b[:4]) != magic {
		return header{}, errors.New("invalid binary input: wrong magic number")
	}
	if v := binary.LittleEndian.Uint16(b[4:]); v != version {
		return header{}, fmt.Errorf("invalid binary input: version %d is not supported; want %d", v, version)
	}
	h := header{kind: binary.LittleEndian.Uint16(b[6:])}
	if !slices.Contains(kinds, h.kind) {
		return header{}, fmt.Errorf("invalid binary input: kind %d; want one of %v", h.kind, kinds)
	}
	for i, size := range []*int{&h.rows, &h.cols, &h.edges} {
		x := binary.LittleEndian.Uint64(b[8+8*i:])
		if x > math.MaxInt {
			return header{}, fmt.Errorf("invalid binary input: size %d is out of range", x)
		}
		*size = int(x)
	}
	switch h.kind {
	case kindDenseCosts, kindDenseGraph:
		if h.edges != 0 {
			return header{}, fmt.Errorf("invalid binary input: dense input with %d edges; want 0", h.edges)
		}
	case kindQAP:
		if h.edges != 2 && h.edges != 3 {
			return header{}, fmt.Errorf("invalid binary input: %d matrices; want 2 or 3", h.edges)
		}
	default:
		return h, nil
	}
	if h.rows == 0 || h.cols == 0 {
		return header{}, errors.New("empty matrix")
	}
	return h, nil
}

// binaryReader reads arrays in chunks, reusing one buffer.
type binaryReader struct {
	r   io.Reader
	buf []byte
}

// next returns the next n bytes, which are valid until the next call.
func (b *binaryReader) next(n int) ([]byte, error) {
	if cap(b.buf) < n {
		b.buf = make([]byte, n)
	}
	buf := b.buf[:n]
	if _, err := io.ReadFull(b.r, buf); err != nil {
		return nil, truncated(err)
	}
	return buf, nil
}

func (b *binaryReader) matrix(rows, cols int) ([][]int64, error) {
	m := make([][]int64, 0, min(rows, chunk))
	for range rows {
		row, err := b.ints(cols)
		if err != nil {
			return nil, err
		}
		m = append(m, row)
	}
	return m, nil
}

func (b *binaryReader) ints(n int) ([]int64, error) {
	out := make([]int64, 0, min(n, chunk))
	for len(out) < n {
		buf, err := b.next(8 * min(n-len(out), chunk))
		if err != nil {
			return nil, err
		}
		for ; len(buf) >= 8; buf = buf[8:] {
			out = append(out, int64(binary.LittleEndian.Uint64(buf)))
		}
	}
	return out, nil
}

func (b *binaryReader) bools(n int) ([]bool, error) {
	out := make([]bool, 0, min(n, chunk))
	for len(out) < n {
		buf, err := b.next(min(n-len(out), chunk))
		if err != nil {
			return nil, err
		}
		for _, x := range buf {
			if x > 1 {
				return nil, fmt.Errorf("invalid binary input: graph entry %d; want 0 or 1", x)
			}
			out = append(out, x == 1)
		}
	}
	return out, nil
}

// endpoints reads the rows, then the columns, of n edges, and checks that they
// fit in an int. The solvers' constructors check them against the problem size.
func (b *binaryReader) endpoints(n int) (us, vs []int64, err error) {
	if us, err = b.ints(n); err != nil {
		return nil, nil, err
	}
	if vs, err = b.ints(n); err != nil {
		return nil, nil, err
	}
	for _, xs := range [][]int64{us, vs} {
		for i, x := range xs {
			if int64(int(x)) != x {
				return nil, nil, fmt.Errorf("edge %d: endpoint %d is out of range", i, x)
			}
		}
	}
	return us, vs, nil
}

// end returns an error unless the input is exhausted.
func (b *binaryReader) end() error {
	var one [1]byte
	switch _, err := io.ReadFull(b.r, one[:]); err {
	case io.EOF:
		return nil
	case nil:
		return errors.New("invalid binary input: trailing data")
	default:
		return err
	}
}

func truncated(err error) error {
	if err == io.EOF || err == io.ErrUnexpectedEOF {
		return errors.New("invalid binary input: truncated")
	}
	return err
}
