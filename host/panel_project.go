package host

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// An oversized working tree must not yield a partial or falsely clean snapshot.
type panelOutput struct{ data bytes.Buffer }

func (out *panelOutput) Write(p []byte) (int, error) {
	if out.data.Len()+len(p) > 4<<20 {
		return 0, io.ErrShortBuffer
	}
	return out.data.Write(p)
}

func panelGit(ctx context.Context, dir string, args ...string) ([]byte, error) {
	var out panelOutput
	cmd := gitCommand(ctx, dir, append([]string{"-c", "core.fsmonitor=false"}, args...)...)
	cmd.Stdout = &out
	err := cmd.Run()
	return out.data.Bytes(), err
}

// Count new lines while fingerprinting the changed files. Binary files use
// their mode, size, mtime and prefix. Never resolve a link outside the repo.
func panelFile(root *os.Root, path string, hash io.Writer, remaining *int64, counter *lineCounter) (lines, error) {
	info, err := root.Lstat(path)
	if os.IsNotExist(err) {
		io.WriteString(hash, "\x00missing")
		return lines{}, nil
	}
	if err != nil {
		return lines{}, err
	}
	fmt.Fprintf(hash, "\x00%d/%d/%d\x00", info.Mode(), info.Size(), info.ModTime().UnixNano())
	if info.Mode()&os.ModeSymlink != 0 {
		link, err := root.Readlink(path)
		io.WriteString(hash, link)
		return lines{}, err
	}
	if !info.Mode().IsRegular() {
		return lines{}, nil
	}
	f, err := root.Open(path)
	if err != nil {
		return lines{}, err
	}
	defer f.Close()
	r := &io.LimitedReader{R: f, N: *remaining + 1}
	n, err := counter.read(io.TeeReader(r, hash))
	if r.N == 0 {
		return lines{}, io.ErrShortBuffer
	}
	*remaining = r.N - 1
	return n, err
}

// PanelWorkspace is an explicit, read-only snapshot. Only aggregate values
// leave the host. The digest also covers equal-sized edits and staged content.
type PanelWorkspace struct {
	Head, Branch, Digest  string
	Files, Added, Removed int
}

func ReadPanelWorkspace(ctx context.Context, cwd string) (PanelWorkspace, error) {
	ctx, cancel := context.WithTimeout(ctx, workspaceWait)
	defer cancel()
	top, err := repoTop(ctx, cwd)
	if err != nil {
		return PanelWorkspace{}, err
	}
	// Porcelain v2 binds each path to its index object and mode. It also
	// exposes an unborn HEAD, for which diff HEAD would be an error.
	raw, err := panelGit(ctx, top, "status",
		"--porcelain=v2", "--branch", "--no-ahead-behind", "-z", "--no-renames", "-uall")
	if err != nil {
		return PanelWorkspace{}, err
	}
	root, err := os.OpenRoot(top)
	if err != nil {
		return PanelWorkspace{}, err
	}
	defer root.Close()
	var remaining int64 = 64 << 20
	var w PanelWorkspace
	var counter lineCounter
	h := sha256.New()
	h.Write(raw)
	for row := range strings.SplitSeq(string(raw), "\x00") {
		if err := ctx.Err(); err != nil {
			return PanelWorkspace{}, err
		}
		if row == "" {
			continue
		}
		var fields int
		switch row[0] {
		case '#':
			if head, ok := strings.CutPrefix(row, "# branch.oid "); ok && head != "(initial)" {
				w.Head = head
			}
			if branch, ok := strings.CutPrefix(row, "# branch.head "); ok {
				w.Branch = branch
			}
			continue
		case '?':
			fields = 2
		case '1':
			fields = 9
		case 'u':
			fields = 11
		default:
			return PanelWorkspace{}, errors.New("unknown Git status")
		}
		parts := strings.SplitN(row, " ", fields)
		if len(parts) != fields || !filepath.IsLocal(parts[fields-1]) {
			return PanelWorkspace{}, errors.New("invalid Git status")
		}
		if w.Files >= 8192 {
			return PanelWorkspace{}, io.ErrShortBuffer
		}
		n, err := panelFile(root, parts[fields-1], h, &remaining, &counter)
		if err != nil {
			return PanelWorkspace{}, err
		}
		w.Files++
		if w.Head == "" || row[0] == '?' {
			w.Added += n.added
		}
	}
	if w.Head != "" && w.Files > 0 {
		diff, err := panelGit(ctx, top, "diff", "--no-ext-diff",
			"--no-textconv", "--numstat", "--no-renames", "-z", w.Head, "--")
		if err != nil {
			return PanelWorkspace{}, err
		}
		for _, n := range parseNumstat(string(diff)) {
			w.Added += n.added
			w.Removed += n.removed
		}
	}
	w.Digest = fmt.Sprintf("%x", h.Sum(nil))
	return w, ctx.Err()
}
