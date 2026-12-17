package iteration

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/shqingda/versta/daemon"
	"github.com/shqingda/versta/host"
	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/proto"
)

// Include committed WAL pages and never run migrations on the source.
func backupDB(path, backup string) error {
	lock, err := store.LockRuntime(path)
	if err != nil {
		return err
	}
	defer lock.Close()
	uri := url.URL{Scheme: "file", Path: path, RawQuery: "mode=ro"}
	db, err := sql.Open("sqlite", uri.String())
	if err != nil {
		return err
	}
	defer db.Close()
	var version int
	if err := db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version != 2 {
		return fmt.Errorf("unsupported schema %d", version)
	}
	var result string
	if err := db.QueryRow("PRAGMA quick_check").Scan(&result); err != nil {
		return err
	}
	if result != "ok" {
		return errors.New("database integrity failure")
	}
	_, err = db.Exec("VACUUM INTO ?", backup)
	return err
}

// Exercise the installed path on both activation and rollback. Preview
// probes alone use the candidate executable directly.
func (s slot) activeProbe(ctx context.Context, root string, work func(client) error) error {
	s.binary = filepath.Join(root, "active", "versta")
	actual, err := os.Stat(s.binary)
	if err != nil {
		return err
	}
	expected, err := os.Stat(filepath.Join(s.RootDir, "versta"))
	if err != nil {
		return err
	}
	if !os.SameFile(expected, actual) {
		return errors.New("wrong active executable")
	}
	return s.probe(ctx, work)
}

func switchOffline(ctx context.Context, root string, old, next slot, pre host.SwitchPrecheck, id string) error {
	if err := host.ValidateRehearsal(pre); err != nil {
		return err
	}
	active, err := os.Readlink(filepath.Join(root, "active"))
	if err != nil || active != old.RootDir {
		return errors.New("baseline changed")
	}
	lock, err := store.LockRuntime(old.DBPath)
	if err != nil {
		return err
	}
	defer func() {
		if lock != nil {
			lock.Close()
		}
	}()
	if err := activate(root, next); err != nil {
		return err
	}
	if err := next.activeProbe(ctx, root, resume(id, true)); err != nil {
		if restore := activate(root, old); restore != nil {
			return errors.Join(err, restore)
		}
		if unlock := lock.Close(); unlock != nil {
			return errors.Join(err, unlock)
		}
		lock = nil
		if restart := old.activeProbe(ctx, root, resume(id, false)); restart != nil {
			return errors.Join(err, restart)
		}
		return fmt.Errorf("%w: %v", errRestored, err)
	}
	return nil
}

var errRestored = errors.New("baseline restored")

func rehearse(t *testing.T, root, fixture, want string, verify func() string) {
	ctx := t.Context()
	create := func(id, build string) slot {
		cfg, err := host.BuildIsolatedPreviewConfig(root, id, nil)
		check(t, err)
		cfg.Env["VERSTA_DEMO_FIXTURE"] = fixture
		cfg.Env["VERSTA_E2E_OGMA"] = filepath.Join(root, "ogma", "dist", "ogma.mjs")
		bin := filepath.Join(cfg.RootDir, "versta")
		check(t, os.Link(filepath.Join(root, build), bin))
		return slot{cfg, bin}
	}
	old := create("baseline", "baseline")
	check(t, activate(root, old))
	var session proto.Session
	check(t, old.activeProbe(ctx, root, func(c client) error {
		if err := c.call(proto.MethodSessionCreate, proto.SessionCreate{Cwd: filepath.Join(root, "versta"), Title: "S4"}, &session); err != nil {
			return err
		}
		if err := c.call(proto.MethodPrompt, proto.Prompt{SessionID: session.ID, Text: "baseline"}, nil); err != nil {
			return err
		}
		return c.call(proto.MethodDraftSet, proto.DraftSet{SessionID: session.ID, Text: "continue S4"}, nil)
	}))
	backup := filepath.Join(root, "backup.db")
	check(t, backupDB(old.DBPath, backup))
	dbHash, err := digest(backup)
	check(t, err)
	restore := func(id string) slot {
		s := create(id, "candidate")
		b, err := os.ReadFile(backup)
		check(t, err)
		check(t, os.WriteFile(s.DBPath, b, 0600))
		check(t, os.CopyFS(filepath.Join(s.DataDir, "ogma"), os.DirFS(filepath.Join(old.DataDir, "ogma"))))
		return s
	}
	preview := restore("preview")
	start := time.Now()
	check(t, preview.probe(ctx, resume(session.ID, true)))
	t.Log("isolated candidate startup, resumed fixture turn and shutdown", time.Since(start))
	pre := host.SwitchPrecheck{ExpectedHash: want + dbHash, TestsPassed: true, DBCompatible: true, BackupPath: backup}
	for _, fail := range []bool{true, false} {
		next := restore(fmt.Sprintf("candidate-%t", fail))
		if fail {
			next.Env["VERSTA_DEMO_FIXTURE"] = filepath.Join(root, "missing.mjs")
		}
		hash, err := digest(backup)
		check(t, err)
		pre.ActualHash = verify() + hash
		err = switchOffline(ctx, root, old, next, pre, session.ID)
		expected := next.RootDir
		if fail {
			if !errors.Is(err, errRestored) {
				t.Fatalf("failed rollback: %v", err)
			}
			t.Log(err)
			expected = old.RootDir
		} else {
			check(t, err)
		}
		active, err := os.Readlink(filepath.Join(root, "active"))
		check(t, err)
		if active != expected {
			t.Fatal("incorrect active slot")
		}
	}
	t.Log("resumed original session and sent a new fixture turn on the candidate")
}

func TestS4DatabaseAndActivityGates(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "src.db"), filepath.Join(dir, "backup.db")
	db, err := sql.Open("sqlite", src)
	check(t, err)
	defer db.Close()
	_, err = db.Exec("PRAGMA journal_mode=WAL; PRAGMA user_version=3; CREATE TABLE sample(id INTEGER); INSERT INTO sample VALUES (42)")
	check(t, err)
	if backupDB(src, dst) == nil {
		t.Fatal("accepted a future schema")
	}
	_, err = db.Exec("PRAGMA user_version=2")
	check(t, err)
	lock, err := store.LockRuntime(src)
	check(t, err)
	if backupDB(src, dst) == nil {
		t.Fatal("copied an active database")
	}
	check(t, lock.Close())
	check(t, backupDB(src, dst))
	copyDB, err := sql.Open("sqlite", dst)
	check(t, err)
	defer copyDB.Close()
	var id int
	check(t, copyDB.QueryRow("SELECT id FROM sample").Scan(&id))
	if id != 42 {
		t.Fatal("missing WAL data")
	}
	for _, st := range []daemon.StatusSnapshot{{ActiveClients: 1}, {PendingApprovals: 1}, {AliveTerminals: 1}, {RunningTasks: 1}, {EnabledAutomations: 1}, {ExitBlockers: []string{"unknown"}}} {
		if idle(&st) {
			t.Fatal("ignored activity", st)
		}
	}
}
