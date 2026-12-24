package pages

import (
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, name, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestPages(t *testing.T) {
	top := t.TempDir()
	dir := filepath.Join(top, "design")
	page := filepath.Join(dir, "a page.html")
	write(t, page, "<p>hi")
	write(t, filepath.Join(dir, "assets", "app.js"), "1")
	write(t, filepath.Join(dir, "docs", "index.html"), "docs")
	write(t, filepath.Join(dir, ".env"), "secret")
	write(t, filepath.Join(dir, ".git", "config"), "secret")
	write(t, filepath.Join(top, "outside.txt"), "secret")
	if err := os.Symlink(filepath.Join(top, "outside.txt"), filepath.Join(dir, "link.txt")); err != nil {
		t.Fatal(err)
	}
	var s Server
	defer s.Close()
	address, err := s.Address(page)
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(address)
	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar}
	get := func(c *http.Client, path, host string) (int, string, http.Header) {
		t.Helper()
		req, _ := http.NewRequest("GET", "http://"+u.Host+path, nil)
		req.Host = host
		res, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b), res.Header
	}
	if code, _, _ := get(c, "/a%20page.html", ""); code != 403 {
		t.Errorf("without the key: %d", code)
	}
	if code, _, _ := get(c, "/a%20page.html?versta-key=no", ""); code != 403 {
		t.Errorf("with a wrong key: %d", code)
	}
	res, err := c.Get(address)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if string(b) != "<p>hi" || strings.Contains(res.Request.URL.String(), "key") || res.Header.Get("Access-Control-Allow-Origin") != "" {
		t.Errorf("%q at %s", b, res.Request.URL)
	}
	if file, ok := s.File(res.Request.URL.String()); !ok || file != page {
		t.Errorf("the address is of %q", file)
	}
	for path, want := range map[string]int{
		"/assets/app.js": 200, "/docs": 200, "/docs/": 200,
		"/.env": 404, "/.git/config": 404, "/assets/../.env": 404, "/%2e%2e/outside.txt": 404, "/link.txt": 404, "/assets": 404, "/none": 404,
	} {
		if code, body, _ := get(c, path, ""); code != want || strings.Contains(body, "secret") {
			t.Errorf("%s: %d %q", path, code, body)
		}
	}
	if code, _, _ := get(c, "/a%20page.html", "evil.test"); code != 403 {
		t.Errorf("under another name: %d", code)
	}
	if _, err := s.Address("a.html"); err == nil {
		t.Error("a relative path has an address")
	}
	if _, ok := s.File("http://127.0.0.1:1/a.html"); ok {
		t.Error("another server's address is a file")
	}

	if s.Changed(page) {
		t.Error("changed before it was")
	}
	write(t, filepath.Join(dir, "assets", "app.js"), "12")
	if s.Changed(page) {
		t.Error("a file still being written counts")
	}
	if !s.Changed(page) {
		t.Error("the change was missed")
	}
	if s.Changed(page) {
		t.Error("told twice")
	}
	// A folder of its own has a port of its own.
	other, err := s.Address(filepath.Join(dir, "docs", "index.html"))
	if o, _ := url.Parse(other); err != nil || o.Host == u.Host {
		t.Errorf("%s %v", other, err)
	}
}
