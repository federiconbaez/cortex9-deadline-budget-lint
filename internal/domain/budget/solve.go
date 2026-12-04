package budget

import "time"

// MaxRounds acota el punto fijo: con recursión y loops la necesidad podría crecer sin fin.
const MaxRounds = 8

// SolveNeeds calcula la necesidad de cada función del paquete por punto fijo,
// usando imported para las funciones de otros paquetes.
func SolveNeeds(funcs []Func, imported Needs) map[string]time.Duration {
	local := map[string]time.Duration{}
	lookup := func(c string) (time.Duration, bool) {
		if d, ok := local[c]; ok {
			return d, true
		}
		return imported(c)
	}
	for round := 0; round < MaxRounds; round++ {
		changed := false
		for _, f := range funcs {
			d, ok := Need(f, lookup)
			if ok && d > local[f.Name] {
				local[f.Name] = d
				changed = true
			}
		}
		if !changed {
			break
		}
	}
	return local
}
