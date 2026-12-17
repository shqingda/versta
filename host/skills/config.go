package skills

import (
	"crypto/rand"
	"errors"
	"io"
	"os"
	"path/filepath"
	"syscall"
)

// Pin each directory just as the instruction loader does. A project must
// never redirect edits through .versta or a nested directory symlink.
func configDir(base string, create bool, dirs ...string) (*os.Root, error) {
	root, err := os.OpenRoot(base)
	if err != nil {
		return nil, err
	}
	for _, name := range dirs {
		if !component(name) {
			root.Close()
			return nil, os.ErrInvalid
		}
		if create {
			if err := root.Mkdir(name, 0700); err != nil && !os.IsExist(err) {
				root.Close()
				return nil, err
			}
		}
		child, err := openChild(root, name)
		root.Close()
		if err != nil {
			return nil, err
		}
		root = child
	}
	return root, nil
}

func component(name string) bool {
	return filepath.IsLocal(name) && name != "." && filepath.Base(name) == name
}

func ReadMemory(base string) (string, error) {
	dir, err := configDir(base, false, ".versta")
	if err != nil {
		return "", err
	}
	defer dir.Close()
	f, err := dir.OpenFile("MEMORY.md", os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return "", err
	}
	defer f.Close()
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() {
		return "", os.ErrInvalid
	}
	b, err := io.ReadAll(f)
	return string(b), err
}

// WriteConfig replaces a regular file atomically without modifying hard links.
func WriteConfig(base, name string, data []byte, dirs ...string) error {
	return writeFile(base, name, data, append([]string{".versta"}, dirs...)...)
}

// WriteLocalFile replaces a file directly inside a supplied configuration directory.
func WriteLocalFile(base, name string, data []byte) error { return writeFile(base, name, data) }

func writeFile(base, name string, data []byte, dirs ...string) error {
	if !component(name) {
		return os.ErrInvalid
	}
	dir, err := configDir(base, true, dirs...)
	if err != nil {
		return err
	}
	defer dir.Close()
	if info, err := dir.Lstat(name); err == nil {
		if !info.Mode().IsRegular() {
			return errors.New("not a regular configuration file")
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	tmp := ".save-" + rand.Text()
	f, err := dir.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer dir.Remove(tmp)
	_, writeErr := f.Write(data)
	if err := errors.Join(writeErr, f.Close()); err != nil {
		return err
	}
	return dir.Rename(tmp, name)
}

func RemoveSkill(base, name string) error {
	if !component(name) {
		return os.ErrInvalid
	}
	dir, err := configDir(base, false, ".versta", "skills")
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.RemoveAll(name)
}
