package ogma_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/shqingda/versta/ogma"
	"github.com/shqingda/versta/proto"
)

// TestA1GrokRealCrossFile verifies A1 (real cross-file development via Ogma)
// using ONLY the user-authorized xai/grok-4.7 (effort: low) model.
// Opt-in only: requires VERSTA_LIVE_GROK=1 and never runs in offline CI/S0.
func TestA1GrokRealCrossFile(t *testing.T) {
	if os.Getenv("VERSTA_LIVE_GROK") != "1" {
		t.Skip("set VERSTA_LIVE_GROK=1 to run authorized xai/grok-4.7 low live verification")
	}
	script := os.Getenv("VERSTA_E2E_OGMA")
	if script == "" {
		home, _ := os.UserHomeDir()
		script = filepath.Join(home, "Projects", "ogma", "dist", "ogma.mjs")
	}
	bun, err := exec.LookPath("bun")
	if err != nil {
		t.Fatalf("bun required: %v", err)
	}
	userHome, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	ogmaHome := os.Getenv("VERSTA_LIVE_OGMA_HOME")
	if ogmaHome == "" {
		ogmaHome = filepath.Join(userHome, ".versta", "ogma")
	}

	work := t.TempDir()
	gitIn(t, work, "init", "-q")
	if err := os.WriteFile(filepath.Join(work, "calc.mjs"), []byte("export const TAX_RATE = 0.2;\nexport function total(price) { return price - price * TAX_RATE; }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, "app.mjs"), []byte("import { total } from './calc.mjs';\nexport function invoice(p) { return `total=${total(p)}`; }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, "test.mjs"), []byte("import assert from 'node:assert/strict';\nimport { invoice } from './app.mjs';\nassert.equal(invoice(100), 'total=110');\nconsole.log('PASS');\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, work, "add", ".")
	gitIn(t, work, "commit", "-q", "-m", "init")

	db := filepath.Join(t.TempDir(), "versta.db")
	h := harnessAt(t, work, []string{bun, "--smol", script}, ogmaHome, db, func(o *ogma.Options) {
		o.ExtraArgs = nil
		o.UserDir = t.TempDir()
	})

	var accounts []proto.Account
	h.call(proto.MethodAccounts, nil, &accounts)
	for _, a := range accounts {
		t.Logf("account: provider=%s model=%s", a.Provider, a.Model)
	}
	var sess proto.Session
	h.call(proto.MethodSessionCreate, proto.SessionCreate{
		Cwd:    work,
		Mode:   "full",
		Model:  "xai/grok-4.7",
		Effort: "low",
		Title:  "A1 grok-4.7 low cross-file",
	}, &sess)
	if sess.ID == "" {
		t.Fatal("empty session id")
	}

	started := time.Now()
	h.call(proto.MethodPrompt, proto.Prompt{
		SessionID: sess.ID,
		Text:      "Fix the tax bug in calc.mjs (TAX_RATE should be 0.1 and total should add tax, not subtract) and update app.mjs to export formatInvoice as an alias of invoice. Run `node test.mjs` to verify it prints PASS.",
	}, nil)

	waitUntil(t, 90*time.Second, "grok-4.7 turn end", func() bool {
		return h.countEvents(sess.ID, proto.EventTurnEnd) >= 1
	})
	elapsed := time.Since(started)

	ev, ok := h.lastEvent(sess.ID, proto.EventTurnEnd)
	if !ok {
		t.Fatal("missing turn_end")
	}
	var end proto.TurnEnd
	_ = json.Unmarshal(ev.Data, &end)
	if end.Error != "" {
		t.Fatalf("turn failed: err=%s", end.Error)
	}

	// Independently verify the cross-file edits and test execution.
	cmd := exec.Command("node", "test.mjs")
	cmd.Dir = work
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("node test.mjs failed: %v\n%s", err, out)
	}
	appSrc, err := os.ReadFile(filepath.Join(work, "app.mjs"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(appSrc), "formatInvoice") {
		t.Fatalf("app.mjs missing formatInvoice export:\n%s", appSrc)
	}
	toolCalls := h.countEvents(sess.ID, proto.EventToolStart)
	t.Logf("A1 PASS: model=xai/grok-4.7 effort=low elapsed=%v toolCalls=%d in=%d out=%d",
		elapsed.Round(time.Millisecond), toolCalls, end.Usage.Input, end.Usage.Output)
}
