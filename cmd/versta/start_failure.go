package main

import (
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"syscall"

	"github.com/egoist/mygo"
	"github.com/shqingda/versta/daemon"
	"github.com/shqingda/versta/locales"
)

// Background and desktop logs may be shared for troubleshooting. Preserve
// system error codes, not arbitrary paths, notification text or server replies.
// The startup dialog still shows the full error locally.
func diagnosticError(err error) string {
	var errno syscall.Errno
	var coded interface{ Code() int }
	switch {
	case errors.As(err, &errno):
		return fmt.Sprintf("%T (errno %d: %s)", err, errno, errno.Error())
	case errors.As(err, &coded):
		return fmt.Sprintf("%T (code %d)", coded, coded.Code())
	default:
		return fmt.Sprintf("%T", err)
	}
}

// desktopLog is where the window's process logs: opened from Finder, it has
// no terminal to show what went wrong.
func desktopLog(demo string) string { return filepath.Join(dataDir(demo), "desktop.log") }

// logToFile keeps the log in desktopLog as well.
func logToFile(demo string) {
	f, err := daemon.OpenRotatingLog(desktopLog(demo), 1<<20, 1)
	if err != nil {
		log.Printf("log: %s", diagnosticError(err))
		return
	}
	// The file first: a closed stderr must not keep lines from it.
	log.SetOutput(io.MultiWriter(f, os.Stderr))
}

// askStartAgain says why the kernel did not open and returns when the user
// wants to try again; otherwise the app exits.
func askStartAgain(cause error) {
	log.Printf("start: %s", diagnosticError(cause))
	r, err := mygo.Dialog.Message(mygo.MessageOptions{
		Type: mygo.MessageError, Message: locales.StartFailed(), Detail: cause.Error(),
		Buttons: []string{locales.Retry(), locales.QuitApp()}, CancelButton: 1,
	})
	if err != nil || r.Button != 0 {
		mygo.App.Exit(1)
	}
}
