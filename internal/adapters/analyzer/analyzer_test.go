package analyzer_test

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/federiconbaez/cortex9-deadline-budget-lint/internal/adapters/analyzer"
)

// Positivos: cada `// want` debe aparecer. Negativos: cualquier diagnóstico es un falso positivo y falla.
func TestAnalyzer(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), analyzer.Analyzer, "positive", "negative")
}

func count(t *testing.T, file, pattern string) int {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "src", file))
	if err != nil {
		t.Fatal(err)
	}
	return len(regexp.MustCompile(pattern).FindAll(b, -1))
}

func TestCorpusSize(t *testing.T) {
	if n := count(t, "positive/positive.go", "// want `"); n != 20 {
		t.Fatalf("%d casos positivos, se esperaban 20", n)
	}
	if n := count(t, "negative/negative.go", `(?m)^// \d+: `); n != 20 {
		t.Fatalf("%d casos negativos, se esperaban 20", n)
	}
}
