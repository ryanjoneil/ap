"""Check every solver against brute force, and the translation at the edges."""

import itertools
import json
import os
import subprocess

import numpy as np
import pytest
import scipy.sparse as sp

import apsolve as ap
from apsolve import _run

COSTS = [[90, 76, 75, 70], [35, 85, 55, 65], [125, 95, 90, 105], [45, 110, 95, 115]]
EDGES = ([0, 0, 1, 1, 2, 2], [0, 1, 0, 2, 1, 2], [4, 1, 2, 6, 3, 5])


def instances():
    rng = np.random.default_rng(1)
    for n in (1, 2, 3, 5):
        for low, high in ((0, 100), (-50, 50), (1, 3)):
            yield rng.integers(low, high, size=(n, n))


def rankings(c, allowed=None):
    """Return the cost of every allowed assignment, in nondecreasing order."""
    n = len(c)
    return sorted(
        sum(int(c[u, v]) for u, v in enumerate(p))
        for p in itertools.permutations(range(n))
        if allowed is None or all(allowed[u, v] for u, v in enumerate(p))
    )


def random_sparse():
    rng = np.random.default_rng(2)
    for _ in range(15):
        n = int(rng.integers(1, 6))
        c, allowed = rng.integers(-20, 20, (n, n)), rng.random((n, n)) < 0.6
        u, v = np.nonzero(allowed)
        yield c, allowed, ap.Edges((n, n), u, v, c[u, v])


def test_lsap_brute_force():
    for c in instances():
        r = ap.lsap(c, duals=True, reduced_costs=True)
        n = len(c)
        assert r.cost == rankings(c)[0] == c[np.arange(n), r.permutation].sum()
        assert sorted(r.permutation) == list(range(n))
        assert r.u.sum() + r.v.sum() == r.cost
        np.testing.assert_array_equal(r.reduced_costs, c - r.u[:, None] - r.v)
        assert (r.reduced_costs >= 0).all()


def test_lbap_brute_force():
    for c in instances():
        n = len(c)
        best = min(
            max(c[u, v] for u, v in enumerate(p))
            for p in itertools.permutations(range(n))
        )
        r = ap.lbap(c)
        assert r.cost == best == c[np.arange(n), r.permutation].max()


def test_klsap_brute_force():
    for c in instances():
        got = ap.klsap(c, 1000)
        assert [a.cost for a in got] == rankings(c)
        assert len({tuple(a.permutation) for a in got}) == len(got)
        assert [a.cost for a in ap.klsap(c, 2)] == rankings(c)[:2]


def test_sparse_brute_force():
    for c, allowed, edges in random_sparse():
        want = rankings(c, allowed)
        assert [a.cost for a in ap.klsap(edges, 1000)] == want
        if want:
            assert ap.lsap(edges).cost == want[0]
            assert allowed[np.arange(len(c)), ap.lbap(edges).permutation].all()
        else:
            for solve in (ap.lsap, ap.lbap):
                with pytest.raises(ap.InfeasibleError):
                    solve(edges)


def test_mcm_brute_force():
    rng = np.random.default_rng(3)
    for _ in range(15):
        nu, nv = (int(x) for x in rng.integers(1, 5, 2))
        g = rng.random((nu, nv)) < 0.4
        pad = np.zeros((max(nu, nv),) * 2, bool)
        pad[:nu, :nv] = g
        best = max(
            sum(pad[u, v] for u, v in enumerate(p))
            for p in itertools.permutations(range(len(pad)))
        )
        for graph in (g, sp.coo_array(g), ap.Edges((nu, nv), *np.nonzero(g))):
            r = ap.mcm(graph)
            matched = [(u, v) for u, v in enumerate(r.matching) if v >= 0]
            assert r.size == best == len(matched)
            assert all(g[u, v] for u, v in matched)
            assert len({v for _, v in matched}) == best
            assert r.perfect == (nu == nv == best)


def test_sparse_reduced_costs_keep_edge_order():
    u, v, c = (np.array(x)[::-1] for x in EDGES)
    r = ap.lsap(ap.Edges((3, 3), u, v, c), duals=True, reduced_costs=True)
    assert r.cost == 8
    np.testing.assert_array_equal(r.reduced_costs, c - r.u[u] - r.v[v])


def test_scipy_sparse():
    u, v, c = EDGES
    for make in (sp.coo_array, sp.csr_array, sp.csc_matrix):
        m = make((c, (u, v)), shape=(3, 3))
        assert ap.lsap(m).cost == 8
    r = ap.lsap(sp.csc_array((c, (u, v)), shape=(3, 3)), reduced_costs=True)
    assert r.reduced_costs.shape == (6,)


def test_scipy_explicit_zero_is_an_edge_with_cost_zero():
    m = sp.coo_array(([0, 0], ([0, 1], [1, 0])), shape=(2, 2))
    assert ap.lsap(m).cost == 0
    assert ap.mcm(m).size == 0  # In a graph, a stored zero is no edge.


def test_numpy_and_list_inputs_agree():
    want = ap.lsap(COSTS)
    assert (want.cost, want.permutation.tolist()) == (265, [3, 2, 1, 0])
    assert want.u is want.v is want.reduced_costs is None
    for dtype in (np.int16, np.uint8, np.float32, np.float64):
        for order in "CF":
            r = ap.lsap(np.array(COSTS, dtype=dtype, order=order))
            assert r.cost == 265 and isinstance(r.cost, int)


def test_scale():
    c = [[1.25, 2], [2, 1.5]]
    r = ap.lsap(c, scale=100, duals=True, reduced_costs=True)
    assert r.cost == 2.75 and r.u.dtype == float
    assert r.v.dtype == r.reduced_costs.dtype == float
    assert ap.lbap(c, scale=100).cost == 1.5
    for whole in (ap.lsap, ap.lbap, lambda c, scale: ap.klsap(c, 1, scale=scale)[0]):
        assert isinstance(whole([[2.0]], scale=10).cost, float)
    assert [a.cost for a in ap.klsap(c, 5, scale=100)] == [2.75, 4]


def test_scale_and_reduced_costs_match_the_cli():
    """Python scales and prices; the CLI's own -scale and -rc must agree."""
    rng = np.random.default_rng(4)
    halves = np.array([[0.5, -0.5, 1.5], [2.5, -2.5, 0.49999999999999994], [7, 0, 1]])
    for c in (halves, *(rng.normal(0, 100, (n, n)).round(3) for n in (1, 4, 9))):
        for scale in (1, 10, 0.1, 1000 / 3):
            cli = json.loads(
                subprocess.run(
                    [_run._BIN / "lsap", "-dual", "-rc", f"-scale={float(scale)!r}"],
                    input=json.dumps(c.tolist()).encode(),
                    capture_output=True,
                    check=True,
                ).stdout
            )
            r = ap.lsap(c, scale=scale, duals=True, reduced_costs=True)
            assert r.cost == cli["cost"]
            assert r.permutation.tolist() == cli["permutation"]
            assert r.u.tolist() == cli["dual"]["u"]
            assert r.v.tolist() == cli["dual"]["v"]
            assert r.reduced_costs.tolist() == cli["rc"]


def test_memory_layouts():
    """Byte order, strides and Fortran order don't reach the binaries."""
    c = np.arange(16).reshape(4, 4) ** 2 % 13
    want = ap.lsap(c).cost
    for x in (c.astype(">i8"), np.asfortranarray(c), c[::-1], c[:, ::-1], c.T):
        assert ap.lsap(x).cost == want
    g = np.zeros((4, 6), bool)
    g[0, 5] = g[3, 5] = g[1, 0] = True
    assert ap.mcm(g[::2, ::-1]).size == 1
    assert ap.mcm(np.asfortranarray(g)).size == 2


def test_input_is_not_modified():
    c = np.array([[1.5, 2.0], [2.0, 1.5]])
    before = c.copy()
    ap.lsap(c, scale=10, duals=True, reduced_costs=True)
    np.testing.assert_array_equal(c, before)


def test_large_integers_are_exact():
    big = 2**60 + 1
    assert ap.lsap([[big]], duals=True).cost == big
    assert ap.lsap(np.array([[-big]])).cost == -big


@pytest.mark.parametrize(
    ("costs", "match"),
    [
        ([], "2-D"),
        ([1, 2], "2-D"),
        (np.zeros((0, 0)), "empty"),
        ([[1, 2]], "square"),
        ([[1.5]], "scale"),
        ([[float("nan")]], "finite"),
        ([[float("inf")]], "finite"),
        ([[2**63]], "64-bit"),
        ([[2**70]], "64-bit"),
        ([[1e300]], "2\\*\\*53"),
        ([["a"]], "numeric"),
        ([[1 + 2j]], "numeric"),
        ([[-(2**63)]], "lsap|klsap|lbap"),
        (ap.Edges((2, 3), [0], [0], [1]), "square"),
        (ap.Edges((2, 2), [0], [0]), "costs"),
        (ap.Edges((2, 2), [0], [2], [1]), "range"),
        (ap.Edges((2, 2), [0, 0], [1, 1], [1, 2]), "duplicate"),
    ],
)
def test_invalid_costs(costs, match):
    for solve in (ap.lsap, lambda c: ap.klsap(c, 2)):
        with pytest.raises(ap.InvalidProblemError, match=match):
            solve(costs)


def test_invalid_arguments():
    with pytest.raises(ValueError, match="length"):
        ap.Edges((2, 2), [0, 1], [0], [1, 2])
    with pytest.raises(ValueError, match="integers"):
        ap.Edges((2, 2), [0.5], [0], [1])
    for k in (0, -1):
        with pytest.raises(ValueError, match="k must"):
            ap.klsap(COSTS, k)
    with pytest.raises(TypeError):
        ap.klsap(COSTS, 2.5)
    for scale in (0, -1, float("nan"), float("inf")):
        with pytest.raises(ValueError, match="scale"):
            ap.lsap(COSTS, scale=scale)
    for costs, scale in (([[1e300]], 1e300), ([[1e10]], 1e10)):
        with pytest.raises(ValueError, match="64-bit"):
            ap.lsap(costs, scale=scale)
    with pytest.raises(ValueError, match="2-D"):
        ap.mcm([True])
    with pytest.raises(ValueError, match="negative"):
        ap.mcm(ap.Edges((-1, 2), [], []))


def test_errors():
    assert issubclass(ap.InvalidProblemError, (ap.APError, ValueError))
    with pytest.raises(ap.InfeasibleError):
        ap.lsap(ap.Edges((2, 2), [0, 1], [0, 0], [1, 1]))
    assert ap.klsap(ap.Edges((2, 2), [0, 1], [0, 0], [1, 1]), 3) == []
    big = 2**62
    with pytest.raises(ap.CostOverflowError):
        ap.lsap(ap.Edges((2, 2), [0, 1], [0, 1], [big, big]))


def test_missing_binary(monkeypatch, tmp_path):
    monkeypatch.setattr(_run, "_BIN", tmp_path)
    with pytest.raises(ap.APError, match="lsap"):
        ap.lsap(COSTS)


@pytest.mark.skipif(os.name == "nt", reason="needs a shell script")
def test_crashed_binary(monkeypatch, tmp_path):
    fake = tmp_path / "lsap"
    fake.write_text("#!/bin/sh\necho 'panic: boom' >&2\nexit 2\n")
    fake.chmod(0o755)
    monkeypatch.setattr(_run, "_BIN", tmp_path)
    with pytest.raises(ap.APError, match="boom") as e:
        ap.lsap(np.ones((300, 300), int))  # More than a pipe buffer.
    assert not isinstance(e.value, ValueError)
