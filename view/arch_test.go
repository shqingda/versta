package view

import (
	"os/exec"
	"strings"
	"testing"
)

// deps lists the packages pkg depends on, itself included.
func deps(t *testing.T, pkg string) []string {
	t.Helper()
	out, err := exec.Command("go", "list", "-deps", "-f", "{{.ImportPath}}", pkg).Output()
	if err != nil {
		t.Fatalf("go list %s: %v", pkg, err)
	}
	return strings.Fields(string(out))
}

// The view knows nothing of windows: only the app (cmd/versta) binds it to
// MyGo. What it uses of MyGo is what the app's words (locales) use. The client
// is below the view and knows nothing of it.
func TestLayers(t *testing.T) {
	words := map[string]bool{}
	for _, d := range deps(t, "github.com/shqingda/versta/locales") {
		words[d] = true
	}
	allowed := func(p string) bool { return words[p] }
	for _, d := range deps(t, "github.com/shqingda/versta/view") {
		if strings.HasPrefix(d, "github.com/egoist/mygo") && !allowed(d) {
			t.Errorf("view depends on %s", d)
		}
	}
	for _, d := range deps(t, "github.com/shqingda/versta/client") {
		if strings.HasPrefix(d, "github.com/egoist/mygo") && !allowed(d) || d == "github.com/shqingda/versta/view" {
			t.Errorf("client depends on %s", d)
		}
	}
}
