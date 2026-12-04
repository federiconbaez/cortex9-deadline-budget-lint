package budget

import (
	"testing"
	"time"
)

func none(string) (time.Duration, bool) { return 0, false }

func rules(fs []Finding) []string {
	out := []string{}
	for _, f := range fs {
		out = append(out, f.Rule)
	}
	return out
}

func eq(t *testing.T, got []Finding, want ...string) {
	t.Helper()
	g := rules(got)
	if len(g) != len(want) {
		t.Fatalf("reglas %v, se esperaba %v (%v)", g, want, got)
	}
	for i := range g {
		if g[i] != want[i] {
			t.Fatalf("reglas %v, se esperaba %v", g, want)
		}
	}
}

const s = time.Second

func TestChildExceedsParent(t *testing.T) {
	f := Func{Events: []Event{
		Root{Ref: 1, Timeout: 2 * s, HasTimeout: true},
		Derive{Ref: 2, Parent: 1, Timeout: 5 * s, HasTimeout: true},
		Derive{Ref: 3, Parent: 2, Timeout: 3 * s, HasTimeout: true}, // el presupuesto de 2 sigue siendo 2 s
	}}
	eq(t, Check(f, none), ChildExceeds, ChildExceeds)
}

func TestShorterChildNarrowsBudget(t *testing.T) {
	f := Func{Events: []Event{
		Root{Ref: 1, Timeout: 5 * s, HasTimeout: true},
		Derive{Ref: 2, Parent: 1, Timeout: 1 * s, HasTimeout: true},
		Derive{Ref: 3, Parent: 2, Timeout: 2 * s, HasTimeout: true},
	}}
	eq(t, Check(f, none), ChildExceeds)
}

func TestUnknownParentNeverReports(t *testing.T) {
	f := Func{Events: []Event{
		Param{Ref: 1},
		Derive{Ref: 2, Parent: 1, Timeout: 50 * s, HasTimeout: true},
		Derive{Ref: 3, Parent: 0, Timeout: 50 * s, HasTimeout: true},
		Call{Callee: "x", Arg: 1},
	}}
	eq(t, Check(f, func(string) (time.Duration, bool) { return time.Hour, true }))
}

func TestDetachedOnlyWithCtxParam(t *testing.T) {
	eq(t, Check(Func{Events: []Event{Param{Ref: 1}, Root{Ref: 2}}}, none), Detached)
	eq(t, Check(Func{Events: []Event{Root{Ref: 2}}}, none))
}

func TestCalleeNeedAndRetries(t *testing.T) {
	needs := func(c string) (time.Duration, bool) {
		return map[string]time.Duration{"get": 2 * s, "slow": 9 * s}[c], c != "?"
	}
	f := Func{Events: []Event{
		Root{Ref: 1, Timeout: 5 * s, HasTimeout: true},
		Call{Callee: "slow", Arg: 1},
		Loop{N: 3, Body: []Event{Call{Callee: "get", Arg: 1}, Sleep{D: s / 2}}},
		Loop{N: 2, Body: []Event{Call{Callee: "get", Arg: 1}, Sleep{D: s / 2}}},
	}}
	got := Check(f, needs)
	eq(t, got, CalleeExceeds, RetriesExceeds)
	if want := "3 intentos × 2s + 2 esperas × 500ms = 7s superan el presupuesto de 5s: los últimos nunca corren completos"; got[1].Msg != want {
		t.Fatalf("mensaje %q", got[1].Msg)
	}
}

func TestNeedPropagates(t *testing.T) {
	needs := func(c string) (time.Duration, bool) { return 3 * s, c == "g" }
	f := Func{Events: []Event{
		Param{Ref: 1},
		Derive{Ref: 2, Parent: 1, Timeout: 2 * s, HasTimeout: true},
		Call{Callee: "g", Arg: 1},
		Call{Callee: "g", Arg: 2}, // sobre un derivado: no suma a la necesidad del parámetro
	}}
	if d, ok := Need(f, needs); !ok || d != 3*s {
		t.Fatalf("need %v %v", d, ok)
	}
	loop := Func{Events: []Event{Param{Ref: 1}, Loop{N: 4, Body: []Event{Call{Callee: "g", Arg: 1}, Sleep{D: s}}}}}
	if d, _ := Need(loop, needs); d != 15*s {
		t.Fatalf("need del loop %v", d)
	}
	if _, ok := Need(Func{Events: []Event{Root{Ref: 1, Timeout: s, HasTimeout: true}}}, needs); ok {
		t.Fatal("sin parámetro ctx no hay necesidad")
	}
}

func TestBranchesAreCheckedButNotCountedAsAttempts(t *testing.T) {
	f := Func{Events: []Event{
		Root{Ref: 1, Timeout: 3 * s, HasTimeout: true},
		Loop{N: 5, Body: []Event{Branch{Body: []Event{Derive{Ref: 2, Parent: 1, Timeout: 2 * s, HasTimeout: true}}}}},
		Branch{Body: []Event{Derive{Ref: 3, Parent: 1, Timeout: 4 * s, HasTimeout: true}}},
	}}
	eq(t, Check(f, none), ChildExceeds)
}

func TestReassignedParamStopsCountingAsCallerContext(t *testing.T) {
	needs := func(c string) (time.Duration, bool) { return 3 * s, c == "g" }
	f := Func{Events: []Event{
		Param{Ref: 1},
		Derive{Ref: 1, Parent: 1, Timeout: 2 * s, HasTimeout: true},
		Call{Callee: "g", Arg: 1},
	}}
	if d, _ := Need(f, needs); d != 2*s {
		t.Fatalf("need %v", d)
	}
	eq(t, Check(f, needs), CalleeExceeds)
}

func TestSolveNeedsAcrossFunctionsAndRecursion(t *testing.T) {
	funcs := []Func{
		{Name: "a", Events: []Event{Param{Ref: 1}, Call{Callee: "b", Arg: 1}}},
		{Name: "b", Events: []Event{Param{Ref: 1}, Call{Callee: "ext", Arg: 1}}},
		{Name: "r", Events: []Event{Param{Ref: 1}, Loop{N: 2, Body: []Event{Call{Callee: "r", Arg: 1}, Derive{Ref: 2, Parent: 1, Timeout: s, HasTimeout: true}}}}},
	}
	got := SolveNeeds(funcs, func(c string) (time.Duration, bool) { return 4 * s, c == "ext" })
	if got["a"] != 4*s || got["b"] != 4*s {
		t.Fatalf("%v", got)
	}
	if got["r"] == 0 {
		t.Fatal("la recursión debe terminar con una cota")
	}
}
