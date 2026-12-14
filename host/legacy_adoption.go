package host

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// LegacyAdoption is a retained Electron task-result adoption record (read-only).
type LegacyAdoption struct {
	ID           string `json:"id"`
	ProjectID    string `json:"projectId,omitempty"`
	TargetPath   string `json:"targetPath"`
	TargetBranch string `json:"targetBranch,omitempty"`
	TargetHead   string `json:"targetHead,omitempty"`
	SourceCommit string `json:"sourceCommit,omitempty"`
	State        string `json:"state"`
	CreatedAt    int64  `json:"createdAt,omitempty"`
}

// LegacyAdoptionStatus describes the live Git merge state of a legacy adoption.
type LegacyAdoptionStatus struct {
	Adoption  LegacyAdoption `json:"adoption"`
	Head      string         `json:"head,omitempty"`
	MergeHead string         `json:"mergeHead,omitempty"`
	Conflicts []string       `json:"conflicts,omitempty"`
	CanAct    bool           `json:"canAct"`
	Error     string         `json:"error,omitempty"`
}

// ReadLegacyAdoptionsFromDB lists unfinished legacy adoption records from a
// SQLite database without mutating it.
func ReadLegacyAdoptionsFromDB(ctx context.Context, dbPath string) ([]LegacyAdoption, error) {
	db, err := openReadOnlySQLite(dbPath)
	if err != nil {
		return nil, err
	}
	defer db.Close()

	rows, err := db.QueryContext(ctx, `SELECT value FROM settings WHERE key LIKE 'adoption:%' ORDER BY key`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []LegacyAdoption
	for rows.Next() {
		var val []byte
		if err := rows.Scan(&val); err != nil {
			return nil, err
		}
		var a LegacyAdoption
		if err := json.Unmarshal(val, &a); err != nil {
			continue
		}
		if a.State == "complete" || a.State == "aborted" {
			continue
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func runGitPlain(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git %s: %w (%s)", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return strings.TrimSpace(string(out)), nil
}

// InspectLegacyAdoption checks the live Git state of a legacy adoption record
// without modifying the repository.
func InspectLegacyAdoption(ctx context.Context, a LegacyAdoption) LegacyAdoptionStatus {
	st := LegacyAdoptionStatus{Adoption: a}
	if a.TargetPath == "" {
		st.Error = "missing target directory"
		return st
	}
	if _, err := os.Stat(a.TargetPath); err != nil {
		st.Error = "target directory not found"
		return st
	}
	head, err := runGitPlain(ctx, a.TargetPath, "rev-parse", "HEAD")
	if err != nil {
		st.Error = "not a git repository"
		return st
	}
	st.Head = head
	mergeHead, err := runGitPlain(ctx, a.TargetPath, "rev-parse", "--verify", "MERGE_HEAD")
	if err != nil {
		st.Error = "no active merge in target repository"
		return st
	}
	st.MergeHead = mergeHead
	if a.TargetHead != "" && head != a.TargetHead {
		st.Error = "target HEAD changed since adoption started; refusing to modify"
		return st
	}
	if a.SourceCommit != "" && mergeHead != a.SourceCommit {
		st.Error = "active MERGE_HEAD does not match adoption record"
		return st
	}
	if out, err := runGitPlain(ctx, a.TargetPath, "diff", "--name-only", "--diff-filter=U"); err == nil && out != "" {
		for _, line := range strings.Split(out, "\n") {
			if line = strings.TrimSpace(line); line != "" {
				st.Conflicts = append(st.Conflicts, line)
			}
		}
	}
	st.CanAct = true
	return st
}

// ResolveLegacyAdoptionFile resolves one conflicted file in a verified legacy
// adoption merge using side ("ours", "theirs", or "" to stage current content).
func ResolveLegacyAdoptionFile(ctx context.Context, a LegacyAdoption, relPath, side string) (LegacyAdoptionStatus, error) {
	st := InspectLegacyAdoption(ctx, a)
	if !st.CanAct {
		return st, errors.New(st.Error)
	}
	clean := filepath.Clean(relPath)
	if clean == "." || strings.HasPrefix(clean, "..") || filepath.IsAbs(clean) {
		return st, errors.New("invalid conflict path")
	}
	switch side {
	case "ours":
		if _, err := runGitPlain(ctx, a.TargetPath, "checkout", "--ours", "--", clean); err != nil {
			return st, err
		}
	case "theirs":
		if _, err := runGitPlain(ctx, a.TargetPath, "checkout", "--theirs", "--", clean); err != nil {
			return st, err
		}
	case "":
	default:
		return st, fmt.Errorf("unknown resolution side %q", side)
	}
	if _, err := runGitPlain(ctx, a.TargetPath, "add", "--", clean); err != nil {
		return st, err
	}
	return InspectLegacyAdoption(ctx, a), nil
}

// CompleteLegacyAdoption finishes a verified legacy adoption merge once all
// conflicts are resolved.
func CompleteLegacyAdoption(ctx context.Context, a LegacyAdoption) error {
	st := InspectLegacyAdoption(ctx, a)
	if !st.CanAct {
		return errors.New(st.Error)
	}
	if len(st.Conflicts) > 0 {
		return fmt.Errorf("%d unresolved conflict(s) remain", len(st.Conflicts))
	}
	_, err := runGitPlain(ctx, a.TargetPath, "commit", "--no-edit")
	return err
}

// AbortLegacyAdoption safely undoes a verified legacy adoption merge with
// `git merge --abort`. Refuses if HEAD or MERGE_HEAD changed.
func AbortLegacyAdoption(ctx context.Context, a LegacyAdoption) error {
	st := InspectLegacyAdoption(ctx, a)
	if !st.CanAct {
		return errors.New(st.Error)
	}
	_, err := runGitPlain(ctx, a.TargetPath, "merge", "--abort")
	return err
}
