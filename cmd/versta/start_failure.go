package main

import (
	"io"
	"log"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
	"github.com/shqingda/versta/daemon"
	"github.com/shqingda/versta/locales"
)

// desktopLog is where the window's process logs: opened from Finder, it has
// no terminal to show what went wrong.
func desktopLog(demo string) string { return filepath.Join(dataDir(demo), "desktop.log") }

// logToFile keeps the log in desktopLog as well.
func logToFile(demo string) {
	f, err := daemon.OpenRotatingLog(desktopLog(demo), 1<<20, 1)
	if err != nil {
		log.Printf("log: %v", err)
		return
	}
	// The file first: a closed stderr must not keep lines from it.
	log.SetOutput(io.MultiWriter(f, os.Stderr))
}

// askStartAgain says why the kernel did not open and returns when the user
// wants to try again; otherwise the app exits.
func askStartAgain(cause error) {
	log.Printf("start: %v", cause)
	r, err := mygo.Dialog.Message(mygo.MessageOptions{
		Type: mygo.MessageError, Message: locales.StartFailed(), Detail: cause.Error(),
		Buttons: []string{locales.Retry(), locales.QuitApp()}, CancelButton: 1,
	})
	if err != nil || r.Button != 0 {
		mygo.App.Exit(1)
	}
}
