package proto

// 智能体改动的查看、撤销和重做。

const (
	MethodChangesList    = "changes.list"
	MethodChangesDiff    = "changes.diff"
	MethodChangesRevert  = "changes.revert"
	MethodChangesRedo    = "changes.redo"
	EventChangesReverted = "changes.reverted"
	EventChangesRedone   = "changes.redone"
)

// ChangeQuery selects a turn and, for diff, one recorded absolute path.
type ChangeQuery struct {
	SessionID string `json:"sessionId,omitempty"`
	TurnSeq   int64  `json:"turnSeq,omitempty"`
	Path      string `json:"path,omitempty"`
}

type ChangeFile struct {
	Staged  bool   `json:"staged,omitempty"`
	Path    string `json:"path,omitempty"`
	Added   int    `json:"added,omitempty"`
	Removed int    `json:"removed,omitempty"`
	// Binary is a file that is not text: it has no lines to count.
	Binary bool `json:"binary,omitempty"`
}

type ChangeTurn struct {
	TurnSeq int64        `json:"turnSeq,omitempty"`
	Files   []ChangeFile `json:"files,omitempty"`
}

// Nil text denotes an absent file; a pointer to an empty string is an empty file.
type ChangeDiff struct {
	OldImage    string  `json:"oldImage,omitempty"`
	NewImage    string  `json:"newImage,omitempty"`
	Fingerprint string  `json:"fingerprint,omitempty"`
	Path        string  `json:"path,omitempty"`
	Before      *string `json:"before,omitempty"`
	After       *string `json:"after,omitempty"`
	// Binary and Large say why the texts are left out, as empty ones.
	Binary bool `json:"binary,omitempty"`
	Large  bool `json:"large,omitempty"`
}

// ChangeResult is a restore: of the whole turn, or of Path alone.
type ChangeResult struct {
	TurnSeq   int64    `json:"turnSeq,omitempty"`
	Path      string   `json:"path,omitempty"`
	Paths     []string `json:"paths,omitempty"`
	Conflicts []string `json:"conflicts,omitempty"`
}

const (
	// MethodChangesRevertHunk puts back the old lines of one hunk of what
	// a turn did to a file: HunkQuery → ChangeResult.
	MethodChangesRevertHunk = "changes.revertHunk"
	// MethodChangesRedoHunk puts back the last hunk taken out of what a
	// turn did to a file: ChangeQuery → ChangeResult.
	MethodChangesRedoHunk = "changes.redoHunk"
	EventChangesPatched   = "changes.patched" // durable; ChangeResult
)

// HunkQuery names a hunk as "@@ -OldStart,OldLen +NewStart,NewLen @@" of
// the turn's diff of Path gives it, lines counted from 1.
type HunkQuery struct {
	ChangeQuery
	OldStart int `json:"oldStart"`
	OldLen   int `json:"oldLen"`
	NewStart int `json:"newStart"`
	NewLen   int `json:"newLen"`
}
