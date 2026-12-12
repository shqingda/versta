package view

import (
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
