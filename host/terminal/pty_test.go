package terminal

import (
	"encoding/base64"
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
	becomes(true, "sleep 30\n")
	becomes(false, "\x03")
	becomes(true, "sleep 30 &\n")
	becomes(false, "kill %1; wait\n")
}
