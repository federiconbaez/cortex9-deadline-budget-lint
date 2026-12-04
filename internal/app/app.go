// Package app orquesta un análisis: modelos → necesidades → facts → reglas → diagnósticos.
package app

import (
	"time"

	"github.com/federiconbaez/cortex9-deadline-budget-lint/internal/domain/budget"
	"github.com/federiconbaez/cortex9-deadline-budget-lint/internal/ports"
)

// Analyze corre el análisis de un paquete.
func Analyze(l ports.Loader, store ports.NeedStore, diag ports.Diagnostics) {
	funcs := l.Funcs()
	local := budget.SolveNeeds(funcs, store.Imported)
	for _, f := range funcs {
		if d, ok := local[f.Name]; ok {
			store.Export(f.Name, d)
		}
	}
	needs := func(c string) (time.Duration, bool) {
		if d, ok := local[c]; ok {
			return d, true
		}
		return store.Imported(c)
	}
	for _, f := range funcs {
		for _, finding := range budget.Check(f, needs) {
			diag.Report(finding)
		}
	}
}
