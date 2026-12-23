package service

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestTheSpecificationIsWhatSpecModeOpensAndThePageOfRules(t *testing.T) {
	events := `{"name":"events","paths":["../shared/events/"],"modes":["spec","platform"]}`
	f := newFixture(t, func() (string, error) {
		return strings.Replace(printed(t), `"areas":[`, `"areas":[`+events+`,`, 1), nil
	})
	f.svc = filepath.Join(f.svc, "shop")
	for _, name := range []string{"specrig.yaml", "tests/feature/pay.feature", "tests/feature/node_modules/x/x.feature", "tests/steps/pay.go",
		"tests/rules.md", "specrig.md", "package.json", "src/a.ts", "../shared/events/paid.yaml", "../shared/other.yaml"} {
		if err := os.MkdirAll(filepath.Dir(f.path(name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f.path(name), []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	text, ok := f.g.Specification(f.svc)

	want := []string{"../shared/events/paid.yaml", "tests/feature/pay.feature", "tests/rules.md"}
	if got := slices.Sorted(maps.Keys(text)); !ok || !slices.Equal(got, want) || text[want[1]] != want[1] {
		t.Errorf("%v %q", ok, got)
	}
}
