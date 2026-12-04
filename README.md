# cortex9-deadline-budget-lint (`deadlinebudget`)

Analizador de Go (`go/analysis`) que encuentra **timeouts de `context` mal encadenados**. Propaga por el call graph cuánto tiempo pide cada función a su `ctx`, también entre paquetes, y lo compara con el presupuesto que le queda al llamador.

```bash
go install github.com/federiconbaez/cortex9-deadline-budget-lint/cmd/deadlinebudget@latest
deadlinebudget ./...
```

## Qué detecta

| regla | caso | ejemplo |
|---|---|---|
| **DB001** | contexto nuevo desde `context.Background`/`context.TODO` en una función que recibe `ctx` | se pierden el deadline y la cancelación del request |
| **DB002** | timeout hijo mayor que el presupuesto del padre | `WithTimeout(ctx2s, 5*time.Second)` |
| **DB003** | llamada a una función que espera más de lo que le queda al `ctx` | handler de 2 s → `Reserve` con 3 s propios |
| **DB004** | reintentos que no entran: `N × intento + (N−1) × espera > presupuesto` | 3 × 2 s en 5 s: el último intento nunca corre completo |

Salida real de `make demo` sobre [`examples/service`](examples/service/service.go):

```
examples/service/service.go:42:12: DB003: Inventory.Reserve espera hasta 3s pero al contexto le quedan 2s
examples/service/service.go:45:9: DB003: Payments.Charge espera hasta 4s pero al contexto le quedan 2s
examples/service/service.go:50:16: DB001: contexto nuevo desde Background/TODO en una función que recibe ctx: …
```

`Payments.Charge` no tiene un timeout de 4 s escrito en ningún lado. Hace 3 intentos de 1 s con 500 ms de espera entre cada uno (3 × 1 s + 2 × 0,5 s), y eso es lo que se propaga hasta `Checkout`.

## Precisión

- `analysistest` con **20 casos positivos**, cada uno con su `// want`, y **20 negativos**: cualquier diagnóstico en un negativo hace fallar el test, así que hay **0 falsos positivos** en el corpus.
- Los negativos cubren lo que el analizador **decide no reportar**: cotas o timeouts no constantes, variables reasignadas dentro de un `if`, direcciones tomadas, clausuras, goroutines, contextos que vienen de un campo, intentos condicionales dentro de un loop y llamadas secuenciales.
- Un caso entre paquetes (`remote.Relay` → `remote.Fetch`, 10 s) solo se detecta gracias a los *facts*.

La regla de diseño es no reportar nunca con información incompleta: lo dudoso queda como "presupuesto desconocido".

## Cómo funciona

1. El adaptador traduce cada función a un **modelo abstracto**: parámetros `ctx`, `WithTimeout(padre, D)`, raíces `context.Background`/`context.TODO`, llamadas que reciben un `ctx`, `time.Sleep(D)` y loops de cota constante (`for i := 0; i < N; i++`, `for range N`). Lo que está dentro de un `if` o un `switch` se revisa, pero no cuenta como intento seguro.
2. El dominio, puro y sin `go/ast`, calcula el **presupuesto** de cada contexto, `min(padre, D)`. `WithCancel`, `WithValue` y `WithDeadline` heredan el del padre, que es una cota superior segura.
3. La **necesidad** de cada función es el mayor timeout que deriva de su `ctx`, más lo que necesitan las funciones a las que se lo pasa, multiplicado por las vueltas si es un loop. Dentro del paquete se calcula por punto fijo; entre paquetes se exporta como *fact*.

## Uso

```bash
deadlinebudget ./...                                   # sale con 3 si hay diagnósticos
deadlinebudget -json ./...                             # JSON estándar de go/analysis
go vet -vettool="$(which deadlinebudget)" ./...
```

**golangci-lint** (módulo): en `.custom-gcl.yml`

```yaml
version: v2.15.0
plugins:
  - module: github.com/federiconbaez/cortex9-deadline-budget-lint
    import: github.com/federiconbaez/cortex9-deadline-budget-lint/plugin
```

y en `.golangci.yml`, `linters.settings.custom.deadlinebudget: {type: module}`.

**Suprimir** un caso intencional, como un trabajo en segundo plano que debe sobrevivir al request:

```go
go audit(context.Background()) //deadline:ok el audit no depende del request
```

## Arquitectura (hexagonal)

```
 cmd/deadlinebudget · plugin ──► adapters/analyzer (AST tipado → modelo, facts, diagnósticos)
                                        │ implementa
                         ports: Loader · NeedStore · Diagnostics
                                        │
                         app.Analyze ──► domain/budget (puro): Check · Need · SolveNeeds
```

`scripts/check-hexagonal.sh` usa `go list` para verificar que `internal/domain` no importe E/S ni otras capas.

## Desarrollo

```bash
make lint   # gofmt, go vet, chequeo hexagonal, golangci-lint
make test   # go test -race: dominio, analysistest (40 casos) y plugin
make demo   # servicio de ejemplo contra la salida esperada, vía go vet y en JSON
```

## Límites

- Solo timeouts **constantes**. Un `WithTimeout(ctx, cfg.Timeout)` queda desconocido.
- Las llamadas secuenciales no se suman: dos llamadas de 3 s en 5 s no se reportan, porque cada timeout es un techo y no una duración.
- Las clausuras y las goroutines no se analizan como parte del flujo de la función.
- Las llamadas por interfaz no tienen callee estático y no propagan necesidad.
