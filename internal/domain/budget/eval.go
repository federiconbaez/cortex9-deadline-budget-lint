package budget

import (
	"fmt"
	"sort"
	"time"
)

type state struct {
	known   bool
	d       time.Duration
	isParam bool
	// origin describe de dónde sale el presupuesto, para el mensaje.
	origin string
}

type evaluator struct {
	needs    Needs
	env      map[Ref]state
	hasParam bool
	out      []Finding
}

func (e *evaluator) report(rule string, pos Pos, format string, args ...any) {
	e.out = append(e.out, Finding{Rule: rule, Pos: pos, Msg: fmt.Sprintf(format, args...)})
}

func hasParam(evs []Event) bool {
	for _, ev := range evs {
		if _, ok := ev.(Param); ok {
			return true
		}
	}
	return false
}

// Check evalúa las reglas DB001–DB004 sobre una función.
func Check(f Func, needs Needs) []Finding {
	e := &evaluator{needs: needs, env: map[Ref]state{}, hasParam: hasParam(f.Events)}
	e.run(f.Events)
	return e.out
}

func (e *evaluator) run(evs []Event) {
	for _, ev := range evs {
		switch v := ev.(type) {
		case Param:
			e.env[v.Ref] = state{isParam: true}
		case Root:
			if e.hasParam {
				e.report(Detached, v.Pos, "contexto nuevo desde Background/TODO en una función que recibe ctx: se pierden el deadline y la cancelación del llamador")
			}
			if v.Ref != 0 {
				e.env[v.Ref] = state{known: v.HasTimeout, d: v.Timeout, origin: "su timeout de " + v.Timeout.String()}
			}
		case Derive:
			p := e.env[v.Parent]
			child := p
			child.isParam = false
			if v.HasTimeout {
				if p.known && v.Timeout > p.d {
					e.report(ChildExceeds, v.Pos, "el timeout hijo de %s excede el presupuesto del padre (%s): nunca se usa completo", v.Timeout, p.d)
				}
				if !p.known || v.Timeout < p.d {
					child = state{known: true, d: v.Timeout, origin: "su timeout de " + v.Timeout.String()}
				}
			}
			if v.Ref != 0 {
				e.env[v.Ref] = child
			}
		case Call:
			s := e.env[v.Arg]
			if need, ok := e.needs(v.Callee); ok && s.known && need > s.d {
				name := v.Name
				if name == "" {
					name = v.Callee
				}
				e.report(CalleeExceeds, v.Pos, "%s espera hasta %s pero al contexto le quedan %s", name, need, s.d)
			}
		case Loop:
			e.checkLoop(v)
			e.run(v.Body)
		case Branch:
			e.run(v.Body)
		}
	}
}

// cost es lo que consume una vuelta respecto de un contexto: intentos (timeouts y llamadas) y esperas.
func (e *evaluator) cost(body []Event, ref Ref) (attempt, sleep time.Duration) {
	for _, ev := range body {
		switch v := ev.(type) {
		case Derive:
			if v.Parent == ref && v.HasTimeout {
				attempt += v.Timeout
			}
		case Call:
			if v.Arg == ref {
				if need, ok := e.needs(v.Callee); ok {
					attempt += need
				}
			}
		case Sleep:
			sleep += v.D
		case Loop:
			a, s := e.cost(v.Body, ref)
			attempt += time.Duration(v.N) * a
			sleep += time.Duration(v.N) * s
		}
	}
	return attempt, sleep
}

func (e *evaluator) checkLoop(l Loop) {
	if l.N < 2 {
		return
	}
	refs := make([]Ref, 0, len(e.env))
	for r := range e.env {
		refs = append(refs, r)
	}
	sort.Slice(refs, func(i, j int) bool { return refs[i] < refs[j] })
	for _, ref := range refs {
		s := e.env[ref]
		if !s.known {
			continue
		}
		attempt, sleep := e.cost(l.Body, ref)
		if attempt == 0 || attempt > s.d {
			continue // sin intentos sobre este ctx, o ya lo reporta DB002/DB003
		}
		total := time.Duration(l.N)*attempt + time.Duration(l.N-1)*sleep
		if total > s.d {
			e.report(RetriesExceeds, l.Pos, "%d intentos × %s%s = %s superan el presupuesto de %s: los últimos nunca corren completos",
				l.N, attempt, sleepText(l.N, sleep), total, s.d)
		}
	}
}

func sleepText(n int, sleep time.Duration) string {
	if sleep == 0 {
		return ""
	}
	return fmt.Sprintf(" + %d esperas × %s", n-1, sleep)
}

// Need calcula cuánto tiempo pide la función a su ctx parámetro: el mayor timeout derivado
// directamente de él y lo que piden las funciones a las que se lo pasa, multiplicado por las vueltas.
func Need(f Func, needs Needs) (time.Duration, bool) {
	params := map[Ref]bool{}
	for _, ev := range f.Events {
		if p, ok := ev.(Param); ok {
			params[p.Ref] = true
		}
	}
	if len(params) == 0 {
		return 0, false
	}
	d := need(f.Events, params, needs)
	return d, d > 0
}

func need(evs []Event, params map[Ref]bool, needs Needs) time.Duration {
	var best time.Duration
	for _, ev := range evs {
		switch v := ev.(type) {
		case Derive:
			if params[v.Parent] && v.HasTimeout {
				best = max(best, v.Timeout)
			}
			// Un parámetro reasignado con un derivado ya no es el ctx del llamador.
			delete(params, v.Ref)
		case Root:
			delete(params, v.Ref)
		case Call:
			if params[v.Arg] {
				if n, ok := needs(v.Callee); ok {
					best = max(best, n)
				}
			}
		case Loop:
			e := &evaluator{needs: needs}
			var attempt, sleep time.Duration
			for ref := range params {
				a, s := e.cost(v.Body, ref)
				attempt += a
				sleep = max(sleep, s)
			}
			if v.N >= 1 && attempt > 0 {
				best = max(best, time.Duration(v.N)*attempt+time.Duration(v.N-1)*sleep)
			}
			best = max(best, need(v.Body, params, needs))
		case Branch:
			best = max(best, need(v.Body, params, needs))
		}
	}
	return best
}
