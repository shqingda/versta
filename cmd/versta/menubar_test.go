package main

import (
	"errors"
	"testing"
	"time"
)

func TestOneDesktopAtATime(t *testing.T) {
	demo := t.TempDir()
	first, err := lockDesktop(demo, "window", 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lockDesktop(demo, menuBarArg, 0); !errors.Is(err, errDesktopRunning) {
		t.Fatal(err)
	}
	// The menu bar item waits for the app that started it to end.
	time.AfterFunc(50*time.Millisecond, func() { first.Close() })
	second, err := lockDesktop(demo, menuBarArg, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	second.Close()
}
