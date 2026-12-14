package view

import (
	"context"
	"errors"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// BrowserHistoryEntry is one visited URL in the in-app browser.
type BrowserHistoryEntry struct {
	URL       string `json:"url"`
	Title     string `json:"title"`
	VisitedAt int64  `json:"visitedAt"`
}

// BrowserDownloadEntry records one completed or in-progress browser download.
type BrowserDownloadEntry struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	URL  string `json:"url"`
	Path string `json:"path"`
	At   int64  `json:"at"`
}

// BrowserSnapshot is a lightweight HTTP fallback snapshot (status, title, text)
// used when the native WebPane fails or is unavailable.
type BrowserSnapshot struct {
	URL    string `json:"url"`
	Status int    `json:"status"`
	Title  string `json:"title,omitempty"`
	Text   string `json:"text,omitempty"`
	Error  string `json:"error,omitempty"`
}

// BrowserHistoryStore keeps bounded in-memory browsing history & download logs
// with per-item deletion, suggestions, and selective clearing.
type BrowserHistoryStore struct {
	mu        sync.Mutex
	history   []BrowserHistoryEntry
	downloads []BrowserDownloadEntry
}

func (b *BrowserHistoryStore) RecordVisit(rawURL, title string) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.history = slices.DeleteFunc(b.history, func(e BrowserHistoryEntry) bool { return e.URL == rawURL })
	b.history = append([]BrowserHistoryEntry{{
		URL:       rawURL,
		Title:     or(strings.TrimSpace(title), rawURL),
		VisitedAt: time.Now().UnixMilli(),
	}}, b.history...)
	if len(b.history) > 500 {
		b.history = b.history[:500]
	}
}

func (b *BrowserHistoryStore) Suggest(query string, limit int) []BrowserHistoryEntry {
	b.mu.Lock()
	defer b.mu.Unlock()
	if limit <= 0 {
		limit = 10
	}
	q := strings.ToLower(strings.TrimSpace(query))
	var out []BrowserHistoryEntry
	for _, e := range b.history {
		if q == "" || strings.Contains(strings.ToLower(e.URL), q) || strings.Contains(strings.ToLower(e.Title), q) {
			out = append(out, e)
			if len(out) >= limit {
				break
			}
		}
	}
	return out
}

func (b *BrowserHistoryStore) DeleteVisit(rawURL string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.history = slices.DeleteFunc(b.history, func(e BrowserHistoryEntry) bool { return e.URL == rawURL })
}

func (b *BrowserHistoryStore) RecordDownload(d BrowserDownloadEntry) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if d.At == 0 {
		d.At = time.Now().UnixMilli()
	}
	b.downloads = append([]BrowserDownloadEntry{d}, b.downloads...)
	if len(b.downloads) > 200 {
		b.downloads = b.downloads[:200]
	}
}

func (b *BrowserHistoryStore) Downloads() []BrowserDownloadEntry {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.Clone(b.downloads)
}

// ClearSelective clears only the chosen categories (history, downloads).
func (b *BrowserHistoryStore) ClearSelective(history, downloads bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if history {
		b.history = nil
	}
	if downloads {
		b.downloads = nil
	}
}

var htmlTitleRe = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
var htmlTagRe = regexp.MustCompile(`(?s)<[^>]+>`)

// FetchBrowserSnapshot performs a bounded read-only HTTP GET to capture status
// code, title, and plain text when the native browser view fails to load.
func FetchBrowserSnapshot(ctx context.Context, rawURL string) BrowserSnapshot {
	snap := BrowserSnapshot{URL: rawURL}
	if !strings.HasPrefix(rawURL, "http://") && !strings.HasPrefix(rawURL, "https://") {
		snap.Error = "unsupported URL scheme"
		return snap
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		snap.Error = err.Error()
		return snap
	}
	client := &http.Client{Timeout: 8 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		snap.Error = err.Error()
		return snap
	}
	defer resp.Body.Close()
	snap.Status = resp.StatusCode
	body, err := io.ReadAll(io.LimitReader(resp.Body, 128<<10))
	if err != nil {
		snap.Error = err.Error()
		return snap
	}
	raw := string(body)
	if m := htmlTitleRe.FindStringSubmatch(raw); len(m) > 1 {
		snap.Title = strings.TrimSpace(m[1])
	}
	plain := strings.Join(strings.Fields(htmlTagRe.ReplaceAllString(raw, " ")), " ")
	if len(plain) > 4000 {
		plain = plain[:4000]
	}
	snap.Text = plain
	return snap
}

// AgentBrowserAction bridges authorized Ogma tool calls to the active in-app
// browser panel (navigate, read, tabs, switch_tab). Refuses unless authorized.
func (v *Versta) AgentBrowserAction(ctx context.Context, authorized bool, action, arg string) (any, error) {
	if !authorized {
		return nil, errors.New("browser action requires user authorization")
	}
	switch action {
	case "navigate":
		if arg == "" {
			return nil, errors.New("missing URL")
		}
		return map[string]any{"ok": true, "url": arg}, v.Browse("go", 0, arg)
	case "read":
		var currentURL string
		v.s.call(func() {
			if p := v.s.browserPane(); p != nil {
				currentURL = p.URL
			}
		})
		if arg != "" {
			currentURL = arg
		}
		if currentURL == "" {
			return nil, errors.New("no active browser URL")
		}
		return FetchBrowserSnapshot(ctx, currentURL), nil
	case "tabs":
		var tabs []BrowserTabRow
		v.s.call(func() {
			if p := v.s.browserPane(); p != nil {
				tabs = p.Tabs
			}
		})
		return tabs, nil
	default:
		return nil, errors.New("unsupported browser action: " + action)
	}
}
