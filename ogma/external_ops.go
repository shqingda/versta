package ogma

import (
	"cmp"
	"context"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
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

// transcriptPage is how many messages externalTranscript reads at a time.
const transcriptPage = 64

// externalTranscript is the end of the conversation after since and before
// beforeSeq (0: to the end) in at most maxBytes. What does not fit is left out
// from the start: the latest messages matter most. It reads from the end back,
// and no further than what fits.
func (s *Server) externalTranscript(ctx context.Context, sessionID string, since, beforeSeq int64, maxBytes int) string {
	text, _ := s.externalTranscriptCut(ctx, sessionID, since, beforeSeq, maxBytes)
	return text
}

// How much of a conversation goes along, in bytes, when an agent has to go on
// without its own record of it. These agents' models read well over 100,000
// tokens: a few pages would make them forget most of a long session.
const (
	carriedTranscript   = 200_000
	compactedTranscript = 48_000 // for agents that cannot compact by themselves
)

// carried is the conversation as an agent starting afresh is told of it,
// which says so when its beginning is left out.
func (s *Server) carried(ctx context.Context, sessionID string, beforeSeq int64) string {
	text, cut := s.externalTranscriptCut(ctx, sessionID, 0, beforeSeq, carriedTranscript)
	if cut {
		text = "[Earlier messages are left out.]\n" + text
	}
	return text
}

func (s *Server) externalTranscriptCut(ctx context.Context, sessionID string, since, beforeSeq int64, maxBytes int) (text string, cut bool) {
	before := beforeSeq
	if before <= 0 {
		before = math.MaxInt64
	}
	var parts []string // the latest first
	size := 0
read:
	for {
		evs, err := s.opts.Store.EventsBefore(ctx, sessionID, before, transcriptPage, proto.EventMessage)
		if err != nil {
			return "", false
		}
		for _, ev := range slices.Backward(evs) {
			if ev.Seq <= since {
				break read
			}
			before = ev.Seq
			var m proto.Message
			if json.Unmarshal(ev.Data, &m) != nil {
				continue
			}
			plain := strings.TrimSpace(m.PlainText())
			if plain == "" {
				continue
			}
			line := string(m.Role) + ": " + plain + "\n"
			if size+len(line) <= maxBytes {
				parts = append(parts, line)
				size += len(line)
				continue
			}
			// Of the message that only fits in part, its end.
			cut = true
			head := string(m.Role) + ": ..."
			if room := maxBytes - size - len(head); room > 32 {
				body := plain + "\n"
				from := len(body) - room
				for from < len(body) && !utf8.RuneStart(body[from]) {
					from++
				}
				parts = append(parts, head+body[from:])
			}
			break read
		}
		if len(evs) < transcriptPage {
			break
		}
	}
	slices.Reverse(parts)
	return strings.TrimSpace(strings.Join(parts, "")), cut
}

var grokCompactAt = regexp.MustCompile(`(?m)^\s*auto_compact_threshold_percent\s*=\s*(\d+)`)

// compactAt is the size from which an agent sums up its earlier messages by
// itself, 0 where it is not known.
func compactAt(engine string, window int) int {
	if engine != "grok" {
		return 0
	}
	percent := 85 // Grok's default
	home, _ := os.UserHomeDir()
	config, _ := os.ReadFile(filepath.Join(cmp.Or(os.Getenv("GROK_HOME"), filepath.Join(home, ".grok")), "config.toml"))
	if m := grokCompactAt.FindSubmatch(config); m != nil {
		if n, _ := strconv.Atoi(string(m[1])); n > 0 && n <= 100 {
			percent = n
		}
	}
	return window * percent / 100
}

func (s *Server) externalContextUsage(ctx context.Context, x store.Session) proto.ContextUsage {
	window := externalContextWindow(x.Engine, x.Model)
	if used, size := s.codexContext(x.ID); size > 0 {
		// Codex says itself how full the model's context is.
		return proto.ContextUsage{Window: size, Used: used, Messages: used, CompactAt: size * 90 / 100}
	}
	if said := s.contextSaid(ctx, x.ID); said.Context > 0 {
		if said.Window > 0 {
			window = said.Window
		}
		return proto.ContextUsage{Window: window, Used: said.Context, Messages: said.Context, CompactAt: compactAt(x.Engine, window)}
	}
	// A compaction's summary stands for everything before it.
	var msgTok, toolTok, imgTok int
	var from int64
	if last, err := s.opts.Store.EventsBefore(ctx, x.ID, math.MaxInt64, 1, proto.EventCompaction); err == nil && len(last) == 1 {
		var cp proto.Compaction
		if json.Unmarshal(last[0].Data, &cp) == nil {
			from, msgTok = last[0].Seq, estimateTokens(cp.Summary)
		}
	}
	evs, err := s.opts.Store.Events(ctx, x.ID, from, 0, proto.EventMessage, proto.EventToolStart, proto.EventToolEnd)
	if err != nil {
		return proto.ContextUsage{Window: window, CompactAt: compactAt(x.Engine, window)}
	}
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
		CompactAt: compactAt(x.Engine, window),
	}
}

// holds takes what the agent says its context holds: it may have compacted
// it, so the messages kept here tell too much.
func (t *externalTurn) holds(used, window int) {
	if used <= 0 || used == t.context.Context {
		return
	}
	// It has summed up its earlier messages, which agents do without a word.
	before := t.context
	if before.Context == 0 {
		before = t.before
	}
	size := cmp.Or(window, before.Window, externalContextWindow(t.x.Engine, t.x.Model))
	if before.Context >= size/2 && used < before.Context*6/10 {
		_ = t.s.host.Record(context.Background(), t.x.ID, proto.EventAgentCompacted, struct{}{})
	}
	t.context.Input, t.context.Context = used, used
	t.context.Window = cmp.Or(window, before.Window)
	t.s.host.Stream(t.x.ID, proto.EventUsage, t.context)
}

// contextSaid is what the agent last said its context holds, since the last
// compaction by Versta.
func (s *Server) contextSaid(ctx context.Context, id string) (said proto.Usage) {
	evs, err := s.opts.Store.EventsBefore(ctx, id, math.MaxInt64, 20, proto.EventUsage, proto.EventCompaction)
	if err != nil {
		return said
	}
	for _, ev := range slices.Backward(evs) {
		var u proto.Usage
		if ev.Type == proto.EventCompaction {
			break
		}
		if json.Unmarshal(ev.Data, &u) == nil && u.Context > 0 {
			return u
		}
	}
	return said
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
		cctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
		defer cancel()
		if err := s.compactCodex(cctx, x); err != nil {
			return err
		}
		return s.host.Record(ctx, x.ID, proto.EventCompaction, proto.Compaction{
			Summary: locales.CodexCompacted(),
			Asked:   true,
		})
	}
	if x.Engine == "pi" && x.RemoteID != "" {
		cctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
		defer cancel()
		summary, err := s.compactPi(cctx, x, strings.TrimSpace(focus))
		if err != nil && strings.Contains(err.Error(), "Nothing to compact") {
			return proto.Errorf("bad_request", "nothing to compact yet")
		}
		if err != nil {
			return err
		}
		return s.host.Record(ctx, x.ID, proto.EventCompaction, proto.Compaction{Summary: summary, Asked: true})
	}
	transcript := s.externalTranscript(ctx, x.ID, 0, 0, compactedTranscript)
	if transcript == "" {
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
	if thread := s.forkCodex(ctx, x); thread != "" {
		// Codex copies the thread whole: tool calls, reasoning and all.
		_ = s.opts.Store.SetRemoteID(ctx, newID, thread)
	} else if transcript := s.carried(ctx, x.ID, 0); transcript != "" {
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

	transcript := s.carried(ctx, x.ID, p.TurnSeq)
	if p.Action == "summarize_before" {
		if transcript == "" {
			return proto.RewindResult{}, proto.Errorf("bad_request", "nothing to compact yet")
		}
		// What came before is cut short, and the turns since stay whole: the
		// agent goes on with that in a session of its own.
		before := s.externalTranscript(ctx, x.ID, 0, p.TurnSeq, compactedTranscript/4)
		since := s.externalTranscript(ctx, x.ID, p.TurnSeq, 0, carriedTranscript)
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
		afterTranscript := s.externalTranscript(ctx, x.ID, 0, 0, compactedTranscript)
		if afterTranscript != "" {
			_ = s.opts.Store.SetSetting(ctx, store.HistorySeedKey(x.ID), []byte(afterTranscript))
		}
	} else if transcript != "" {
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
