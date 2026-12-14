package store

import (
	"path/filepath"
	"testing"
)

// 锁按打开的文件算，所以同一进程里的两个 Store 就相当于两个 Versta。
func TestIfAlone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "versta.db")
	open := func() (s *Store, alone bool) {
		t.Helper()
		s, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.IfAlone(func() error { alone = true; return nil }); err != nil {
			t.Fatal(err)
		}
		return s, alone
	}
	first, alone := open()
	if !alone {
		t.Error("the first is not alone")
	}
	second, alone := open()
	if alone {
		t.Error("the second is alone")
	}
	first.Close()
	third, alone := open()
	if alone {
		t.Error("the third is alone, with the second still open")
	}
	second.Close()
	third.Close()
	last, alone := open()
	defer last.Close()
	if !alone {
		t.Error("nobody else is left")
	}
}

func TestRuntimeLock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "versta.db")
	a, err := LockRuntime(path)
	if err != nil {
		t.Fatal(err)
	}
	if b, err := LockRuntime(path); err == nil {
		b.Close()
		t.Fatal("two schedulers")
	}
	a.Close()
	c, err := LockRuntime(path)
	if err != nil {
		t.Fatal(err)
	}
	c.Close()
}
