package proto

// 工作区的 Git 操作。

// MethodWorkspace reads what a session's folder is in git; MethodCommit
// commits everything in it; MethodPush pushes HEAD to origin;
// MethodCreatePR pushes and creates a GitHub pull request.
const (
	MethodWorkspace = "workspace.info"     // WorkspaceQuery → Workspace
	MethodCommit    = "workspace.commit"   // Commit → Workspace
	MethodPush      = "workspace.push"     // WorkspaceQuery → Workspace
	MethodCreatePR  = "workspace.pr"       // CreatePR → Workspace
	MethodCheckout  = "workspace.checkout" // Checkout → Workspace
	// MethodDiscard takes the folder's files back to HEAD: Discard →
	// Workspace. Files HEAD lacks are deleted.
	MethodDiscard = "workspace.discard"
	// MethodCommitMessage drafts a commit message for what the folder has
	// not committed: CommitMessageQuery → CommitMessage.
	MethodCommitMessage = "workspace.message"
	// MethodWorkspaceDiff reads a file as HEAD has it and as it is now:
	// WorkspaceQuery with Path → ChangeDiff.
	MethodWorkspaceDiff = "workspace.diff"
)

// Discard names the files to take back to HEAD, by absolute path; none
// means every file not committed.
type Discard struct {
	Reviewed map[string]string `json:"reviewed,omitempty"`
	Head     string            `json:"head,omitempty"`
	Cwd      string            `json:"cwd"`
	Paths    []string          `json:"paths,omitempty"`
}

// CommitMessageQuery asks for a commit message for Cwd, written by the
// session's model (or the light one).
type CommitMessageQuery struct {
	SessionID string `json:"sessionId"`
	Cwd       string `json:"cwd"`
}

type CommitMessage struct {
	Message string `json:"message"`
}

type Checkout struct {
	Cwd    string `json:"cwd"`
	Branch string `json:"branch"`
}

type CreatePR struct {
	Head   string `json:"head,omitempty"`
	Branch string `json:"branch,omitempty"`
	Cwd    string `json:"cwd"`
	Title  string `json:"title"`
	Body   string `json:"body,omitempty"`
}

type PullRequest struct {
	Number int    `json:"number"`
	Title  string `json:"title,omitempty"`
	URL    string `json:"url"`
	State  string `json:"state,omitempty"`  // open, merged, closed
	Checks string `json:"checks,omitempty"` // pass, fail, pending
}

type WorkspaceQuery struct {
	LookupPR bool   `json:"lookupPR,omitempty"` // Only on explicit user request.
	Cwd      string `json:"cwd"`
	Path     string `json:"path,omitempty"`
	// Base reads the file as the branch's base has it, not HEAD.
	Base bool `json:"base,omitempty"`
}

// Workspace is a folder as git sees it. Branch is empty outside a
// repository, and a short commit for a detached head.
// Added and Removed count the lines not yet committed, untracked files'
// too; Dirty is set for any change.
type Workspace struct {
	Head    string `json:"head,omitempty"`
	Branch  string `json:"branch,omitempty"`
	Dirty   bool   `json:"dirty,omitempty"`
	Added   int    `json:"added,omitempty"`
	Removed int    `json:"removed,omitempty"`
	// Files are the files not committed, by absolute path.
	Files []ChangeFile `json:"files,omitempty"`
	// Base names what the branch came from, "main" say, and BaseFiles
	// are the files changed since, committed or not.
	Base      string       `json:"base,omitempty"`
	BaseFiles []ChangeFile `json:"baseFiles,omitempty"`
	Branches  []string     `json:"branches,omitempty"`
	Ahead     int          `json:"ahead,omitempty"`
	PR        *PullRequest `json:"pr,omitempty"`
	// PRMissing is why a PR looked up is not there: PRNone, PRNoGH or
	// what gh said.
	PRMissing string `json:"prMissing,omitempty"`
	// Commits are HEAD's latest commits, newest first, and Recent the
	// files of the folder changed on disk last, newest first: what an
	// empty session shows of the folder. Recent is read outside git too.
	Commits []CommitSummary `json:"commits,omitempty"`
	Recent  []RecentFile    `json:"recent,omitempty"`
}

// CommitSummary is one commit as a list of them shows it.
type CommitSummary struct {
	Hash    string `json:"hash"`
	Subject string `json:"subject"`
	Time    int64  `json:"time"` // Unix seconds, the committer's
}

// RecentFile is a file and when it was last changed on disk.
type RecentFile struct {
	Path string `json:"path"` // absolute
	Time int64  `json:"time"` // Unix seconds
}

type PartialFile struct {
	Before string   `json:"before"`
	After  string   `json:"after"`
	Text   string   `json:"text"`
	Skip   []string `json:"-"`
}

type Commit struct {
	Reviewed map[string]string      `json:"reviewed,omitempty"`
	Partial  map[string]PartialFile `json:"partial,omitempty"`
	Head     string                 `json:"head,omitempty"`
	Paths    []string               `json:"paths"` // absolute file paths; nil for legacy whole-repository commits
	Cwd      string                 `json:"cwd"`
	Message  string                 `json:"message"`
}

const MethodTestCommit = "workspace.testCommit"

type CommitTest struct {
	Cwd     string `json:"cwd"`
	Head    string `json:"head"`
	Command string `json:"command"`
}

type TestResult struct {
	Head    string `json:"head"`
	Command string `json:"command"`
	Passed  bool   `json:"passed"`
	Output  string `json:"output,omitempty"`
}

const MethodMergePR = "workspace.mergePR"

type MergePR struct {
	SessionID string `json:"sessionId"`
	URL       string `json:"url"`
	Head      string `json:"head"`
	Branch    string `json:"branch"`
	Strategy  string `json:"strategy"`
}

type MergeResult struct {
	Session Session `json:"session"`
	Warning string  `json:"warning,omitempty"`
}

// Why a branch has no pull request to show.
const (
	PRNone = "none"
	PRNoGH = "no_gh"
)
