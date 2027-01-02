package view

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"time"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

// Host is what the view needs of the desktop.
type Host interface {
	// ChooseFolder asks the user for a folder, "" when they canceled.
	ChooseFolder(ctx context.Context) (string, error)
	// ChooseFiles asks the user for files, none when they canceled.
	ChooseFiles(ctx context.Context) ([]string, error)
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
//
// 因此这里的字段都不加锁。别的 goroutine 想读写，要经 call、act 或 post 排进循环。
type Store struct {
	composerWrites   map[string]uint64
	composerWriteSeq uint64
	pendingDrafts    int
	// sessionEfforts has a session that goes back to an account find the
	// effort it had there.
	sessionEfforts map[sessionAccount]string
	lastStallState bool
	lastStallAt    time.Time
	// restClosed is the notice the user put away over each session's composer.
	restClosed map[string]string
	outlet
	sidebar
	undo
	fetched

	c    *client.Client
	host Host
	// dropped are the files last dropped on the window; see AttachDropped.
	dropped   []string
	droppedAt time.Time
	emit      func(Patch)
	now       func() time.Time

	preview     previewTasks
	jobs        chan func()
	looked      bool // the job at hand only read the state
	diff        *differ
	view        View
	dirty       bool
	movingFresh bool
	err         string // of the user's last action

	// 页面上各处自己的状态，各由同名文件负责。
	openLoginPage     bool
	currentDaemonMode bool
	page              string
	control           string
	controlRev        int
	// signInTabs are the terminals opened to sign in to an agent; signInAt
	// is when the one in use is next asked whether it was.
	signInTabs    map[string]string
	signInAt      time.Time
	desk          desk
	insp          inspector
	web           webPane
	terms         terminals
	pal           palette
	find          findState
	jump          messageJump
	rewind        *RewindView
	rewindSession string
	remarks       map[string][]Remark
	pr            prWatch
	calls         map[*client.Entry]madeCall // 上次投影用到的工具行，见 transcript.call
	stepTimes     planTiming
	lost          func() // see OnLost
	// notice is what OpenNotice waits to open.
	notice  string
	prefs   prefs
	version string
}

// outlet 是通向内核的出口。重连时整个换新，旧连接迟到的回应靠 outClosed 认出来丢掉。
type outlet struct {
	out       chan []proto.Command
	outClosed chan struct{}
	reconnect func()
}

// sidebar 是侧栏的筛选。filter is the project folder the sidebar shows,
// "" for all; showArchived lists archived sessions too.
type sidebar struct {
	filter       string
	showArchived bool
}

// undo 是还能撤回的操作，过了时限由循环清掉。
type undo struct {
	undoArchive string
	undoProject string // removed from the sidebar
	undoUntil   time.Time
	undoHunk    *proto.ChangeQuery // last taken out; can go back until hunkUntil
	hunkUntil   time.Time
}

// fetched 记住已经问过内核或系统的内容，避免每次刷新都重复读取。
type fetched struct {
	engineRows     []EngineRow
	instr          instructions
	enginesOf      *proto.Settings // what engineRows was read for
	quotaAt        map[string]time.Time
	quotaSource    string
	quotaDue       map[string]time.Time // live turn ends, coalesced by account
	quotaSaved     map[string]proto.AccountQuota
	quotaPath      string
	protocolLogDir string
	outgoing       outgoing
	// models are the model lists read, by account.
	models      map[string][]proto.Model
	modelsAsked map[string]bool
	modelsRetry map[string]time.Time
	levels      map[modelKey]*modelLevels
	// enginesFor is the session the agent's lists were last asked for.
	enginesFor string
	// task is what the sheet of a scheduled task has picked.
	task *taskPick
	// engineVersions are versions the user asked agents for (Settings › Agents).
	engineVersions map[string]string
	// registry is the last ACP directory listing, by id.
	registry    map[string]RegistryAgent
	accountsKey string
	skillsCwd   string
	fonts       func() []FontRow // nil where the system does not list them
}

// NewStore returns a store for the folder cwd. emit sends a patch to the
// page; it is called on the store's loop.
func NewStore(cwd string, host Host, emit func(Patch)) *Store {
	s := &Store{
		c:       client.New(cwd),
		fetched: fetched{quotaAt: make(map[string]time.Time), quotaDue: make(map[string]time.Time)},
		host:    host,
		emit:    emit,
		jobs:    make(chan func(), 64),
		outlet:  outlet{out: make(chan []proto.Command, 256)},
		diff:    newDiffer(),
		now:     time.Now,
	}
	s.c.QuotaInvalidated = s.forgetQuota
	if host != nil {
		s.version = host.Version()
	}
	return s
}

// SetCurrentDaemonMode records whether this desktop window is currently
// attached to the standalone background daemon (vs in-process).
func (s *Store) SetCurrentDaemonMode(on bool) {
	s.currentDaemonMode = on
}

// RefreshSettings re-reads host-backed settings (such as updater preferences)
// and publishes them if the settings page is open.
func (s *Store) RefreshSettings() {
	s.call(func() {
		if s.prefs.open {
			s.flush()
		}
	})
}

// ExitState is the work quitting now would cut off: turns running, turns
// waiting for an approval or an answer, terminal tabs running a command,
// commands agents left in the background,
// automations that would no longer fire, and unsaved local offline drafts.
// Idle shell prompts do not count.
type ExitState struct {
	Running   int
	Waiting   int
	Terminals int
	// Jobs are the commands agents left running in the background.
	Jobs          int
	Automations   int
	UnsavedDrafts int
	// RunningIDs are the sessions with a running turn; WaitingID is the
	// first session waiting for the user.
	RunningIDs []string
	WaitingID  string
	// Unknown says the state could not be read in time.
	Unknown bool
}

// Blocked says whether anything would be cut off.
func (e ExitState) Blocked() bool {
	return e.Unknown || e.Running+e.Waiting+e.Terminals+e.Jobs+e.Automations+e.UnsavedDrafts > 0
}

// ExitState reports what quitting now would interrupt. proto.Session.State
// is "run" while a turn runs and "wait" while it waits for the user. It
// waits for the view loop at most two seconds: callers are on the main
// thread (the menu bar, ⌘Q), which the loop may itself be waiting on, or run
// before the loop has started. A state it could not read is Unknown, which
// counts as blocked: quitting must not cut work off unasked.
func (s *Store) ExitState() ExitState {
	e, ok := s.ExitStateWithin(2 * time.Second)
	if !ok {
		return ExitState{Unknown: true}
	}
	return e
}

// ExitStateWithin is ExitState, or false when the view loop does not answer
// within d. Nothing waits on the loop past d; the question it was asked is
// answered into a buffer later, or dropped.
func (s *Store) ExitStateWithin(d time.Duration) (ExitState, bool) {
	got := make(chan ExitState, 1)
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case s.jobs <- func() { got <- s.exitState(); s.looked = true }:
	case <-timer.C:
		return ExitState{}, false
	}
	select {
	case e := <-got:
		return e, true
	case <-timer.C:
		return ExitState{}, false
	}
}

// exitState is ExitState on the view loop.
func (s *Store) exitState() (e ExitState) {
	for _, x := range s.c.Sessions {
		// The list snapshot can predate a turn or approval event.
		switch s.mark(x) {
		case "run":
			e.Running++
			e.RunningIDs = append(e.RunningIDs, x.ID)
		case "wait":
			e.Waiting++
			if e.WaitingID == "" {
				e.WaitingID = x.ID
			}
		}
	}
	if e.Running == 0 && s.c.Busy && len(s.c.Approvals) == 0 {
		e.Running = 1
		if id := s.currentID(); id != "" {
			e.RunningIDs = []string{id}
		}
	}
	e.Terminals = s.busyTerminalsIn([]string{"/"})
	for _, jobs := range s.c.Jobs {
		for _, j := range jobs {
			if j.Running() {
				e.Jobs++
			}
		}
	}
	if s.c.Automations != nil {
		for _, a := range s.c.Automations.Items {
			if a.Enabled {
				e.Automations++
			}
		}
	}
	e.UnsavedDrafts = s.pendingDrafts
	return e
}

// StopRunning is for the native tray. Composer cancellation stays scoped to the current session.
func (s *Store) StopRunning(id string) error {
	return s.act(func() ([]proto.Command, error) { return s.c.CancelRunning(id) })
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
func (v *Versta) Reconnect() error { return v.s.Reconnect() }

// Reconnect is Versta.Reconnect, for the app itself.
func (s *Store) Reconnect() error {
	return s.act(func() ([]proto.Command, error) {
		if s.c.Phase != client.Disconnected || s.reconnect == nil {
			return nil, nil
		}
		s.c.Disconnected(nil)
		s.c.Phase, s.c.Err, s.err = client.Starting, "", ""
		s.reconnect()
		return nil, nil
	})
}

// OnLost has fn called, on its own goroutine, when the connection to the
// kernel ends. Call it before Serve.
func (s *Store) OnLost(fn func()) { s.lost = fn }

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
				if f.Type == proto.FrameReady {
					s.outgoing.load(s.c)
				}
				s.send(s.c.Receive(f))
				s.trackQuota(f)
				s.outgoing.forget(s.c.TakeTold())
				if f.Type == proto.FrameEvent && f.Event != nil && f.Event.Type == proto.EventLogin {
					s.openSignIn(openLink)
				}
				s.watch()
				s.answerPages()
			})
		}
		err := sc.Err()
		if err == nil {
			err = io.EOF
		}
		s.post(parent, func() {
			if closed == s.outClosed {
				clear(s.composerWrites)
				clear(s.quotaDue)
				s.quotaSource = ""
				s.c.Disconnected(err)
				if s.lost != nil {
					go s.lost()
				}
			}
		})
	}()
}

func (s *Store) loop(ctx context.Context) {
	s.preview.ctx = ctx
	s.preview.slots = make(chan struct{}, 2)
	s.preview.grace = highlightGrace
	defer s.preview.stop()
	sidebarTick := time.NewTicker(time.Minute)
	defer sidebarTick.Stop()
	stallTick := time.NewTicker(5 * time.Second)
	defer stallTick.Stop()
	// The next frame is awaited only while there is something to draw or to
	// end: a timer that always ran would keep the processor from resting.
	frame := time.NewTimer(0)
	defer frame.Stop()
	drawn := time.Now()
	awaited := drawn // when the frame comes; zero for never
	for {
		if wait, due := s.nextFrame(time.Since(drawn)); due {
			if at := time.Now().Add(wait); awaited.IsZero() || at.Before(awaited) {
				frame.Reset(wait)
				awaited = at
			}
		}
		select {
		case fn := <-s.jobs:
			s.looked = false
			fn()
			s.dirty = s.dirty || !s.looked
		case <-sidebarTick.C:
			if len(s.c.Sessions) > 0 {
				s.dirty = true
			}
		case <-stallTick.C:
			s.watchPR()
			if s.c.Busy && len(s.c.Approvals) == 0 {
				status, _, _ := s.turnStatus()
				stalled := status == "stalled"
				if stalled != s.lastStallState || (stalled && s.now().Sub(s.lastStallAt) >= 30*time.Second) {
					s.lastStallState = stalled
					s.lastStallAt = s.now()
					s.dirty = true
				}
			} else if s.lastStallState {
				s.lastStallState = false
				s.dirty = true
			}
		case <-frame.C:
			awaited, drawn = time.Time{}, time.Now()
			s.refreshDueQuotas()
			if (s.undoArchive != "" || s.undoProject != "") && !s.now().Before(s.undoUntil) {
				s.undoArchive, s.undoProject = "", ""
				s.dirty = true
			}
			if s.undoHunk != nil && !s.now().Before(s.hunkUntil) {
				s.undoHunk = nil
				s.dirty = true
			}
			if s.awaitSignIn() {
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

// undoCheck is how often an offer to undo is looked at, to end it in time.
const undoCheck = 250 * time.Millisecond

// nextFrame is how long to wait before the loop has a frame to draw, since
// after the last one, and whether there is one to wait for.
func (s *Store) nextFrame(since time.Duration) (time.Duration, bool) {
	if s.dirty {
		return max(0, frameInterval-since), true
	}
	wait, due := s.nextQuota()
	if (s.undoArchive != "" || s.undoProject != "" || s.undoHunk != nil || s.signInDue()) && (!due || wait > undoCheck) {
		return undoCheck, true
	}
	return wait, due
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
	s.outgoing.note(s.c, cmds)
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
			err = errorString(locales.Error(err.Error()))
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
	// Changing project or agent replaces the session. Keep the composer
	// mounted until the replacement is ready, without hiding failures.
	if s.movingFresh {
		if s.c.Phase == client.Syncing && s.err == "" && s.page == PageSession {
			return
		}
		s.movingFresh = false
	}
	if s.find.session != "" && s.currentID() != s.find.session {
		s.closeFind()
	}
	if s.rewindSession != s.currentID() || s.c.Busy {
		s.rewind = nil
	}
	if !s.prepareProjection() {
		return
	}
	s.publish(s.project())
}

// Keep command production separate from snapshot comparison and publication.
func (s *Store) prepareProjection() bool {
	s.sweepTerminals()
	s.send(s.followNotice())
	s.send(s.c.ReadPlan())
	s.send(s.followJump())
	s.send(s.follow())
	s.send(s.keepModels())
	s.send(s.followSettings())
	if s.jump.session != "" && s.jump.target == "" && s.c.LoadingOlder {
		return false
	}
	return true
}

func (s *Store) publish(v View) {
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
