package view

import (
	"context"
	"encoding/json"
	"net"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

// Drive the real store loop through the protocol, without a mounted sidebar,
// menu click, focus change, or a second event to wake it after the turn.
func TestQuotaRefreshOnStoreConnection(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		app, kernel := net.Pipe()
		defer kernel.Close()
		kernel.SetDeadline(time.Now().Add(5 * time.Second))
		s := NewStore("", nil, nil)
		go s.Run(ctx, app, app)
		send, read := json.NewEncoder(kernel), json.NewDecoder(kernel)
		frame := func(f proto.Frame) {
			t.Helper()
			if err := send.Encode(f); err != nil {
				t.Fatal(err)
			}
		}
		frame(proto.Frame{Type: proto.FrameReady, Version: proto.Version, Capabilities: proto.AllCapabilities()})
		session := proto.Session{ID: "s", Account: "openrouter"}
		for _, percent := range []int{72, 65} {
			for {
				var cmd proto.Command
				if err := read.Decode(&cmd); err != nil {
					t.Fatalf("waiting for quota %d: %v", percent, err)
				}
				var result any
				switch cmd.Method {
				case proto.MethodInitialize:
					result = proto.Hello{}
				case proto.MethodAccounts:
					result = []proto.Account{{ID: session.Account, Provider: session.Account}}
				case proto.MethodSettings:
					result = proto.Settings{Account: session.Account}
				case proto.MethodSessionList:
					result = []proto.Session{session}
				case proto.MethodSessionGet:
					result = proto.Snapshot{Session: session}
				case proto.MethodEvents:
					result = proto.EventPage{}
				case proto.MethodQuota:
					result = proto.AccountQuota{UpdatedAt: time.Now(), RemainingPct: percent}
				default:
					continue
				}
				frame(proto.Frame{Type: proto.FrameResponse, ID: cmd.ID, Result: js(result)})
				if cmd.Method == proto.MethodQuota {
					break
				}
			}
			synctest.Wait()
			if q := s.Snapshot().App.Quota; q == nil || q.Percent == nil || *q.Percent != percent || q.Loading {
				t.Fatalf("want %d%% in footer, got %+v", percent, q)
			}
			if percent == 72 {
				frame(proto.Frame{Type: proto.FrameEvent, Event: &proto.Event{SessionID: session.ID, Type: proto.EventTurnStart, Seq: 1, At: time.Now()}})
				frame(proto.Frame{Type: proto.FrameEvent, Event: &proto.Event{SessionID: session.ID, Type: proto.EventTurnEnd, Seq: 2, Data: js(proto.TurnEnd{}), At: time.Now()}})
			}
		}
	})
}

func takeQuota(t *testing.T, s *Store, id string) proto.Command {
	t.Helper()
	select {
	case batch := <-s.out:
		var ref proto.AccountRef
		if len(batch) != 1 || batch[0].Method != proto.MethodQuota || json.Unmarshal(batch[0].Params, &ref) != nil || ref.Account != id {
			t.Fatalf("expected quota read for %q, got %+v", id, batch)
		}
		return batch[0]
	default:
		t.Fatalf("missing quota read for %q", id)
	}
	return proto.Command{}
}

func TestQuotaActivationAndFocus(t *testing.T) {
	v, _ := s3Service(t)
	s := v.s
	now := time.Now()
	s.now = func() time.Time { return now }
	s.c.Accounts = []proto.Account{{ID: "openrouter/work", Provider: "openrouter", Email: "a@example.org"}, {ID: "deepseek", Provider: "deepseek"}}
	s.c.Current.Account = "openrouter/work"
	s.InitQuotaCache(filepath.Join(t.TempDir(), "quota.json"))
	s.c.QuotaRead("openrouter/work", proto.AccountQuota{UpdatedAt: now.Add(-time.Minute), RemainingPct: 73})
	response := proto.Frame{Type: proto.FrameResponse}
	s.trackQuota(response)
	cmd := takeQuota(t, s, "openrouter/work")
	if q := s.appView().Quota; q == nil || q.Percent == nil || *q.Percent != 73 || !q.Loading {
		t.Fatal(q)
	}
	s.c.Receive(proto.Frame{Type: proto.FrameResponse, ID: cmd.ID, Result: js(proto.AccountQuota{UpdatedAt: now, RemainingPct: 69})})
	s.trackQuota(response)
	now = now.Add(59 * time.Second)
	v.QuotaFocused()
	if len(s.out) != 0 {
		t.Fatal("polled on an unrelated response or a brief focus change")
	}
	now = now.Add(2 * time.Second)
	v.QuotaFocused()
	takeQuota(t, s, "openrouter/work")
	s.c.Current.Account = "deepseek"
	s.trackQuota(proto.Frame{Type: proto.FrameEvent, Event: &proto.Event{Type: proto.EventSession}})
	takeQuota(t, s, "deepseek")
	s.c.Current.Engine = "claude"
	s.trackQuota(response)
	if len(s.out) != 0 {
		t.Fatal("probed a protected CLI")
	}
}

func TestQuotaLiveTurnRefresh(t *testing.T) {
	for _, end := range []proto.TurnEnd{{}, {Stopped: true}, {Error: "network error"}, {Error: "429 quota exceeded"}} {
		s := composing(t)
		now := time.Now()
		s.now = func() time.Time { return now }
		s.c.Current.Engine = "grok"
		f := proto.Frame{Type: proto.FrameEvent, Event: &proto.Event{SessionID: "s", Type: proto.EventTurnEnd, Data: js(end)}}
		s.trackQuota(f)
		s.trackQuota(f)
		delay := 2 * time.Second
		if end.Error == "429 quota exceeded" {
			delay = 0
		}
		if wait, due := s.nextFrame(0); !due || wait != delay {
			t.Fatalf("%+v: %v, %v", end, wait, due)
		}
		now = now.Add(delay)
		s.refreshDueQuotas()
		takeQuota(t, s, "engine:grok")
		if !s.dirty || len(s.quotaDue) != 0 || len(s.out) != 0 {
			t.Fatal("failed to coalesce reads")
		}
	}
}

func TestQuotaBackgroundAndPendingRead(t *testing.T) {
	s := composing(t)
	now := time.Now()
	s.now = func() time.Time { return now }
	s.c.Current.Engine = "codex"
	s.c.Sessions = []proto.Session{{ID: "second", Engine: "pi", Model: "xai/grok"}}
	const id = "engine:pi/xai"
	cmd := s.c.ReadQuota(id)[0]
	event := proto.Frame{Type: proto.FrameEvent, Event: &proto.Event{SessionID: "second", Type: proto.EventTurnEnd}}
	s.trackQuota(event)
	now = now.Add(3 * time.Second)
	s.refreshDueQuotas()
	if _, due := s.nextQuota(); due || len(s.out) != 0 {
		t.Fatal("busy loop or concurrent request")
	}
	s.c.Receive(proto.Frame{Type: proto.FrameResponse, ID: cmd.ID, Result: js(proto.AccountQuota{UpdatedAt: now, RemainingPct: 66})})
	s.refreshDueQuotas()
	takeQuota(t, s, id)
	s.trackQuota(event)
	s.c.InvalidateAgentQuota("engine:pi")
	now = now.Add(time.Minute)
	s.refreshDueQuotas()
	if len(s.out) != 0 || len(s.quotaDue) != 0 {
		t.Fatal("read survived sign-out")
	}
}

func TestQuotaResetOnce(t *testing.T) {
	s := composing(t)
	now := time.Now()
	s.now = func() time.Time { return now }
	s.c.Current.Engine = "codex"
	s.quotaSource = "engine:codex"
	s.c.SetQuota(s.quotaSource, proto.AccountQuota{UpdatedAt: now, ResetAt: now.Add(time.Minute)})
	if wait, due := s.nextQuota(); !due || wait != time.Minute {
		t.Fatal(wait, due)
	}
	now = now.Add(time.Minute)
	s.c.Phase = client.Syncing
	s.refreshDueQuotas()
	if len(s.out) > 0 {
		t.Fatal("read while syncing")
	}
	s.c.Phase = client.Ready
	s.refreshDueQuotas()
	cmd := takeQuota(t, s, s.quotaSource)
	s.c.Receive(proto.Frame{Type: proto.FrameResponse, ID: cmd.ID, Error: proto.Errorf("offline", "offline")})
	if _, due := s.nextQuota(); due || !s.activeQuota().RefreshFailed {
		t.Fatal("kept retrying or dropped last reading")
	}
}

func TestQuotaOverlappingTurnsAndReset(t *testing.T) {
	s := composing(t)
	now := time.Now()
	s.now = func() time.Time { return now }
	s.c.Current.Engine = "codex"
	s.quotaSource = "engine:codex"
	s.c.SetQuota(s.quotaSource, proto.AccountQuota{UpdatedAt: now, ResetAt: now.Add(time.Second)})
	end := proto.Event{SessionID: "s", Type: proto.EventTurnEnd}
	s.queueTurnQuota(end)
	now = now.Add(time.Second)
	s.queueTurnQuota(end)
	s.refreshDueQuotas()
	if wait, due := s.nextQuota(); !due || wait != 2*time.Second || len(s.out) != 0 {
		t.Fatalf("did not wait for the latest turn: %v, %v", wait, due)
	}
	now = now.Add(2 * time.Second)
	s.refreshDueQuotas()
	takeQuota(t, s, s.quotaSource)
	if _, due := s.nextQuota(); due {
		t.Fatal("reset was not consumed by the turn refresh")
	}
}

func TestQuotaLastSuccess(t *testing.T) {
	s := composing(t)
	now := time.Date(2026, 12, 26, 15, 42, 10, 0, time.Local)
	s.now = func() time.Time { return now }
	q := proto.AccountQuota{RemainingPct: 72, UpdatedAt: now}
	check := func(at string, loading bool) {
		t.Helper()
		v := QuotaView{Loading: loading}
		s.fillQuotaView(&AppView{}, &v, &q)
		if v.Percent == nil || *v.Percent != 72 || v.Updated != at {
			t.Fatalf("expected 72%%, %q, got %+v", at, v)
		}
	}
	check(locales.QuotaUpdated()+" 15:42:10", false)
	now = now.Add(15 * time.Second)
	check(locales.QuotaUpdated()+" 15:42:10", true)
	q.RefreshFailed = true
	check(locales.QuotaLastSuccess("15:42:10"), false)
	q.RefreshFailed, q.UpdatedAt = false, now
	check(locales.QuotaUpdated()+" 15:42:25", false)
}
