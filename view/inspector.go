package view

import (
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

// The inspector's scopes: what the session's turns changed, or what the
// folder has not committed.
const (
	ScopeTurn        = "turn"
	ScopeBase        = "base"
	ScopeSession     = "session"
	ScopeUncommitted = "uncommitted"
)

// madeDiff is a diff and what it was made from.
type madeDiff struct {
	from proto.ChangeDiff
	diff *FileDiff
}

// makeDiff is the diff of d for the file id, made once: the view is made anew
// for every change of the state, with all its files.
func (s *Store) makeDiff(made map[string]madeDiff, id string, d proto.ChangeDiff) *FileDiff {
	m, ok := s.insp.made[id]
	if !ok || m.from != d {
		m = madeDiff{d, changeDiff(d)}
	}
	made[id] = m
	return m.diff
}

// binaryDiff is shown for a file known not to be text, which is not read.
func (s *Store) binaryDiff(made map[string]madeDiff, id, path string) *FileDiff {
	return s.makeDiff(made, id, proto.ChangeDiff{Path: path, Binary: true})
}

// readDiff reads the change of the inspector's file id.
func (s *Store) readDiff(id string) ([]proto.Command, error) {
	c := s.c
	kind, path, _ := strings.Cut(id, ":")
	has := func(files []proto.ChangeFile) bool {
		return slices.ContainsFunc(files, func(f proto.ChangeFile) bool { return f.Path == path })
	}
	switch {
	case !c.CanAct():
	case kind == "w" && has(c.Workspace.Files):
		return c.DiffUncommitted(path)
	case kind == "b" && has(c.Workspace.BaseFiles):
		return c.DiffBase(path)
	case kind == "t":
		turn, path, _ := strings.Cut(path, ":")
		if seq, err := strconv.ParseInt(turn, 10, 64); err == nil {
			return c.DiffChange(seq, path)
		}
	}
	return nil, nil
}

// InspectorView is the inspector beside the session, nil when it is shut.
// Its files are the collection "changes".
type InspectorView struct {
	JumpPath  string `json:"jumpPath,omitempty"`
	JumpTurn  int64  `json:"jumpTurn,omitempty"`
	JumpRev   int    `json:"jumpRev,omitempty"`
	MergeHead string `json:"mergeHead,omitempty"`
	PRState   string `json:"prState,omitempty"`
	// PRFailed, PRNotes and PRConflict are what the pull request still
	// lacks; CanFixPR is there being some of it for the agent to do.
	PRFailed   []proto.PRCheck `json:"prFailed,omitempty"`
	PRNotes    []proto.PRNote  `json:"prNotes,omitempty"`
	PRConflict bool            `json:"prConflict,omitempty"`
	CanFixPR   bool            `json:"canFixPR,omitempty"`
	FixingPR   bool            `json:"fixingPR,omitempty"`
	// CanPR is the branch being such that a pull request can be opened.
	CanPR       bool              `json:"canPR,omitempty"`
	Merging     bool              `json:"merging,omitempty"`
	Revision    string            `json:"revision,omitempty"`
	TestCommand string            `json:"testCommand,omitempty"`
	TestRequest int               `json:"testRequest,omitempty"`
	TestSummary string            `json:"testSummary,omitempty"`
	TestStale   bool              `json:"testStale,omitempty"`
	Testing     bool              `json:"testing,omitempty"`
	Result      *proto.TestResult `json:"result,omitempty"`
	PRTitle     string            `json:"prTitle,omitempty"`
	Maximized   bool              `json:"maximized,omitempty"`
	Remarks     []Remark          `json:"remarks,omitempty"`
	Base        string            `json:"base,omitempty"`

	Scope   string `json:"scope"`
	Loading bool   `json:"loading,omitempty"`
	Error   string `json:"error,omitempty"`
	// Files, Added and Removed sum up the files listed.
	Files   int `json:"files"`
	Added   int `json:"added"`
	Removed int `json:"removed"`
	// ByKind splits those lines into code, tests and generated files.
	ByKind  string `json:"byKind,omitempty"`
	Ahead   string `json:"ahead,omitempty"`
	PRLink  string `json:"prLink,omitempty"`
	PRLabel string `json:"prLabel,omitempty"`
	Branch  string `json:"branch,omitempty"`
	// CanCommit is there being something to commit; Committing and Pushing
	// are those on their way.
	CanCommit  bool `json:"canCommit,omitempty"`
	CanPush    bool `json:"canPush,omitempty"`
	Committing bool `json:"committing,omitempty"`
	// Commits grows as a commit succeeds: a message written before it is used.
	Commits int  `json:"commits,omitempty"`
	Pushing bool `json:"pushing,omitempty"`
	// CanRevert is there being changes of turns to take back.
	CanRevert bool `json:"canRevert,omitempty"`
	// HunkUndone is the file a hunk was just taken out of, to put it back.
	HunkUndone string `json:"hunkUndone,omitempty"`
	// Message is a commit message drafted from the changes; CanDiscard is
	// there being uncommitted files to take back.
	Message  string `json:"message,omitempty"`
	PRBody   string `json:"prBody,omitempty"`
	Drafting bool   `json:"drafting,omitempty"`
	// CanDraft is Ogma having a model to write the message with, whichever
	// agent the session is with.
	CanDraft   bool `json:"canDraft,omitempty"`
	CanDiscard bool `json:"canDiscard,omitempty"`

	// Read counts the readings of the files: each asks for its diffs anew.
	Read int `json:"read"`

	// Tabs are all that is open and Front the ID of the one in front, whose
	// kind is Tab: of the panes below its own is filled.
	Tab string `json:"tab"`
	// Folded hides the tabs of a maximized pane.
	Folded   bool          `json:"folded,omitempty"`
	Front    string        `json:"front"`
	Tabs     []PanelTab    `json:"tabs"`
	Tree     *FilesPane    `json:"tree,omitempty"`
	Terminal *TerminalPane `json:"terminal,omitempty"`
	Browser  *BrowserPane  `json:"browser,omitempty"`
	New      *NewTabPane   `json:"new,omitempty"`
}

// ChangedFile is a file of the inspector.
type ChangedFile struct {
	Staged      bool     `json:"staged,omitempty"`
	SelectHunks bool     `json:"selectHunks,omitempty"`
	Skipped     []string `json:"skipped,omitempty"`
	Excluded    bool     `json:"excluded,omitempty"`
	ID          string   `json:"id"`
	// Path is relative to the session's folder; Abs is as the kernel has it.
	Path     string `json:"path"`
	Abs      string `json:"abs"`
	Added    int    `json:"added"`
	Removed  int    `json:"removed"`
	TurnSeq  int64  `json:"turnSeq,omitempty"`
	Reverted bool   `json:"reverted,omitempty"`
	// Binary files have no lines to count.
	Binary bool `json:"binary,omitempty"`
	// Diff is nil until the page asks for it, and while it is read.
	Diff *FileDiff `json:"diff,omitempty"`
}

func (f ChangedFile) key() string { return f.ID }

// split sets the diff apart, which is the same when its pointer is.
func (f ChangedFile) split() (rest, big any) {
	d := f.Diff
	f.Diff = nil
	return f, d
}

// inspector is the inspector's state in the store.
type inspector struct {
	testSession           string
	testRequest           int
	jumpPath, jumpSession string
	jumpTurn              int64
	jumpRev               int
	history               bool
	maximized             bool
	open                  bool
	scope                 string
	made                  map[string]madeDiff // the diffs shown, by ChangedFile.ID

	tab    string              // the kind of tab in front
	root   string              // the session whose tabs these are
	fronts map[string]string   // tab, in the other sessions
	order  map[string][]string // the tabs' IDs as they stand, by session
	folded bool                // the tabs are hidden while maximized; kept for the next time
	fresh  []int               // the empty tabs open, by number
	blank  int                 // the one last in front
	blanks int                 // how many were opened
	closed []string            // the kinds of the tabs closed, the last one last

	fileRoot string
	openFiles
	roots       map[string]openFiles // those of the other folders
	closedFiles []string
	closedURLs  []string
	// files is the tree as last read, for filesFor; it is read again
	// after actions, and when a turn ends (wasBusy).
	files        *FilesPane
	filesDirty   bool
	jumpLine     *FileJump
	jumpLines    int
	filesFor     string
	filesSession string
	wasBusy      bool
}

// openFiles is what is open of a folder.
type openFiles struct {
	sourceFiles map[string]bool // the ones shown as their source
	opened      map[string]bool // folders open in the tree
	fileTabs    []string
	treeHidden  bool
	picked      string // the file shown
}

func (s *Store) inspectorView() (*InspectorView, []ChangedFile) {
	files := []ChangedFile{}
	if s.insp.open && s.c.Current != nil {
		s.panelRoot()
	}
	if !s.insp.open || s.page != PageSession || s.insp.tab != TabChanges || s.insp.testSession != s.currentID() {
		s.insp.testSession = ""
	}
	if !s.insp.open || s.c.Current == nil || s.page != PageSession || s.insp.tab != TabFiles {
		if s.preview.cancel != nil {
			s.preview.stop()
			s.insp.files = nil
		}
	}
	if !s.insp.open || s.c.Current == nil || s.page != PageSession {
		return nil, files
	}
	c := s.c
	made := map[string]madeDiff{}
	defer func() { s.insp.made = made }()
	v := &InspectorView{Maximized: s.insp.maximized, Folded: s.insp.maximized && s.insp.folded, Remarks: s.remarks[s.currentID()], Base: c.Workspace.Base, Scope: s.insp.scope, Branch: c.Workspace.Branch}
	v.Tabs, v.Front = s.panelTabs()
	v.Tab = s.insp.tab
	if c.Workspace.Ahead > 0 {
		v.Ahead = locales.AheadCommits(c.Workspace.Ahead)
	}
	if pr := c.Workspace.PR; pr != nil {
		v.PRLink = pr.URL
		v.PRState = pr.State
		v.Merging = c.Workspace.Merging
		if pr.State == "open" {
			if !c.Busy && !c.Workspace.Pushing && !c.Workspace.Committing && (pr.Head == "" || pr.Head == c.Workspace.Head) {
				v.MergeHead = c.Workspace.Head
			}
			v.PRFailed, v.PRNotes, v.PRConflict = pr.Failed, pr.Notes, pr.Conflict
			v.CanFixPR, v.FixingPR = c.Workspace.ToFix() && !c.Busy, c.Workspace.Fixing
		}
		v.PRLabel = prLabel(pr)
	}

	switch v.Tab {
	case TabFiles:
		cwd := c.Current.Cwd
		if s.insp.filesDirty || s.insp.files == nil || s.insp.filesFor != cwd || s.insp.filesSession != s.currentID() || (s.insp.wasBusy && !c.Busy) {
			s.requestFiles(cwd)
		}
		v.Tree = s.insp.files
	case TabTerminal:
		v.Terminal = s.terminalPane()
	case TabBrowser:
		s.showWeb() // another folder has its own page
		v.Browser = s.browserPane()
	case TabNew:
		v.New = s.newTabPane()
	}
	s.insp.wasBusy = c.Busy
	rel := relTo(c.Current.Cwd)
	v.Read = c.Workspace.Read
	if s.insp.jumpSession == s.currentID() {
		v.JumpPath, v.JumpTurn, v.JumpRev = rel(s.insp.jumpPath), s.insp.jumpTurn, s.insp.jumpRev
	}
	if s.insp.scope != ScopeTurn {
		v.Error = c.Workspace.Failed
	}
	if s.insp.scope == ScopeBase {
		v.Loading = c.Workspace.Read == 0
		if !v.Loading && v.Base == "" && v.Error == "" {
			v.Error = locales.NoBranchBase()
		}
		for _, f := range c.Workspace.BaseFiles {
			cf := ChangedFile{ID: "b:" + f.Path, Path: rel(f.Path), Abs: f.Path, Added: f.Added, Removed: f.Removed, Binary: f.Binary}
			if d, ok := c.Workspace.BaseDiffs[f.Path]; ok {
				d.Path = cf.Path
				cf.Diff = s.makeDiff(made, cf.ID, d)
			} else if f.Binary && !imagePath(f.Path) {
				cf.Diff = s.binaryDiff(made, cf.ID, cf.Path)
			}
			files = append(files, cf)
		}
	} else if s.insp.scope == ScopeUncommitted {
		if s.insp.testSession != "" {
			v.TestRequest = s.insp.testRequest
		}
		v.Loading = c.Workspace.Read == 0
		for _, f := range c.Workspace.Files {
			cf := ChangedFile{Staged: f.Staged, Excluded: f.Staged || c.Workspace.Excluded[f.Path], ID: "w:" + f.Path, Path: rel(f.Path), Abs: f.Path, Added: f.Added, Removed: f.Removed, Binary: f.Binary}
			if d, ok := c.Workspace.Diffs[f.Path]; ok {
				d.Path = cf.Path
				cf.Diff = s.makeDiff(made, cf.ID, d)
				cf.SelectHunks = !f.Staged && d.Before != nil && d.After != nil && len(cf.Diff.Hunks) > 1 && cf.Diff.Truncated == 0
				cf.Skipped = c.Workspace.Partial[f.Path].Skip
			} else if f.Binary && !imagePath(f.Path) {
				cf.Diff = s.binaryDiff(made, cf.ID, cf.Path)
			}
			files = append(files, cf)
		}
		w := &c.Workspace
		check, stale := c.RevisionCheck()
		if check != nil {
			v.TestSummary, v.TestStale = revisionSummary(check, stale), stale
		}
		if w.Head != "" {
			v.Revision = w.Head
			v.Testing = w.Testing
			v.TestCommand = testCommand(c.Current.Cwd)
			if t := w.Test; t != nil {
				if check != nil && t.Head == check.Head && check.Matches(t.Command) && t.Passed == check.Passed {
					v.Result = t
				} else if check == nil && t.Unconfirmed && t.Head == w.Head {
					v.Result, v.TestSummary = t, locales.RevisionUnconfirmed()
				}
				if v.Result != nil && t.Head == w.Head {
					v.TestCommand = t.Command
				}
			}
			if c.CanPublishChecked(w.Head) && w.PR == nil && len(w.Commits) > 0 {
				v.PRTitle = w.Commits[0].Subject
			}
		}
		v.CanCommit = len(c.Workspace.SelectedPaths()) > 0 && !c.Busy
		v.CanDiscard = len(files) > 0 && !c.Busy && !c.Workspace.Committing
		if w.MessageRead == w.Read {
			v.Message, v.PRBody = w.Message, w.Body
		}
		v.Drafting, v.CanDraft = w.Drafting, c.Current != nil && c.Current.Engine == "" || len(c.Accounts) > 0
		v.CanPR = !c.Busy && w.Branch != "" && w.Branch != w.Base && (len(w.BaseFiles) > 0 || len(w.Files) > 0) && (w.PR == nil || w.PR.State != "open")
		v.CanPush = c.Workspace.Ahead > 0
		v.Commits = c.Commits[c.Current.ID]
		v.Committing, v.Pushing = c.Workspace.Committing, c.Workspace.Pushing
	} else {
		v.Loading, v.Error, v.Read = c.Changes.Loading, c.Changes.Err, c.Changes.Read
		turns := c.Changes.Turns
		for i := len(turns) - 1; i >= 0; i-- {
			t := turns[i]
			if s.insp.scope == ScopeTurn && t.TurnSeq != s.lastTurn() {
				continue
			}
			for _, f := range t.Files {
				key := client.DiffKey(t.TurnSeq, f.Path)
				cf := ChangedFile{ID: "t:" + key, Path: rel(f.Path), Abs: f.Path, Added: f.Added, Removed: f.Removed, TurnSeq: t.TurnSeq, Reverted: c.Changes.FileReverted(t.TurnSeq, f.Path)}
				if d, ok := c.Changes.Diffs[key]; ok {
					d.Path = cf.Path
					cf.Diff = s.makeDiff(made, cf.ID, d)
					cf.Binary = d.Binary
				}
				if !cf.Reverted {
					v.CanRevert = !c.Busy && c.Can(proto.CanRevert)
				}
				files = append(files, cf)
			}
		}
	}
	if q := s.undoHunk; q != nil && q.SessionID == c.Current.ID && !c.Busy {
		v.HunkUndone = filepath.Base(q.Path)
	}
	var kinds lineCounts
	for _, f := range files {
		if !f.Reverted {
			kinds.add(f.Path, f.Added, f.Removed)
			v.Files++
			v.Added += f.Added
			v.Removed += f.Removed
		}
	}
	v.ByKind = kinds.text()
	return v, files
}

// follow asks the kernel for what the view lacks: the workspace when it is
// stale, and the inspector's lists. The page asks for the diffs in sight.
func (s *Store) follow() []proto.Command {
	c := s.c
	if c.Phase != client.Ready || c.Current == nil {
		return nil
	}
	var out []proto.Command
	add := func(cmds []proto.Command, err error) {
		if err == nil {
			out = append(out, cmds...)
		}
	}
	if c.Workspace.BranchStale {
		add(c.ReadWorkspace())
	}
	if c.ContextStale && !c.Busy && len(c.Entries) > 0 {
		add(c.ReadContext())
	}
	// Opening or refreshing the inspector must not send the diff to a model.
	shown := s.insp.open && s.insp.scope != ScopeBase && s.insp.scope != ScopeUncommitted
	// The title and turn receipt also use this list. Only Ogma has an
	// edit log. Individual diffs are fetched on demand when in view.
	summary := c.Current.Engine == "" && !c.Busy && c.Changes.SummaryPending
	if (shown || summary || c.Settings != nil && c.Settings.Overview) && c.Changes.Stale && !c.Changes.Loading {
		add(c.ListChanges())
	}
	return append(out, s.quotaEnded()...)
}

// showInspector opens the inspector on scope, or shuts it.
func (s *Store) showInspector(open bool, scope string) ([]proto.Command, error) {
	s.insp.testSession = ""
	if scope == "" {
		// What the folder has not committed, as the design opens on, when
		// the folder is in git.
		scope = ScopeSession
		if s.c.Workspace.Branch != "" {
			scope = ScopeUncommitted
		}
	}
	if !slices.Contains([]string{ScopeSession, ScopeUncommitted, ScopeTurn, ScopeBase}, scope) {
		scope = ScopeSession
	}
	s.insp.jumpSession = ""
	if !open || !s.insp.open {
		s.insp.maximized = false
	}
	s.insp.open, s.insp.scope = open, scope
	if !open {
		return nil, nil
	}
	// The Refresh command opens the same scope again.
	if scope == ScopeUncommitted || scope == ScopeBase {
		if w := &s.c.Workspace; w.Refreshing || w.Committing || w.Pushing {
			return nil, nil
		}
		return s.c.ReadWorkspace()
	}
	if s.c.Changes.Loading {
		return nil, nil
	}
	return s.c.ListChanges()
}

// relTo returns a function that shows a path relative to the folder cwd,
// as the kernel may name it by its real path (macOS's /var is /private/var).
func relTo(cwd string) func(string) string {
	roots := []string{cwd}
	if real, err := filepath.EvalSymlinks(cwd); err == nil && real != cwd {
		roots = append(roots, real)
	}
	return func(p string) string {
		for _, root := range roots {
			if r, err := filepath.Rel(root, p); err == nil && !strings.HasPrefix(r, "..") {
				return r
			}
		}
		return p
	}
}

// showTab puts the tab of a kind last seen in front, or a new one, opening
// the inspector.
func (s *Store) showTab(tab string) ([]proto.Command, error) {
	if !slices.Contains(inspectorTabs, tab) {
		return nil, errNoRequest
	}
	if pages, _ := s.pages(); tab == TabBrowser && len(pages) == 0 {
		if tab = TabNew; len(s.insp.fresh) > 0 { // one is enough, unless asked for
			return s.selectTab(TabNew + ":" + strconv.Itoa(s.insp.fresh[0]))
		}
	}
	s.front(tab)
	s.insp.files = nil
	if p := s.terminalPane(); tab == TabTerminal && p != nil && len(p.Tabs) == 0 {
		_ = s.terminalAction("new", "") // the pane says what went wrong
	}
	if !s.insp.open {
		return s.showInspector(true, s.insp.scope)
	}
	return nil, nil
}
