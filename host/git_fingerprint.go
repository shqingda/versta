package host

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/shqingda/versta/proto"
)

// fileDigest hashes the bytes actually read for the preview. Keep only the
// display prefix in memory and hash symlink text without opening its target.
func fileDigest(dir, rel string, preview bool) (string, *string, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", nil, err
	}
	defer root.Close()
	info, err := root.Lstat(rel)
	if os.IsNotExist(err) {
		return "missing", nil, nil
	}
	if err != nil {
		return "", nil, err
	}
	h := sha256.New()
	fmt.Fprintf(h, "%o\x00", info.Mode())
	var text *string
	switch {
	case info.Mode()&os.ModeSymlink != 0:
		target, err := root.Readlink(rel)
		if err != nil {
			return "", nil, err
		}
		io.WriteString(h, target)
		text = &target
	case info.Mode().IsRegular():
		f, err := root.Open(rel)
		if err != nil {
			return "", nil, err
		}
		defer f.Close()
		if preview {
			b, err := io.ReadAll(io.LimitReader(io.TeeReader(f, h), maxDiffBytes+1))
			if err != nil {
				return "", nil, err
			}
			s := string(b)
			text = &s
		}
		if _, err := io.Copy(h, f); err != nil {
			return "", nil, err
		}
	default:
		return "", nil, fmt.Errorf("unsupported Git file: %s", rel)
	}
	return hex.EncodeToString(h.Sum(nil)), text, nil
}

// Bind a viewed file to its index entry too: discard replaces both copies.
func reviewedFile(ctx context.Context, dir, rel string, preview bool) (string, *string, error) {
	entry, err := gitCommand(ctx, dir, "--literal-pathspecs", "ls-files", "--stage", "-z", "--", rel).Output()
	if err != nil {
		return "", nil, err
	}
	digest, text, err := fileDigest(dir, rel, preview)
	if err != nil {
		return "", nil, err
	}
	sum := sha256.Sum256(append(entry, digest...))
	return hex.EncodeToString(sum[:]), text, nil
}

func checkReviewed(ctx context.Context, dir, rel, want string) error {
	if want == "" {
		return nil
	}
	got, _, err := reviewedFile(ctx, dir, rel, false)
	if err != nil {
		return err
	}
	if got != want {
		return proto.Errorf("conflict", "%s changed; review again", rel)
	}
	return nil
}

// repoSnapshot uses full object IDs and NUL-delimited names. Porcelain status
// alone cannot distinguish successive writes with the same status code.
func repoSnapshot(ctx context.Context, dir string) (CommitFingerprint, bool, error) {
	var fp CommitFingerprint
	top, err := repoTop(ctx, dir)
	if err != nil {
		return fp, false, err
	}
	head, err := gitExec(ctx, top, "rev-parse", "--verify", "HEAD")
	if err != nil {
		return fp, false, err
	}
	index, err := gitCommand(ctx, top, "ls-files", "--stage", "-z").Output()
	if err != nil {
		return fp, false, err
	}
	status, err := gitCommand(ctx, top, "status", "--porcelain=v1", "--no-renames", "-z", "-uall").Output()
	if err != nil {
		return fp, false, err
	}
	h := sha256.New()
	for rec := range bytes.SplitSeq(status, []byte{0}) {
		if len(rec) == 0 {
			continue
		}
		if len(rec) < 4 || !filepath.IsLocal(string(rec[3:])) {
			return fp, false, fmt.Errorf("invalid Git status record")
		}
		digest, _, err := fileDigest(top, string(rec[3:]), false)
		if err != nil {
			return fp, false, err
		}
		h.Write(rec)
		fmt.Fprintf(h, "\x00%s\x00", digest)
	}
	idx := sha256.Sum256(index)
	fp = CommitFingerprint{Head: head, IndexHash: hex.EncodeToString(idx[:]), StatusHash: hex.EncodeToString(h.Sum(nil))}
	return fp, len(status) > 0, nil
}
