package positive

import (
	"context"
	"time"

	"remote"
)

func fetch3s(ctx context.Context) { // want fetch3s:"necesita 3s"
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	<-ctx.Done()
}

func fetch1s(ctx context.Context) { // want fetch1s:"necesita 1s"
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	<-ctx.Done()
}

func fetchAll(ctx context.Context) { fetch3s(ctx) } // want fetchAll:"necesita 3s"

func retry3(ctx context.Context) { // want retry3:"necesita 3s"
	for i := 0; i < 3; i++ {
		fetch1s(ctx)
	}
}

type Client struct{}

func (c *Client) Get(ctx context.Context) { // want Get:"necesita 4s"
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	<-ctx.Done()
}

func (c *Client) Get1s(ctx context.Context) { fetch1s(ctx) } // want Get1s:"necesita 1s"

func use(context.Context) {}

// 1
func childExceeds() {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	ctx2, cancel2 := context.WithTimeout(ctx, 5*time.Second) // want `DB002: el timeout hijo de 5s excede el presupuesto del padre \(2s\)`
	defer cancel2()
	use(ctx2)
}

// 2
func childExceedsAfterParamNarrowing(ctx context.Context) { // want childExceedsAfterParamNarrowing:"necesita 1s"
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	ctx2, cancel2 := context.WithTimeout(ctx, 3*time.Second) // want `DB002`
	defer cancel2()
	use(ctx2)
}

// 3
func detached(ctx context.Context) {
	c, cancel := context.WithTimeout(context.Background(), time.Second) // want `DB001: contexto nuevo desde Background/TODO`
	defer cancel()
	use(c)
}

// 4
func detachedFromTodo(ctx context.Context) {
	use(context.TODO()) // want `DB001`
}

// 5
func calleeExceeds() {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	fetch3s(ctx) // want `DB003: .*fetch3s espera hasta 3s pero al contexto le quedan 1s`
}

// 6
func calleeTransitive() {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	fetchAll(ctx) // want `DB003: .*fetchAll espera hasta 3s`
}

// 7
func methodCallee(c *Client) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	c.Get(ctx) // want `DB003: .*Get espera hasta 4s`
}

// 8
func retries() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for i := 0; i < 3; i++ { // want `DB004: 3 intentos × 2s = 6s superan el presupuesto de 5s`
		c, cancel := context.WithTimeout(ctx, 2*time.Second)
		use(c)
		cancel()
	}
}

// 9
func retriesWithBackoff() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for i := 0; i < 2; i++ { // want `DB004: 2 intentos × 2s \+ 1 esperas × 1.5s = 5.5s`
		c, cancel := context.WithTimeout(ctx, 2*time.Second)
		use(c)
		cancel()
		time.Sleep(1500 * time.Millisecond)
	}
}

// 10
func retriesRangeInt() {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	for range 4 { // want `DB004: 4 intentos × 1s = 4s`
		fetch1s(ctx)
	}
}

// 11
func retriesInclusive() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for i := 1; i <= 3; i++ { // want `DB004: 3 intentos`
		c, cancel := context.WithTimeout(ctx, 2*time.Second)
		use(c)
		cancel()
	}
}

// 12
func deadlineInherits() {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	d, cancel2 := context.WithDeadline(ctx, time.Now().Add(time.Hour))
	defer cancel2()
	fetch3s(d) // want `DB003`
}

// 13
func valueInherits() {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	v := context.WithValue(ctx, struct{}{}, 1)
	fetch3s(v) // want `DB003`
}

// 14
func reassignedParam(ctx context.Context) { // want reassignedParam:"necesita 1s"
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	fetch3s(ctx) // want `DB003`
}

// 15
func crossPackage() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = remote.Relay(ctx) // want `DB003: remote.Relay espera hasta 10s pero al contexto le quedan 5s`
}

// 16
func needFromLoop() {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	retry3(ctx) // want `DB003: .*retry3 espera hasta 3s`
}

// 17
func varDecl(ctx context.Context) { // want varDecl:"necesita 1s"
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	var ctx2, cancel2 = context.WithTimeout(ctx, 10*time.Second) // want `DB002`
	defer cancel2()
	use(ctx2)
}

const budget = 500 * time.Millisecond

// 18
func namedConstant() {
	ctx, cancel := context.WithTimeout(context.Background(), budget)
	defer cancel()
	c, cancel2 := context.WithTimeout(ctx, time.Second) // want `DB002: el timeout hijo de 1s excede el presupuesto del padre \(500ms\)`
	defer cancel2()
	use(c)
}

type S struct{}

func (s *S) run(context.Context) {}

// 19
func (s *S) Do(ctx context.Context) {
	s.run(context.Background()) // want `DB001`
}

// 20
func retriesMethod(c *Client) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	for i := 0; i < 5; i++ { // want `DB004: 5 intentos × 1s = 5s`
		c.Get1s(ctx)
	}
}
