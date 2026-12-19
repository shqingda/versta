package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/egoist/mygo"
	"github.com/shqingda/versta/daemon"
	"github.com/shqingda/versta/view"
)

// The arguments a relaunch passes from the app to its menu bar item and back.
const (
	menuBarArg = "--menubar" // then the sessions running
	openArg    = "--open"    // then what to open, if anything
)

// leaveToMenuBar quits the app and starts it again as its menu bar item.
func leaveToMenuBar() {
	e, _ := desktopStore.ExitStateWithin(time.Second)
	mygo.App.Relaunch(append([]string{menuBarArg}, e.RunningIDs...)...)
}

// runMenuBar is the app without its window and page: the menu bar item,
// which notifies and keeps the machine awake while the background works.
// Opening the app, or a notification, starts the whole app in its place.
// running are the sessions that ran when the app quit.
func runMenuBar(demo string, running []string) error {
	open := func(id string) { mygo.App.Relaunch(openArg, id) }
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	mygo.App.OnActivate(func(bool) { open("") })
	mygo.App.OnNotificationClick(func(id string) {
		if id, ok := strings.CutPrefix(id, notePrefix); ok {
			open(id)
		}
	})
	mygo.App.WhenReady(func() {
		// Being launched brought it to the front, where it has nothing.
		mygo.App.Hide()
		lock, err := lockDesktop(demo, menuBarArg, 5*time.Second)
		if err != nil {
			log.Printf("menu bar item: %v", err)
			mygo.App.Quit()
			return
		}
		kernel, err := ensureDaemonRunning(demo)
		if err != nil {
			log.Printf("menu bar item: %v", err)
			mygo.App.Quit()
			return
		}
		store := view.NewStore("", newHost(), func(view.Patch) {})
		store.SetCurrentDaemonMode(true)
		store.Watch(running)
		desktopStore, daemonDemo = store, demo
		if setupDaemonTray(nil, store, open) == nil {
			mygo.App.Quit()
			return
		}
		watched := &watchedKernel{SocketKernel: kernel, demo: demo}
		mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
			watched.quitting.Store(true)
			lock.Close()
		})
		go store.Serve(context.Background(), watched)
	})
	return mygo.App.Run()
}

// watchedKernel ends the menu bar item with the background, or starts it
// afresh when only the connection was lost.
type watchedKernel struct {
	*daemon.SocketKernel
	demo     string
	quitting atomic.Bool
}

func (k *watchedKernel) Serve(ctx context.Context, r io.Reader, w io.Writer) error {
	err := k.SocketKernel.Serve(ctx, r, w)
	if k.quitting.Load() {
		return err
	}
	probe, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if _, serr := daemon.RequestStatus(probe, k.SocketPath, k.Version); serr == nil {
		log.Printf("menu bar item lost the background: %v", err)
		mygo.App.Relaunch(menuBarArg)
	} else {
		mygo.App.Quit()
	}
	return err
}

var errDesktopRunning = errors.New("Versta is already open")

// lockDesktop makes this process the one that notifies for demo's data: the
// app in background mode, or its menu bar item, as role says. The app ends a
// menu bar item it finds; otherwise whoever holds the lock may be quitting,
// and has wait to do so.
func lockDesktop(demo, role string, wait time.Duration) (*os.File, error) {
	if err := os.MkdirAll(dataDir(demo), 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(dataDir(demo), "desktop.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	told := false
	for end := time.Now().Add(wait); ; time.Sleep(20 * time.Millisecond) {
		err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			break
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) && !errors.Is(err, syscall.EINTR) {
			f.Close()
			return nil, err
		}
		if time.Now().After(end) {
			f.Close()
			return nil, errDesktopRunning
		}
		if role != menuBarArg && !told {
			b := make([]byte, 64)
			n, _ := f.ReadAt(b, 0)
			var pid int
			var holder string
			if _, err := fmt.Sscan(string(b[:n]), &pid, &holder); err == nil && holder == menuBarArg && pid > 1 {
				told = true
				_ = syscall.Kill(pid, syscall.SIGTERM)
			}
		}
	}
	if err := f.Truncate(0); err == nil {
		_, _ = f.WriteAt(fmt.Appendf(nil, "%d %s\n", os.Getpid(), role), 0)
	}
	return f, nil
}

// leftBackground looks for a background still running when the app is set to
// do without one, which would hold its data: idle, it is stopped; at work, it
// is used until the next start.
func leftBackground(demo string) (*daemon.SocketKernel, error) {
	ctx, cancel := context.WithTimeout(context.Background(), daemon.DefaultShutdownTimeout+2*time.Second)
	defer cancel()
	sock, version := daemonSocketPath(demo), runningVersion(ctx, demo)
	if _, err := daemon.RequestStatus(ctx, sock, version); err != nil {
		return nil, nil
	}
	keep, err := takeOver(ctx, sock, version)
	if err != nil || keep == "" {
		return nil, err
	}
	return &daemon.SocketKernel{SocketPath: sock, Version: keep}, nil
}
