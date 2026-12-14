package host

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

func initConflictedRepo(t *testing.T) (dir, head, mergeHead string) {
	t.Helper()
	dir = t.TempDir()
	run := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@versta.local",
			"GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@versta.local",
		)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	run("init", "-b", "main")
	if err := os.WriteFile(filepath.Join(dir, "app.txt"), []byte("base\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "app.txt")
	run("commit", "-m", "base")

	run("checkout", "-b", "feature")
	if err := os.WriteFile(filepath.Join(dir, "app.txt"), []byte("feature\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("commit", "-am", "feature")
	mergeHead = run("rev-parse", "HEAD")

	run("checkout", "main")
	if err := os.WriteFile(filepath.Join(dir, "app.txt"), []byte("main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("commit", "-am", "main")
	head = run("rev-parse", "HEAD")

	// Trigger merge conflict (expected non-zero exit).
	cmd := exec.Command("git", "merge", "--no-commit", "feature")
	cmd.Dir = dir
	_ = cmd.Run()
	return dir, head, mergeHead
}

func TestLegacyAdoptionResolveCompleteAndAbort(t *testing.T) {
	ctx := context.Background()

	// 1. Test reading adoption records from a legacy SQLite DB.
	dbPath := filepath.Join(t.TempDir(), "electron.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = db.Exec(`CREATE TABLE settings (key TEXT PRIMARY KEY, value BLOB)`)
	dir1, head1, merge1 := initConflictedRepo(t)
	rec1 := LegacyAdoption{ID: "ad1", TargetPath: dir1, TargetBranch: "main", TargetHead: head1, SourceCommit: merge1, State: "conflicts"}
	recDone := LegacyAdoption{ID: "ad2", TargetPath: dir1, State: "complete"}
	b1, _ := json.Marshal(rec1)
	b2, _ := json.Marshal(recDone)
	_, _ = db.Exec(`INSERT INTO settings VALUES('adoption:ad1', ?), ('adoption:ad2', ?)`, b1, b2)
	db.Close()

	list, err := ReadLegacyAdoptionsFromDB(ctx, dbPath)
	if err != nil || len(list) != 1 || list[0].ID != "ad1" {
		t.Fatalf("ReadLegacyAdoptionsFromDB: %+v, %v", list, err)
	}

	// 2. Inspect -> Resolve theirs -> Complete.
	st := InspectLegacyAdoption(ctx, list[0])
	if !st.CanAct || len(st.Conflicts) != 1 || st.Conflicts[0] != "app.txt" {
		t.Fatalf("unexpected status: %+v", st)
	}
	// Refusal when HEAD does not match record.
	bad := list[0]
	bad.TargetHead = "0000000000000000000000000000000000000000"
	if err := AbortLegacyAdoption(ctx, bad); err == nil {
		t.Fatal("expected refusal when TargetHead does not match")
	}
	st, err = ResolveLegacyAdoptionFile(ctx, list[0], "app.txt", "theirs")
	if err != nil || len(st.Conflicts) != 0 {
		t.Fatalf("ResolveLegacyAdoptionFile: %+v, %v", st, err)
	}
	if err := CompleteLegacyAdoption(ctx, list[0]); err != nil {
		t.Fatalf("CompleteLegacyAdoption: %v", err)
	}
	got, _ := os.ReadFile(filepath.Join(dir1, "app.txt"))
	if string(got) != "feature\n" {
		t.Fatalf("expected resolved content, got %q", got)
	}

	// 3. Safe Abort restores pre-merge state cleanly.
	dir2, head2, merge2 := initConflictedRepo(t)
	rec2 := LegacyAdoption{ID: "ad3", TargetPath: dir2, TargetBranch: "main", TargetHead: head2, SourceCommit: merge2, State: "conflicts"}
	if err := AbortLegacyAdoption(ctx, rec2); err != nil {
		t.Fatalf("AbortLegacyAdoption: %v", err)
	}
	got2, _ := os.ReadFile(filepath.Join(dir2, "app.txt"))
	if string(got2) != "main\n" {
		t.Fatalf("expected pre-merge main content after abort, got %q", got2)
	}
}
