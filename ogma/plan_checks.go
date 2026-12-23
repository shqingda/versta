package ogma

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/shqingda/versta/host"
	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/proto"
)

const (
	planCheckTimeout = 10 * time.Minute
	// Skipped tests are looked for in all that a command prints, so output
	// past this cannot be vouched for.
	maxCheckOutput = 8 << 20
	// keptCheckOutput is what is stored of it, from the end.
	keptCheckOutput = 4 << 10
	maxPlanCommands = 10
	maxPlanCommand  = 2000
)

// CommandRunner runs the verification commands the user confirmed in a macOS
// sandbox: they write to the workspace, temporary folders and build caches
// only, and reach no network but this machine.
type CommandRunner struct {
	Env     []string // the app's own when nil
	Private []string // folders kept from the commands, besides the usual ones with credentials
	Timeout time.Duration
}

const checkProfile = `(version 1)
(allow default)
(deny appleevent-send)
(deny lsopen)
(deny network-outbound)
(allow network-outbound (remote ip "localhost:*"))
(allow network-outbound (subpath (param "TMP")))
(deny file-write*)
(allow file-write* (subpath (param "WORK")) (subpath (param "TMP")) (subpath "/dev"))
(deny file-write* (subpath (param "GIT")))
`

func (r *CommandRunner) RunCheck(ctx context.Context, req PlanCheckRequest) (proto.PlanCheck, error) {
	res := proto.PlanCheck{Command: req.Check.Command, Phase: "verification", Status: proto.CheckUnavailable}
	if strings.TrimSpace(req.Check.Command) == "" {
		return res, errors.New("no verification command")
	}
	if runtime.GOOS != "darwin" {
		return res, errors.New("verification commands need the macOS sandbox")
	}
	work, err := filepath.EvalSymlinks(req.Cwd)
	if err != nil {
		return res, err
	}
	tmp, err := os.MkdirTemp("", "versta-check-")
	if err != nil {
		return res, err
	}
	defer os.RemoveAll(tmp)
	if tmp, err = filepath.EvalSymlinks(tmp); err != nil {
		return res, err
	}
	timeout := r.Timeout
	if timeout <= 0 {
		timeout = planCheckTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	env := r.Env
	if env == nil {
		env = os.Environ()
	}
	env = checkEnv(env, tmp)
	home := ""
	for _, kv := range env {
		if v, ok := strings.CutPrefix(kv, "HOME="); ok {
			home = v
		}
	}
	args := []string{"-D", "WORK=" + work, "-D", "TMP=" + tmp, "-D", "GIT=" + filepath.Join(work, ".git")}
	profile := checkProfile
	folder := func(rule, path string) {
		if real, err := filepath.EvalSymlinks(path); err == nil {
			path = real
		}
		name := fmt.Sprintf("P%d", len(args))
		args = append(args, "-D", name+"="+path)
		profile += fmt.Sprintf("(%s (subpath (param %q)))\n", rule, name)
	}
	private := slices.Clone(r.Private)
	if home != "" {
		for _, dir := range []string{".ssh", ".aws", ".gnupg", ".config/gh", ".versta", "Library/Keychains", "Library/Cookies"} {
			private = append(private, filepath.Join(home, dir))
		}
	}
	for _, dir := range private {
		folder("deny file-read-data file-write*", dir)
	}
	// The last rule that fits counts: a cache may lie in a folder kept from
	// the commands, as a demo's home is.
	if home != "" {
		_ = os.MkdirAll(filepath.Join(home, "Library", "Caches"), 0o700)
		for _, dir := range []string{"Library/Caches", ".cache", "go/pkg", ".npm", ".bun/install/cache", ".cargo/registry", ".gradle", ".m2", "Library/Developer/Xcode/DerivedData"} {
			folder("allow file-read-data file-write*", filepath.Join(home, dir))
		}
	}
	// Last, as a worktree lies in one of those folders. The rule on .git
	// comes again for the same reason.
	profile += `(allow file-read-data file-write* (subpath (param "WORK")))` + "\n" + `(deny file-write* (subpath (param "GIT")))` + "\n"

	args = append(args, "-p", profile, "/bin/sh", "-c", req.Check.Command)
	cmd := exec.Command("/usr/bin/sandbox-exec", args...)
	cmd.Dir, cmd.Env = work, env
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	out := &cappedOutput{max: maxCheckOutput}
	cmd.Stdout, cmd.Stderr = out, out
	// Something left in the background must not keep the check from ending.
	cmd.WaitDelay = 2 * time.Second
	if err := cmd.Start(); err != nil {
		return res, err
	}
	stop := context.AfterFunc(ctx, func() { _ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) })
	err = cmd.Wait()
	stop()
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) // what the command left behind
	text := out.buf.String()
	res.Output = checkTail(text)
	res.OutputState = "full"
	if text == "" {
		res.OutputState = "empty"
	} else if out.cut {
		res.OutputState = "truncated"
	}
	if ctx.Err() != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return res, fmt.Errorf("timed out after %s", timeout)
		}
		return res, ctx.Err()
	}
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		return res, err
	}
	code := cmd.ProcessState.ExitCode()
	res.ExitCode = &code
	res.Status = proto.CheckPassed
	if code != 0 {
		res.Status = proto.CheckFailed
	} else if skipped, n := detectSkippedTestOutput(withoutEmptyPackages(text)); skipped {
		res.Status, res.SkippedCount = proto.CheckSkipped, n
	}
	return res, nil
}

type cappedOutput struct {
	buf bytes.Buffer
	max int
	cut bool
}

func (o *cappedOutput) Write(p []byte) (int, error) {
	if room := o.max - o.buf.Len(); len(p) > room {
		o.cut = true
		o.buf.Write(p[:room])
		return len(p), nil
	}
	return o.buf.Write(p)
}

var _ io.Writer = (*cappedOutput)(nil)

var secretEnv = regexp.MustCompile(`(?i)(token|secret|passw|api_?key|credential|private_?key|auth_sock)`)

// checkEnv is env without credentials, and with a temporary folder of its own.
func checkEnv(env []string, tmp string) []string {
	out := make([]string, 0, len(env)+1)
	for _, kv := range env {
		name, _, _ := strings.Cut(kv, "=")
		if name != "TMPDIR" && !secretEnv.MatchString(name) {
			out = append(out, kv)
		}
	}
	return append(out, "TMPDIR="+tmp)
}

// checkTail is the end of what a command printed, for people to read.
func checkTail(s string) string {
	if from := len(s) - 16*keptCheckOutput; from > 0 {
		s = s[from:] // what this may cut in two is cut off below
	}
	s = strings.TrimSpace(host.RedactSecrets(s))
	if len(s) > keptCheckOutput {
		s = "…" + strings.ToValidUTF8(s[len(s)-keptCheckOutput:], "")
	}
	return s
}

var (
	reGoEmptyPackage = regexp.MustCompile(`(?m)^(?:\?\s+\S+\s+\[no test files\]|\s+\S+\s+coverage: 0\.0% of statements)\s*$`)
	reGoTested       = regexp.MustCompile(`(?m)^ok\s+\S+\s+(?:\(cached\)|[\d.]+s)\s*(?:coverage:.*)?$`)
)

// withoutEmptyPackages leaves out the packages without tests that "go test
// ./..." lists, once another one was tested: nothing was skipped in them.
func withoutEmptyPackages(s string) string {
	if !reGoTested.MatchString(s) {
		return s
	}
	return reGoEmptyPackage.ReplaceAllString(s, "")
}

// planChecks makes the commands the user confirmed the checks of a plan.
func planChecks(commands []string) ([]proto.PlanCheck, error) {
	var out []proto.PlanCheck
	for _, c := range commands {
		c = strings.TrimSpace(c)
		if c == "" || slices.ContainsFunc(out, func(o proto.PlanCheck) bool { return o.Command == c }) {
			continue
		}
		if len(c) > maxPlanCommand || strings.ContainsAny(c, "\x00\n\r") {
			return nil, proto.Errorf("bad_request", "invalid verification command")
		}
		out = append(out, proto.PlanCheck{
			ID: fmt.Sprintf("command-%d", len(out)+1), Title: c, Command: c,
			Required: true, Phase: "verification", Status: proto.CheckUnrun,
		})
	}
	if len(out) > maxPlanCommands {
		return nil, proto.Errorf("bad_request", "too many verification commands")
	}
	return out, nil
}

// confirmChecks takes up the commands the user confirmed. Those that did not
// change keep their results.
func confirmChecks(st *store.PlanStateRecord, commands []string) error {
	if commands == nil {
		return nil
	}
	checks, err := planChecks(commands)
	if err != nil {
		return err
	}
	same := slices.EqualFunc(checks, st.Checks, func(a, b proto.PlanCheck) bool { return a.Command == b.Command })
	if !same {
		st.Checks = checks
	}
	return nil
}

var (
	reCodeSpan = regexp.MustCompile("`([^`\n]+)`")
	checkTools = []string{"go", "npm", "npx", "pnpm", "yarn", "bun", "bunx", "node", "deno", "cargo", "make", "just", "pytest", "python", "python3", "uv", "ruff", "mypy", "swift", "xcodebuild", "gradle", "mvn", "dotnet", "bundle", "rake", "rspec", "phpunit", "composer", "mix", "ctest", "cmake", "tsc", "vitest", "jest", "eslint", "bash", "sh", "test", "git", "grep", "rg", "diff"}
)

// suggestCommands finds commands in how the model says to validate a plan.
// They run only after the user confirmed them.
func suggestCommands(validation string) []string {
	var found []string
	add := func(s string) {
		s = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "$ "))
		first, _, _ := strings.Cut(s, " ")
		if s == "" || len(s) > maxPlanCommand || len(found) == maxPlanCommands || slices.Contains(found, s) {
			return
		}
		if slices.Contains(checkTools, first) && strings.Contains(s, " ") || first == "make" || first == "pytest" || strings.HasPrefix(first, "./") {
			found = append(found, s)
		}
	}
	if spans := reCodeSpan.FindAllStringSubmatch(validation, -1); len(spans) > 0 {
		for _, m := range spans {
			add(m[1])
		}
		return found
	}
	for line := range strings.Lines(validation) {
		// A sentence that starts with such a word is not a command.
		if line = strings.TrimSpace(line); !strings.ContainsAny(line, "。，；") && !strings.HasSuffix(line, ".") || strings.HasSuffix(line, "...") {
			add(line)
		}
	}
	return found
}

func commandOf(call proto.ToolCall) string {
	var args struct{ Command string }
	_ = json.Unmarshal(call.Args, &args)
	return strings.TrimSpace(args.Command)
}

// shellCommand is what a command tool ran, "" when it did so elsewhere than
// in the session's folder.
func shellCommand(call proto.ToolCall) string {
	var args struct{ Command, Cwd, Workdir string }
	if json.Unmarshal(call.Args, &args) != nil || args.Cwd != "" && args.Cwd != "." || args.Workdir != "" && args.Workdir != "." {
		return ""
	}
	return strings.TrimSpace(args.Command)
}

// expectFailure notes that the user says a command was meant to fail, as one
// that reproduces a bug is. It covers the runs there were, not later ones.
func (s *Server) expectFailure(ctx context.Context, x store.Session, plan proto.Plan, callID string) error {
	i := slices.IndexFunc(plan.Acceptance.Blockers, func(b proto.PlanBlocker) bool {
		return b.Code == "check_failed" && b.CheckID == "" && b.CallID != "" && b.CallID == callID
	})
	if i < 0 {
		return proto.Errorf("conflict", "not a failed command of this plan")
	}
	st, err := s.opts.Store.ReadPlanState(ctx, x.ID)
	if err != nil {
		return proto.Errorf("conflict", "plan state unreadable: %v", err)
	}
	if st.PlanID != plan.ID {
		st = store.PlanStateRecord{PlanID: plan.ID, PlanHash: plan.Binding.PlanHash}
	}
	// The same command may have failed more than once by now.
	command := plan.Acceptance.Blockers[i].Command
	for _, b := range plan.Acceptance.Blockers {
		if b.Code != "check_failed" || b.CheckID != "" || b.CallID == "" || b.Command != command {
			continue
		}
		st.CheckHistory = append(st.CheckHistory, proto.PlanCheck{
			ID: "repro:" + b.CallID, Title: command, Command: command, Phase: "repro",
			Status: proto.CheckFailed, EvidenceCallID: b.CallID, PlanHash: plan.Binding.PlanHash, CheckedAt: time.Now(),
		})
	}
	return s.opts.Store.SavePlanState(ctx, x.ID, st)
}
