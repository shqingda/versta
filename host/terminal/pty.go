// Package terminal owns the local interactive shells. Output never goes
// into the agent log, a view snapshot or the saved tab layout.
package terminal

import (
	"context"
	"encoding/base64"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/creack/pty"
)

const history = 1 << 20

type Shell struct {
	file    *os.File
	cmd     *exec.Cmd
	once    sync.Once
	done    chan struct{}
	mu      sync.Mutex
	buf     []byte
	end     int64
	changed chan struct{}
	exited  bool
}

func Start(dir, path string) (*Shell, error) {
	cmd := exec.Command(path, "-i")
	cmd.Dir = dir
	cmd.Env = append(cmd.Environ(), "TERM=xterm-256color", "COLORTERM=truecolor")
	f, err := pty.StartWithSize(cmd, &pty.Winsize{Rows: 24, Cols: 80})
	if err != nil {
		return nil, err
	}
	s := &Shell{file: f, cmd: cmd, done: make(chan struct{}), changed: make(chan struct{})}
	go s.pump()
	return s, nil
}

func (s *Shell) pump() {
	b := make([]byte, 32768)
	for {
		n, err := s.file.Read(b)
		if n > 0 {
			s.mu.Lock()
			s.buf = append(s.buf, b[:n]...)
			s.end += int64(n)
			if len(s.buf) > history {
				s.buf = s.buf[len(s.buf)-history:]
			}
			close(s.changed)
			s.changed = make(chan struct{})
			s.mu.Unlock()
		}
		if err != nil {
			break
		}
	}
	_ = s.cmd.Wait()
	_ = s.file.Close()
	s.mu.Lock()
	s.exited = true
	close(s.changed)
	close(s.done)
	s.mu.Unlock()
}

// Read waits for bytes after offset. Base64 preserves split UTF-8 sequences
// and terminal escape sequences across the JSON bridge.
func (s *Shell) Read(offset int64) (string, int64, bool) {
	s.mu.Lock()
	if s.end == offset && !s.exited {
		ch := s.changed
		s.mu.Unlock()
		select {
		case <-ch:
		case <-time.After(500 * time.Millisecond):
		}
		s.mu.Lock()
	}
	defer s.mu.Unlock()
	first := s.end - int64(len(s.buf))
	pos := max(0, min(offset-first, int64(len(s.buf))))
	end := min(pos+65536, int64(len(s.buf)))
	return base64.StdEncoding.EncodeToString(s.buf[pos:end]), first + end, s.exited && first+end == s.end
}

func (s *Shell) Write(text string) error {
	_, err := io.WriteString(s.file, text)
	return err
}

func (s *Shell) Resize(cols, rows int) error {
	return pty.Setsize(s.file, &pty.Winsize{Cols: uint16(min(1000, max(2, cols))), Rows: uint16(min(1000, max(1, rows)))})
}

func (s *Shell) Close() {
	s.once.Do(func() {
		_ = s.file.Close()
		_ = s.cmd.Process.Signal(syscall.SIGHUP)
		go func() {
			select {
			case <-s.done:
			case <-time.After(time.Second):
				_ = s.cmd.Process.Kill()
			}
		}()
	})
}

// Directory reads the interactive shell's cwd without sending it input.
func (s *Shell) Directory(ctx context.Context) string {
	select {
	case <-s.done:
		return ""
	default:
	}
	pid := strconv.Itoa(s.cmd.Process.Pid)
	if runtime.GOOS == "darwin" {
		out, err := exec.CommandContext(ctx, "/usr/sbin/lsof", "-a", "-p", pid, "-d", "cwd", "-F0n").Output()
		if err == nil {
			for _, field := range strings.Split(string(out), "\x00") {
				if strings.HasPrefix(field, "n/") {
					return field[1:]
				}
			}
		}
		return ""
	}
	dir, _ := os.Readlink("/proc/" + pid + "/cwd")
	return dir
}
