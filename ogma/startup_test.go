package ogma_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/shqingda/versta/ogma"
	"github.com/shqingda/versta/proto"
)

// TestStartupSample measures a fresh offline backend. Run via scripts/measure.sh.
// The desktop shell, browser and real account sign-in are outside this test.
func TestStartupSample(t *testing.T) {
	if os.Getenv("VERSTA_MEASURE") == "" {
		t.Skip("use scripts/measure.sh")
	}
	cmd, home := ogmaFixtureEnv(t)
	work, db := t.TempDir(), filepath.Join(t.TempDir(), "versta.db")
	trace := func(stage string, d time.Duration) { t.Logf("%s=%.2fms", stage, float64(d)/float64(time.Millisecond)) }
	start := time.Now()
	h := harnessAt(t, work, cmd, home, db, func(o *ogma.Options) {
		o.Trace = trace
		if os.Getenv("VERSTA_BUNDLED") == "1" {
			o.ProviderCatalog = filepath.Join(filepath.Dir(cmd[0]), "providers.json")
			if path := os.Getenv("VERSTA_PROVIDER_CATALOG"); path != "" {
				o.ProviderCatalog = path
			}
		}
		o.Env = []string{"HOME=" + home, "PATH=" + os.Getenv("PATH"), "TMPDIR=" + os.TempDir()}
		trace("db_open", time.Since(start))
	})
	trace("ready", time.Since(start))
	var providers []proto.Provider
	h.call(proto.MethodProviders, nil, &providers)
	if len(providers) < 30 {
		t.Fatal("incomplete catalog")
	}
	trace("providers", time.Since(start))
	again := time.Now()
	h.call(proto.MethodProviders, nil, nil)
	trace("repeat", time.Since(again))
	h.call(proto.MethodAccounts, nil, nil)
	trace("accounts", time.Since(start))
	sid := h.session(work).ID
	trace("session", time.Since(start))
	if got := h.answer(sid, "hello"); got != "echo: hello" {
		t.Fatal(got)
	}
	trace("reply", time.Since(start))
	time.Sleep(time.Second)
	for name, pid := range map[string]int{"go_test": os.Getpid(), "ogma": h.srv.AgentPID()} {
		if pid <= 0 {
			t.Fatal("missing process")
		}
		out, err := exec.Command("ps", "-p", strconv.Itoa(pid), "-o", "rss=").Output()
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("%s=%sKiB", name, strings.TrimSpace(string(out)))
	}
}
