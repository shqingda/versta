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
	setMenuOnce := func(lang string) {
		menuMu.Lock()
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
	store := view.NewStore(cwd, newHost(), func(p view.Patch) {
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

	// `mygo generate` runs main up to App.Run, so the kernel starts once the
	// app is ready. Decide in-process vs standalone daemon mode BEFORE opening SQLite.
	mygo.App.WhenReady(func() {
		var (
			srv         view.Kernel
			closeKernel func()
			err         error
			background  *backgroundKernel
		)
		useDaemon := readDaemonModePref(demo).Enabled
		// Held until the process ends. Without it the app still works.
		desktop, lerr := lockDesktop(demo, "window", 3*time.Second)
		if lerr != nil {
			log.Printf("desktop lock: %v", lerr)
		}
		var running *daemon.SocketKernel
		if !useDaemon {
			running, err = leftBackground(demo)
			useDaemon = running != nil
		}
		inBackgroundMode.Store(useDaemon)
		store.SetCurrentDaemonMode(useDaemon)
		if err != nil {
			log.Fatal(err)
		}
		if useDaemon {
			if running == nil {
				running, err = ensureDaemonRunning(demo)
			}
			if err == nil {
				background = newBackgroundKernel(demo, running)
				srv = background
			}
			closeKernel = func() {} // Desktop disconnect leaves background daemon running
		} else {
			srv, closeKernel, err = startOgma(demo)
		}
		if err != nil {
			log.Fatal(err)
		}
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
			if terms != nil {
				terms.Close()
			}
			closeKernel()
			if desktop != nil {
				desktop.Close()
			}
		})

		pane := newWebPane(nil, service.WebChanged, service.DownloadPath)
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
		// Start serving before creating the window so the kernel handshake and
		// initial snapshot complete in parallel with WKWebView startup; Ogma
		// itself spawns lazily on the first turn.
		go store.Serve(ctx, srv)

		w := mygo.NewWindow(mygo.WindowOptions{
			Title:           "Versta",
			URL:             "/",
			Width:           1240,
			Height:          800,
			MinWidth:        900,
			MinHeight:       600,
			StateKey:        "main",
			TitleBarStyle:   mygo.TitleBarHiddenInset,
			Transparent:     true,
			Vibrancy:        mygo.VibrancyGlass,
			BackgroundColor: "#00000000",

			TrafficLightPosition: trafficLights,
		})
		mainWindow.Store(w)
		systemGlass(w)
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
		setMenuOnce("")
		handleClose(w, useDaemon)
		if useDaemon {
			setupDaemonTray(w, store, func(id string) {
				if id != "" {
					go store.OpenNotice(id)
				}
				showWindow()
			})
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

// trafficLights centers the window's 14 pt controls on the line the page's
// toolbar buttons and titles sit on, 30 pt from the top (--size-toolbar / 2).
var trafficLights = &mygo.Point{X: 23, Y: 23}

func verstaDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".versta")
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
	// Asking the shell takes a moment, which the window need not wait for.
	ready := make(chan struct{})
	go func() {
		defer close(ready)
		setPath(extraBin, demo == "")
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
		opts.MCPTokens = keychainTokens{}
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
		// Prefer minified code-split ogma.mjs: reuse system bun when already
		// verified by macOS for instant cold start, otherwise fall back to the
		// bundled bin/bun so plain Macs work with zero external dependencies.
		bundledJS := filepath.Join(resOgma, "ogma.mjs")
		if _, err := os.Stat(bundledJS); err == nil {
			home, _ := os.UserHomeDir()
			if sysBun := findJSRuntime("bun", []string{
				filepath.Join(home, ".bun", "bin", "bun"),
				"/opt/homebrew/bin/bun",
				"/usr/local/bin/bun",
			}); sysBun != "" {
				return []string{sysBun, "--smol", bundledJS}, binDir, cat
			}
			bundledBun := filepath.Join(resOgma, "bin", "bun")
			if st, err := os.Stat(bundledBun); err == nil && !st.IsDir() {
				return []string{bundledBun, "--smol", bundledJS}, binDir, cat
			}
			if rt := jsRuntimeFor(bundledJS); len(rt) > 0 {
				return rt, binDir, cat
			}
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
