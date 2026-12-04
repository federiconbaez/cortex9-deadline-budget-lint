// Comando deadlinebudget: corre el analizador sobre paquetes de Go.
//
//	deadlinebudget ./...
//	go vet -vettool=$(which deadlinebudget) ./...
package main

import (
	"golang.org/x/tools/go/analysis/singlechecker"

	"github.com/federiconbaez/cortex9-deadline-budget-lint/internal/adapters/analyzer"
)

func main() { singlechecker.Main(analyzer.Analyzer) }
