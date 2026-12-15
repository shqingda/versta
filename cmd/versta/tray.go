package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"github.com/egoist/mygo"
	"github.com/shqingda/versta/view"
)

// RestartApp spawns a fresh instance of Versta and cleanly quits the current
// window so a toggled BackgroundDaemon mode takes effect immediately.
func (host) RestartApp() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, os.Args[1:]...)
	cmd.Env = os.Environ()
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	_ = cmd.Process.Release()
	go func() {
		time.Sleep(150 * time.Millisecond)
		mygo.App.Quit()
	}()
	return nil
}

// QuitDaemon cleanly stops the standalone background daemon (synchronously
// waiting for lock release and process exit) and quits the desktop app.
func (host) QuitDaemon() error {
	demo := os.Getenv("VERSTA_DEMO")
	if err := quitDaemon(demo, false); err != nil {
		return err
	}
	go func() {
		time.Sleep(100 * time.Millisecond)
		mygo.App.Quit()
	}()
	return nil
}

// setupDaemonTray creates the Option A macOS menu bar item when running in
// standalone background daemon mode, providing live status, approval jump,
// stop-all, open window, and complete daemon shutdown.
func setupDaemonTray(w *mygo.Window, store *view.Store, service *view.Versta, demo string) *mygo.Tray {
	tray, err := mygo.NewTray(mygo.TrayOptions{
		ID:      "versta-daemon",
		Title:   "Versta",
		ToolTip: "Versta Background Daemon",
	})
	if err != nil {
		return nil
	}

	rebuild := func() {
		blockers, approvalID := store.ExitBlockers()
		statusText := "后台运行中 · 空闲"
		if len(blockers) > 0 {
			statusText = "后台运行中 · " + strings.Join(blockers, " / ")
			tray.SetTitle(fmt.Sprintf("Versta · %d", len(blockers)))
		} else {
			tray.SetTitle("Versta")
		}
		items := []*mygo.MenuItem{
			{Label: statusText, Disabled: true},
			mygo.Separator(),
		}
		if approvalID != "" {
			items = append(items, &mygo.MenuItem{
				Label: "前往待审批会话…",
				Click: func(*mygo.MenuItem, *mygo.Window) {
					go func() {
						_ = service.OpenSession(approvalID)
						w.Show()
						w.Focus()
					}()
				},
			})
		}
		items = append(items,
			&mygo.MenuItem{
				Label: "打开 Versta 窗口",
				Click: func(*mygo.MenuItem, *mygo.Window) {
					w.Show()
					w.Focus()
				},
			},
			mygo.Separator(),
			&mygo.MenuItem{
				Label: "彻底退出后台与全部子进程",
				Click: func(*mygo.MenuItem, *mygo.Window) {
					go func() {
						if err := quitDaemon(demo, false); err != nil {
							_, _ = mygo.Dialog.Message(mygo.MessageOptions{
								Parent:  w,
								Title:   "彻底退出后台失败",
								Message: "后台停止超时或仍有残留进程",
								Detail:  err.Error(),
							})
							return
						}
						mygo.App.Quit()
					}()
				},
			},
		)
		tray.SetMenu(mygo.NewMenu(items))
	}

	rebuild()
	go func() {
		t := time.NewTicker(3 * time.Second)
		defer t.Stop()
		for range t.C {
			rebuild()
		}
	}()
	return tray
}

// installQuitBlocker intercepts ⌘Q when active work (running tasks, pending
// approvals, alive terminals, or enabled automations) would be interrupted in
// in-process mode, showing the exact blocker reasons before quitting.
func installQuitBlocker(w *mygo.Window, store *view.Store, useDaemon bool) {
	mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
		if e.SessionEnding || useDaemon {
			return
		}
		blockers, _ := store.ExitBlockers()
		if len(blockers) == 0 {
			return
		}
		res, err := mygo.Dialog.Message(mygo.MessageOptions{
			Parent:  w,
			Title:   "仍有活动项正在运行",
			Message: "当前存在以下未结束项，退出将中断它们：" + strings.Join(blockers, "、"),
			Detail:  "如需关闭窗口后继续运行，可在「设置 → 通用」中开启独立本机后台。",
			Buttons: []string{"取消", "仍然退出"},
		})
		if err != nil || res.Button == 0 {
			e.PreventDefault()
		}
	})
}
