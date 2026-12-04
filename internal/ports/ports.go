// Package ports define lo que la app necesita del exterior.
package ports

import (
	"time"

	"github.com/federiconbaez/cortex9-deadline-budget-lint/internal/domain/budget"
)

// Loader entrega el modelo de cada función del paquete en análisis (Func.Name es su clave).
type Loader interface {
	Funcs() []budget.Func
}

// NeedStore guarda y recupera necesidades entre paquetes.
type NeedStore interface {
	Imported(callee string) (time.Duration, bool)
	Export(fn string, d time.Duration)
}

// Diagnostics recibe los hallazgos.
type Diagnostics interface {
	Report(f budget.Finding)
}
