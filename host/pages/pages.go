// Package pages serves HTML files of the user's folders to a browser on this
// machine, so that a page an agent wrote runs as it would on a site: with its
// scripts, and the files beside it.
package pages

import (
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// maxWatched bounds the files of a folder looked at for changes.
const maxWatched = 500

// Server serves each folder on a port of its own, so that the pages of one
// cannot read those of another. A page gets no further than its folder, and
// none of its hidden files. The zero value is ready.
type Server struct {
	mu    sync.Mutex
	sites map[string]*site // by folder
}

type site struct {
	dir  string
	root *os.Root
	host string // 127.0.0.1:port
	key  string
	srv  *http.Server

	mu     sync.Mutex
	served map[string]stamp
	moving map[string]stamp // what changed at the last look
}

type stamp struct {
	at   time.Time
	size int64
}

// Address is where the page file, an absolute path, is served. It has the key
// to the folder, which the first answer turns into a cookie.
func (s *Server) Address(file string) (string, error) {
	if !filepath.IsAbs(file) {
		return "", errors.New("pages: not an absolute path")
	}
	dir, name := filepath.Split(filepath.Clean(file))
	dir = filepath.Clean(dir)
	s.mu.Lock()
	defer s.mu.Unlock()
	t := s.sites[dir]
	if t == nil {
		var err error
		if t, err = open(dir); err != nil {
			return "", err
		}
		if s.sites == nil {
			s.sites = map[string]*site{}
		}
		s.sites[dir] = t
	}
	return (&url.URL{Scheme: "http", Host: t.host, Path: "/" + name, RawQuery: "versta-key=" + t.key}).String(), nil
}

// File is the file an address of the server shows.
func (s *Server) File(address string) (string, bool) {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "http" {
		return "", false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, t := range s.sites {
		if t.host != u.Host {
			continue
		}
		name := path.Clean("/" + u.Path)
		if strings.HasSuffix(u.Path, "/") || name == "/" {
			name = path.Join(name, "index.html")
		}
		return filepath.Join(t.dir, filepath.FromSlash(name)), true
	}
	return "", false
}

// Changed reports, once for each change, whether files of the folder of the
// page file differ from what was served. One still being written waits until
// it is the same at two calls.
func (s *Server) Changed(file string) bool {
	s.mu.Lock()
	t := s.sites[filepath.Dir(filepath.Clean(file))]
	s.mu.Unlock()
	return t != nil && t.changed()
}

// Close ends the server.
func (s *Server) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, t := range s.sites {
		_ = t.srv.Close()
		_ = t.root.Close()
	}
	s.sites = nil
}

func open(dir string) (*site, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		root.Close()
		return nil, err
	}
	t := &site{dir: dir, root: root, host: ln.Addr().String(), key: rand.Text(), served: map[string]stamp{}}
	t.srv = &http.Server{Handler: t, ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = t.srv.Serve(ln) }()
	return t, nil
}

func (t *site) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Another name for this address would let a site on the web read the folder.
	if r.Host != t.host {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	same := func(key string) bool { return subtle.ConstantTimeCompare([]byte(key), []byte(t.key)) == 1 }
	// Cookies are shared between the ports of a host: each has its own name.
	_, port, _ := net.SplitHostPort(t.host)
	name := "versta-" + port
	if q := r.URL.Query(); q.Has("versta-key") {
		if !same(q.Get("versta-key")) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		http.SetCookie(w, &http.Cookie{Name: name, Value: t.key, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
		q.Del("versta-key")
		to := url.URL{Path: path.Clean("/" + r.URL.Path), RawQuery: q.Encode()}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Location", to.String())
		w.WriteHeader(http.StatusFound)
		return
	}
	if c, err := r.Cookie(name); err != nil || !same(c.Value) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	t.serve(w, r)
}

func (t *site) serve(w http.ResponseWriter, r *http.Request) {
	rel := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	for part := range strings.SplitSeq(rel, "/") {
		if strings.HasPrefix(part, ".") {
			http.NotFound(w, r)
			return
		}
	}
	if rel == "" {
		rel = "index.html"
	}
	info, err := t.root.Stat(rel)
	if err == nil && info.IsDir() {
		if !strings.HasSuffix(r.URL.Path, "/") {
			http.Redirect(w, r, (&url.URL{Path: "/" + rel + "/", RawQuery: r.URL.RawQuery}).String(), http.StatusFound)
			return
		}
		rel = path.Join(rel, "index.html")
		info, err = t.root.Stat(rel)
	}
	if err != nil || !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	f, err := t.root.Open(rel)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	t.mu.Lock()
	if _, ok := t.served[rel]; ok || len(t.served) < maxWatched {
		t.served[rel] = stamp{info.ModTime(), info.Size()}
	}
	t.mu.Unlock()
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	if ext := strings.ToLower(path.Ext(rel)); ext == ".html" || ext == ".htm" {
		h.Set("Content-Type", "text/html; charset=utf-8")
	}
	http.ServeContent(w, r, path.Base(rel), info.ModTime(), f)
}

func (t *site) changed() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	moving := map[string]stamp{}
	settled := false
	for rel, was := range t.served {
		info, err := t.root.Stat(rel)
		if err != nil {
			continue // being replaced, or gone: nothing to show in its place
		}
		if now := (stamp{info.ModTime(), info.Size()}); now != was {
			moving[rel] = now
			settled = settled || t.moving[rel] == now
		}
	}
	for rel, now := range moving {
		if t.moving[rel] != now {
			settled = false
		}
	}
	t.moving = moving
	if settled {
		// The page asks anew for what it still uses.
		t.served, t.moving = map[string]stamp{}, nil
	}
	return settled
}
