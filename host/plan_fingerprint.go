package host

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

var (
	maxFingerprintFiles       = 10_000
	maxFingerprintBytes int64 = 256 << 20 // 256 MiB
)

// WorkspaceFingerprint computes a deterministic content fingerprint of dir for
// strict plan verification, independent review, and acceptance binding.
//
// For Git repositories with a valid HEAD, it hashes HEAD + staged index +
// working tree status (including full file contents of modified/untracked
// non-ignored files) via repoSnapshot. For non-Git directories or repositories
// with an unborn HEAD, it falls back to a bounded deterministic filesystem walk.
// Any read error, unsupported file type, or safety-cap overrun fails closed.
func WorkspaceFingerprint(ctx context.Context, dir string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if dir == "" || !filepath.IsAbs(dir) {
		return "", fmt.Errorf("workspace path must be absolute: %q", dir)
	}
	info, err := os.Stat(dir)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("workspace path is not a directory: %q", dir)
	}

	if top, topErr := repoTop(ctx, dir); topErr == nil {
		if _, headErr := gitExec(ctx, top, "rev-parse", "--verify", "HEAD"); headErr == nil {
			fp, _, err := repoSnapshot(ctx, dir)
			if err != nil {
				return "", err
			}
			sum := sha256.Sum256([]byte(fp.Head + "\x00" + fp.IndexHash + "\x00" + fp.StatusHash))
			return "git:" + hex.EncodeToString(sum[:]), nil
		}
		if err := ctx.Err(); err != nil {
			return "", err
		}
	} else if err := ctx.Err(); err != nil {
		return "", err
	}

	return fsWorkspaceFingerprint(ctx, dir)
}

func fsWorkspaceFingerprint(ctx context.Context, dir string) (string, error) {
	rootPath := dir
	if resolved, err := filepath.EvalSymlinks(dir); err == nil {
		rootPath = resolved
	}
	h := sha256.New()
	var files int
	var hashedBytes int64
	buf := make([]byte, 32<<10)

	err := filepath.WalkDir(rootPath, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if path == rootPath {
			return nil
		}
		name := d.Name()
		if d.IsDir() && (name == ".git" || name == "node_modules") {
			return filepath.SkipDir
		}
		rel, err := filepath.Rel(rootPath, path)
		if err != nil {
			return err
		}
		slashRel := filepath.ToSlash(rel)
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		mode := info.Mode()
		switch {
		case mode.IsDir():
			fmt.Fprintf(h, "d\x00%s\x00%o\x00", slashRel, mode.Perm())
			return nil
		case mode&os.ModeSymlink != 0:
			files++
			if files > maxFingerprintFiles {
				return fmt.Errorf("workspace exceeds max fingerprint file limit (%d)", maxFingerprintFiles)
			}
			target, err := os.Readlink(path)
			if err != nil {
				return err
			}
			hashedBytes += int64(len(target))
			if hashedBytes > maxFingerprintBytes {
				return fmt.Errorf("workspace exceeds max fingerprint byte limit (%d)", maxFingerprintBytes)
			}
			fmt.Fprintf(h, "l\x00%s\x00%o\x00%d\x00%s\x00", slashRel, mode, len(target), target)
			return nil
		case mode.IsRegular():
			files++
			if files > maxFingerprintFiles {
				return fmt.Errorf("workspace exceeds max fingerprint file limit (%d)", maxFingerprintFiles)
			}
			f, err := os.Open(path)
			if err != nil {
				return err
			}
			defer f.Close()
			fileHash := sha256.New()
			var fileBytes int64
			for {
				if err := ctx.Err(); err != nil {
					return err
				}
				n, rerr := f.Read(buf)
				if n > 0 {
					fileBytes += int64(n)
					hashedBytes += int64(n)
					if hashedBytes > maxFingerprintBytes {
						return fmt.Errorf("workspace exceeds max fingerprint byte limit (%d)", maxFingerprintBytes)
					}
					_, _ = fileHash.Write(buf[:n])
				}
				if errors.Is(rerr, io.EOF) {
					break
				}
				if rerr != nil {
					return rerr
				}
			}
			fmt.Fprintf(h, "f\x00%s\x00%o\x00%d\x00%s\x00", slashRel, mode.Perm(), fileBytes, hex.EncodeToString(fileHash.Sum(nil)))
			return nil
		default:
			return fmt.Errorf("unsupported file type in workspace: %s (%s)", slashRel, mode.Type())
		}
	})
	if err != nil {
		return "", err
	}
	return "fs:" + hex.EncodeToString(h.Sum(nil)), nil
}
