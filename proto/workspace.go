package proto

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// 工作区的 Git 操作。

// MethodWorkspace reads what a session's folder is in git; MethodCommit
// commits everything in it; MethodPush pushes HEAD to origin;
// MethodCreatePR pushes and creates a GitHub pull request.
const (
	MethodWorkspace = "workspace.info"     // WorkspaceQuery → Workspace
	MethodCommit    = "workspace.commit"   // Commit → Workspace
	MethodPush      = "workspace.push"     // WorkspaceQuery → Workspace
	MethodCreatePR  = "workspace.pr"       // CreatePR → Workspace
	MethodReadPR    = "workspace.readPR"   // PRQuery → PRReading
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
// With PR it is for a pull request of the whole branch, with a body.
type CommitMessageQuery struct {
	SessionID string `json:"sessionId"`
	Cwd       string `json:"cwd"`
	PR        bool   `json:"pr,omitempty"`
}

type CommitMessage struct {
	Message string `json:"message"`
	Body    string `json:"body,omitempty"`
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
	// Head is the commit GitHub has; Conflict is the PR not merging cleanly.
	Head     string `json:"head,omitempty"`
	Conflict bool   `json:"conflict,omitempty"`
	// Failed are the checks that failed, and Notes what reviewers still
	// want. Unread is why the notes could not be read.
	Failed []PRCheck `json:"failed,omitempty"`
	Notes  []PRNote  `json:"notes,omitempty"`
	Unread string    `json:"unread,omitempty"`
}

// PRCheck is a check of a pull request that failed. Log is the end of what
// it printed, read only when asked for.
type PRCheck struct {
	Name string `json:"name"`
	URL  string `json:"url,omitempty"`
	Log  string `json:"log,omitempty"`
}

// PRNote is a review thread not resolved, or a review asking for changes.
// Outside is an author who may not write to the repository.
type PRNote struct {
	Author  string `json:"author"`
	Path    string `json:"path,omitempty"`
	Line    int    `json:"line,omitempty"`
	Text    string `json:"text"`
	URL     string `json:"url,omitempty"`
	Outside bool   `json:"outside,omitempty"`
}

// PRQuery reads the pull request of Cwd's branch: → PRReading. Logs reads
// also what its failed checks printed.
type PRQuery struct {
	Cwd  string `json:"cwd"`
	Logs bool   `json:"logs,omitempty"`
}

// PRReading is a branch's pull request, or why there is none: PRNone,
// PRNoGH or what gh said.
type PRReading struct {
	Branch  string       `json:"branch,omitempty"`
	PR      *PullRequest `json:"pr,omitempty"`
	Missing string       `json:"missing,omitempty"`
}

type WorkspaceQuery struct {
	Cwd       string `json:"cwd"`
	SessionID string `json:"sessionId,omitempty"`
	Path      string `json:"path,omitempty"`
	// Base reads the file as the branch's base has it, not HEAD.
	Base bool `json:"base,omitempty"`
}

// Workspace is a folder as git sees it. Branch is empty outside a
// repository, and a short commit for a detached head.
// Added and Removed count the lines not yet committed, untracked files'
// too; Dirty is set for any change.
type Workspace struct {
	// LastCheck is the last receipt for this session, not a claim about HEAD.
	LastCheck *RevisionCheck `json:"lastCheck,omitempty"`
	Head      string         `json:"head,omitempty"`
	Branch    string         `json:"branch,omitempty"`
	Dirty     bool           `json:"dirty,omitempty"`
	Added     int            `json:"added,omitempty"`
	Removed   int            `json:"removed,omitempty"`
	// Files are the files not committed, by absolute path.
	Files []ChangeFile `json:"files,omitempty"`
	// Base names what the branch came from, "main" say, and BaseFiles
	// are the files changed since, committed or not.
	Base      string       `json:"base,omitempty"`
	BaseFiles []ChangeFile `json:"baseFiles,omitempty"`
	Branches  []string     `json:"branches,omitempty"`
	Ahead     int          `json:"ahead,omitempty"`
	PR        *PullRequest `json:"pr,omitempty"`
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
	SessionID string `json:"sessionId,omitempty"`
	PlanID    string `json:"planId,omitempty"`
	Cwd       string `json:"cwd"`
	Head      string `json:"head"`
	Command   string `json:"command"`
}

type TestResult struct {
	Head        string `json:"head"`
	Command     string `json:"command"`
	Passed      bool   `json:"passed"`
	Output      string `json:"output,omitempty"`
	Unconfirmed bool   `json:"unconfirmed,omitempty"`
}

// RevisionCheck is safe to retain across restarts. Neither test output nor
// the original command (which may contain credentials) goes into the record.
type RevisionCheck struct {
	SessionID     string `json:"sessionId"`
	Cwd           string `json:"cwd"`
	PlanID        string `json:"planId,omitempty"`
	Head          string `json:"head"`
	CommandDigest string `json:"commandDigest"`
	Passed        bool   `json:"passed"`
}

func checkDigest(command string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(command)))
	return hex.EncodeToString(sum[:])
}

func (q CommitTest) Check(passed bool) RevisionCheck {
	return RevisionCheck{SessionID: q.SessionID, Cwd: q.Cwd, PlanID: q.PlanID, Head: q.Head, CommandDigest: checkDigest(q.Command), Passed: passed}
}

func (r RevisionCheck) Matches(command string) bool {
	return strings.TrimSpace(command) != "" && r.CommandDigest == checkDigest(command)
}

func (r RevisionCheck) ValidFor(session, cwd string) bool {
	if session == "" || session != r.SessionID || cwd == "" || r.Cwd != cwd || r.Head == "" || len(r.CommandDigest) != sha256.Size*2 {
		return false
	}
	_, err := hex.DecodeString(r.CommandDigest)
	return err == nil && r.CommandDigest != checkDigest("")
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
