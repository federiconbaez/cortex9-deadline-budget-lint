# CONTRATO — cortex9-deadline-budget-lint (`deadlinebudget`)

## Dolor
Los timeouts de `context` se encadenan mal y nadie lo ve en el code review:
- un handler con 2 s de presupuesto llama a un cliente que se arma su propio `WithTimeout(ctx, 5*time.Second)`;
- un loop de 3 reintentos de 2 s cada uno vive dentro de un presupuesto de 5 s, así que el último intento nunca corre completo;
- una función que recibe `ctx` crea `context.Background()` y pierde el deadline y la cancelación del llamador.

## Dominio (puro, sin go/ast)
Un **modelo abstracto por función**: parámetros `ctx`, derivaciones `WithTimeout(padre, D)`, raíces (`context.Background`/`context.TODO`),
llamadas con un `ctx` como argumento, esperas (`time.Sleep(D)`) y loops con cantidad de vueltas constante.
- **Presupuesto** de cada contexto: `min(presupuesto del padre, D)`; desconocido si viene de un parámetro sin dato.
- **Necesidad** de una función: el mayor timeout que deriva directamente de su `ctx` parámetro, más lo que necesitan las
  funciones a las que les pasa ese `ctx` (× vueltas si es dentro de un loop). Se propaga por el call graph: dentro del
  paquete por punto fijo y entre paquetes como *fact* de `go/analysis`.
- Reglas:
  - **DB001** contexto nuevo desde `context.Background`/`context.TODO` en una función que recibe `ctx`.
  - **DB002** timeout hijo mayor que el presupuesto del padre.
  - **DB003** llamada a una función que necesita más tiempo del que le queda al `ctx` que recibe.
  - **DB004** loop de reintentos: `N × intento + (N−1) × espera` excede el presupuesto aunque un intento solo entre.
- Nunca se reporta con información incompleta: variables reasignadas, timeouts no constantes o bucles sin cota constante
  quedan como desconocidos.

## Puertos
- `Loader`: entrega paquetes tipados (lo implementa el driver de `go/analysis`).
- `Diagnostics`: recibe hallazgos con posición, regla y mensaje.

## Adaptadores
- `analyzer`: `*analysis.Analyzer` que traduce el AST tipado al modelo, exporta las necesidades como facts y reporta.
- `cmd/deadlinebudget`: `singlechecker` (`-json`, `-fix` no aplica), usable como `go vet -vettool`.
- `plugin`: módulo de golangci-lint (`register.Plugin`).
- Supresión con el comentario `//deadline:ok` en la línea.

## Aceptación
- `analysistest` con **20 casos positivos** (cada uno con su `// want`) y **20 negativos** sin diagnósticos: 0 falsos positivos.
- Un caso entre paquetes que solo se detecta por la propagación de facts.
- Tests de dominio de presupuesto, necesidad y cada regla.
