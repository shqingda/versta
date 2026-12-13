package view

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"time"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/proto"
)

// Host is what the view needs of the desktop.
type Host interface {
	// ChooseFolder asks the user for a folder, "" when they canceled.
	ChooseFolder(ctx context.Context) (string, error)
	// ChooseFiles asks the user for files, none when they canceled.
	ChooseFiles(ctx context.Context) ([]string, error)
	// OpenSettings shows the settings window, or brings it forward;
	// closed is called when the user shuts it.
	OpenSettings(closed func())
	// Version is the app's version.
	Version() string
}

// Browsing is a Host whose pages keep site data the user can clear.
type Browsing interface {
	// ClearBrowsingData deletes the cookies and other data sites stored.
	ClearBrowsingData() error
	// BrowserMenu shows the browser's menu at a place in the window, in
	// fractions of its size, and returns what was picked, "settings" or "clear", once that is
	// confirmed; nothing when it was dismissed. It is the system's own: one
	// drawn by the page would be under the browser's.
	BrowserMenu(ctx context.Context, x, y float64) (string, error)
}

// frameInterval is how often patches go out at most: streamed text that
// arrives faster is gathered into one.
const frameInterval = 30 * time.Millisecond

// Store owns the client and the view built from it. Everything touching
// them runs on its loop, one function at a time.
type Store struct {
	web           webPane
	engineRows    []EngineRow
	quotaAt       time.Time
	quotaFor      string
	remarks       map[string][]Remark
	rewind        *RewindView
	rewindSession string
	find          findState
	terms         terminals
	c             *client.Client
	host          Host
	emit          func(Patch)

	jobs      chan func()
	out       chan []proto.Command
	outClosed chan struct{}
	reconnect func()
	diff      *differ
	view      View
	dirty     bool
	err       string // of the user's last action
	now       func() time.Time

	// filter is the project folder the sidebar shows, "" for all;
	// showArchived lists archived sessions too.
	filter       string
	showArchived bool
	undoArchive  string
	undoUntil    time.Time
	fonts        func() []FontRow   // nil where the system does not list them
	undoHunk     *proto.ChangeQuery // last taken out; can go back until hunkUntil
	hunkUntil    time.Time

	desk       desk
	insp       inspector
	control    string
	controlRev int
	jump       messageJump
	pal        palette
	page       string
	prefs      prefs
	// models are the model lists read, by account.
	models      map[string][]proto.Model
	modelsAsked map[string]bool
	accountsKey string
	skillsCwd   string
	version     string
}

// NewStore returns a store for the folder cwd. emit sends a patch to the
// page; it is called on the store's loop.
func NewStore(cwd string, host Host, emit func(Patch)) *Store {
	s := &Store{
		c:    client.New(cwd),
		host: host,
		emit: emit,
		jobs: make(chan func(), 64),
		out:  make(chan []proto.Command, 256),
		diff: newDiffer(),
		now:  time.Now,
	}
	if host != nil {
		s.version = host.Version()
	}
	return s
}

// Kernel answers the commands of one connection: it reads them from r as
// JSON lines and writes frames to w, until r ends or ctx does.
type Kernel interface {
	Serve(ctx context.Context, r io.Reader, w io.Writer) error
}

// Serve connects the store to a kernel on in-process pipes and runs its
// loop until ctx ends.
func (s *Store) Serve(ctx context.Context, srv Kernel) {
	var stop context.CancelFunc
	var previous chan struct{}
	s.reconnect = func() {
		if stop != nil {
			stop()
		}
		conn, cancel := context.WithCancel(ctx)
		stop = cancel
		cr, cw := io.Pipe()
		fr, fw := io.Pipe()
		context.AfterFunc(conn, func() { cr.Close(); fr.Close() })
		last, done := previous, make(chan struct{})
		previous = done
		go func() {
			defer close(done)
			defer cancel()
			defer fw.Close()
			if last != nil {
				select {
				case <-last:
				case <-conn.Done():
					return
				}
			}
			srv.Serve(conn, cr, fw)
		}()
		s.connect(ctx, conn, cw, fr)
	}
	s.reconnect()
	defer func() { stop() }()
	s.loop(ctx)
}

// Reconnect starts a fresh pipe and handshake. Retire the old queue with
// its writer; the client checks receipts for pending mutations on ready.
func (v *Versta) Reconnect() error {
	return v.s.act(func() ([]proto.Command, error) {
		s := v.s
		if s.c.Phase != client.Disconnected || s.reconnect == nil {
			return nil, nil
		}
		s.c.Disconnected(nil)
		s.c.Phase, s.c.Err, s.err = client.Starting, "", ""
		s.reconnect()
		return nil, nil
	})
}

// Run runs the store's loop on a kernel connection: commands are written
// to w as JSON lines, frames read from r.
func (s *Store) Run(ctx context.Context, w io.WriteCloser, r io.Reader) {
	s.connect(ctx, ctx, w, r)
	s.loop(ctx)
}

func (s *Store) connect(parent, ctx context.Context, w io.WriteCloser, r io.Reader) {
	out, closed := make(chan []proto.Command, 256), make(chan struct{})
	s.out, s.outClosed = out, closed
	// Commands go out on their own goroutine, so that the loop never waits
	// on a pipe the kernel is not reading yet.
	go func() {
		defer close(closed)
		defer w.Close()
		for {
			select {
			case cmds := <-out:
				for _, cmd := range cmds {
					b, _ := json.Marshal(cmd)
					if _, err := w.Write(append(b, '\n')); err != nil {
						return
					}
				}
			case <-ctx.Done():
				return
			}
		}
	}()
	go func() {
		sc := bufio.NewScanner(r)
		sc.Buffer(nil, proto.MaxLine)
		for sc.Scan() {
			var f proto.Frame
			if json.Unmarshal(sc.Bytes(), &f) != nil {
				continue
			}
			client.PreDecodeFrame(&f)
			s.post(parent, func() {
				if closed != s.outClosed {
					return
				}
				s.send(s.c.Receive(f))
				s.watch()
			})
		}
		err := sc.Err()
		if err == nil {
			err = io.EOF
		}
		s.post(parent, func() {
			if closed == s.outClosed {
				s.c.Disconnected(err)
			}
		})
	}()
}

func (s *Store) loop(ctx context.Context) {
	tick := time.NewTicker(frameInterval)
	defer tick.Stop()
	for {
		select {
		case fn := <-s.jobs:
			fn()
			s.dirty = true
		case <-tick.C:
			if s.undoArchive != "" && !s.now().Before(s.undoUntil) {
				s.undoArchive = ""
				s.dirty = true
			}
			if s.undoHunk != nil && !s.now().Before(s.hunkUntil) {
				s.undoHunk = nil
				s.dirty = true
			}
			if s.dirty {
				s.flush()
			}
		case <-ctx.Done():
			return
		}
	}
}

func (s *Store) post(ctx context.Context, fn func()) {
	select {
	case s.jobs <- fn:
	case <-ctx.Done():
	}
}

// call runs fn on the loop and waits for it.
func (s *Store) call(fn func()) {
	done := make(chan struct{})
	s.jobs <- func() { fn(); close(done) }
	<-done
}

func (s *Store) send(cmds []proto.Command) {
	if len(cmds) == 0 {
		return
	}
	if s.outClosed == nil {
		s.out <- cmds
		return
	}
	select {
	case s.out <- cmds:
	case <-s.outClosed:
	}
}

// act runs an action of the user's on the loop and sends the commands it
// returned, or keeps its error to show.
func (s *Store) act(fn func() ([]proto.Command, error)) error {
	var err error
	s.call(func() {
		var cmds []proto.Command
		cmds, err = fn()
		// An action changes the client's state, or the view's own.
		s.dirty = true
		if err != nil {
			s.err = err.Error()
			return
		}
		s.err = ""
		s.send(cmds)
	})
	return err
}

// flush projects the client and sends what changed.
func (s *Store) flush() {
	s.dirty = false
	if s.find.session != "" && s.currentID() != s.find.session {
		s.closeFind()
	}
	if s.rewindSession != s.currentID() || s.c.Busy {
		s.rewind = nil
	}
	s.send(s.c.ReadPlan())
	s.send(s.readQuota(false))
	s.send(s.followJump())
	s.send(s.follow())
	s.send(s.keepModels())
	s.send(s.followSettings())
	v := s.project()
	var ops []Op
	ops = s.diff.single(ops, CollApp, v.App)
	ops = s.diff.single(ops, CollCurrent, v.Current)
	ops = s.diff.single(ops, CollComposer, v.Composer)
	ops = collOps(s.diff, ops, CollSessions, v.Sessions)
	ops = collOps(s.diff, ops, CollProjects, v.Projects)
	ops = collOps(s.diff, ops, CollItems, v.Items)
	ops = collOps(s.diff, ops, CollPermissions, v.Permissions)
	ops = s.diff.single(ops, CollInspector, v.Inspector)
	ops = collOps(s.diff, ops, CollChanges, v.Changes)
	ops = s.diff.single(ops, CollPalette, v.Palette)
	ops = s.diff.single(ops, CollAutoPage, v.AutoPage)
	ops = collOps(s.diff, ops, CollAutomations, v.Automations)
	ops = s.diff.single(ops, CollSettings, v.Settings)
	v.Rev = s.view.Rev
	if len(ops) > 0 {
		v.Rev++
		if s.emit != nil {
			s.emit(Patch{Rev: v.Rev, Ops: ops})
		}
	}
	s.view = v
}

// Snapshot returns the whole view, after sending what changed since the
// last patch: patches after it have greater revisions.
func (s *Store) Snapshot() View {
	var v View
	s.call(func() {
		s.flush()
		v = s.view
	})
	return v
}

// errNoSession is returned by actions on a session when none is open.
var (
	errNoSession = errors.New("no session is open")
	errNoRequest = errors.New("no such request is waiting")
)
