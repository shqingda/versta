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
	s := NewStore("", nil, func(Patch) {})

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

	res, err := s.ExecuteAuthorizedBrowserAction(context.Background(), NewBrowserActionGrant("sess-1"), "read", srv.URL)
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
