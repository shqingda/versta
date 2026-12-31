// Command versta is the desktop app: the Ogma kernel adapter, the view model
// and the window in one process. The window's page (web/) renders the view
// that package view keeps, through the methods of view.Versta and the "view"
// event.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	"github.com/shqingda/versta/daemon"
	"github.com/shqingda/versta/host/store"
	offline "github.com/shqingda/versta/internal/demo"
	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/ogma"
	"github.com/shqingda/versta/view"
)

// Changed carries the view's patches to the page.
var Changed = mygo.NewEvent[view.Patch]("view")

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	cwd, _ := os.Getwd()
	if cwd == "/" {
		// Opened from Finder: no project until the user picks one.
		cwd = ""
	}
	demo := os.Getenv("VERSTA_DEMO")
	var opening string
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "-h", "--help", "-help":
			fmt.Println("Usage: versta [directory | --daemon | --daemon-status | --quit-daemon | --force-quit-daemon]")
			return
		case "--daemon":
			if err := runDaemon(demo); err != nil {
				log.Fatal(err)
			}
			return
		case "--daemon-status":
			if err := daemonStatus(demo); err != nil {
				log.Fatal(err)
			}
			return
		case "--quit-daemon":
			if err := quitDaemon(demo, false); err != nil {
				log.Fatal(err)
			}
			return
		case "--force-quit-daemon":
			if err := quitDaemon(demo, true); err != nil {
				log.Fatal(err)
			}
			return
		case menuBarArg:
			if err := runMenuBar(demo, os.Args[2:]); err != nil {
				log.Fatal(err)
			}
			return
		case openArg:
			if len(os.Args) > 2 {
				opening = os.Args[2]
			}
			os.Args = os.Args[:1] // a relaunch does not open it again
		default:
			cwd = resolveArgCwd(os.Args[1], cwd)
		}
	}
	preload()
	if demo != "" {
		log.Printf("demo data: %s", dataDir(demo))
		if _, err := os.Stat(filepath.Join(demo, "calc")); err == nil {
			cwd = filepath.Join(demo, "calc")
		}
	}

	// A run without the CLI (go run, scripts/demo.sh) loads the built page
	// from VERSTA_FRONTEND; mygo dev and mygo build give it their own.
	if dir := os.Getenv("VERSTA_FRONTEND"); dir != "" {
		mygo.SetFrontend(os.DirFS(dir))
	}
	var service *view.Versta
	var menuMu sync.Mutex
	var menuLanguage string
	var menuInstalled bool
	var painted atomic.Bool
	setMenuOnce := func(lang string) {
		menuMu.Lock()
		if !painted.Load() {
			// AppKit loads a lot with the first real menu. The page goes first.
			if lang != "" {
				menuLanguage = lang
			}
			menuMu.Unlock()
			return
		}
		if menuInstalled && (lang == "" || lang == menuLanguage) {
			menuMu.Unlock()
			return
		}
		if lang != "" {
			menuLanguage = lang
		}
		menuInstalled = true
		menuMu.Unlock()
		mygo.App.SetMenu(menu(service))
	}
	desk := newHost()
	desk.ogma = filepath.Join(dataDir(demo), "ogma")
	store := view.NewStore(cwd, desk, func(p view.Patch) {
		for _, op := range p.Ops {
			if app, ok := op.Value.(view.AppView); ok {
				setMenuOnce(app.Language)
			}
		}
		Changed.Broadcast(p)
	})
	if read := systemFonts; read != nil {
		store.UseFonts(read)
	}
	service = view.NewService(store)
	mygo.Bind(service)
	openFromNotifications(store)
	if opening != "" {
		go store.OpenNotice(opening)
	}
	// MenuItem and the command palette require the plugin even in dev.
	mygo.Use(updater.New(updater.Options{DisableAutomaticChecks: demo != ""}))
	updater.OnChange(func() { go store.RefreshSettings() })

	// connect runs on the main thread once the kernel is open.
	connect := func(w *mygo.Window, k openKernel) {
		srv, closeKernel, background, desktop, useDaemon := k.srv, k.close, k.background, k.desktop, k.daemon
		inBackgroundMode.Store(useDaemon)
		store.SetCurrentDaemonMode(useDaemon)
		dir := dataDir(demo)
		var terms *daemon.TerminalClient
		if useDaemon {
			// Terminal tabs run in the background, so closing the window
			// leaves their programs running and reopening shows them again.
			terms = &daemon.TerminalClient{SocketPath: daemonSocketPath(demo), CurrentVersion: background.version, ClientID: "desktop-" + strconv.Itoa(os.Getpid())}
			store.UseBackgroundShells(func(key, dir, shell string) (view.Shell, error) {
				sh, _, err := terms.Attach(key, dir, shell)
				if err != nil {
					return nil, err
				}
				return sh, nil
			})
		}
		store.InitTerminals(filepath.Join(dir, "terminal-tabs.json"))
		store.InitQuotaCache(filepath.Join(dir, "quota-cache.json"))
		store.SetProtocolLogDir(filepath.Join(dir, "protocol-logs"))
		store.SetOutgoingDir(dir)
		if terms != nil {
			// Idle shells of tabs this window no longer has (it crashed or
			// was killed before closing them) end now.
			go func() { _, _ = terms.Retain(store.TerminalKeys()) }()
		}
		mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
			if background != nil {
				background.quitting.Store(true)
			}
			store.CloseTerminals() // in background mode, keeps the shells
			store.ClosePages()
			if terms != nil {
				terms.Close()
			}
			closeKernel()
			if desktop != nil {
				desktop.Close()
			}
		})

		pane := newWebPane(nil, service.WebChanged, service.DownloadPath, service.PageMarked)
		if pane != nil {
			store.UseWebPane(pane)
		}
		desktopStore, daemonDemo = store, demo
		if background != nil {
			// With the window shown, its Reconnect button does this.
			store.OnLost(func() {
				if windowHidden.Load() {
					background.restore(store)
				}
			})
		}
		// The kernel handshake and initial snapshot complete while WKWebView
		// starts; Ogma itself spawns lazily on the first turn.
		go store.Serve(ctx, srv)
		// Which agents are installed is looked up in this process, also when
		// they run in the background one.
		go func() {
			_, extraBin, _ := ogmaCommand()
			findTools(extraBin, demo == "")
			_ = service.RefreshEngines()
		}()

		if pane != nil {
			pane.SetWindow(w)
		}
		// A folder dropped on the window before there is a project opens it.
		w.OnFileDrop(func(e *mygo.FileDropEvent) { service.DropFolder(e.Paths) })
		// The inspector's browser saves files where the settings say.
		w.Page().OnWillDownload(func(e *mygo.DownloadEvent) {
			e.Path = service.DownloadPath(e.SuggestedName)
		})
		installQuitBlocker(w, store, useDaemon)
		if useDaemon {
			setupDaemonTray(w, store, func(id string) {
				if id != "" {
					go store.OpenNotice(id)
				}
				showWindow()
			})
		}
	}

	// `mygo generate` runs main up to App.Run, so the kernel starts once the
	// app is ready.
	mygo.App.WhenReady(func() {
		logToFile(demo)
		// The kernel opens beside the window: neither needs the other yet.
		opened := make(chan openKernel, 1)
		go func() { opened <- startKernel(demo) }()
		w := mygo.NewWindow(mygo.WindowOptions{
			Title:           "Versta",
			URL:             "/",
			Width:           1240,
			Height:          800,
			MinWidth:        900,
			MinHeight:       600,
			StateKey:        "main",
			TitleBarStyle:   mygo.TitleBarHiddenInset,
			Hidden:          true,
			Transparent:     true,
			Vibrancy:        mygo.VibrancyGlass,
			BackgroundColor: "#00000000",

			TrafficLightPosition: trafficLights,
		})
		mainWindow.Store(w)
		fullFrameRate(w)
		showWhenPainted(w, w.Show, func() {
			painted.Store(true)
			setMenuOnce("")
		})
		handleClose(w)
		// Off the main thread, so that the window answers while the kernel
		// opens: updating a large database takes a while.
		go func() {
			k := <-opened
			for k.err != nil {
				askStartAgain(k.err)
				if k.desktop != nil {
					k.desktop.Close()
				}
				k = startKernel(demo)
			}
			mygo.App.WhenReady(func() { connect(w, k) })
		}()
	})
	mygo.App.SetMenu(mygo.NewMenu(nil)) // in place of the default one, until the page has painted
	if err := mygo.App.Run(); err != nil {
		log.Fatal(diagnosticError(err))
	}
}

// trafficLights centers the window's 14 pt controls on the line the page's
// toolbar buttons and titles sit on, 26 pt from the top (--size-toolbar / 2).
var trafficLights = &mygo.Point{X: 20, Y: 19}

func verstaDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".versta")
}

// openKernel is what the window talks to, in this process or the background.
type openKernel struct {
	srv        view.Kernel
	close      func()
	background *backgroundKernel
	desktop    *os.File // the lock of the one window, held until the process ends
	daemon     bool
	err        error
}

// startKernel decides in-process vs standalone daemon mode BEFORE opening
// SQLite. It runs off the main thread.
func startKernel(demo string) (k openKernel) {
	k.daemon = readDaemonModePref(demo).Enabled
	// Without the lock the app still works.
	desktop, err := lockDesktop(demo, "window", 3*time.Second)
	if err != nil {
		log.Printf("desktop lock: %s", diagnosticError(err))
	}
	k.desktop = desktop
	var running *daemon.SocketKernel
	if !k.daemon {
		if running, k.err = leftBackground(demo); k.err != nil {
			return k
		}
		k.daemon = running != nil
	}
	if !k.daemon {
		k.srv, k.close, k.err = startOgma(demo)
		return k
	}
	if running == nil {
		if running, k.err = ensureDaemonRunning(demo); k.err != nil {
			return k
		}
	}
	k.background = newBackgroundKernel(demo, running)
	k.srv = k.background
	k.close = func() {} // Desktop disconnect leaves background daemon running
	return k
}

func startOgma(demo string) (view.Kernel, func(), error) {
	dir := dataDir(demo)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, nil, err
	}
	dbPath := filepath.Join(dir, "versta.db")
	owner, err := store.LockRuntime(dbPath)
	if err != nil {
		return nil, nil, err
	}
	home := filepath.Join(dir, "ogma")
	var extraArgs []string
	if offlineDemo(demo) {
		if err := offline.Configure(home, os.Getenv("VERSTA_DEMO_FIXTURE")); err != nil {
			owner.Close()
			return nil, nil, err
		}
		extraArgs = []string{"--provider", "fixture", "--model", "m"}
	}
	st, err := store.Open(dbPath)
	if err != nil {
		owner.Close()
		return nil, nil, err
	}
	cmd, extraBin, catalog := ogmaCommand()
	if catalog != "" {
		// macOS checks a program the first time it runs, which takes a second
		// after each install or update. Have that done before the first message.
		go func() { _ = exec.Command(cmd[0], "--version").Run() }()
	}
	// Asking the shell takes a moment, which the window need not wait for.
	ready := make(chan struct{})
	go func() {
		defer close(ready)
		findTools(extraBin, demo == "")
	}()
	opts := ogma.Options{
		Store: st,
		// Not the default, a temporary folder: the system empties it.
		WorktreeDir: filepath.Join(dir, "worktrees"),
		Command:     cmd,
		Home:        home,
		ExtraArgs:   extraArgs,
		Ready:       ready,
		IdleTimeout: 5 * time.Minute,
		MCPFile:     filepath.Join(dir, "mcp.json"),
		OpenURL:     mygo.Shell.OpenExternal,
		// Kept only while the user has the protocol log on.
		ProtocolLogDir: filepath.Join(dir, "protocol-logs"),
	}
	if catalog != "" {
		opts.ProviderCatalog = catalog
	}
	if demo != "" {
		opts.UserDir = dir
		opts.Cwd = demo
	} else {
		opts.MCPTokens = &fileTokens{path: filepath.Join(home, "mcp-credentials.json")}
	}
	if offlineDemo(demo) {
		opts.OfflineDemo = true
		// Inherit tools, not credentials, login hooks or provider variables.
		opts.Env = []string{
			"HOME=" + dir, "PATH=" + joinPath(os.Getenv("PATH"), extraBin),
			"TMPDIR=" + os.TempDir(), "LANG=en_US.UTF-8", "OGMA_OFFLINE=1",
		}
		opts.MCPFile, opts.OpenURL = "", nil
	}
	srv := ogma.New(opts)
	return srv, func() {
		_ = srv.Close()
		_ = st.Close()
		_ = owner.Close()
	}, nil
}

func resolveArgCwd(arg, fallback string) string {
	if arg == "" || strings.HasPrefix(arg, "-") {
		return fallback
	}
	abs, err := filepath.Abs(arg)
	if err != nil {
		return fallback
	}
	st, err := os.Stat(abs)
	if err != nil || !st.IsDir() {
		return fallback
	}
	return abs
}

func findJSRuntime(name string, extra []string) string {
	if p, err := exec.LookPath(name); err == nil {
		return p
	}
	for _, p := range extra {
		if p != "" {
			if st, err := os.Stat(p); err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
				return p
			}
		}
	}
	return ""
}

func jsRuntimeFor(script string) []string {
	home, _ := os.UserHomeDir()
	bunPaths := []string{
		filepath.Join(home, ".bun", "bin", "bun"),
		"/opt/homebrew/bin/bun",
		"/usr/local/bin/bun",
	}
	if bun := findJSRuntime("bun", bunPaths); bun != "" {
		return []string{bun, "--smol", script}
	}
	nodePaths := []string{
		"/opt/homebrew/bin/node",
		"/usr/local/bin/node",
	}
	if node := findJSRuntime("node", nodePaths); node != "" {
		return []string{node, "--max-semi-space-size=1", script}
	}
	return nil
}

func ogmaCommand() (cmd []string, extraBin string, catalog string) {
	if raw := strings.TrimSpace(os.Getenv("VERSTA_OGMA_CMD")); raw != "" {
		return strings.Fields(raw), "", ""
	}
	if exe, err := os.Executable(); err == nil {
		resOgma := filepath.Join(filepath.Dir(exe), "..", "Resources", "ogma")
		binDir := filepath.Join(resOgma, "bin")
		if _, err := os.Stat(binDir); err != nil {
			binDir = ""
		}
		cat := filepath.Join(resOgma, "providers.json")
		if _, err := os.Stat(cat); err != nil {
			cat = ""
		}
		bundled := filepath.Join(resOgma, "ogma")
		if _, err := os.Stat(bundled); err == nil {
			return []string{bundled}, binDir, cat
		}
	}
	script := os.Getenv("VERSTA_E2E_OGMA")
	if script == "" {
		if home, err := os.UserHomeDir(); err == nil {
			script = filepath.Join(home, "Projects", "ogma", "dist", "ogma.mjs")
		}
	}
	if rt := jsRuntimeFor(script); len(rt) > 0 {
		return rt, "", ""
	}
	return []string{"node", "--max-semi-space-size=1", script}, "", ""
}

func (host) ChooseFolder(ctx context.Context) (string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:    mygo.CallerWindow(ctx),
		Directory: true,
	})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return paths[0], nil
}

func (host) ChooseFiles(ctx context.Context) ([]string, error) {
	return mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: mygo.CallerWindow(ctx), Multiple: true})
}

// menu is the default menu bar with "Check for Updates…" after About
// and Settings… (⌘,).
func menu(v *view.Versta) *mygo.Menu {
	return mygo.NewMenu([]*mygo.MenuItem{
		{Label: "Versta", Submenu: []*mygo.MenuItem{
			{Role: mygo.RoleAbout},
			updater.MenuItem(),
			mygo.Separator(),
			{Label: locales.OpenSettings(), Accelerator: "CmdOrCtrl+,", Click: func(*mygo.MenuItem, *mygo.Window) { go v.OpenSettings() }},
			mygo.Separator(),
			{Role: mygo.RoleServices},
			mygo.Separator(),
			{Role: mygo.RoleHide},
			{Role: mygo.RoleHideOthers},
			{Role: mygo.RoleUnhide},
			mygo.Separator(),
			quitItem(),
		}},
		{Role: mygo.RoleEditMenu},
		sessionMenu(), displayMenu(),
		{Role: mygo.RoleWindowMenu},
		helpMenu(),
	})
}

func (host) BackupPath(ctx context.Context, save bool) (string, error) {
	if save {
		return mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: mygo.CallerWindow(ctx), DefaultPath: "Versta.json", Title: locales.BackupSession()})
	}
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: mygo.CallerWindow(ctx), Title: locales.RestoreSession()})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return paths[0], nil
}
