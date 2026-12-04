package negative

import (
	"context"
	"time"
)

func fetch3s(ctx context.Context) { // want fetch3s:"necesita 3s"
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	<-ctx.Done()
}

func use(context.Context) {}

// 1: hijo más corto
func childShorter() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, cancel2 := context.WithTimeout(ctx, 2*time.Second)
	defer cancel2()
	use(c)
}

// 2: hijo igual
func childEqual() {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	c, cancel2 := context.WithTimeout(ctx, 2*time.Second)
	defer cancel2()
	use(c)
}

// 3: raíz legítima en una función sin ctx
func main() {
	ctx := context.Background()
	use(ctx)
}

// 4: presupuesto del llamador desconocido
func unknownParent(ctx context.Context) { // want unknownParent:"necesita 1h0m0s"
	c, cancel := context.WithTimeout(ctx, time.Hour)
	defer cancel()
	use(c)
}

// 5: el callee entra
func calleeFits() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	fetch3s(ctx)
}

// 6: los reintentos entran
func retriesFit() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for i := 0; i < 2; i++ {
		c, cancel := context.WithTimeout(ctx, 2*time.Second)
		use(c)
		cancel()
	}
}

// 7: cota no constante
func dynamicBound(n int) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for i := 0; i < n; i++ {
		c, cancel := context.WithTimeout(ctx, 2*time.Second)
		use(c)
		cancel()
	}
}

// 8: timeout no constante
func dynamicTimeout(d time.Duration) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	c, cancel2 := context.WithTimeout(ctx, d)
	defer cancel2()
	use(c)
}

// 9: reasignado dentro de un if
func reassignedInBranch(x bool) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if x {
		ctx, cancel = context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
	}
	fetch3s(ctx)
}

// 10: goroutine aparte
func goroutine() {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	go fetch3s(ctx)
}

// 11: clausura
func closure() func() {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	return func() { fetch3s(ctx) }
}

// 12: suprimido a propósito
func suppressed(ctx context.Context) {
	use(context.Background()) //deadline:ok trabajo en segundo plano que debe sobrevivir al request
}

// 13: intentos condicionales no cuentan como seguros
func conditionalAttempts(fail func() bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	for i := 0; i < 5; i++ {
		if fail() {
			c, cancel := context.WithTimeout(ctx, 2*time.Second)
			use(c)
			cancel()
		}
	}
}

// 14: variable del loop modificada en el cuerpo
func loopVarModified() {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	for i := 0; i < 5; i++ {
		c, cancel := context.WithTimeout(ctx, 2*time.Second)
		use(c)
		cancel()
		i += 2
	}
}

type holder struct{ ctx context.Context }

// 15: contexto desde un campo
func fromField(h holder) {
	fetch3s(h.ctx)
}

// 16: raíz con timeout sin ctx parámetro
func rootOnly() {
	ctx, cancel := context.WithTimeout(context.Background(), time.Hour)
	defer cancel()
	use(ctx)
}

// 17: WithCancel hereda 5 s y el hijo de 3 s entra
func cancelChild() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cc, stop := context.WithCancel(ctx)
	defer stop()
	c, cancel2 := context.WithTimeout(cc, 3*time.Second)
	defer cancel2()
	use(c)
}

// 18: llamadas secuenciales (por diseño no se suman)
func sequential() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	fetch3s(ctx)
	fetch3s(ctx)
}

// 19: dirección tomada
func addressTaken(set func(*context.Context)) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	set(&ctx)
	fetch3s(ctx)
}

// 20: espera no constante y intentos que entran
func dynamicBackoff(backoff time.Duration) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for i := 0; i < 2; i++ {
		c, cancel := context.WithTimeout(ctx, 2*time.Second)
		use(c)
		cancel()
		time.Sleep(backoff)
	}
}
