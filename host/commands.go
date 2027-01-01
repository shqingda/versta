package host

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/shqingda/versta/host/preview"
	ws "github.com/shqingda/versta/host/workspace"
	"github.com/shqingda/versta/proto"
)

// ErrNotHere is Handle's answer to a command that is the kernel's.
var ErrNotHere = errors.New("host: not a command of the host")

// Run decodes a command's parameters and answers it with fn.
func Run[T any](cmd proto.Command, fn func(T) (any, error)) (any, error) {
	var p T
	if len(cmd.Params) > 0 {
		if err := json.Unmarshal(cmd.Params, &p); err != nil {
			return nil, proto.Errorf("bad_request", "%s: %v", cmd.Method, err)
		}
	}
	return fn(p)
}

// Handle answers the commands that need no model, the same for every
// kernel, and others with ErrNotHere.
func (h *Host) Handle(ctx context.Context, cmd proto.Command) (any, error) {
	switch cmd.Method {
	case proto.MethodBackup:
		return Run(cmd, func(p proto.BackupFile) (any, error) { return nil, h.backup(ctx, p) })
	case proto.MethodRestore:
		return Run(cmd, func(p proto.BackupFile) (any, error) { return h.restore(ctx, p) })
	case proto.MethodSettings:
		return h.Settings(ctx)
	case proto.MethodAutomationHistory:
		return Run(cmd, func(q proto.AutomationQuery) (any, error) { return h.Store.AutomationHistory(ctx, q) })
	case proto.MethodAutomationList:
		return h.ListAutomations(ctx)
	case proto.MethodPreviewState:
		return previewProto(preview.Default.State()), nil
	case proto.MethodPreviewOpen:
		return Run(cmd, func(p proto.PreviewRequest) (any, error) {
			snap, err := preview.Default.Open(ctx, p.URL)
			return previewProto(snap), err
		})
	case proto.MethodFilesFind:
		return Run(cmd, func(p proto.FilesQuery) (any, error) {
			if p.Limit <= 0 {
				p.Limit = 20
			}
			return ws.Match(withDirs(listed(ctx, p.Cwd)), p.Query, p.Limit), nil
		})
	case proto.MethodSessionFlag:
		return Run(cmd, func(p proto.SessionFlag) (any, error) { return h.Flag(ctx, p) })
	case proto.MethodPanelState:
		return Run(cmd, func(p proto.PanelState) (any, error) { return h.Store.PanelState(ctx, p) })
	case proto.MethodDraftSet:
		return Run(cmd, func(p proto.DraftSet) (any, error) { return nil, h.SetDraft(ctx, p) })
	case proto.MethodEvents:
		return Run(cmd, func(p proto.EventsQuery) (any, error) { return h.Events(ctx, p) })
	case proto.MethodSearch:
		return Run(cmd, func(p proto.SearchQuery) (any, error) { return h.Search(ctx, p) })
	case proto.MethodSetSettings:
		return Run(cmd, func(p proto.Settings) (any, error) { return h.SetSettings(ctx, p) })
	case proto.MethodAutomationUpsert:
		return Run(cmd, func(p proto.Automation) (any, error) { return h.UpsertAutomation(ctx, p) })
	case proto.MethodAutomationDelete:
		return Run(cmd, func(p proto.AutomationID) (any, error) { return nil, h.DeleteAutomation(ctx, p.ID) })
	case proto.MethodAutomationRun:
		return Run(cmd, func(p proto.AutomationID) (any, error) { return h.RunAutomationNow(ctx, p.ID) })
	case proto.MethodMCPList:
		return Run(cmd, func(p proto.MCPQuery) (any, error) { return h.MCPList(ctx, p) })
	case proto.MethodMCPLogin:
		return Run(cmd, func(p proto.MCPRef) (any, error) { return h.MCPLogin(ctx, p) })
	case proto.MethodMCPRetry:
		return Run(cmd, func(p proto.MCPRef) (any, error) { return h.MCPRetry(ctx, p) })
	case proto.MethodMCPTrust:
		return Run(cmd, func(p proto.MCPTrust) (any, error) { return h.MCPTrust(ctx, p) })
	case proto.MethodMCPSave:
		return Run(cmd, func(p proto.MCPSave) (any, error) { return h.MCPSave(ctx, p) })
	case proto.MethodMCPRemove:
		return Run(cmd, func(p proto.MCPRemove) (any, error) { return h.MCPRemove(ctx, p) })
	case proto.MethodSkillSave:
		return Run(cmd, func(p proto.SkillSave) (any, error) { return h.SkillSave(ctx, p) })
	case proto.MethodSkillToggle:
		return Run(cmd, func(p proto.SkillToggle) (any, error) { return h.SkillToggle(ctx, p) })
	case proto.MethodSkillRemove:
		return Run(cmd, func(p proto.SkillRemove) (any, error) { return h.SkillRemove(ctx, p) })
	case proto.MethodHooksList:
		return Run(cmd, func(p proto.HooksQuery) (any, error) { return h.ListHooks(ctx, p.Cwd) })
	case proto.MethodHooksTrust:
		return Run(cmd, func(p proto.HookTrust) (any, error) { return h.TrustHook(ctx, p) })
	case proto.MethodHooksSave:
		return Run(cmd, func(p proto.HooksSave) (any, error) { return h.SaveHooks(ctx, p) })
	case proto.MethodPluginList:
		return Run(cmd, func(p proto.HooksQuery) (any, error) { return h.ListPlugins(ctx, p.Cwd) })
	case proto.MethodPluginInstall:
		return Run(cmd, func(p proto.PluginInstall) (any, error) { return h.InstallPlugin(ctx, p) })
	case proto.MethodPluginToggle:
		return Run(cmd, func(p proto.PluginToggle) (any, error) { return h.TogglePlugin(ctx, p) })
	case proto.MethodPluginRemove:
		return Run(cmd, func(p proto.PluginRemove) (any, error) { return h.RemovePlugin(ctx, p) })
	case proto.MethodWorkspace:
		return Run(cmd, func(p proto.WorkspaceQuery) (any, error) {
			w, err := workspace(ctx, p.Cwd)
			if err == nil && p.SessionID != "" && h.Store != nil {
				w.LastCheck, err = h.Store.LastRevisionCheck(ctx, p.SessionID, p.Cwd)
			}
			return w, err
		})
	case proto.MethodReadPR:
		return Run(cmd, func(p proto.PRQuery) (any, error) { return lookupPR(ctx, p) })
	case proto.MethodWorkspaceDiff:
		return Run(cmd, func(p proto.WorkspaceQuery) (any, error) { return workspaceDiff(ctx, p) })
	case proto.MethodTestCommit:
		return Run(cmd, func(p proto.CommitTest) (any, error) { return h.checkRevision(ctx, p) })
	case proto.MethodCommit:
		return Run(cmd, func(p proto.Commit) (any, error) { return commit(ctx, p) })
	case proto.MethodPush:
		return Run(cmd, func(p proto.WorkspaceQuery) (any, error) { return push(ctx, p) })
	case proto.MethodCreatePR:
		return Run(cmd, func(p proto.CreatePR) (any, error) { return createPR(ctx, p) })
	case proto.MethodCheckout:
		return Run(cmd, func(p proto.Checkout) (any, error) { return checkout(ctx, p) })
	case proto.MethodDiscard:
		return Run(cmd, func(p proto.Discard) (any, error) { return discard(ctx, p) })
	}
	return nil, ErrNotHere
}

func previewProto(s preview.Snapshot) proto.PreviewSnapshot {
	out := proto.PreviewSnapshot{
		URL:        s.URL,
		Title:      s.Title,
		Status:     s.Status,
		Screenshot: s.Screenshot,
		Error:      s.Error,
		UpdatedAt:  s.UpdatedAt,
	}
	for _, c := range s.Console {
		out.Console = append(out.Console, proto.PreviewConsoleEntry{
			Level:  c.Level,
			Text:   c.Text,
			Source: c.Source,
			Line:   c.Line,
		})
	}
	for _, n := range s.Network {
		out.Network = append(out.Network, proto.PreviewNetworkEntry{
			URL:    n.URL,
			Status: n.Status,
			Method: n.Method,
			Error:  n.Error,
		})
	}
	return out
}
