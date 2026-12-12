package ogma_test

import (
	"os/exec"
	"strings"
	"testing"
)

const module = "github.com/shqingda/versta"

// Only package ogma may import acp-go so the rest of Versta stays decoupled
// from the ACP wire protocol.
func TestOnlyOgmaImportsACPGo(t *testing.T) {
	out, err := exec.Command("go", "list", "-f", `{{$p := .ImportPath}}{{range .Imports}}{{$p}} {{.}}{{"\n"}}{{end}}`, module+"/...").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if line == "" {
			continue
		}
		pkg, dep, _ := strings.Cut(line, " ")
		if strings.HasPrefix(dep, "github.com/shqingda/acp-go") && pkg != module+"/ogma" {
			t.Errorf("%s imports %s (only %s/ogma may import acp-go)", pkg, dep, module)
		}
	}
}
