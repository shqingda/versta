package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWhyBackgroundWasLost(t *testing.T) {
	demo := t.TempDir()
	k := newBackgroundKernel(demo, nil)
	now := time.Now()
	if got := k.why(now); got != lostStopped {
		t.Fatal("without a socket", got)
	}
	k.restored = now.Add(-time.Second)
	if got := k.why(now); got != lostStopped {
		t.Fatal("stopped just after it was brought back", got)
	}
	k.failed = true
	if got := k.why(now); got != lostCrashedAgain {
		t.Fatal("did not start", got)
	}
	k.failed, k.restored = false, time.Time{}
	sock := daemonSocketPath(demo)
	if err := os.MkdirAll(filepath.Dir(sock), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sock, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := k.why(now); got != lostCrashed {
		t.Fatal("with a dead socket", got)
	}
	k.restored = now.Add(-time.Second)
	if got := k.why(now); got != lostCrashedAgain {
		t.Fatal("just brought back", got)
	}
	k.restored = now.Add(-time.Hour)
	if got := k.why(now); got != lostCrashed {
		t.Fatal("brought back long ago", got)
	}
}

func TestMemoryLimitLeavesRoom(t *testing.T) {
	if got := memoryLimit(5 << 20); got != baseMemory {
		t.Fatal("idle", got)
	}
	for _, live := range []uint64{12 << 20, 24 << 20, 100 << 20} {
		if got := memoryLimit(live); got < int64(live)*3/2 {
			t.Fatal(live, got)
		}
	}
}
