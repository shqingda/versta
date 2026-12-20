package terminal

import (
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestInteractiveShell(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("ENV", "")
	t.Setenv("HISTFILE", "/dev/null")
	s, err := Start(dir, "/bin/sh")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err = s.Resize(90, 30); err != nil {
		t.Fatal(err)
	}
	if err = s.Write("stty size; read value; echo result-$value; exit\ninteractive\n"); err != nil {
		t.Fatal(err)
	}
	var cursor int64
	var output string
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		data, next, done := s.Read(cursor)
		b, _ := base64.StdEncoding.DecodeString(data)
		output += string(b)
		cursor = next
		if done {
			if !strings.Contains(output, "30 90") || !strings.Contains(output, "result-interactive") {
				t.Fatal(output)
			}
			return
		}
	}
	t.Fatal("timeout", output)
}

func TestBusy(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("ENV", "")
	t.Setenv("HISTFILE", "/dev/null")
	s, err := Start(dir, "/bin/sh")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	becomes := func(want bool, after string) {
		t.Helper()
		if err := s.Write(after); err != nil {
			t.Fatal(err)
		}
		for until := time.Now().Add(5 * time.Second); s.Busy() != want; time.Sleep(20 * time.Millisecond) {
			if time.Now().After(until) {
				t.Fatalf("busy is %v after %q", !want, after)
			}
		}
	}
	becomes(false, "")
	// Busy also detects a newly forked job before the shell hands it
	// the terminal. Wait for the foreground child before sending Ctrl+C.
	becomes(true, "sh -c 'echo ready > started; exec sleep 30'\n")
	for until := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if _, err := os.Stat(filepath.Join(dir, "started")); err == nil {
			break
		}
		if time.Now().After(until) {
			t.Fatal("foreground job did not start")
		}
	}
	becomes(false, "\x03")
	becomes(true, "sleep 30 &\n")
	becomes(false, "kill %1; wait\n")
}

// 切回标签时从头回放。即使输出能一次读完，也不能跨列宽拼接。
func TestReplayWidth(t *testing.T) {
	s := &Shell{buf: []byte("80%\r48%"), end: 7, exited: true,
		widths: []widthChange{{cols: 80}, {offset: 4, cols: 48}}}
	var offset int64
	for _, want := range []struct {
		text string
		cols int
		done bool
		more bool // the view keeps the replay hidden while more is there
	}{{"80%\r", 80, false, true}, {"48%", 48, true, false}} {
		data, next, done, cols, more := s.ReadSized(offset)
		b, err := base64.StdEncoding.DecodeString(data)
		if err != nil || string(b) != want.text || cols != want.cols || done != want.done || more != want.more {
			t.Fatalf("offset %d: got %q, cols %d, done %v, more %v", offset, b, cols, done, more)
		}
		offset = next
	}
}

func TestPromptHelpersAreNotTerminalJobs(t *testing.T) {
	// ps columns: pid, ppid, pgid, tty, stat. Prompt workers may have
	// their own foreground groups and even come before the parent.
	const idle = "21 10 21 ttys004 Ss+\n22 10 22 ttys005 SNs+\n10 1 10 ttys003 Ss+\n"
	for _, test := range []struct {
		child string
		busy  bool
	}{
		{"", false}, {"30 10 30 ?? Ss", false}, {"30 10 30 ttys003 Z", false},
		{"30 10 10 ttys003 S", false}, {"30 11 30 ttys003 S", false},
		{"30 10 30 ttys003 S", true}, {"30 10 30 ttys003 T", true},
	} {
		if got := hasTerminalJobs("10", idle+test.child); got != test.busy {
			t.Errorf("child %q: busy=%v", test.child, got)
		}
	}
}

func TestBusyIgnoresZshPromptPTY(t *testing.T) {
	if _, err := os.Stat("/bin/zsh"); err != nil {
		t.Skip("requires zsh")
	}
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("ZDOTDIR", dir)
	if err := os.WriteFile(filepath.Join(dir, ".zshrc"), []byte(
		"zmodload zsh/zpty && zpty worker /bin/cat && PROMPT=WORKER_READY || exit 1\n"), 0600); err != nil {
		t.Fatal(err)
	}
	s, err := Start(dir, "/bin/zsh")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		s.Close()
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err := s.Wait(ctx); err != nil {
			t.Error(err)
		}
	}()
	var cursor int64
	var output string
	for deadline := time.Now().Add(4 * time.Second); time.Now().Before(deadline); {
		data, next, done := s.Read(cursor)
		b, _ := base64.StdEncoding.DecodeString(data)
		output += string(b)
		cursor = next
		if done {
			break
		}
		if strings.Contains(output, "WORKER_READY") {
			if s.Busy() {
				t.Fatal("zpty prompt worker counted as a job")
			}
			return
		}
	}
	t.Fatalf("zpty prompt did not start: %q", output)
}
