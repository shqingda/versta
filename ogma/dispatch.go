package ogma

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/shqingda/versta/host"
	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/proto"
)

// 命令分发和回执。先看是不是内核自己的命令，剩下的交给 host。

func asProtoError(err error) *proto.Error {
	var pe *proto.Error
	if errors.As(err, &pe) {
		return pe
	}
	return proto.Errorf("internal", "%v", err)
}

// mutations are the commands whose outcome a client asks for after it lost
// the answer (receipt.get).
var mutations = map[string]bool{
	proto.MethodWorktrees: true, proto.MethodPlanAction: true, proto.MethodSessionCreate: true, proto.MethodSessionUpdate: true, proto.MethodSessionDelete: true,
	proto.MethodSessionFork: true, proto.MethodSessionRetitle: true, proto.MethodPrompt: true,
	proto.MethodQueueEdit: true, proto.MethodSideAsk: true, proto.MethodRewind: true, proto.MethodShell: true,
	proto.MethodCancel: true, proto.MethodApprovalRespond: true,
	proto.MethodChangesRevert: true, proto.MethodChangesRedo: true, proto.MethodChangesRevertHunk: true, proto.MethodChangesRedoHunk: true,
}

// keepReceipt records that a mutation was received; the function returned
// records what became of it, before the answer is sent. Once a command is
// answered "unknown" to receipt.get, it was never carried out.
func (s *Server) keepReceipt(ctx context.Context, cmd proto.Command) func(error) {
	if cmd.ID == "" || !mutations[cmd.Method] {
		return func(error) {}
	}
	var ref proto.SessionRef
	_ = json.Unmarshal(cmd.Params, &ref)
	ctx = context.WithoutCancel(ctx)
	r := store.Receipt{ID: cmd.ID, SessionID: ref.SessionID, Method: cmd.Method, Status: "accepted"}
	_ = s.opts.Store.PutReceipt(ctx, r)
	return func(err error) {
		r.Status = "completed"
		if err != nil {
			r.Status, r.Error = "failed", asProtoError(err).Message
		}
		_ = s.opts.Store.PutReceipt(ctx, r)
	}
}

func (s *Server) handle(ctx context.Context, cmd proto.Command) (any, error) {
	s.touchActivity()
	switch cmd.Method {
	case proto.MethodReadPlan:
		return host.Run(cmd, func(p proto.SessionRef) (any, error) { return s.readPlan(ctx, p.SessionID) })
	case proto.MethodPlanAction:
		return host.Run(cmd, func(p proto.PlanAction) (any, error) { return nil, s.planAction(ctx, p, cmd.ID) })
	case proto.MethodInitialize:
		return proto.Hello{Version: proto.Version, Instance: s.Instance()}, nil
	case proto.MethodSessionList:
		return s.listSessions(ctx)
	case proto.MethodSessionGet:
		return host.Run(cmd, func(p proto.SessionRef) (any, error) { return s.getSession(ctx, p.SessionID) })
	case proto.MethodSessionCreate:
		return host.Run(cmd, func(p proto.SessionCreate) (any, error) { return s.createSession(ctx, p) })
	case proto.MethodWorktrees:
		return host.Run(cmd, func(a proto.WorktreeAction) (any, error) {
			x, err := s.host.Session(ctx, a.SessionID)
			if err != nil {
				return nil, err
			}
			if a.Action != "preview" {
				if ls := s.live(x.ID); ls != nil {
					release, err := s.hold(ls)
					if err != nil {
						return nil, err
					}
					defer release()
				}
			}
			return s.host.ReviewWorktrees(ctx, x, a)
		})
	case proto.MethodSessionUpdate:
		return host.Run(cmd, func(p proto.SessionUpdate) (any, error) { return s.updateSession(ctx, p) })
	case proto.MethodSessionDelete:
		return host.Run(cmd, func(p proto.SessionRef) (any, error) { return nil, s.deleteSession(ctx, p.SessionID) })
	case proto.MethodSessionFork:
		return host.Run(cmd, func(p proto.SessionRef) (any, error) { return s.forkSession(ctx, p.SessionID) })
	case proto.MethodSessionRetitle:
		return host.Run(cmd, func(p proto.SessionRef) (any, error) { return s.retitleSession(ctx, p.SessionID) })
	case proto.MethodPrompt:
		return host.Run(cmd, func(p proto.Prompt) (any, error) {
			result, err := s.prompt(ctx, p, cmd.ID)
			if err == nil && len(p.Images) > 0 {
				_ = s.opts.Store.ClearSentImages(ctx, p.SessionID, p.Images)
			}
			return result, err
		})
	case proto.MethodQueueEdit:
		return host.Run(cmd, func(p proto.QueueEdit) (any, error) { return nil, s.editQueue(ctx, p) })
	case proto.MethodSideAsk:
		return host.Run(cmd, func(p proto.SideAsk) (any, error) { return s.sideAsk(ctx, p) })
	case proto.MethodContextUsage:
		return host.Run(cmd, func(p proto.SessionRef) (any, error) { return s.contextUsage(ctx, p.SessionID) })
	case proto.MethodRewind:
		return host.Run(cmd, func(p proto.Rewind) (any, error) { return s.rewindSession(ctx, p) })
	case proto.MethodChangesList:
		return host.Run(cmd, func(p proto.SessionRef) (any, error) { return s.changesList(ctx, p.SessionID) })
	case proto.MethodChangesDiff:
		return host.Run(cmd, func(p proto.ChangeQuery) (any, error) { return s.changesDiff(ctx, p) })
	case proto.MethodChangesRevert:
		return host.Run(cmd, func(p proto.ChangeQuery) (any, error) { return s.changesApply(ctx, p, false) })
	case proto.MethodChangesRedo:
		return host.Run(cmd, func(p proto.ChangeQuery) (any, error) { return s.changesApply(ctx, p, true) })
	case proto.MethodChangesRevertHunk:
		return host.Run(cmd, func(p proto.HunkQuery) (any, error) { return s.changesRevertHunk(ctx, p) })
	case proto.MethodChangesRedoHunk:
		return host.Run(cmd, func(p proto.ChangeQuery) (any, error) { return s.changesRedoHunk(ctx, p) })
	case proto.MethodCancel:
		return host.Run(cmd, func(p proto.SessionRef) (any, error) { return nil, s.cancel(ctx, p.SessionID) })
	case proto.MethodApprovalRespond:
		return host.Run(cmd, func(p proto.ApprovalAnswer) (any, error) { return nil, s.answerApproval(ctx, p) })
	case proto.MethodProviders:
		return s.listProviders(ctx)
	case proto.MethodQuota:
		return host.Run(cmd, func(p proto.AccountRef) (any, error) { return s.accountQuota(ctx, p.Account) })
	case proto.MethodAccounts:
		return s.listAccounts(ctx)
	case proto.MethodModels:
		return host.Run(cmd, func(p proto.ModelsQuery) (any, error) { return s.listModels(ctx, p.Account) })
	case proto.MethodLogin:
		return host.Run(cmd, func(p proto.Login) (any, error) { return s.login(ctx, p) })
	case proto.MethodLoginCancel:
		s.cancelLogin()
		return struct{}{}, nil
	case proto.MethodLogout:
		return host.Run(cmd, func(p proto.AccountRef) (any, error) { return struct{}{}, s.logout(ctx, p.Account) })
	case proto.MethodSetSettings:
		return host.Run(cmd, func(p proto.Settings) (any, error) { return s.setSettings(ctx, p) })
	case proto.MethodShell:
		return host.Run(cmd, func(p proto.ShellRun) (any, error) { return nil, s.runShell(ctx, p) })
	case proto.MethodCommitMessage:
		return host.Run(cmd, func(p proto.CommitMessageQuery) (any, error) { return s.commitMessage(ctx, p) })
	}
	result, err := s.host.Handle(ctx, cmd)
	if errors.Is(err, host.ErrNotHere) {
		return nil, proto.Errorf("bad_request", "unsupported method %q", cmd.Method)
	}
	if err == nil {
		switch cmd.Method {
		case proto.MethodSkillSave, proto.MethodSkillToggle, proto.MethodSkillRemove,
			proto.MethodHooksSave,
			proto.MethodPluginInstall, proto.MethodPluginToggle, proto.MethodPluginRemove:
			s.reloadResourcesAsync()
		}
	}
	return result, err
}
