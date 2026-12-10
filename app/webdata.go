package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/shqingda/stratum/locales"
)

// WebData are the kinds of what the panel's browser keeps, which the user
// clears together or apart, as Chrome's and Codex's Clear browsing data
// offer them.
type WebData uint

const (
	// WebCookies is cookies and what sites store (local storage,
	// IndexedDB, service workers): sites' sign-ins go with them.
	WebCookies WebData = 1 << iota
	// WebCache is the images and files kept to load pages faster.
	WebCache
	// WebHistory is the pages visited and the tabs' back and forward.
	WebHistory
)

// webAll is every kind of browser data cleared by Clear History.
const webAll = WebCookies | WebCache | WebHistory

// webVisit is a page the browser showed, for its history.
type webVisit struct {
	URL   string    `json:"url"`
	Title string    `json:"title,omitempty"`
	At    time.Time `json:"at"`
}

// historyMax is how many visits the history keeps: the oldest go first.
const historyMax = 5000

// webDownload is a file downloaded by the browser.
type webDownload struct {
	id              int
	url, name, path string
	staged          string // where it downloads to while asking or before moving
	ask, retried    bool
	done, canceled  bool
	err             string
	at              time.Time
}

// downloadPrefs are Settings' download choices, as the page's download
// events, on the main thread, read them.
type downloadPrefs struct {
	mu  sync.Mutex
	dir string
	ask bool
}

func (d *downloadPrefs) set(dir string, ask bool) {
	d.mu.Lock()
	d.dir, d.ask = dir, ask
	d.mu.Unlock()
}

func (d *downloadPrefs) get() (string, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.dir, d.ask
}

// KeepBrowserHistory reads the browser's history from file and keeps it
// there, as SaveBrowserHistory writes it.
func (a *App) KeepBrowserHistory(file string) {
	a.historyFile = file
	data, err := os.ReadFile(file)
	if err != nil {
		return
	}
	var visits []webVisit
	if json.Unmarshal(data, &visits) == nil {
		a.webHistory = visits
	}
}

// SaveBrowserHistory writes the history where KeepBrowserHistory read it,
// when it changed: at a quit, and after it was cleared.
func (a *App) SaveBrowserHistory() error {
	if a.historyFile == "" || !a.historyDirty {
		return nil
	}
	a.historyDirty = false
	if len(a.webHistory) == 0 {
		if err := os.Remove(a.historyFile); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	data, err := json.Marshal(a.webHistory)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(a.historyFile), 0o700); err != nil {
		return err
	}
	tmp := a.historyFile + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, a.historyFile)
}

// historyURL says whether a page belongs in the history: not a blank
// page, nor one that is the page's own data.
func historyURL(u string) bool {
	return strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://")
}

// recordVisit adds a page that finished loading to the history. A reload
// of the page last visited only moves its time.
func (a *App) recordVisit(u, title string) {
	if !historyURL(u) {
		return
	}
	now := a.now()
	if n := len(a.webHistory); n > 0 && a.webHistory[n-1].URL == u {
		a.webHistory[n-1].At = now
		if title != "" {
			a.webHistory[n-1].Title = title
		}
	} else {
		a.webHistory = append(a.webHistory, webVisit{URL: u, Title: title, At: now})
		if over := len(a.webHistory) - historyMax; over > 0 {
			a.webHistory = slices.Delete(a.webHistory, 0, over)
		}
	}
	a.historyDirty = true
}

// titleVisit gives the page's last visit the title it got after loading.
func (a *App) titleVisit(u, title string) {
	if title == "" {
		return
	}
	for i := len(a.webHistory) - 1; i >= 0; i-- {
		if a.webHistory[i].URL == u {
			if a.webHistory[i].Title != title {
				a.webHistory[i].Title = title
				a.historyDirty = true
			}
			return
		}
	}
}

// historyMatches are the pages of the history whose title or address has
// q, newest first, each page once: at most n.
func (a *App) historyMatches(q string, n int) []webVisit {
	q = strings.ToLower(strings.TrimSpace(q))
	var out []webVisit
	seen := map[string]bool{}
	for i := len(a.webHistory) - 1; i >= 0 && len(out) < n; i-- {
		v := a.webHistory[i]
		if seen[v.URL] {
			continue
		}
		seen[v.URL] = true
		if q == "" || strings.Contains(strings.ToLower(v.Title), q) || strings.Contains(strings.ToLower(v.URL), q) {
			out = append(out, v)
		}
	}
	return out
}

// removeVisits takes a page out of the history, every visit of it.
func (a *App) removeVisits(u string) {
	n := len(a.webHistory)
	a.webHistory = slices.DeleteFunc(a.webHistory, func(v webVisit) bool { return v.URL == u })
	if len(a.webHistory) != n {
		a.historyDirty = true
		_ = a.SaveBrowserHistory()
	}
}

// askClearWeb asks what of the browser's data to clear, all of it chosen.
func (a *App) askClearWeb() {
	if a.clearWebData != nil {
		a.clearKinds, a.webClearing = webAll, true
	}
}

// clearWebDialog asks which of the browser's data to clear.
func (a *App) clearWebDialog() {
	if !a.webClearing {
		return
	}
	open := true
	p := a.p
	// TODO(mygo 1.0): ui.DialogBase takes a signal in 1.0, not a pointer: keep open in a *ui.Signal and pass it
	openS := a.openSig(&open)
	ui.DialogBase(openS, func(backdrop, panel ui.Element) {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		backdrop.Style(style.Background(p.Scrim))
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
		panel.Style(style.Width(420)).Style(style.Padding(24)).Style(style.Radius(28)).Style(style.Background(p.SurfaceContainerHigh)).Label(locales.ClearWebTitle())
		elevation3(panel, p).Children(func() {
			// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.ClearWebTitle()).Style(style.FontSize(20), style.FontWeight(500), style.TextColor(p.OnSurface))
			ui.Column().Style(style.Gap(10), style.Margin(16, 0, 12, 0)).Children(func() {
				for _, k := range []struct {
					kind      WebData
					label, at string
				}{
					{WebHistory, locales.WebHistoryKind(), locales.WebHistoryKindNote()},
					{WebCookies, locales.WebCookiesKind(), locales.WebCookiesKindNote()},
					{WebCache, locales.WebCacheKind(), locales.WebCacheKindNote()},
				} {
					on := a.clearKinds&k.kind != 0
					// TODO(mygo 1.0): ui.CheckboxBase takes a signal in 1.0, not a pointer: keep on in a *ui.Signal and pass it
					kind := k.kind
					onS := siteSig(a, on)
					row := ui.CheckboxBase(onS).OnChange(func() {
						if onS.Peek() {
							a.clearKinds |= kind
						} else {
							a.clearKinds &^= kind
						}
						a.touch()
					}).Key(fmt.Sprint("clear-kind:", k.kind)).Style(style.Direction(style.Horizontal), style.Gap(12), style.Align(style.Start)).Label(k.label)
					m3Focus(row, p)
					row.Children(func() {
						box := ui.Box().Style(style.Width(18), style.Height(18), style.NoShrink(true), style.Radius(4), style.Margin(1, 0, 0, 0), style.Align(style.Center), style.Justify(style.Center))
						if on {
							// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
							box.Style(style.Background(p.Primary)).Children(func() { sym("check", 12, p.OnPrimary) })
						} else {
							// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
							box.Style(style.BorderWidth(1.5), style.BorderColor(p.OnSurfaceVariant))
						}
						ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
							// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(k.label).Style(style.FontSize(13.5), style.FontWeight(500), style.TextColor(p.OnSurface))
							// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(k.at).Style(style.FontSize(12), style.LineHeight(1.4), style.TextColor(p.OnSurfaceVariant))
						})
					})
				}
			})
			// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.CantUndo()).Style(style.FontSize(12), style.TextColor(p.OnSurfaceVariant), style.Margin(0, 0, 16, 0))
			ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
				cancel := a.button("clear-web-cancel", locales.Cancel(), "esc", false)
				cancel.Ref(a.autoFocus())
				// TODO(mygo 1.0): this handler changes open, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				cancel.OnClick(func() {
					defer a.touch()
					openS.Set(false)
				})
				ok := a.dangerButton("clear-web-ok", locales.ClearWebOK(), "").Disabled(a.clearKinds == 0)
				// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
				if a.clearKinds != 0 && a.clicked(ok) {
					a.clearWeb(a.clearKinds)
					openS.Set(false)
				}
			})
		})
	})
	if !open {
		a.webClearing = false
	}
}

// clearWeb deletes kinds of the browser's data. Clearing the history or
// the cookies makes each tab anew at its page: its back and forward go,
// and the page drops what it held in memory.
func (a *App) clearWeb(kinds WebData) {
	wipe, update := a.clearWebData, a.update
	if wipe == nil || kinds == 0 {
		return
	}
	done := func(err error) {
		if err != nil {
			a.flash("alert-circle", locales.ClearWebFailed(err.Error()))
			return
		}
		if kinds&WebHistory != 0 {
			a.webHistory = nil
			a.historyDirty = true
			_ = a.SaveBrowserHistory()
		}
		if kinds&(WebHistory|WebCookies) != 0 {
			a.remakeWebTabs()
		}
		switch kinds {
		case WebCookies:
			a.flash("check", locales.CookiesCleared())
		case WebCache:
			a.flash("check", locales.CacheCleared())
		case WebHistory:
			a.flash("check", locales.HistoryCleared())
		default:
			a.flash("check", locales.WebDataCleared())
		}
	}
	site := kinds &^ WebHistory
	if site == 0 {
		done(nil)
		return
	}
	if update == nil {
		done(wipe(site))
		return
	}
	// WebKit clears on the main thread: wait for it off the UI's.
	go func() {
		err := wipe(site)
		update(func() { done(err) })
	}()
}

// remakeWebTabs makes each tab's page anew, at the page it showed.
func (a *App) remakeWebTabs() {
	for i, b := range a.webTabs {
		nb, err := a.newBrowser()
		if err != nil {
			continue
		}
		nb.id = b.id
		a.webTabs[i] = nb
		if b.destroy != nil {
			b.destroy()
		}
		if b.shown != "" {
			a.load(nb, b.shown)
		}
	}
}

// webMoreMenu is the toolbar's ⋯: clearing the browser's cookies, cache
// and data, as Cursor's browser menu has them, and its settings.
func (a *App) webMoreMenu() {
	if a.clearWebData == nil {
		return
	}
	p := a.p
	bt := ui.ButtonBase().Key("web-more").Style(style.Width(30), style.Height(30), style.Radius(15), style.Align(style.Center), style.Justify(style.Center)).Label(locales.MoreBrowser()).Tooltip(locales.MoreBrowser())
	m3Focus(bt, p)
	m3State(bt, p, style.Color{}, false)
	bt.Children(func() { sym("dots", 16, p.OnSurfaceVariant) })
	bt.PopoverMenuButton(a.menuBuild(func(m *ui.Menu) {
		m.Item(locales.ClearCookies()).ID("web-clear-cookies").OnClick(func() {
			defer a.touch()
			a.clearWeb(WebCookies)
		})
		m.Item(locales.ClearCache()).ID("web-clear-cache").OnClick(func() {
			defer a.touch()
			a.clearWeb(WebCache)
		})
		m.Item(locales.ClearWebData() + "…").ID("web-clear-all").OnClick(func() {
			defer a.touch()
			a.askClearWeb()
		})
		m.Separator()
		// TODO(mygo 1.0): this handler changes a.downloadsOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		m.Item(locales.Downloads()).ID("web-downloads").OnClick(func() {
			defer a.touch()
			a.downloadsOpen = true
		})
		// TODO(mygo 1.0): this handler changes a.settingsPage, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		m.Item(locales.BrowserSettings() + "…").ID("web-settings").OnClick(func() {
			defer a.touch()
			a.openSettings()
			a.settingsPage = "browser"
		})
	}), a.menuOptions(nil))
}

// syncDownloadPrefs passes Settings' download choices to the pages'
// download events.
func (a *App) syncDownloadPrefs() {
	if a.C.Settings != nil {
		a.dlPrefs.set(a.C.Settings.BrowserDownloads, a.C.Settings.BrowserAskDownload)
	}
}

// willDownload says where a page's download goes: the folder Settings
// name, or Downloads; while the user is to say where, a folder of its own
// until then. It runs on the main thread, as the page's events do.
func (a *App) willDownload(e *mygo.DownloadEvent) {
	defer a.touch()
	dir, ask := a.dlPrefs.get()
	staged := ""
	switch {
	case ask || dir == "":
		// Stage in TMPDIR when asking or using default ~/Downloads so macOS
		// WebKit's networking XPC process does not fail with "Cannot create file"
		// under TCC/sandbox before our Go process moves it into ~/Downloads.
		tmp, err := os.MkdirTemp("", "stratum-download-")
		if err != nil {
			if ask {
				e.PreventDefault()
				return
			}
		} else {
			staged = filepath.Join(tmp, e.SuggestedName)
			e.Path = staged
		}
	case dir != "":
		if err := os.MkdirAll(dir, 0o755); err == nil {
			e.Path = uniquePath(filepath.Join(dir, e.SuggestedName))
		}
	}
	u, name, path := e.URL, e.SuggestedName, e.Path
	a.edit(func() {
		a.nextDownload++
		a.webDownloads = append(a.webDownloads, &webDownload{id: a.nextDownload, url: u, name: filepath.Base(name), path: path, staged: staged, ask: ask, at: a.now()})
		if path != "" && staged == "" {
			a.webDownloads[len(a.webDownloads)-1].name = filepath.Base(path)
		}
	})
}

// downloadDone marks a download done, or failed; one that waits for where
// to go asks now.
func (a *App) downloadDone(u, path string, err error) {
	defer a.touch()
	a.edit(func() {
		var d *webDownload
		for _, x := range a.webDownloads {
			if !x.done && (path != "" && x.path == path || path == "" && x.url == u) {
				d = x
				break
			}
		}
		if d == nil {
			d = &webDownload{url: u, path: path, name: filepath.Base(path), at: a.now()}
			a.nextDownload++
			d.id = a.nextDownload
			a.webDownloads = append(a.webDownloads, d)
		}
		if err != nil {
			if !d.retried && (strings.HasPrefix(d.url, "http://") || strings.HasPrefix(d.url, "https://")) &&
				strings.Contains(err.Error(), "Cannot create file") {
				if d.staged != "" {
					_ = os.RemoveAll(filepath.Dir(d.staged))
					d.staged = ""
				}
				d.retried = true
				a.fallbackDownload(d)
				return
			}
			d.done = true
			d.err = err.Error()
			a.flash("alert-circle", locales.DownloadFailed(d.err))
			return
		}
		d.done = true
		if d.staged != "" {
			if d.ask {
				a.placeDownload(d)
				return
			}
			a.finishStagedDownload(d)
			return
		}
		a.flash("download", locales.Downloaded(d.name))
	})
}

func (a *App) defaultDownloadDir() string {
	dir, _ := a.dlPrefs.get()
	if dir == "" {
		if d, err := mygo.App.Path(mygo.PathDownloads); err == nil {
			dir = d
		}
	}
	return dir
}

// finishStagedDownload moves an auto-staged download to the configured folder
// or system Downloads directory without prompting.
func (a *App) finishStagedDownload(d *webDownload) {
	staged, name := d.staged, d.name
	dir := a.defaultDownloadDir()
	d.staged = ""
	if dir == "" {
		_ = os.RemoveAll(filepath.Dir(staged))
		d.err = "downloads directory unavailable"
		a.flash("alert-circle", locales.DownloadFailed(d.err))
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		_ = os.RemoveAll(filepath.Dir(staged))
		d.err = err.Error()
		a.flash("alert-circle", locales.DownloadFailed(d.err))
		return
	}
	to := uniquePath(filepath.Join(dir, name))
	err := moveFile(staged, to)
	_ = os.RemoveAll(filepath.Dir(staged))
	if err != nil {
		d.err = err.Error()
		a.flash("alert-circle", locales.DownloadFailed(d.err))
		return
	}
	d.path, d.name = to, filepath.Base(to)
	a.flash("download", locales.Downloaded(d.name))
}

// fallbackDownload fetches u directly over HTTP when WebKit's WKDownload fails
// with "Cannot create file" (e.g. XPC sandbox restrictions on destination).
func (a *App) fallbackDownload(d *webDownload) {
	u, name, destPath, ask := d.url, d.name, d.path, d.ask
	dir := a.defaultDownloadDir()
	run := func() {
		var tmpStaged string
		var finalPath string
		var dlErr error
		client := &http.Client{Timeout: 60 * time.Second}
		resp, err := client.Get(u)
		if err != nil {
			dlErr = err
		} else {
			defer resp.Body.Close()
			if resp.StatusCode >= 400 {
				dlErr = fmt.Errorf("%d %s", resp.StatusCode, http.StatusText(resp.StatusCode))
			} else if ask {
				if tmp, err := os.MkdirTemp("", "stratum-download-"); err != nil {
					dlErr = err
				} else {
					tmpStaged = filepath.Join(tmp, name)
					f, err := os.Create(tmpStaged)
					if err != nil {
						dlErr = err
						_ = os.RemoveAll(tmp)
						tmpStaged = ""
					} else {
						_, dlErr = io.Copy(f, resp.Body)
						if cerr := f.Close(); dlErr == nil {
							dlErr = cerr
						}
						if dlErr != nil {
							_ = os.RemoveAll(tmp)
							tmpStaged = ""
						}
					}
				}
			} else {
				target := destPath
				if target == "" || strings.Contains(target, string(filepath.Separator)+"stratum-download-") {
					if dir == "" {
						dlErr = errors.New("downloads directory unavailable")
					} else if err := os.MkdirAll(dir, 0o755); err != nil {
						dlErr = err
					} else {
						target = uniquePath(filepath.Join(dir, name))
					}
				} else {
					if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
						dlErr = err
					} else {
						target = uniquePath(target)
					}
				}
				if dlErr == nil {
					f, err := os.Create(target)
					if err != nil {
						dlErr = err
					} else {
						_, dlErr = io.Copy(f, resp.Body)
						if cerr := f.Close(); dlErr == nil {
							dlErr = cerr
						}
						if dlErr == nil {
							finalPath = target
						} else {
							_ = os.Remove(target)
						}
					}
				}
			}
		}
		a.edit(func() {
			d.done = true
			if dlErr != nil {
				d.err = dlErr.Error()
				a.flash("alert-circle", locales.DownloadFailed(d.err))
				return
			}
			if tmpStaged != "" {
				d.staged = tmpStaged
				a.placeDownload(d)
				return
			}
			d.path, d.name = finalPath, filepath.Base(finalPath)
			a.flash("download", locales.Downloaded(d.name))
		})
	}
	if a.update == nil {
		run()
		return
	}
	go run()
}

// placeDownload asks where a download that waited goes, then moves it
// there; canceled, it is deleted.
func (a *App) placeDownload(d *webDownload) {
	ask := a.askSavePath
	if ask == nil {
		ask = func(name, dir string) (string, error) {
			return mygo.Dialog.Save(mygo.SaveDialogOptions{DefaultPath: filepath.Join(dir, name), CreateDirectories: true})
		}
	}
	dir, _ := a.dlPrefs.get()
	if dir == "" {
		if d, err := mygo.App.Path(mygo.PathDownloads); err == nil {
			dir = d
		}
	}
	staged, name := d.staged, d.name
	run := func() {
		// TODO(mygo 1.0): ask reads ui.Current() itself in 1.0, where this call gave it a context taken elsewhere: call it while that window's view, handlers or effects run, or keep the context in a parameter of another type
		to, err := ask(name, dir)
		if err == nil && to != "" {
			err = moveFile(staged, to)
		}
		_ = os.RemoveAll(filepath.Dir(staged))
		a.edit(func() {
			d.staged = ""
			switch {
			case err != nil:
				d.err = err.Error()
				a.flash("alert-circle", locales.DownloadFailed(d.err))
			case to == "":
				d.canceled = true
			default:
				d.path, d.name = to, filepath.Base(to)
				a.flash("download", locales.Downloaded(d.name))
			}
		})
	}
	if a.update == nil {
		run() // a test's: no panel to wait for
		return
	}
	// The save panel waits for the user: not on the UI thread.
	go run()
}

// moveFile moves a file, copying it where a rename cannot: to another
// volume.
func moveFile(from, to string) error {
	if err := os.Rename(from, to); err == nil {
		return nil
	}
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(to)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// uniquePath numbers path, as "name (2).ext", when a file has its name,
// as the Downloads folder's are.
func uniquePath(path string) string {
	if _, err := os.Lstat(path); err != nil {
		return path
	}
	ext := filepath.Ext(path)
	base := strings.TrimSuffix(path, ext)
	for i := 2; ; i++ {
		p := base + " (" + strconv.Itoa(i) + ")" + ext
		if _, err := os.Lstat(p); err != nil {
			return p
		}
	}
}

// edit changes the UI's state from the page's events: on the UI thread,
// or at once where there is none (a test).
func (a *App) edit(f func()) {
	if a.update != nil {
		a.post(f)
		return
	}
	f()
}

// downloadsButton is the toolbar's Downloads list.
func (a *App) downloadsButton() {
	if a.newBrowser == nil {
		return
	}
	p := a.p
	busy := false
	for _, d := range a.webDownloads {
		busy = busy || !d.done || d.staged != ""
	}
	bt := ui.ButtonBase().Key("web-downloads").Style(style.Width(30), style.Height(30), style.Radius(15), style.Align(style.Center), style.Justify(style.Center)).Label(locales.Downloads()).Tooltip(locales.Downloads())
	m3Focus(bt, p)
	m3State(bt, p, style.Color{}, a.downloadsOpen)
	col := p.OnSurfaceVariant
	if busy {
		col = p.Primary
	}
	bt.Children(func() { sym("download", 16, col) })
	// TODO(mygo 1.0): this handler changes a.downloadsOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	bt.OnClick(func() {
		defer a.touch()
		a.downloadsOpen = !a.downloadsOpen
	})
	// TODO(mygo 1.0): ui.Popover takes a signal in 1.0, not a pointer: keep a.downloadsOpen in a *ui.Signal and pass it
	ui.Popover(bt, a.quietSig(&a.downloadsOpen), func(panel ui.Element) {
		a.live(func() {
			panel.Style(style.Width(308), style.Background(p.SurfaceContainerHigh), style.Radius(16), style.Padding(8), style.Shadow(style.BoxShadow{}))
			elevation2(panel, p)
			ui.Column().Style(style.Width(style.Fill), style.Gap(2)).Children(func() {
				ui.Row().Style(style.Padding(4, 6, 6, 8), style.Align(style.Center)).Children(func() {
					// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(locales.Downloads()).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(p.OnSurface))
					ui.Spacer()
					// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
					if len(a.webDownloads) > 0 && a.clicked(a.pushButton("downloads-clear", locales.ClearList()).Style(style.Height(24))) {
						// Clear the list entries, keeping downloaded files on disk.
						a.webDownloads = slices.DeleteFunc(a.webDownloads, func(d *webDownload) bool { return d.done && d.staged == "" })
					}
				})
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if len(a.webDownloads) == 0 {
					// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(locales.NoDownloads()).Style(style.FontSize(12.5), style.TextColor(p.OnSurfaceVariant), style.Padding(10, 8, 14, 8))
					return
				}
				for i := len(a.webDownloads) - 1; i >= 0; i-- {
					a.downloadRow(a.webDownloads[i])
				}
			})
		})
	}, ui.Placement{Side: ui.SideBottom, Align: style.End, Offset: 6})
}

// downloadRow is a download in the list: its name, and how it went.
func (a *App) downloadRow(d *webDownload) {
	p := a.p
	status, col := locales.Downloading(), p.Primary
	switch {
	case d.err != "":
		status, col = locales.DownloadFailed(d.err), p.Minus
	case d.canceled:
		status, col = locales.DownloadCanceled(), p.OnSurfaceVariant
	case d.staged != "":
		status, col = locales.ChoosingWhere(), p.OnSurfaceVariant
	case d.done:
		status, col = shortHost(d.url), p.OnSurfaceVariant
		if fi, err := os.Stat(d.path); err == nil {
			status = formatBytes(fi.Size()) + " · " + status
		}
	}
	found := d.done && d.err == "" && !d.canceled && d.staged == ""
	row := ui.ButtonBase().Key(fmt.Sprint("download:", d.id)).Style(style.Direction(style.Horizontal), style.Width(style.Fill), style.Padding(8, 10), style.Gap(10), style.Radius(10), style.Align(style.Center)).
		Label(d.name).Disabled(!found)
	if found {
		row.Tooltip(locales.RevealInFinder())
		m3Focus(row, p)
		m3State(row, p, style.Color{}, false)
	}
	row.Children(func() {
		sym("file", 18, p.OnSurfaceVariant)
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(1)).Children(func() {
			// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(d.name).Style(style.FontSize(12.5), style.FontWeight(500), style.TextColor(p.OnSurface), style.SingleLine(true), style.Ellipsis("…"))
			// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(status).Style(style.FontSize(11.5), style.TextColor(col), style.SingleLine(true), style.Ellipsis("…"))
		})
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	if found && a.clicked(row) {
		_ = exec.Command("open", "-R", d.path).Start()
	}
}

// shortHost is a URL's host, or the URL.
func shortHost(raw string) string {
	if u, err := url.Parse(raw); err == nil && u.Host != "" {
		return strings.TrimPrefix(u.Host, "www.")
	}
	return raw
}

// formatBytes is a file's size as Finder says it, in units of 1000.
func formatBytes(n int64) string {
	switch {
	case n < 1000:
		return locales.SizeBytes(int(n))
	case n < 1000*1000:
		return fmt.Sprintf("%.0f KB", math.Round(float64(n)/1000))
	case n < 1000*1000*1000:
		return fmt.Sprintf("%.1f MB", float64(n)/1e6)
	}
	return fmt.Sprintf("%.1f GB", float64(n)/1e9)
}

// browserSettingsPage is Settings › Browser, as Codex's: the history, to
// search, reopen a page of or take a page out of; Clear Browsing Data;
// and where downloads go.
func (a *App) browserSettingsPage() {
	p := a.p
	set := a.settings()
	section(p, locales.BrowsingHistory(), true)
	// TODO(mygo 1.0): ui.SearchField takes a signal in 1.0, not a pointer: keep a.historyQuery in a *ui.Signal and pass it
	ui.SearchField(a.strSig(&a.historyQuery)).OnChange(a.touchText).Placeholder(locales.SearchHistory()).Label(locales.SearchHistory()).Style(style.Margin(0, 0, 8, 0))
	visits := a.historyMatches(a.historyQuery, 200)
	group(p, func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(visits) == 0 {
			empty := locales.NoHistory()
			if strings.TrimSpace(a.historyQuery) != "" {
				empty = locales.NoHistoryFound()
			}
			// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(empty).Style(style.FontSize(13), style.TextColor(p.OnSurfaceVariant), style.Padding(14, 12))
			return
		}
		r := rows{p: p}
		for _, v := range visits {
			a.historyRow(&r, v)
		}
	})
	if a.clearWebData != nil {
		group(p, func() {
			r := rows{p: p}
			r.row("set-web-clear", locales.ClearWebData(), locales.ClearWebDataNote(), func() {
				a.pushButton("set-clear-web", locales.ClearWebData()+"…").OnClick(func() {
					defer a.touch()
					a.askClearWeb()
				})
			})
		})
	}

	section(p, locales.Downloads(), false)
	group(p, func() {
		r := rows{p: p}
		where := set.BrowserDownloads
		if where == "" {
			if d, err := mygo.App.Path(mygo.PathDownloads); err == nil {
				where = d
			} else {
				where = locales.Downloads()
			}
		}
		if home, err := os.UserHomeDir(); err == nil && strings.HasPrefix(where, home+"/") {
			where = "~" + strings.TrimPrefix(where, home)
		}
		r.row("set-dl-dir", locales.DownloadLocation(), where, func() {
			ui.Row().Style(style.Gap(6), style.NoShrink(true)).Children(func() {
				// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
				if set.BrowserDownloads != "" && a.clicked(a.pushButton("set-dl-default", locales.UseDownloadsFolder())) {
					s := set
					s.BrowserDownloads = ""
					a.do(a.C.SaveSettings(s))
				}
				// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
				if a.pickDir != nil && a.clicked(a.pushButton("set-dl-change", locales.ChangeFolder())) {
					pick, update := a.pickDir, a.update
					save := func(dir string) {
						s := a.settings()
						s.BrowserDownloads = dir
						a.do(a.C.SaveSettings(s))
					}
					if update == nil {
						if dir := pick(); dir != "" {
							save(dir)
						}
					} else {
						go func() {
							if dir := pick(); dir != "" {
								update(func() { save(dir) })
							}
						}()
					}
				}
			})
		})
		r.toggle("set-dl-ask", locales.AskWhereToSave(), set.BrowserAskDownload, false, func(on bool) {
			s := set
			s.BrowserAskDownload = on
			a.do(a.C.SaveSettings(s))
		})
	})
}

// historyRow is a page of the history: clicked, it opens in the browser;
// its × takes it out of the history.
func (a *App) historyRow(r *rows, v webVisit) {
	p := a.p
	r.sep()
	title := v.Title
	if title == "" {
		title = v.URL
	}
	row := ui.ButtonBase().Key("visit:"+v.URL).Style(style.Direction(style.Horizontal), style.Width(style.Fill), style.MinHeight(48), style.Padding(8, 10, 8, 14), style.Gap(10), style.Align(style.Center)).
		Label(title).Tooltip(v.URL)
	m3Focus(row, p)
	m3State(row, p, style.Color{}, false)
	removed := false
	row.Children(func() {
		sym("world", 16, p.OnSurfaceVariant)
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(title).Style(style.FontSize(13), style.FontWeight(500), style.TextColor(p.OnSurface), style.SingleLine(true), style.Ellipsis("…"))
			// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(shortHost(v.URL)+" · "+ago(a.now(), v.At)).Style(style.FontSize(12), style.TextColor(p.OnSurfaceVariant), style.SingleLine(true), style.Ellipsis("…"))
		})
		x := ui.ButtonBase().Key("visit-remove:"+v.URL).Style(style.Width(28), style.Height(28), style.Radius(14), style.Align(style.Center), style.Justify(style.Center)).
			Label(locales.RemoveFromHistory()).Tooltip(locales.RemoveFromHistory())
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		row.Group()
		x.Style(reveal(false))
		m3Focus(x, p)
		m3State(x, p, style.Color{}, false)
		x.Children(func() { sym("x", 14, p.OnSurfaceVariant) })
		// TODO(mygo 1.0): this handler changes removed, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		x.OnClick(func() {
			defer a.touch()
			a.removeVisits(v.URL)
			removed = true // the row under it takes the click next
		})
	})
	row.OnClick(func() {
		defer a.touch()
		if removed {
			return
		}
		a.settingsOpen = false
		a.showBrowser()
		a.newWebTab(v.URL)
	})
}

// addressSuggestions are the pages of the history the address field's
// text finds while it is being typed in: none for the page's own address.
func (a *App) addressSuggestions(b *browser, text string, focused bool) []webVisit {
	q := strings.TrimSpace(text)
	if a.webSuggestOff != "" && text != a.webSuggestOff {
		a.webSuggestOff = "" // typed on: they come back
	}
	if !focused || q == "" || a.webSuggestOff != "" || b != nil && text == b.shown {
		return nil
	}
	return a.historyMatches(q, 6)
}

// suggestionList is the list under the address field: each page's title
// and address, the one ↓ picked marked. It returns the page clicked.
func (a *App) suggestionList(field ui.Element, text string, sugg []webVisit) string {
	open := len(sugg) > 0
	if !open {
		return ""
	}
	p := a.p
	picked := ""
	// TODO(mygo 1.0): ui.Popover takes a signal in 1.0, not a pointer: keep open in a *ui.Signal and pass it
	openS := a.openSig(&open)
	ui.Popover(field, openS, func(panel ui.Element) {
		a.live(func() {
			panel.Style(style.Width(max(field.Bounds().W, 280)), style.Background(p.SurfaceContainerHigh), style.Radius(16), style.Padding(6), style.Shadow(style.BoxShadow{}))
			elevation2(panel, p)
			ui.Column().Style(style.Width(style.Fill), style.Gap(1)).Children(func() {
				for i, v := range sugg {
					title := v.Title
					if title == "" {
						title = v.URL
					}
					row := ui.ButtonBase().Key("suggest:"+v.URL).Style(style.Direction(style.Horizontal), style.Width(style.Fill), style.Height(40), style.Padding(0, 10), style.Gap(10), style.Radius(10), style.Align(style.Center)).Label(title).KeepFocus()
					if i == a.webSuggest {
						// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
						row.Style(style.Background(p.SecondaryContainer))
					} else {
						m3State(row, p, style.Color{}, false)
					}
					row.Children(func() {
						fg, sub := p.OnSurface, p.OnSurfaceVariant
						if i == a.webSuggest {
							fg = p.OnSecondaryContainer
						}
						sym("history", 15, sub)
						ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
							// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(title).Style(style.FontSize(12.5), style.FontWeight(500), style.TextColor(fg), style.SingleLine(true), style.Ellipsis("…"))
							// TODO(mygo 1.0): .TextColor(sub) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(v.URL).Style(style.FontSize(11.5), style.TextColor(sub), style.SingleLine(true), style.Ellipsis("…"))
						})
					})
					// TODO(mygo 1.0): this handler changes picked, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					row.OnClick(func() {
						defer a.touch()
						a.webPicked = v.URL
					})
				}
			})
		})
	}, ui.Placement{Side: ui.SideBottom, Offset: 6})
	if !open {
		a.webSuggestOff = text // Escape or a click away: until the next key
	}
	if a.webPicked != "" {
		picked, a.webPicked = a.webPicked, ""
	}
	return picked
}
