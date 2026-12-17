package view

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func TestBrowserActionNotExposedOnVerstaIPC(t *testing.T) {
	vt := reflect.TypeOf(&Versta{})
	if _, ok := vt.MethodByName("AgentBrowserAction"); ok {
		t.Fatal("AgentBrowserAction must not be exported on *Versta IPC surface")
	}
	if _, ok := vt.MethodByName("ExecuteAuthorizedBrowserAction"); ok {
		t.Fatal("ExecuteAuthorizedBrowserAction must not be exported on *Versta IPC surface")
	}
}

func TestExecuteAuthorizedBrowserActionRequiresGrant(t *testing.T) {
	v, dir := s3Service(t)
	s := v.s

	// Zero-value grant must be rejected.
	if _, err := s.ExecuteAuthorizedBrowserAction(context.Background(), BrowserActionGrant{}, "tabs", ""); err == nil {
		t.Fatal("expected error for zero-value BrowserActionGrant")
	}
	// Empty session ID grant must be rejected.
	if _, err := s.ExecuteAuthorizedBrowserAction(context.Background(), NewBrowserActionGrant("   "), "tabs", ""); err == nil {
		t.Fatal("expected error for empty session grant")
	}

	// Valid grant can read a local httptest server snapshot without touching external network.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<html><head><title>Local Test</title></head><body>Hello Versta</body></html>"))
	}))
	defer srv.Close()

	s.UseWebPane(&fakePane{})
	if err := v.Browse("new", 0, ""); err != nil {
		t.Fatal(err)
	}
	grant := NewBrowserActionGrant("fixture")
	if _, err := s.ExecuteAuthorizedBrowserAction(t.Context(), grant, "navigate", srv.URL); err != nil {
		t.Fatal(err)
	}
	for _, op := range []string{"read", "navigate", "tabs"} {
		if _, err := s.ExecuteAuthorizedBrowserAction(t.Context(), NewBrowserActionGrant("other"), op, srv.URL); err == nil {
			t.Fatal("cross-session grant", op)
		}
	}
	if _, err := s.ExecuteAuthorizedBrowserAction(t.Context(), grant, "read", srv.URL+"/other"); err == nil {
		t.Fatal("off-tab read")
	}
	s.c.Settings.BrowserDownloads = dir
	s3Write(t, dir+"/file.txt", "keep")
	if v.DownloadPath("../file.txt") != dir+"/file 2.txt" {
		t.Fatal("download collision")
	}
	res, err := s.ExecuteAuthorizedBrowserAction(context.Background(), NewBrowserActionGrant("fixture"), "read", srv.URL)
	if err != nil {
		t.Fatalf("ExecuteAuthorizedBrowserAction(read): %v", err)
	}
	snap, ok := res.(BrowserSnapshot)
	if !ok {
		t.Fatalf("expected BrowserSnapshot, got %T", res)
	}
	if snap.Status != http.StatusOK || snap.Title != "Local Test" || !strings.Contains(snap.Text, "Hello Versta") {
		t.Fatalf("unexpected snapshot: %+v", snap)
	}
}
