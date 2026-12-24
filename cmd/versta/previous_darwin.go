package main

import (
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"

	"github.com/egoist/mygo"
	"golang.org/x/sys/unix"
)

// An update keeps the version it replaced beside the app, and deletes it
// once the new one has shown its window (MyGo's updater_rollback.go). It is
// copied here before that, so that a user whom the new version does not
// suit can go back. Going back swaps the two, so that the way forward again
// stays open.

// previousApp is where the other version of the app is kept. Without .app
// at the end, Launch Services does not take it for an app installed.
func previousApp(dir string) string { return filepath.Join(dir, "previous", "Versta") }

func init() {
	keepPreviousApp = func() {
		if err := keepPrevious(appBundle(), verstaDir()); err != nil {
			log.Printf("not keeping the version before the update: %v", err)
		}
	}
}

// appBundle is the bundle this process runs from, "" outside of one.
func appBundle() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	if b := filepath.Dir(filepath.Dir(filepath.Dir(exe))); strings.HasSuffix(b, ".app") {
		return b
	}
	return ""
}

// keepPrevious keeps the version that an update has just replaced at bundle.
// The copy shares its blocks with the original, so it takes no time or room.
func keepPrevious(bundle, dir string) error {
	from := filepath.Join(filepath.Dir(bundle), "."+filepath.Base(bundle)+".previous", filepath.Base(bundle))
	if bundle == "" || bundleVersion(from) == "" {
		return nil
	}
	kept := previousApp(dir)
	if bundleVersion(kept) == bundleVersion(from) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(kept), 0o700); err != nil {
		return err
	}
	next := kept + ".new"
	if err := os.RemoveAll(next); err != nil {
		return err
	}
	if err := unix.Clonefile(from, next, 0); err != nil {
		return fmt.Errorf("copying: %w", err)
	}
	if err := os.RemoveAll(kept); err != nil {
		return err
	}
	return os.Rename(next, kept)
}

var versionInPlist = regexp.MustCompile(`<key>CFBundleShortVersionString</key>\s*<string>([0-9A-Za-z.+-]+)</string>`)

// bundleVersion is the version of the app in the bundle, "" when there is
// none to read.
func bundleVersion(bundle string) string {
	b, err := os.ReadFile(filepath.Join(bundle, "Contents", "Info.plist"))
	if err != nil {
		return ""
	}
	if m := versionInPlist.FindSubmatch(b); m != nil {
		return string(m[1])
	}
	return ""
}

// PreviousVersion is the version GoBack would start, "" when none is kept.
func (host) PreviousVersion() string {
	bundle := appBundle()
	if bundle == "" {
		return ""
	}
	if v := bundleVersion(previousApp(verstaDir())); v != bundleVersion(bundle) {
		return v
	}
	return ""
}

// swapAfterExit waits for the app to exit, then swaps the bundles at target
// and kept, putting things back when that fails, and opens the app.
// Replacing the bundle of an app that runs confuses the Dock.
const swapAfterExit = `pid=$1 target=$2 kept=$3
trap '' HUP
while kill -0 "$pid" 2>/dev/null; do sleep 0.05; done
old="$kept.old"
rm -rf "$old"
if mv "$target" "$old"; then
	if mv "$kept" "$target"; then
		mv "$old" "$kept"
	else
		rm -rf "$target"
		mv "$old" "$target"
	fi
fi
if [ -n "$4" ]; then exec "$4" "$target"; fi
`

// swapHelper starts the helper that swaps the versions once pid has exited.
func swapHelper(pid int, bundle, kept, open string) (*exec.Cmd, error) {
	if out, err := exec.Command("/usr/bin/codesign", "--verify", "--deep", "--strict", kept).CombinedOutput(); err != nil {
		return nil, fmt.Errorf("the version kept is damaged: %s", strings.TrimSpace(string(out)))
	}
	cmd := exec.Command("/bin/sh", "-c", swapAfterExit, "versta-swap", strconv.Itoa(pid), bundle, kept, open)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return cmd, cmd.Start()
}

// GoBack restarts Versta as the version it was before its last update.
func (h host) GoBack() error {
	bundle, kept := appBundle(), previousApp(verstaDir())
	if h.PreviousVersion() == "" {
		return errors.New("no other version is kept")
	}
	cmd, err := swapHelper(os.Getpid(), bundle, kept, "/usr/bin/open")
	if err != nil {
		return err
	}
	_ = cmd.Process.Release()
	// The updater then offers only what is newer than the version left.
	if dir, err := mygo.App.Path(mygo.PathUserData); err == nil {
		if err := os.WriteFile(filepath.Join(dir, "mygo-rolled-back"), []byte(mygo.App.Version()+"\ntold\n"), 0o644); err != nil {
			log.Printf("going back: %v", err)
		}
	}
	mygo.App.Quit()
	return nil
}
