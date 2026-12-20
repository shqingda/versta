package ogma_test

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/shqingda/versta/proto"
)

// Every built-in tool that needs no network or other program works. Some
// load files of their own, which a bundle can lack while all else runs:
// scripts/bundle-ogma.sh runs this on what it built.
func TestBuiltInTools(t *testing.T) {
	cmd, home := ogmaFixtureEnv(t)
	config := filepath.Join(home, "config.json")
	b, err := os.ReadFile(config)
	if err != nil {
		t.Fatal(err)
	}
	var settings map[string]any
	if err := json.Unmarshal(b, &settings); err != nil {
		t.Fatal(err)
	}
	settings["index"] = map[string]any{"enabled": true}
	b, _ = json.Marshal(settings)
	if err := os.WriteFile(config, b, 0o600); err != nil {
		t.Fatal(err)
	}

	work := t.TempDir()
	if out, err := exec.Command("git", "init", "-q", work).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}
	for name, data := range map[string]string{"a.txt": "needle\n", "n.pdf": onePagePDF("in a pdf")} {
		if err := os.WriteFile(filepath.Join(work, name), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	h := harnessAt(t, work, cmd, home, filepath.Join(t.TempDir(), "versta.db"))
	var x proto.Session
	h.call(proto.MethodSessionCreate, proto.SessionCreate{Cwd: work, Mode: "full"}, &x)

	// use runs one tool and returns its output, which has to contain want.
	use := func(tool string, args map[string]any, want string) string {
		t.Helper()
		in, _ := json.Marshal(args)
		ran := h.countEvents(x.ID, proto.EventToolEnd)
		h.answer(x.ID, fmt.Sprintf("call %s %s", tool, in))
		if h.countEvents(x.ID, proto.EventToolEnd) == ran {
			t.Errorf("%s did not run", tool)
			return ""
		}
		e, _ := h.lastEvent(x.ID, proto.EventToolEnd)
		var end struct {
			Result struct {
				Content string
				IsError bool
			}
		}
		if err := json.Unmarshal(e.Data, &end); err != nil {
			t.Fatal(err)
		}
		if end.Result.IsError || !strings.Contains(end.Result.Content, want) {
			t.Errorf("%s: %.400q, want %q", tool, end.Result.Content, want)
		}
		return end.Result.Content
	}
	type args = map[string]any
	use("shell", args{"command": "echo $((20+22))"}, "42")
	use("list_files", args{}, "a.txt")
	use("search", args{"pattern": "needle"}, "a.txt")
	use("read_file", args{"path": "a.txt"}, "needle")
	use("read_file", args{"path": "n.pdf"}, "in a pdf")
	use("write_file", args{"path": "b.txt", "content": "written"}, "")
	holds(t, filepath.Join(work, "b.txt"), "written")
	use("git_status", args{}, "b.txt")
	use("codemode", args{"code": "print(6*7)"}, "42")
	use("codemode", args{"code": `print(await tools.read_file({path: "a.txt"}))`}, "needle")
	use("index_codebase", args{}, "Indexed")
	use("semantic_search", args{"query": "needle"}, "a.txt")

	id := regexp.MustCompile(`[0-9a-f]{8}-[0-9a-f-]{27}`).FindString(
		use("terminal_start", args{"command": "read x; echo got-$x; sleep 60"}, "started"))
	use("terminal_send", args{"id": id, "input": "abc\r"}, "")
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		e := ""
		if time.Now().After(end) {
			e = "got-abc"
		}
		if out := use("terminal_read", args{"id": id}, e); strings.Contains(out, "got-abc") || e != "" {
			break
		}
	}
	use("terminal_stop", args{"id": id}, "")
}

// onePagePDF is a PDF with one line of text.
func onePagePDF(text string) string {
	draw := "BT /F1 12 Tf 20 100 Td (" + text + ") Tj ET"
	var b strings.Builder
	b.WriteString("%PDF-1.4\n")
	var at []int
	for i, o := range []string{
		"<</Type/Catalog/Pages 2 0 R>>",
		"<</Type/Pages/Kids[3 0 R]/Count 1>>",
		"<</Type/Page/Parent 2 0 R/MediaBox[0 0 200 200]/Contents 4 0 R/Resources<</Font<</F1 5 0 R>>>>>>",
		fmt.Sprintf("<</Length %d>>stream\n%s\nendstream", len(draw), draw),
		"<</Type/Font/Subtype/Type1/BaseFont/Helvetica>>",
	} {
		at = append(at, b.Len())
		fmt.Fprintf(&b, "%d 0 obj%s endobj\n", i+1, o)
	}
	xref := b.Len()
	b.WriteString("xref\n0 6\n0000000000 65535 f \n")
	for _, n := range at {
		fmt.Fprintf(&b, "%010d 00000 n \n", n)
	}
	fmt.Fprintf(&b, "trailer<</Size 6/Root 1 0 R>>\nstartxref\n%d\n%%%%EOF", xref)
	return b.String()
}
