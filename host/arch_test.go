package host_test

import (
	"os/exec"
	"strings"
	"testing"
)

const module = "github.com/shqingda/versta/"

// The host serves any kernel, so it needs none: what it still takes from
// the Go kernel is listed here and goes away with it. It knows nothing of
// the client, the view or windows.
func TestNeedsNoKernel(t *testing.T) {
	still := map[string]bool{
		"host kernel/skills":    true, // reading skills, to move here too
		"host/mcp kernel/tools": true, // host/mcp/tools.go: tools as the Go kernel takes them
		"host/mcp kernel/perm":  true,
	}
	out, err := exec.Command("go", "list", "-f", `{{$p := .ImportPath}}{{range .Imports}}{{$p}} {{.}}{{"\n"}}{{end}}`, module+"host/...").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		pkg, dep, _ := strings.Cut(line, " ")
		edge := strings.TrimPrefix(pkg, module) + " " + strings.TrimPrefix(dep, module)
		switch {
		case still[edge]:
			delete(still, edge)
		case strings.HasPrefix(dep, module+"kernel/"), strings.HasPrefix(dep, module+"client"),
			strings.HasPrefix(dep, module+"view"), strings.HasPrefix(dep, "github.com/egoist/mygo"):
			t.Errorf("%s imports %s", pkg, dep)
		}
	}
	for edge := range still {
		t.Errorf("no longer imported, take it off the list: %s", edge)
	}
}
