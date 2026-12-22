package store

import (
	"errors"
	"os"
	"syscall"

	"github.com/shqingda/versta/locales"
)

// LockRuntime is held by the desktop (or its background process) for the
// whole lifetime of the scheduler, including schema updates and shutdown.
// Never unlink a live lock file: another open would see a different inode.
func LockRuntime(path string) (*os.File, error) {
	f, err := os.OpenFile(path+".runtime.lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = flock(f, syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, errors.New(locales.DataInUse())
		}
		return nil, err
	}
	return f, nil
}

// IfAlone runs f unless another process has this database open. It is
// called once, when a process starts using the database.
//
// 每个进程一直持有共享锁，能拿到独占锁就说明没有别人。f 运行时保持独占，
// 这时启动的另一个进程会等它做完，不会在中途开始新的回合。
func (s *Store) IfAlone(f func() error) error {
	if s.path == ":memory:" {
		return f()
	}
	lock, err := os.OpenFile(s.path+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	s.lock = lock
	err = flock(lock, syscall.LOCK_EX|syscall.LOCK_NB)
	switch {
	case errors.Is(err, syscall.EWOULDBLOCK):
		err = nil
	default: // 文件系统不支持锁时，照没有别人处理
		err = errors.Join(err, f())
	}
	return errors.Join(err, flock(lock, syscall.LOCK_SH))
}

func flock(f *os.File, how int) error {
	for {
		if err := syscall.Flock(int(f.Fd()), how); err != syscall.EINTR {
			return err
		}
	}
}
