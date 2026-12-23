package ogma

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/proto"
)

func TestCommandRunner(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("needs the macOS sandbox")
	}
	work, home := t.TempDir(), t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, ".ssh"), 0o700); err != nil {
		t.Fatal(err)
	}
	for path, text := range map[string]string{
		filepath.Join(home, ".ssh", "id"): "private", filepath.Join(home, "open"): "readable",
	} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(work, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	r := &CommandRunner{Env: []string{"HOME=" + home, "PATH=/usr/bin:/bin", "SOME_API_KEY=secret-value"}}
	run := func(command string) (proto.PlanCheck, error) {
		t.Helper()
		return r.RunCheck(t.Context(), PlanCheckRequest{Cwd: work, Check: proto.PlanCheck{Command: command}})
	}
	for command, want := range map[string]proto.PlanCheckStatus{
		"true":                     proto.CheckPassed,
		"echo fine":                proto.CheckPassed,
		"echo 3 passed, 2 skipped": proto.CheckSkipped,
		"exit 3":                   proto.CheckFailed,
		"no-such-command":          proto.CheckFailed,
		"echo x > inside":          proto.CheckPassed,
		`echo x > "$TMPDIR/x"`:     proto.CheckPassed,
		`echo x > "$HOME/outside"`: proto.CheckFailed,
		"echo x > .git/config":     proto.CheckFailed,
		`cat "$HOME/open"`:         proto.CheckPassed,
		`cat "$HOME/.ssh/id"`:      proto.CheckFailed,
		`test -z "$SOME_API_KEY"`:  proto.CheckPassed,
		"nc -z -w 2 192.0.2.1 80":  proto.CheckFailed,
		"printf 'ok  \\tm/a\\t0.1s\\n?   \\tm/b\\t[no test files]\\n'": proto.CheckPassed,
		"printf '?   \\tm/b\\t[no test files]\\n'":                     proto.CheckSkipped,
		"printf 'ok  \\tm/a\\t0.1s [no tests to run]\\n'":              proto.CheckSkipped,
	} {
		if got, err := run(command); err != nil || got.Status != want || got.ExitCode == nil {
			t.Errorf("%s: %+v, %v; want %s", command, got, err, want)
		}
	}
	// Caches work even when the home itself is kept from the commands.
	r.Private = []string{home}
	for command, want := range map[string]proto.PlanCheckStatus{
		`mkdir -p "$HOME/Library/Caches/go-build" && echo x > "$HOME/Library/Caches/go-build/x" && cat "$HOME/Library/Caches/go-build/x"`: proto.CheckPassed,
		`cat "$HOME/open"`: proto.CheckFailed,
	} {
		if got, err := run(command); err != nil || got.Status != want {
			t.Errorf("private home, %s: %+v, %v; want %s", command, got, err, want)
		}
	}
	r.Private = nil
	if got, _ := run("echo password=hunter2"); strings.Contains(got.Output, "hunter2") || got.Output == "" {
		t.Errorf("output not masked: %q", got.Output)
	}
	if got, err := run(""); err == nil || got.Status == proto.CheckPassed {
		t.Errorf("no command: %+v, %v", got, err)
	}
	if got, _ := run("yes | head -c 9000000"); got.OutputState != "truncated" || len(got.Output) > 5000 {
		t.Errorf("long output: %s, %d bytes", got.OutputState, len(got.Output))
	}

	// A command that takes too long, or that is stopped, goes with all it started.
	r.Timeout = 300 * time.Millisecond
	started := time.Now()
	if got, err := run("(sleep 1; echo late > late) & sleep 30"); err == nil || got.Status == proto.CheckPassed || time.Since(started) > 5*time.Second {
		t.Errorf("timeout: %+v, %v", got, err)
	}
	time.Sleep(1200 * time.Millisecond)
	if _, err := os.Stat(filepath.Join(work, "late")); err == nil {
		t.Error("a child outlived its check")
	}
	r.Timeout = 0
	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()
	if got, err := r.RunCheck(ctx, PlanCheckRequest{Cwd: work, Check: proto.PlanCheck{Command: "sleep 30"}}); err == nil || got.Status == proto.CheckPassed {
		t.Errorf("stopped: %+v, %v", got, err)
	}
}

func TestSuggestCommands(t *testing.T) {
	for in, want := range map[string][]string{
		"go test ./...": {"go test ./..."},
		"Run `go vet ./...` and `npm test`, see `x`": {"go vet ./...", "npm test"},
		"Check the file":               nil,
		"make sure that it works.":     nil,
		"运行 `make`，再看 `README.md`":     {"make"},
		"go build ./...\n$ ./check.sh": {"go build ./...", "./check.sh"},
	} {
		if got := suggestCommands(in); !slices.Equal(got, want) {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func TestConfirmChecks(t *testing.T) {
	st := store.PlanStateRecord{}
	if err := confirmChecks(&st, []string{" go test ./... ", "", "go vet ./...", "go vet ./..."}); err != nil || len(st.Checks) != 2 || st.Checks[0].Command != "go test ./..." {
		t.Fatalf("%+v, %v", st.Checks, err)
	}
	st.Checks[0].Status = proto.CheckPassed
	if err := confirmChecks(&st, []string{"go test ./...", "go vet ./..."}); err != nil || st.Checks[0].Status != proto.CheckPassed {
		t.Fatal("the same commands lost their results")
	}
	if err := confirmChecks(&st, []string{"true"}); err != nil || len(st.Checks) != 1 || st.Checks[0].Status != proto.CheckUnrun {
		t.Fatalf("%+v, %v", st.Checks, err)
	}
	if err := confirmChecks(&st, nil); err != nil || len(st.Checks) != 1 {
		t.Fatal("nil must keep the checks")
	}
	if err := confirmChecks(&st, []string{"a\nb"}); err == nil {
		t.Fatal("took a command of two lines")
	}
}

func TestParseReview(t *testing.T) {
	for in, want := range map[string]string{
		`{"status":"approved","summary":"ok"}`:                                                 "approved",
		"Fine:\n```json\n{\"status\":\"changes_requested\",\"summary\":\"no {x}\"}\n```":       "changes_requested",
		`{"status":"approved","summary":"a"} no: {"status":"changes_requested","summary":"b"}`: "changes_requested",
		"Looks good":                         "",
		`{"status":"approved"}`:              "",
		`{"status":"passed","summary":"ok"}`: "",
		`{"status":"approved","summary":`:    "",
		"":                                   "",
	} {
		if got, err := parseReview(in); got.Status != want || (err == nil) != (want != "") {
			t.Errorf("%q: %+v, %v", in, got, err)
		}
	}
}

// The last run of a command counts; any other failure needs the user's word.
func TestFailedCommands(t *testing.T) {
	const ph, ws = "p", "w"
	type run struct {
		id, command string
		exit        int
	}
	check := proto.PlanCheck{ID: "command-1", Title: "make check", Command: "make check", Required: true, Phase: "verification",
		Status: proto.CheckPassed, ExitCode: intPtr(0), OutputState: "full", PlanHash: ph, WorkspaceHash: ws}
	eval := func(runs []run, history ...proto.PlanCheck) []proto.PlanBlocker {
		plan := makeSevenStepCompletedPlan("p1")
		calls := map[string]corroboratedCall{}
		for i, r := range runs {
			calls[r.id] = corroboratedCall{
				Call:      proto.Call(r.id, "shell", map[string]string{"command": r.command}),
				Result:    proto.ToolResult{CallID: r.id, Name: "shell", Content: "x", ExitCode: intPtr(r.exit)},
				HasResult: true, Ended: i + 1,
			}
			plan.Steps[0].Evidence.Tools = append(plan.Steps[0].Evidence.Tools, proto.EvidenceTool{CallID: r.id, Name: "shell", Status: "completed"})
		}
		applyCorroboration(&plan, calls)
		_, blockers, state := evaluateChecks(plan, store.PlanStateRecord{PlanID: "p1", Checks: []proto.PlanCheck{check}, CheckHistory: history}, ph, ws, calls)
		if (state == "passed") != (len(blockers) == 0) {
			t.Errorf("%v: %s with %+v", runs, state, blockers)
		}
		return blockers
	}
	if b := eval([]run{{"a", "go test ./...", 1}, {"b", "go test ./...", 0}}); len(b) != 0 {
		t.Errorf("a later pass of the same command: %+v", b)
	}
	if b := eval([]run{{"a", "make check", 1}}); len(b) != 0 {
		t.Errorf("a passed check of the same command: %+v", b)
	}
	if b := eval([]run{{"b", "go test ./...", 0}, {"a", "go test ./...", 1}}); len(b) != 1 {
		t.Errorf("a pass before the failure counted: %+v", b)
	}
	b := eval([]run{{"a", "go test ./...", 1}, {"b", "go test ./a", 0}})
	if len(b) != 1 || b[0].CallID != "a" || b[0].Command != "go test ./..." {
		t.Errorf("another command's pass counted: %+v", b)
	}
	if b := eval([]run{{"a", "go test ./...", 1}}, proto.PlanCheck{Phase: "repro", EvidenceCallID: "a"}); len(b) != 0 {
		t.Errorf("a failure the user expected: %+v", b)
	}
}

func TestExpectFailureNeedsABlocker(t *testing.T) {
	st, sid := openPlanTestStore(t, t.TempDir())
	s := New(Options{Store: st})
	x, _ := s.host.Session(t.Context(), sid)
	plan := proto.Plan{ID: "p1", Acceptance: proto.PlanAcceptance{Blockers: []proto.PlanBlocker{
		{Code: "check_failed", CallID: "a", Command: "go test"}, {Code: "check_failed", CheckID: "command-1"},
		{Code: "check_failed", CallID: "a2", Command: "go test"}, {Code: "check_failed", CallID: "other", Command: "go vet"}}}}
	for _, id := range []string{"", "b", "command-1"} {
		if s.expectFailure(t.Context(), x, plan, id) == nil {
			t.Errorf("took %q", id)
		}
	}
	if err := s.expectFailure(t.Context(), x, plan, "a"); err != nil {
		t.Fatal(err)
	}
	got, err := st.ReadPlanState(t.Context(), sid)
	if err != nil || len(got.CheckHistory) != 2 || got.CheckHistory[0].EvidenceCallID != "a" || got.CheckHistory[1].EvidenceCallID != "a2" || got.CheckHistory[0].Phase != "repro" {
		t.Fatalf("%+v, %v", got, err)
	}
}

// A stopped verification keeps no result of the command it cut off.
func TestStoppedVerification(t *testing.T) {
	st, sid := openPlanTestStore(t, t.TempDir())
	ctx, cancel := context.WithCancel(t.Context())
	s := New(Options{Store: st, PlanCheckRunner: &funcPlanCheckRunner{fn: func(ctx context.Context, req PlanCheckRequest) (proto.PlanCheck, error) {
		if req.Check.Command == "second" {
			cancel()
			return proto.PlanCheck{Status: proto.CheckPassed, ExitCode: intPtr(0)}, errors.New("killed")
		}
		return proto.PlanCheck{Status: proto.CheckPassed, ExitCode: intPtr(0), OutputState: "full"}, nil
	}}})
	x, _ := s.host.Session(t.Context(), sid)
	plan := makeSevenStepCompletedPlan("p1")
	plan.Binding.PlanHash = computePlanHash(plan)
	if err := s.confirmPlanCommands(t.Context(), x, plan, []string{"first", "second", "third"}); err != nil {
		t.Fatal(err)
	}
	if err := s.runPlanVerification(ctx, x, "", plan); err != nil {
		t.Fatal(err)
	}
	got, _ := st.ReadPlanState(t.Context(), sid)
	var states []proto.PlanCheckStatus
	for _, c := range got.Checks {
		states = append(states, c.Status)
	}
	if !slices.Equal(states, []proto.PlanCheckStatus{proto.CheckPassed, proto.CheckUnrun, proto.CheckUnrun}) {
		t.Fatal(states)
	}
}
