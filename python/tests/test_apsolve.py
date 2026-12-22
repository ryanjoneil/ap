"""Check every solver against brute force, and the translation at the edges."""

import itertools
import json
import os
import subprocess

import numpy as np
import pytest
import scipy.sparse as sp

import apsolve as ap
from apsolve import _run, _solvers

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
        r = ap.lsap(c, reduced_costs=True)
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
    r = ap.lsap(ap.Edges((3, 3), u, v, c), reduced_costs=True)
    assert r.cost == 8
    np.testing.assert_array_equal(r.reduced_costs, c - r.u[u] - r.v[v])


def test_scipy_sparse():
    u, v, c = EDGES
    for make in (sp.coo_array, sp.csr_array, sp.csc_matrix):
        m = make((c, (u, v)), shape=(3, 3))
        assert ap.lsap(m).cost == 8
    r = ap.lsap(sp.csc_array((c, (u, v)), shape=(3, 3)), reduced_costs=True)
    assert r.reduced_costs.shape == (6,)


def test_lsap_duals_can_be_turned_off():
    r = ap.lsap(COSTS, duals=False)
    assert r.u is r.v is r.reduced_costs is None
    r = ap.lsap(COSTS, duals=False, reduced_costs=True)
    assert r.u is r.v is None
    assert (r.reduced_costs >= 0).all()


def test_scipy_explicit_zero_is_an_edge_with_cost_zero():
    m = sp.coo_array(([0, 0], ([0, 1], [1, 0])), shape=(2, 2))
    assert ap.lsap(m).cost == 0
    assert ap.mcm(m).size == 0  # In a graph, a stored zero is no edge.


def test_numpy_and_list_inputs_agree():
    want = ap.lsap(COSTS)
    assert (want.cost, want.permutation.tolist()) == (265, [3, 2, 1, 0])
    assert want.reduced_costs is None
    assert want.u.sum() + want.v.sum() == want.cost
    for dtype in (np.int16, np.uint8, np.float32, np.float64):
        for order in "CF":
            r = ap.lsap(np.array(COSTS, dtype=dtype, order=order))
            assert r.cost == 265 and isinstance(r.cost, int)


def test_scale():
    c = [[1.25, 2], [2, 1.5]]
    r = ap.lsap(c, scale=100, reduced_costs=True)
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
            r = ap.lsap(c, scale=scale, reduced_costs=True)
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
    ap.lsap(c, scale=10, reduced_costs=True)
    np.testing.assert_array_equal(c, before)


def test_large_integers_are_exact():
    big = 2**60 + 1
    assert ap.lsap([[big]]).cost == big
    assert ap.lsap(np.array([[-big]])).cost == -big


@pytest.mark.parametrize(
    ("costs", "match"),
    [
        ([], "2-D"),
        ([1, 2], "2-D"),
        (np.zeros((0, 0)), "empty"),
        ([[1.5]], "scale"),
        ([[float("nan")]], "finite"),
        ([[float("inf")]], "finite"),
        ([[2**63]], "64-bit"),
        ([[2**70]], "64-bit"),
        ([[1e300]], "2\\*\\*53"),
        ([["a"]], "numeric"),
        ([[1 + 2j]], "numeric"),
        ([[-(2**63)]], "lsap|klsap|lbap"),
        (ap.Edges((2, 2), [0], [0]), "costs"),
        (ap.Edges((2, 2), [0], [2], [1]), "range"),
        (ap.Edges((2, 2), [0, 0], [1, 1], [1, 2]), "duplicate"),
    ],
)
def test_invalid_costs(costs, match):
    for solve in (ap.lsap, lambda c: ap.klsap(c, 2)):
        with pytest.raises(ap.InvalidProblemError, match=match):
            solve(costs)


@pytest.mark.parametrize(
    "costs", [[[1, 2]], ap.Edges((2, 3), [0], [0], [1]), sp.coo_matrix([[1, 2]])]
)
def test_square_only_solvers_reject_rectangles(costs):
    with pytest.raises(ap.InvalidProblemError, match="square"):
        ap.lbap(costs)
    with pytest.raises(ap.InvalidProblemError, match="square"):
        ap.klsap(costs, 2)


def test_lsap_rectangular():
    r = ap.lsap([[3, 1, 2]], reduced_costs=True)
    assert r.cost == 1 and r.permutation is None
    assert r.matching.tolist() == [1] and r.w == 0
    assert r.reduced_costs.tolist() == [[2, 0, 1]]


def test_lsap_k():
    c = np.array([[4, 1, 3], [2, 0, 5]])
    r = ap.lsap(c, k=1, reduced_costs=True)
    assert r.cost == 0 and r.matching.tolist() == [-1, 1]
    assert r.permutation is None
    assert (r.reduced_costs == c - r.u[:, None] - r.v - r.w).all()
    assert (r.reduced_costs >= 0).all() and r.reduced_costs[1, 1] == 0


def test_lsap_square_sets_permutation_and_matching():
    r = ap.lsap([[1, 2], [2, 1]])
    assert r.permutation.tolist() == r.matching.tolist() == [0, 1]
    assert r.w == 0
    assert ap.lsap([[1, 2], [2, 1]], duals=False).w is None


def test_lsap_square_with_k_below_n():
    r = ap.lsap([[1, 2], [2, 1]], k=1)
    assert r.cost == 1 and r.permutation is None
    assert sorted(r.matching.tolist()) == [-1, 0] or sorted(r.matching.tolist()) == [
        -1,
        1,
    ]


def test_lsap_rectangular_sparse():
    c = np.array([[4, 1, 3], [2, 0, 5]])
    dense = ap.lsap(c, reduced_costs=True)
    rows, cols = [0, 0, 0, 1, 1, 1], [0, 1, 2, 0, 1, 2]
    edges = ap.Edges((2, 3), rows, cols, c.ravel())
    stored = sp.coo_matrix((c.ravel(), (rows, cols)), shape=(2, 3))  # keeps the 0
    for problem in (edges, stored):
        r = ap.lsap(problem, reduced_costs=True)
        assert r.cost == dense.cost == 3
        assert r.matching.shape == (2,)
        assert (r.reduced_costs >= 0).all() and len(r.reduced_costs) == 6


def test_lsap_rectangular_scale_and_w():
    r = ap.lsap([[4.5, 1.5, 3.5], [2.5, 0.5, 5.5]], k=1, scale=10)
    assert r.cost == 0.5 and r.matching.tolist() == [-1, 1]
    assert r.w is not None and r.w >= 0


def test_lsap_k_errors():
    c = [[4, 1, 3], [2, 0, 5]]
    for k in (0, -1, 3):
        with pytest.raises(ap.InvalidProblemError):
            ap.lsap(c, k=k)


def test_lsap_rectangular_infeasible():
    with pytest.raises(ap.InfeasibleError):
        ap.lsap(ap.Edges((2, 3), [0, 1], [0, 0], [1, 1]))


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


def qap_cost(a, b, c, p):
    n = len(p)
    linear = 0 if c is None else c[np.arange(n), p].sum()
    return (a * b[np.ix_(p, p)]).sum() + linear


def test_qap_brute_force():
    rng = np.random.default_rng(5)
    for n in (1, 2, 4, 6):
        for low in (0, -9):
            a, b, c = (rng.integers(low, 10, (n, n)) for _ in range(3))
            for linear in (None, c):
                best = min(
                    qap_cost(a, b, linear, list(p))
                    for p in itertools.permutations(range(n))
                )
                for limit in (10, None):
                    r = ap.qap(a, b, linear, time_limit=limit)
                    assert r.cost == r.bound == best and r.optimal
                    assert qap_cost(a, b, linear, r.permutation) == best


def test_qap_stopped():
    rng = np.random.default_rng(6)
    a, b = rng.integers(0, 100, (2, 30, 30))
    r = ap.qap(a, b, iterations=100, time_limit=0.05)
    assert 0 < r.bound < r.cost == qap_cost(a, b, None, r.permutation)
    assert not r.optimal
    h = ap.qap(a, b, iterations=100, heuristic=True)
    assert h.cost == qap_cost(a, b, None, h.permutation) and not h.optimal
    same = ap.qap(a, b, iterations=100, heuristic=True)
    assert h.permutation.tolist() == same.permutation.tolist()
    other = ap.qap(a, b, iterations=100, heuristic=True, seed=2**64 - 1)
    assert h.permutation.tolist() != other.permutation.tolist()


def test_qap_starts():
    rng = np.random.default_rng(6)
    a, b = rng.integers(0, 100, (2, 30, 30))

    def search(**kwargs):
        return ap.qap(a, b, iterations=50, heuristic=True, **kwargs)

    # min keeps the earliest seed if several find the cheapest solution.
    best = min((search(seed=s) for s in range(3, 9)), key=lambda r: r.cost)
    assert best.cost < search(seed=3).cost
    for workers in (0, 1, 3):
        r = search(seed=3, starts=6, workers=workers)
        assert (r.cost, list(r.permutation)) == (best.cost, list(best.permutation))


def test_workers(monkeypatch):
    rng = np.random.default_rng(8)
    costs = rng.integers(0, 3, (7, 7))  # Many ties.
    a, b = rng.integers(0, 10, (2, 8, 8))
    ranking, cost = ap.klsap(costs, 50), ap.qap(a, b).cost
    for workers in (0, 1, 3):
        got = ap.klsap(costs, 50, workers=workers)
        for x, y in zip(got, ranking, strict=True):
            assert (x.cost, list(x.permutation)) == (y.cost, list(y.permutation))
        r = ap.qap(a, b, workers=workers)
        assert r.optimal and r.cost == cost == qap_cost(a, b, None, r.permutation)

    # Results don't show how many workers there were, so check what is asked for.
    calls = []

    def spy(name, problem, *args):
        calls.append(args)
        return _run.run(name, problem, *args)

    monkeypatch.setattr(_solvers, "run", spy)
    for workers in (0, 1, 3):
        ap.klsap(costs, 2, workers=workers)
        ap.qap(a, b, workers=workers)
        assert all(f"-workers={workers}" in args for args in calls[-2:])

    for solve, args in ((ap.klsap, (costs, 2)), (ap.qap, (a, b))):
        with pytest.raises(ap.InvalidProblemError, match="workers"):
            solve(*args, workers=-1)
        with pytest.raises(ap.InvalidProblemError, match="workers"):
            solve(*args, workers=1_000_001)
        with pytest.raises(TypeError):
            solve(*args, workers=1.5)


def test_qap_scale_matches_the_cli():
    rng = np.random.default_rng(7)
    a, b, c = (rng.normal(0, 3, (5, 5)).round(2) for _ in range(3))
    for scale in (1, 10, 100 / 3):
        cli = json.loads(
            subprocess.run(
                [_run._BIN / "qap", f"-scale={float(scale)!r}"],
                input=json.dumps({"a": a.tolist(), "b": b.tolist(), "c": c.tolist()}),
                capture_output=True,
                check=True,
                text=True,
            ).stdout
        )
        r = ap.qap(a, b, c, scale=scale)
        assert (r.cost, r.bound) == (cli["cost"], cli["bound"])
        assert r.permutation.tolist() == cli["permutation"]
    assert isinstance(ap.qap([[1.0]], [[2.0]], scale=10).cost, float)


def test_qap_invalid():
    ok = [[0, 1], [1, 0]]
    for args, match in (
        (([[1, 2]], ok), "a must be 1x1, not 1x2"),
        ((ok, [[1]]), "b must be 2x2"),
        ((ok, ok, [[1]]), "c must be 2x2"),
        ((ok, [[0.5, 0], [0, 0]]), "b: .*scale"),
        ((ok, None), "b: .*2-D"),
        ((ok, sp.coo_array(ok)), "b must be a dense"),
        (([[2**40]], [[2**40]]), "too large"),
    ):
        with pytest.raises(ap.InvalidProblemError, match=match):
            ap.qap(*args)
    for kwargs, match in (
        ({"iterations": -1}, "iterations"),
        ({"seed": -1}, "seed"),
        ({"seed": 2**64}, "seed"),
        ({"starts": 0}, "starts"),
        ({"starts": 2**63}, "starts"),
        ({"time_limit": 0}, "time_limit"),
        ({"time_limit": float("inf")}, "time_limit"),
        ({"scale": 0}, "scale"),
        ({"scale": 1e200}, "scale"),
    ):
        with pytest.raises(ap.InvalidProblemError, match=match):
            ap.qap(ok, ok, **kwargs)
    ap.qap(ok, ok, time_limit=1e300)
