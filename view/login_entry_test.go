package view

import (
	"encoding/json"
	"testing"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/proto"
)

func TestMainLoginEntry(t *testing.T) {
	s := NewStore(t.TempDir(), nil, nil)
	s.c.Phase = client.Ready
	if s.appView().LoginEntry != nil {
		t.Fatal("still loading")
	}
	s.c.Accounts = []proto.Account{}
	if s.appView().LoginEntry == nil {
		t.Fatal("missing entry")
	}
	s.c.AccountsErr = "offline"
	if s.appView().LoginEntry != nil {
		t.Fatal("read failed")
	}
	s.c.AccountsErr = ""
	s.c.Accounts = []proto.Account{{ID: "fixture"}}
	if s.appView().LoginEntry != nil {
		t.Fatal("already signed in")
	}
}

func TestOpenSignIn(t *testing.T) {
	s := composing(t)
	var opened []string
	open := func(url string) error {
		opened = append(opened, url)
		return nil
	}
	const device = "https://example.test/device?user_code=TEST"
	const browser = "https://example.test/oauth"
	progress := func(data proto.LoginProgress) {
		t.Helper()
		raw, err := json.Marshal(data)
		if err != nil {
			t.Fatal(err)
		}
		s.c.Receive(proto.Frame{Type: proto.FrameEvent, Event: &proto.Event{Type: proto.EventLogin, Data: raw}})
		s.openSignIn(open)
	}
	for _, tc := range []struct {
		data proto.LoginProgress
		want string
	}{
		{proto.LoginProgress{Code: "TEST", CodeURL: device}, device},
		{proto.LoginProgress{CodeURL: device, URL: browser}, device},
		{proto.LoginProgress{URL: browser}, browser},
	} {
		if _, err := s.login("xai", "oauth", "", false); err != nil {
			t.Fatal(err)
		}
		progress(proto.LoginProgress{Code: "TEST"})
		progress(tc.data)
		progress(tc.data)
		if len(opened) != 1 || opened[0] != tc.want {
			t.Fatalf("opened %v, want only %s", opened, tc.want)
		}
		opened = nil
	}
	s.login("xai", "", "key", false)
	progress(proto.LoginProgress{URL: browser})
	s.login("xai", "oauth", "", false)
	s.c.CancelLogin()
	progress(proto.LoginProgress{URL: browser})
	if len(opened) != 0 {
		t.Fatalf("unexpected browser launch %v", opened)
	}
}
