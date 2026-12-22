package ogma

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/shqingda/versta/host"
	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

func estimateTokens(text string) int {
	if text == "" {
		return 0
	}
	// Blend byte length and rune count so both ASCII and CJK estimate closely.
	n := (len(text) + len([]rune(text))*2) / 6
	if n < 1 {
		return 1
	}
	return n
}

func externalContextWindow(engine, model string) int {
	m := strings.ToLower(model)
	switch {
	case strings.Contains(m, "gemini-2.5"), strings.Contains(m, "gemini-3"):
		return 1_000_000
	case strings.Contains(m, "gpt-6"), strings.Contains(m, "gpt-5.4"), strings.Contains(m, "gpt-5.3"):
		return 400_000
	case strings.Contains(m, "grok-4"):
		return 256_000
	case strings.Contains(m, "claude"):
		return 200_000
	case engine == "grok":
		return 256_000
	case engine == "codex":
		return 200_000
	default:
		return 200_000
	}
}

// externalTranscriptBefore is the end of the conversation before beforeSeq (0:
// all of it) in at most maxBytes, and how many messages there are. What does
// not fit is left out from the start: the latest messages matter most.
func (s *Server) externalTranscriptBefore(ctx context.Context, sessionID string, beforeSeq int64, maxBytes int) (string, int) {
	return s.externalTranscript(ctx, sessionID, 0, beforeSeq, maxBytes)
}

// externalTranscript is externalTranscriptBefore for the messages after since.
func (s *Server) externalTranscript(ctx context.Context, sessionID string, since, beforeSeq int64, maxBytes int) (string, int) {
	evs, err := s.opts.Store.Events(ctx, sessionID, since, 0, proto.EventMessage)
	if err != nil {
		return "", 0
	}
	var lines []string
	for _, ev := range evs {
		if beforeSeq > 0 && ev.Seq >= beforeSeq {
			continue
		}
		var m proto.Message
		if json.Unmarshal(ev.Data, &m) != nil {
			continue
		}
		if plain := strings.TrimSpace(m.PlainText()); plain != "" {
			lines = append(lines, string(m.Role)+": "+plain+"\n")
		}
	}
	first, size := len(lines), 0
	for first > 0 && (maxBytes <= 0 || size+len(lines[first-1]) <= maxBytes) {
		first--
		size += len(lines[first])
	}
	var sb strings.Builder
	if first > 0 {
		// Of the message that only fits in part, its end.
		role, body, _ := strings.Cut(lines[first-1], ": ")
		head := role + ": ..."
		if room := maxBytes - size - len(head); room > 32 {
			cut := len(body) - room
			for cut < len(body) && !utf8.RuneStart(body[cut]) {
				cut++
			}
			sb.WriteString(head + body[cut:])
		}
	}
	for _, line := range lines[first:] {
		sb.WriteString(line)
	}
	return strings.TrimSpace(sb.String()), len(lines)
}

func (s *Server) externalContextUsage(ctx context.Context, x store.Session) proto.ContextUsage {
	window := externalContextWindow(x.Engine, x.Model)
	evs, err := s.opts.Store.Events(ctx, x.ID, 0, 0)
	if err != nil {
		return proto.ContextUsage{Window: window, CompactAt: window * 75 / 100}
	}
	var msgTok, toolTok, imgTok int
	for _, ev := range evs {
		switch ev.Type {
		case proto.EventMessage:
			var m proto.Message
			if json.Unmarshal(ev.Data, &m) == nil {
				for _, p := range m.Parts {
					if p.Text != "" {
						msgTok += estimateTokens(p.Text)
					}
					if p.ToolCall != nil {
						toolTok += estimateTokens(string(p.ToolCall.Args))
					}
					if p.ToolResult != nil {
						toolTok += estimateTokens(p.ToolResult.Content)
					}
					if p.Image != nil {
						if p.Image.IsImage() {
							imgTok += 1200
						} else {
							msgTok += estimateTokens(string(p.Image.Data))
						}
					}
				}
			}
		case proto.EventToolStart, proto.EventToolEnd:
			toolTok += estimateTokens(string(ev.Data))
		case proto.EventCompaction:
			// After compaction, only count messages from the compaction onward.
			var cp proto.Compaction
			if json.Unmarshal(ev.Data, &cp) == nil {
				msgTok = estimateTokens(cp.Summary)
				toolTok = 0
				imgTok = 0
			}
		}
	}
	if seed, err := s.opts.Store.Setting(ctx, store.HistorySeedKey(x.ID)); err == nil && len(seed) > 0 && msgTok == 0 {
		msgTok = estimateTokens(string(seed))
	}
	sysTok := 0
	if msgTok > 0 || toolTok > 0 || imgTok > 0 {
		sysTok = 2400
	}
	used := sysTok + msgTok + toolTok + imgTok
	return proto.ContextUsage{
		Window:    window,
		Used:      used,
		System:    sysTok,
		Tools:     toolTok,
		Messages:  msgTok,
		Images:    imgTok,
		CompactAt: window * 75 / 100,
	}
}

func (s *Server) compactExternalSession(ctx context.Context, x store.Session, focus string) (retErr error) {
	// Nothing else may run on the session while its conversation is replaced.
	_, ls, err := s.promptSession(ctx, x)
	if err != nil {
		return err
	}
	release, err := s.hold(ls)
	if err != nil {
		return err
	}
	defer release()
	_ = s.host.Record(ctx, x.ID, proto.EventTurnStart, proto.TurnStart{Text: "/compact"})
	defer func() {
		var end proto.TurnEnd
		if retErr != nil {
			end.Error = retErr.Error()
		}
		_ = s.host.Record(context.Background(), x.ID, proto.EventTurnEnd, end)
	}()
	// A Codex thread compacts itself: Codex summarises with the model and
	// the thread goes on, instead of starting over from a cut transcript.
	// thread/compact/start takes no focus, so a focused /compact still
	// takes the transcript path.
	if x.Engine == "codex" && x.RemoteID != "" && strings.TrimSpace(focus) == "" {
		path, err := s.externalPath(ctx, "codex")
		if err != nil {
			return err
		}
		cctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
		defer cancel()
		if err := CodexCompactThread(cctx, path, x.Cwd, x.RemoteID); err != nil {
			return err
		}
		return s.host.Record(ctx, x.ID, proto.EventCompaction, proto.Compaction{
			Summary: locales.CodexCompacted(),
			Asked:   true,
		})
	}
	transcript, count := s.externalTranscriptBefore(ctx, x.ID, 0, 6000)
	if count == 0 {
		return proto.Errorf("bad_request", "nothing to compact yet")
	}
	summary := transcript
	if focus = strings.TrimSpace(focus); focus != "" {
		summary = "Focus: " + focus + "\n\n" + summary
	}
	if err := s.opts.Store.SetSetting(ctx, store.HistorySeedKey(x.ID), []byte(summary)); err != nil {
		return err
	}
	if x.RemoteID != "" {
		_ = s.opts.Store.SetRemoteID(ctx, x.ID, "")
	}
	return s.host.Record(ctx, x.ID, proto.EventCompaction, proto.Compaction{
		Summary: summary,
		Asked:   true,
	})
}

func (s *Server) forkExternalSession(ctx context.Context, x store.Session) (proto.Session, error) {
	newID := host.NewID()
	child := store.Session{
		ID:       newID,
		Title:    x.Title,
		Cwd:      x.Cwd,
		Engine:   x.Engine,
		Model:    x.Model,
		Effort:   x.Effort,
		Mode:     x.Mode,
		Agent:    x.Agent,
		ParentID: x.ID,
	}
	if err := s.opts.Store.CreateSession(ctx, child); err != nil {
		return proto.Session{}, err
	}
	if err := s.copyLog(ctx, x.ID, newID); err != nil {
		return proto.Session{}, err
	}
	if transcript, count := s.externalTranscriptBefore(ctx, x.ID, 0, 12000); count > 0 {
		_ = s.opts.Store.SetSetting(ctx, store.HistorySeedKey(newID), []byte(transcript))
	}
	ps := s.host.SessionProto(ctx, child)
	_ = s.host.Record(ctx, newID, proto.EventSession, ps)
	return ps, nil
}

func (s *Server) retitleExternalSession(ctx context.Context, x store.Session) (proto.Session, error) {
	evs, err := s.opts.Store.Events(ctx, x.ID, 0, 20, proto.EventMessage)
	if err != nil {
		return proto.Session{}, err
	}
	title := ""
	for _, ev := range evs {
		var m proto.Message
		if json.Unmarshal(ev.Data, &m) == nil && m.Role == proto.User {
			plain := strings.Join(strings.Fields(m.PlainText()), " ")
			if plain != "" {
				r := []rune(plain)
				if len(r) > 48 {
					r = r[:48]
				}
				title = string(r)
				break
			}
		}
	}
	x, err = s.retitle(ctx, x, title)
	if err != nil {
		return proto.Session{}, err
	}
	ps := s.host.SessionProto(ctx, x)
	_ = s.host.Record(ctx, x.ID, proto.EventSession, ps)
	return ps, nil
}

func (s *Server) rewindExternalSession(ctx context.Context, x store.Session, p proto.Rewind) (proto.RewindResult, error) {
	if s.isRunning(x.ID) {
		return proto.RewindResult{}, proto.Errorf("conflict", "stop the running turn before rewinding")
	}
	starts, err := s.opts.Store.Events(ctx, x.ID, 0, 0, proto.EventTurnStart)
	if err != nil {
		return proto.RewindResult{}, err
	}
	if len(starts) == 0 {
		return proto.RewindResult{}, proto.Errorf("not_found", "no turns to rewind")
	}
	i := -1
	if p.TurnSeq == 0 {
		i = len(starts) - 1
		p.TurnSeq = starts[i].Seq
	} else {
		i = slices.IndexFunc(starts, func(e store.Event) bool { return e.Seq == p.TurnSeq })
	}
	if i < 0 {
		return proto.RewindResult{}, proto.Errorf("not_found", "no turn %d", p.TurnSeq)
	}
	var start proto.TurnStart
	_ = json.Unmarshal(starts[i].Data, &start)

	out := proto.RewindResult{TurnSeq: p.TurnSeq, Action: p.Action}
	if p.Action == "code" || p.Action == "both" {
		// Never return fake success when no verifiable code snapshot exists.
		return proto.RewindResult{}, proto.Errorf("unsupported", "external agent session has no verifiable code snapshot for turn %d", p.TurnSeq)
	}

	transcript, count := s.externalTranscriptBefore(ctx, x.ID, p.TurnSeq, 12000)
	if p.Action == "summarize_before" {
		if count == 0 {
			return proto.RewindResult{}, proto.Errorf("bad_request", "nothing to compact yet")
		}
		// What came before is cut short, and the turns since stay whole: the
		// agent goes on with that in a session of its own.
		before, _ := s.externalTranscriptBefore(ctx, x.ID, p.TurnSeq, 4000)
		since, _ := s.externalTranscript(ctx, x.ID, p.TurnSeq, 0, 24000)
		summary := strings.TrimSpace(before + "\n" + since)
		if err := s.opts.Store.SetSetting(ctx, store.HistorySeedKey(x.ID), []byte(summary)); err != nil {
			return proto.RewindResult{}, err
		}
		if err := s.opts.Store.SetRemoteID(ctx, x.ID, ""); err != nil {
			return proto.RewindResult{}, err
		}
		return out, s.host.Record(ctx, x.ID, proto.EventCompaction, proto.Compaction{Summary: summary, Partial: true})
	}
	if p.Action == "summarize" {
		afterTranscript, _ := s.externalTranscriptBefore(ctx, x.ID, 0, 8000)
		if afterTranscript != "" {
			_ = s.opts.Store.SetSetting(ctx, store.HistorySeedKey(x.ID), []byte(afterTranscript))
		}
	} else if count > 0 {
		_ = s.opts.Store.SetSetting(ctx, store.HistorySeedKey(x.ID), []byte(transcript))
	} else {
		_ = s.opts.Store.DeleteSetting(ctx, store.HistorySeedKey(x.ID))
	}
	// Reset external thread ID so the next turn continues cleanly from the
	// rewound transcript seed without carrying dropped turns.
	if x.RemoteID != "" {
		_ = s.opts.Store.SetRemoteID(ctx, x.ID, "")
	}
	if err := s.opts.Store.Truncate(ctx, x.ID, p.TurnSeq); err != nil {
		return proto.RewindResult{}, err
	}
	if p.Action == "summarize" {
		_ = s.host.Record(ctx, x.ID, proto.EventCompaction, proto.Compaction{
			Summary: "Conversation summarized from rewind point",
			Partial: true,
		})
	} else {
		out.Prompt = start.Text
	}
	return out, nil
}
