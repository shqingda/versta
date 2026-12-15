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
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/creack/pty"
	"golang.org/x/sys/unix"
)

const history = 1 << 20
const initialCols = 80
const initialRows = 24

// 只记录有输出的列宽变化。回放时，依赖行宽的控制序列必须在原列宽下执行。
type widthChange struct {
	offset int64
	cols   int
}

type Shell struct {
	file    *os.File
	cmd     *exec.Cmd
	once    sync.Once
	done    chan struct{}
	mu      sync.Mutex
	buf     []byte
	end     int64
	widths  []widthChange
	changed chan struct{}
	exited  bool
	rows    int
}

func Start(dir, path string) (*Shell, error) {
	cmd := exec.Command(path, "-i")
	cmd.Dir = dir
	cmd.Env = append(cmd.Environ(), "TERM=xterm-256color", "COLORTERM=truecolor", "TERM_PROGRAM=Versta", "TERM_PROGRAM_VERSION=")
	// An app opened from the Dock or Finder has no locale, without which a
	// shell takes anything beyond ASCII apart.
	if os.Getenv("LC_ALL") == "" && os.Getenv("LC_CTYPE") == "" && os.Getenv("LANG") == "" {
		ctype := "C.UTF-8"
		if runtime.GOOS == "darwin" {
			ctype = "UTF-8"
		}
		cmd.Env = append(cmd.Env, "LC_CTYPE="+ctype)
	}
	f, err := pty.StartWithSize(cmd, &pty.Winsize{Rows: initialRows, Cols: initialCols})
	if err != nil {
		return nil, err
	}
	s := &Shell{
		file: f, cmd: cmd, done: make(chan struct{}), changed: make(chan struct{}),
		rows: initialRows, widths: []widthChange{{cols: initialCols}},
	}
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
				for len(s.widths) > 1 && s.widths[1].offset <= s.end-history {
					s.widths = s.widths[1:]
				}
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
	data, next, done, _, _ := s.ReadSized(offset)
	return data, next, done
}

// ReadSized 每次只返回同一列宽下的连续输出，offset 始终按原始字节计数。
// more 表示 next 之后已有输出可读：回放历史时界面据此等追上再显示。
func (s *Shell) ReadSized(offset int64) (string, int64, bool, int, bool) {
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
	next := sort.Search(len(s.widths), func(i int) bool { return s.widths[i].offset > first+pos })
	if next < len(s.widths) {
		end = min(end, s.widths[next].offset-first)
	}
	return base64.StdEncoding.EncodeToString(s.buf[pos:end]), first + end, s.exited && first+end == s.end, s.widths[next-1].cols, first+end < s.end
}

func (s *Shell) Write(text string) error {
	_, err := io.WriteString(s.file, text)
	return err
}

func (s *Shell) Resize(cols, rows int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cols = min(1000, max(2, cols))
	rows = min(1000, max(1, rows))
	last := &s.widths[len(s.widths)-1]
	if last.cols == cols && s.rows == rows {
		return nil
	}
	if err := pty.Setsize(s.file, &pty.Winsize{Cols: uint16(cols), Rows: uint16(rows)}); err != nil {
		return err
	}
	s.rows = rows
	if last.offset == s.end {
		last.cols = cols
	} else if last.cols != cols {
		s.widths = append(s.widths, widthChange{offset: s.end, cols: cols})
	}
	return nil
}

// Busy tells whether something besides the shell would end with it: a
// program in front, or jobs in the background or stopped.
func (s *Shell) Busy() bool {
	select {
	case <-s.done:
		return false
	default:
	}
	pid := s.cmd.Process.Pid
	front := pid
	if c, err := s.file.SyscallConn(); err == nil {
		_ = c.Control(func(fd uintptr) {
			if pgrp, err := unix.IoctlGetInt(int(fd), unix.TIOCGPGRP); err == nil {
				front = pgrp
			}
		})
	}
	if front > 0 && front != pid {
		return true
	}
	if busy, ok := nativeJobs(pid); ok {
		return busy
	}
	// A prompt plugin can start helper shells on separate PTYs. They are
	// children too, but not jobs in this terminal's session.
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	out, _ := exec.CommandContext(ctx, "ps", "-A", "-o", "pid=,ppid=,pgid=,tty=,stat=").Output()
	return hasTerminalJobs(strconv.Itoa(pid), string(out))
}

func hasTerminalJobs(shell, processes string) bool {
	var tty string
	var jobs []string
	for line := range strings.Lines(processes) {
		f := strings.Fields(line)
		if len(f) != 5 {
			continue
		}
		if f[0] == shell {
			tty = f[3]
		} else if f[1] == shell && f[2] != shell && !strings.HasPrefix(f[4], "Z") {
			jobs = append(jobs, f[3])
		}
	}
	return tty != "" && tty != "?" && tty != "??" && slices.Contains(jobs, tty)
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

// Exited tells whether the shell has ended.
func (s *Shell) Exited() bool {
	select {
	case <-s.done:
		return true
	default:
		return false
	}
}

// Wait waits for the shell to end, or ctx.
func (s *Shell) Wait(ctx context.Context) error {
	select {
	case <-s.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// PID is the shell's process id.
func (s *Shell) PID() int { return s.cmd.Process.Pid }
