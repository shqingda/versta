// Command versta is the desktop app: the kernel, the view model and the
// window in one process. The window's page (web/) renders the view that
// package view keeps, through the methods of view.Versta and the "view"
// event.
package main

import (
	"context"
	"encoding/json"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/kernel/boot"
	"github.com/shqingda/versta/llm/auth"
	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/ogma"
	"github.com/shqingda/versta/proto"
	"github.com/shqingda/versta/view"
)

// Changed carries the view's patches to the page: the one event of the app.
var Changed = mygo.NewEvent[view.Patch]("view")

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	cwd, _ := os.Getwd()
	if cwd == "/" {
		// Opened from Finder: no project until the user picks one.
		cwd = ""
	}
	if len(os.Args) > 1 {
		cwd, _ = filepath.Abs(os.Args[1])
	}
	demo := os.Getenv("VERSTA_DEMO")
	if demo != "" {
		if _, err := os.Stat(filepath.Join(demo, "calc")); err == nil {
			cwd = filepath.Join(demo, "calc")
		}
	}

	// A run without the CLI (go run, scripts/demo.sh) loads the built page
	// from VERSTA_FRONTEND; mygo dev and mygo build give it their own.
	if dir := os.Getenv("VERSTA_FRONTEND"); dir != "" {
		mygo.SetFrontend(os.DirFS(dir))
	}
	store := view.NewStore(cwd, newHost(), func(p view.Patch) { Changed.Broadcast(p) })
	service := view.NewService(store)
	mygo.Bind(service)
	openFromNotifications(service)
	mygo.Use(updater.Plugin) // checks a day apart; builds without updates never do

	// `mygo generate` runs main up to App.Run, so the kernel starts once the
	// app is ready.
	mygo.App.WhenReady(func() {
		srv, closeKernel, err := startBackend(ctx, demo)
		if err != nil {
			log.Fatal(err)
		}
		mygo.App.OnWillQuit(func(*mygo.QuitEvent) { closeKernel() })

		mygo.App.SetMenu(menu(service))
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
		systemGlass(w)
		// A folder dropped on the window before there is a project opens it.
		w.OnFileDrop(func(e *mygo.FileDropEvent) { service.DropFolder(e.Paths) })
		// The inspector's browser saves files where the settings say.
		w.Page().OnWillDownload(func(e *mygo.DownloadEvent) {
			e.Path = service.DownloadPath(e.SuggestedName)
		})
		// Start serving after the window is created so Ogma startup never
		// blocks the first screen.
		go store.Serve(ctx, srv)
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

// trafficLights centers the window's 14 pt controls on the line the page's
// toolbar buttons and titles sit on, 30 pt from the top (--size-toolbar / 2).
var trafficLights = &mygo.Point{X: 23, Y: 23}

// startBackend chooses between Ogma (default) and the built-in Go kernel
// fallback (VERSTA_KERNEL=go or settings.kernel="go", or VERSTA_DEMO).
func startBackend(ctx context.Context, demo string) (view.Kernel, func(), error) {
	if useOgma(demo) {
		return startOgma(demo)
	}
	k, err := startKernel(ctx, demo)
	if err != nil {
		return nil, nil, err
	}
	return k.Server, func() { k.Close() }, nil
}

func useOgma(demo string) bool {
	if v := strings.TrimSpace(os.Getenv("VERSTA_KERNEL")); v != "" {
		return strings.EqualFold(v, "ogma")
	}
	if demo != "" {
		return false
	}
	db := boot.DBPath()
	if _, err := os.Stat(db); err != nil {
		return true
	}
	st, err := store.Open(db)
	if err != nil {
		return true
	}
	defer st.Close()
	b, err := st.Setting(context.Background(), "defaults")
	if err != nil || len(b) == 0 {
		return true
	}
	var set proto.Settings
	if json.Unmarshal(b, &set) != nil {
		return true
	}
	return !strings.EqualFold(set.Kernel, "go")
}

func startOgma(demo string) (view.Kernel, func(), error) {
	dir := auth.Dir
	if demo != "" {
		tmp, err := os.MkdirTemp("", "versta-ogma-demo-")
		if err != nil {
			return nil, nil, err
		}
		mygo.App.OnWillQuit(func(*mygo.QuitEvent) { os.RemoveAll(tmp) })
		dir = tmp
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, nil, err
	}
	st, err := store.Open(filepath.Join(dir, "versta.db"))
	if err != nil {
		return nil, nil, err
	}
	cmd, extraBin := ogmaCommand()
	var env []string
	if extraBin != "" {
		env = appendPathEnv(os.Environ(), extraBin)
	}
	srv := ogma.New(ogma.Options{
		Store:       st,
		Command:     cmd,
		Home:        filepath.Join(dir, "ogma"),
		Env:         env,
		IdleTimeout: 5 * time.Minute,
	})
	return srv, func() {
		_ = srv.Close()
		_ = st.Close()
	}, nil
}

func ogmaCommand() (cmd []string, extraBin string) {
	if raw := strings.TrimSpace(os.Getenv("VERSTA_OGMA_CMD")); raw != "" {
		return strings.Fields(raw), ""
	}
	if exe, err := os.Executable(); err == nil {
		resOgma := filepath.Join(filepath.Dir(exe), "..", "Resources", "ogma")
		bundled := filepath.Join(resOgma, "ogma")
		if _, err := os.Stat(bundled); err == nil {
			binDir := filepath.Join(resOgma, "bin")
			if _, err := os.Stat(binDir); err != nil {
				binDir = ""
			}
			return []string{bundled}, binDir
		}
	}
	script := os.Getenv("VERSTA_E2E_OGMA")
	if script == "" {
		if home, err := os.UserHomeDir(); err == nil {
			script = filepath.Join(home, "Projects", "ogma", "dist", "ogma.mjs")
		}
	}
	if bun, err := exec.LookPath("bun"); err == nil {
		return []string{bun, script}, ""
	}
	return []string{"node", "--max-semi-space-size=1", script}, ""
}

func appendPathEnv(env []string, dir string) []string {
	out := make([]string, 0, len(env)+1)
	found := false
	for _, kv := range env {
		if strings.HasPrefix(kv, "PATH=") {
			out = append(out, kv+string(os.PathListSeparator)+dir)
			found = true
		} else {
			out = append(out, kv)
		}
	}
	if !found {
		out = append(out, "PATH="+dir)
	}
	return out
}

// startKernel starts the kernel in this process. A demo keeps out of
// ~/.versta and the keychain: a fresh data directory, one scripted account,
// and sessions seeded in scripts/demo.sh's folders.
func startKernel(ctx context.Context, demo string) (*boot.Kernel, error) {
	opts := boot.Options{Creds: &auth.Keychain{}, MCPTokens: boot.KeychainTokens{K: &auth.Keychain{Service: "versta-mcp"}}}
	if demo != "" {
		dir, err := os.MkdirTemp("", "versta-demo-")
		if err != nil {
			return nil, err
		}
		mygo.App.OnWillQuit(func(*mygo.QuitEvent) { os.RemoveAll(dir) })
		auth.Dir, opts.Creds, opts.Demo = dir, &auth.Memory{}, true
	}
	if err := os.MkdirAll(auth.Dir, 0o700); err != nil {
		return nil, err
	}
	opts.DB = boot.DBPath()
	k, err := boot.Start(ctx, opts)
	if err != nil {
		return nil, err
	}
	if demo != "" {
		seed(ctx, k, demo)
	}
	return k, nil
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
			{Role: mygo.RoleQuit},
		}},
		{Role: mygo.RoleEditMenu},
		{Role: mygo.RoleViewMenu},
		{Role: mygo.RoleWindowMenu},
	})
}

// seed fills a demo's sidebar from scripts/demo.sh's folder: site gets a
// finished answer and notes a turn waiting for approval, so the sidebar
// shows more than one project and state.
func seed(ctx context.Context, k *boot.Kernel, root string) {
	if _, err := os.Stat(filepath.Join(root, "calc")); err != nil {
		return
	}
	for _, s := range []struct{ dir, title, text string }{
		{"site", "讲讲这个仓库", "详细解释一下这个仓库"},
		{"notes", "跑一遍测试", "跑测试"},
	} {
		x, err := k.Sessions.Create(ctx, proto.SessionCreate{Cwd: filepath.Join(root, s.dir), Title: s.title})
		if err == nil {
			k.Sessions.Prompt(ctx, proto.Prompt{SessionID: x.ID, Text: s.text}, "")
		}
	}
}
