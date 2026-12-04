// Package budget modela los contextos de una función y evalúa sus presupuestos de tiempo.
// No conoce go/ast: trabaja sobre eventos abstractos que arma el adaptador.
package budget

import "time"

// Pos es una posición opaca que el adaptador sabe traducir.
type Pos int

// Ref identifica una variable de contexto dentro de una función. 0 significa "desconocida".
type Ref int

// Event es un paso relevante del cuerpo de una función, en orden de fuente.
type Event interface{ isEvent() }

// Param declara un parámetro context.Context.
type Param struct{ Ref Ref }

// Root es un contexto nuevo desde Background/TODO, opcionalmente con timeout.
type Root struct {
	Ref        Ref
	Timeout    time.Duration
	HasTimeout bool
	Pos        Pos
}

// Derive es ctx2 := WithTimeout(Parent, Timeout) (o WithCancel/WithValue si !HasTimeout).
type Derive struct {
	Ref, Parent Ref
	Timeout     time.Duration
	HasTimeout  bool
	Pos         Pos
}

// Call es una llamada a Callee (clave única) pasándole el contexto Arg. Name es el nombre para mostrar.
type Call struct {
	Callee string
	Name   string
	Arg    Ref
	Pos    Pos
}

// Sleep es una espera de duración constante.
type Sleep struct {
	D   time.Duration
	Pos Pos
}

// Loop es un bucle con cantidad de vueltas constante.
type Loop struct {
	N    int
	Body []Event
	Pos  Pos
}

// Branch agrupa eventos que pueden no ejecutarse (if, switch, bucles sin cota constante).
// Se revisan uno por uno, pero no cuentan como intentos seguros de un reintento.
type Branch struct{ Body []Event }

func (Param) isEvent()  {}
func (Branch) isEvent() {}
func (Root) isEvent()   {}
func (Derive) isEvent() {}
func (Call) isEvent()   {}
func (Sleep) isEvent()  {}
func (Loop) isEvent()   {}

// Func es el modelo de una función.
type Func struct {
	Name   string
	Events []Event
}

// Needs devuelve cuánto tiempo necesita una función de su ctx parámetro, si se sabe.
type Needs func(callee string) (time.Duration, bool)

// Finding es un hallazgo con su regla.
type Finding struct {
	Rule string
	Pos  Pos
	Msg  string
}

// Reglas.
const (
	Detached       = "DB001"
	ChildExceeds   = "DB002"
	CalleeExceeds  = "DB003"
	RetriesExceeds = "DB004"
)
