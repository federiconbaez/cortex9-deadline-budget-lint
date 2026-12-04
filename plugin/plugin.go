// Package plugin registra el analizador como módulo de golangci-lint (`golangci-lint custom`).
package plugin

import (
	"github.com/golangci/plugin-module-register/register"
	"golang.org/x/tools/go/analysis"

	"github.com/federiconbaez/cortex9-deadline-budget-lint/internal/adapters/analyzer"
)

func init() { register.Plugin("deadlinebudget", New) }

type deadlineBudget struct{}

// New crea el plugin; no tiene configuración.
func New(any) (register.LinterPlugin, error) { return deadlineBudget{}, nil }

func (deadlineBudget) BuildAnalyzers() ([]*analysis.Analyzer, error) {
	return []*analysis.Analyzer{analyzer.Analyzer}, nil
}

func (deadlineBudget) GetLoadMode() string { return register.LoadModeTypesInfo }
