package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"time"

	"github.com/ryanjoneil/ap"
	"github.com/ryanjoneil/ap/internal/cli"
	"github.com/ryanjoneil/ap/qap"
)

const name = "qap"

const usageText = `qap solves quadratic assignment problems. Given square matrices a (the flow
between facilities), b (the distance between locations) and optionally c (the
cost of placing a facility at a location), it finds the permutation p that
minimizes the sum of a[i][k]*b[p[i]][p[k]] over all i and k, plus the sum of
c[i][p[i]] over all i.

Input is a JSON object {"a": [[...]], "b": [[...]], "c": [[...]]}. Numbers must
be integers unless -scale s is given, which multiplies a and b by s and c by s*s
and rounds them to integers. The reported cost and bound are divided by s*s.

It first looks for a good solution with a tabu search, then for a proof that it
or a better one is optimal, which is practical only for small problems. The
output has a "status" of "optimal", or "feasible" if the time limit ended the
proof. No solution costs less than "bound".

With several -workers, the tabu searches of -starts run in parallel, and so does
the proof. The cost proven optimal is the same for any number of them, but the
permutation may be a different optimal one each time.

Usage:

qap < input.json -time 1m > output.json

cat <<EOF | qap | jq
{
	"a": [[0, 5, 2, 0], [5, 0, 3, 1], [2, 3, 0, 4], [0, 1, 4, 0]],
	"b": [[0, 1, 2, 3], [1, 0, 1, 2], [2, 1, 0, 1], [3, 2, 1, 0]]
}
EOF

Flags:
`

// maxStarts keeps a mistyped -starts from using up the memory.
const maxStarts = 1_000_000

type output struct {
	Status      string         `json:"status"`
	Cost        any            `json:"cost"`
	Bound       any            `json:"bound"`
	Permutation ap.Permutation `json:"permutation"`
	Cycles      ap.Cycles      `json:"cycles,omitempty"`
	Matrix      ap.Matrix      `json:"matrix,omitempty"`
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	cycles := fs.Bool("cycles", false, "output cyclic assignment form")
	heuristic := fs.Bool("heuristic", false, "run only the tabu search, without trying to prove optimality")
	iterations := fs.Int("iterations", 10_000, "iterations of the tabu search")
	matrix := fs.Bool("matrix", false, "output matrix assignment form")
	scale := cli.ScaleFlag(fs)
	seed := fs.Uint64("seed", 0, "random seed of the tabu search")
	starts := fs.Int("starts", 1, "run a tabu search for each of `s` seeds, from -seed up (0 follows the largest), and keep the best solution")
	limit := fs.Duration("time", 10*time.Second, "time limit for proving optimality, after the tabu search (0 means none)")
	workers := cli.WorkersFlag(fs)
	fs.Usage = func() {
		_, _ = fmt.Fprint(fs.Output(), usageText)
		fs.PrintDefaults()
	}
	if code, exit := cli.Parse(fs, args); exit {
		return code
	}
	if *iterations < 0 {
		return cli.Fail(stderr, name, errors.New("-iterations must not be negative"))
	}
	if *starts < 1 || *starts > maxStarts {
		return cli.Fail(stderr, name, fmt.Errorf("-starts must be from 1 to %d", maxStarts))
	}
	if *limit < 0 {
		return cli.Fail(stderr, name, errors.New("-time must not be negative"))
	}
	if err := cli.CheckWorkers(*workers); err != nil {
		return cli.Fail(stderr, name, err)
	}

	in, err := cli.ReadQAP(stdin, *scale)
	if err != nil {
		return cli.Fail(stderr, name, err)
	}
	q, err := qap.New(in.A, in.B, in.C)
	if err != nil {
		return cli.Fail(stderr, name, err)
	}

	q.SetWorkers(*workers)

	seeds := make([]uint64, *starts)
	for i := range seeds {
		seeds[i] = *seed + uint64(i) // After the largest seed comes 0.
	}
	p := q.Search(*iterations, seeds...)
	if !*heuristic {
		ctx := context.Background()
		if *limit > 0 {
			var cancel context.CancelFunc
			ctx, cancel = context.WithTimeout(ctx, *limit)
			defer cancel()
		}
		p, err = q.Assign(ctx)
		if errors.Is(err, ap.ErrOverflow) {
			return cli.FailOverflow(stderr, name, err)
		}
		if err != nil && !errors.Is(err, context.DeadlineExceeded) {
			return cli.Fail(stderr, name, err)
		}
	}

	out := output{
		Status:      cli.StatusFeasible,
		Cost:        cli.Unscale(q.Cost(), cli.QAPScale(*scale)),
		Bound:       cli.Unscale(q.Bound(), cli.QAPScale(*scale)),
		Permutation: p,
	}
	if q.Optimal() {
		out.Status = cli.StatusOptimal
	}
	if *cycles {
		out.Cycles = p.Cycles()
	}
	if *matrix {
		out.Matrix = p.Matrix()
	}
	if err := cli.Write(stdout, out); err != nil {
		return cli.Fail(stderr, name, err)
	}
	return 0
}
