package client

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

func TestAuditLate(t *testing.T) {
	c := New("")
	c.Phase = Ready
	id := "engine:codex"
	b, _ := json.Marshal(proto.QuotaUpdate{Account: id, Quota: proto.AccountQuota{RemainingPct: 11}})
	c.InvalidateAgentQuota(id)
	r := c.ReadQuota(id)[0]
	c.Receive(resp(r.ID, proto.AccountQuota{RemainingPct: 88}))
	c.Receive(proto.Frame{Type: proto.FrameEvent, Event: &proto.Event{Type: proto.EventQuota, Data: b}})
	if c.Quota(id).RemainingPct != 88 {
		t.Errorf("late push replaced 88 with %d", c.Quota(id).RemainingPct)
	}
}

func TestAuditAccountList(t *testing.T) {
	c := New("")
	c.Phase = Ready
	a := proto.Account{ID: "a", Provider: "openai", Email: "old@example.invalid"}
	c.keepAccounts([]proto.Account{a})
	old := c.listAccounts()
	l, _ := c.Login(proto.Login{Provider: "openai"})
	n := a
	n.Email = "new@example.invalid"
	c.Receive(resp(l[0].ID, n))
	c.Receive(resp(old.ID, []proto.Account{a}))
	if c.Accounts[0].Email != n.Email {
		t.Errorf("old account restored: got %q, want %q", c.Accounts[0].Email, n.Email)
	}
}

func TestOnResultGuardsAndPreservesDefaultFailure(t *testing.T) {
	c, _ := connected(t, []proto.Event{})

	// Missing command ID must not panic and must invoke finish(ErrNotReady).
	var missingErr error
	c.OnResult("nonexistent", func(err error) { missingErr = err })
	if !errors.Is(missingErr, ErrNotReady) {
		t.Fatalf("missing ID error = %v, want ErrNotReady", missingErr)
	}

	// Wrapping a command with original failed == nil must still call c.failed().
	cmds, err := c.Prompt("hello")
	if err != nil {
		t.Fatal(err)
	}
	var gotErr error
	c.OnResult(cmds[0].ID, func(err error) { gotErr = err })
	c.Receive(errResp(cmds[0].ID, "busy", "turn running"))
	if gotErr == nil {
		t.Fatal("OnResult did not forward failure error")
	}
	if len(c.Entries) == 0 || c.Entries[len(c.Entries)-1].Role != Notice || c.Entries[len(c.Entries)-1].Note != "fail" {
		t.Fatalf("default c.failed notice was suppressed: %+v", c.Entries)
	}
}

func TestDisconnectedMutationReturnsUncertainAndResolvesOnReconnect(t *testing.T) {
	c, _ := connected(t, []proto.Event{})
	cmds, err := c.Prompt("send once")
	if err != nil {
		t.Fatal(err)
	}
	cmdID := cmds[0].ID
	var interruptErr error
	c.OnResult(cmdID, func(err error) { interruptErr = err })

	c.Disconnected(nil)
	var pe *proto.Error
	if !errors.As(interruptErr, &pe) || pe.Code != "uncertain" || !strings.Contains(pe.Message, cmdID) {
		t.Fatalf("expected uncertain error referencing %s, got %v", cmdID, interruptErr)
	}
	if len(c.Unknown) != 1 || c.Unknown[0].SessionID != sid || c.Unknown[0].Text != "send once" {
		t.Fatalf("unexpected Unknown entry: %+v", c.Unknown)
	}

	// Reconnect and resolve receipt as "completed" for MethodPrompt.
	init := one(t, c.Receive(proto.Frame{Type: proto.FrameReady, Version: proto.Version}), proto.MethodInitialize)
	next := c.Receive(resp(init.ID, proto.Hello{Version: proto.Version}))
	receipt := one(t, next, proto.MethodReceipt)
	list := one(t, next, proto.MethodSessionList)
	c.Receive(resp(receipt.ID, proto.Receipt{ID: cmdID, Status: "completed"}))
	get := one(t, c.Receive(resp(list.ID, []proto.Session{sess(sid, "/w")})), proto.MethodSessionGet)
	evCmd := one(t, c.Receive(resp(get.ID, proto.Snapshot{Session: sess(sid, "/w")})), proto.MethodEvents)
	c.Receive(resp(evCmd.ID, proto.EventPage{}))

	res := c.LastResolvedSend(sid)
	if res == nil || res.ID != cmdID || res.Status != "completed" || res.Text != "send once" || res.Method != proto.MethodPrompt {
		t.Fatalf("expected resolved send for completed prompt, got %+v", res)
	}
	c.DismissResolvedSend(cmdID)
	if c.LastResolvedSend(sid) != nil {
		t.Fatal("DismissResolvedSend did not clear entry")
	}
}

func TestActionNameIncludesDraftSet(t *testing.T) {
	if got := actionName(proto.MethodDraftSet); got != locales.ActionDraft() || got == proto.MethodDraftSet {
		t.Fatalf("actionName(MethodDraftSet) = %q, want %q", got, locales.ActionDraft())
	}
}

func TestSaveDraftMutatesDraftOnlyPostAck(t *testing.T) {
	c, _ := connected(t, []proto.Event{})
	c.Draft = "initial"
	var doneErr error
	cmds, err := c.SaveDraft(sid, "pending edit", c.DraftBase(sid), "w1", func(e error) { doneErr = e })
	if err != nil {
		t.Fatal(err)
	}
	if c.Draft != "initial" {
		t.Fatalf("c.Draft mutated optimistically before ACK: %q", c.Draft)
	}
	// Reject with conflict: c.Draft must stay "initial".
	c.Receive(errResp(cmds[0].ID, "draft_conflict", "conflict"))
	if doneErr == nil || c.Draft != "initial" {
		t.Fatalf("after conflict: err=%v draft=%q", doneErr, c.Draft)
	}
	// Retry and ACK: c.Draft updates post-ACK.
	doneErr = errors.New("unset")
	cmds, err = c.SaveDraft(sid, "confirmed edit", c.DraftBase(sid), "w2", func(e error) { doneErr = e })
	if err != nil {
		t.Fatal(err)
	}
	c.Receive(resp(cmds[0].ID, nil))
	if doneErr != nil || c.Draft != "confirmed edit" {
		t.Fatalf("after ACK: err=%v draft=%q", doneErr, c.Draft)
	}
}

func TestQuotaAndLoginEdgeCases(t *testing.T) {
	// [L1] SetQuota works even when EngineQuotas is nil.
	c := &Client{}
	c.SetQuota("engine:grok", proto.AccountQuota{RemainingPct: 50})
	if q := c.Quota("engine:grok"); q == nil || q.RemainingPct != 50 {
		t.Fatalf("SetQuota on nil EngineQuotas failed: %+v", q)
	}

	// [H4] Non-Codex EventQuota push triggers ReadQuota.
	c = New("")
	c.Phase = Ready
	b, _ := json.Marshal(proto.QuotaUpdate{Account: "engine:grok", Quota: proto.AccountQuota{RemainingPct: 44}})
	cmds := c.Receive(proto.Frame{Type: proto.FrameEvent, Event: &proto.Event{Type: proto.EventQuota, Data: b}})
	if len(cmds) != 1 || cmds[0].Method != proto.MethodQuota {
		t.Fatalf("expected non-Codex quota push to trigger ReadQuota, got %+v", cmds)
	}

	// [H4] EventAccounts during Syncing still triggers listAccounts.
	c.Phase = Syncing
	cmds = c.Receive(proto.Frame{Type: proto.FrameEvent, Event: &proto.Event{Type: proto.EventAccounts}})
	if len(cmds) != 1 || cmds[0].Method != proto.MethodAccounts {
		t.Fatalf("expected EventAccounts during Syncing to trigger listAccounts, got %+v", cmds)
	}

	// [H4] Completed Login after CancelLogin still bumps accountEpoch, invalidates quota, and updates Accounts.
	c.Phase = Ready
	oldAcc := proto.Account{ID: "openai", Provider: "openai", Email: "old@example.invalid"}
	c.keepAccounts([]proto.Account{oldAcc})
	c.Accounts[0].Quota = &proto.AccountQuota{RemainingPct: 20}
	staleList := c.listAccounts()
	loginCmds, err := c.Login(proto.Login{Provider: "openai"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.CancelLogin(); err != nil {
		t.Fatal(err)
	}
	newAcc := proto.Account{ID: "openai", Provider: "openai", Email: "new@example.invalid"}
	c.Receive(resp(loginCmds[0].ID, newAcc))
	// Stale listAccounts response arriving later must be ignored because accountEpoch bumped.
	c.Receive(resp(staleList.ID, []proto.Account{oldAcc}))
	if len(c.Accounts) != 1 || c.Accounts[0].Email != "new@example.invalid" || c.Accounts[0].Quota != nil {
		t.Fatalf("login completion after CancelLogin did not update identity/invalidate quota: %+v", c.Accounts)
	}
}

func TestContinuePromptLeavesDraftImagesUntouched(t *testing.T) {
	c, _ := connected(t, []proto.Event{})
	c.DraftImages = []proto.Image{{ID: "img1", Name: "shot.png", MediaType: "image/png", Data: []byte("png")}}
	cmds, err := c.ContinuePrompt(locales.ContinuePrompt())
	if err != nil {
		t.Fatal(err)
	}
	p := params[proto.Prompt](t, cmds[0])
	if len(p.Images) != 0 {
		t.Fatalf("ContinuePrompt attached DraftImages: %+v", p.Images)
	}
	if len(c.DraftImages) != 1 || c.DraftImages[0].ID != "img1" {
		t.Fatalf("ContinuePrompt mutated DraftImages: %+v", c.DraftImages)
	}
}
