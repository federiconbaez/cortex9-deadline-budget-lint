package plugin

import (
	"testing"

	"github.com/golangci/plugin-module-register/register"
)

func TestRegistered(t *testing.T) {
	newPlugin, err := register.GetPlugin("deadlinebudget")
	if err != nil {
		t.Fatal(err)
	}
	p, err := newPlugin(nil)
	if err != nil {
		t.Fatal(err)
	}
	as, err := p.BuildAnalyzers()
	if err != nil || len(as) != 1 || as[0].Name != "deadlinebudget" {
		t.Fatalf("%v %v", as, err)
	}
	if p.GetLoadMode() != register.LoadModeTypesInfo {
		t.Fatal("modo de carga")
	}
}
