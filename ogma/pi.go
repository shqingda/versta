package ogma

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/shqingda/versta/proto"
)

// pi runs one turn against Pi's dedicated JSON-RPC protocol (`pi --mode rpc`).
// Session continuity uses `--session <sessionFile>` persisted in RemoteID.
func (t *externalTurn) pi(ctx context.Context, text string, images []proto.Image) error {
	if t.x.RemoteID != "" && filepath.IsAbs(t.x.RemoteID) {
		if _, err := os.Stat(t.x.RemoteID); errors.Is(err, os.ErrNotExist) {
			// Pi would start an empty session in its place.
			if text, err = t.startOver(ctx, text); err != nil {
				return err
			}
		}
	}
	args := []string{"--mode", "rpc"}
	if t.x.Effort != "" {
		args = append(args, "--thinking", t.x.Effort)
	}
	if t.x.RemoteID != "" {
		args = append(args, "--session", t.x.RemoteID)
	}
	cmd := exec.CommandContext(ctx, t.path, args...)
	cmd.Dir = t.x.Cwd
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	// Only a stop kills the whole group, as in codex.
	killsGroup(cmd, out)
	if err = cmd.Start(); err != nil {
		return err
	}
	defer func() { _ = in.Close(); _ = cmd.Process.Kill(); _ = cmd.Wait() }()

	enc := json.NewEncoder(in)
	send := func(req map[string]any) error { return enc.Encode(req) }

	// Query initial state to learn sessionFile and model.
	if err = send(map[string]any{"id": "1", "type": "get_state"}); err != nil {
		return err
	}

	promptText := text
	for _, img := range images {
		if !img.IsImage() {
			promptText += "\n\n" + formatFileAttachment(img)
		}
	}
	if t.x.Agent == proto.AgentPlan {
		promptText = "[Read-only plan mode: do not edit files or execute mutating tools; propose a plan only.]\n\n" + promptText
	} else if t.x.Agent == proto.AgentGoal {
		promptText = "[Goal mode: keep working step by step until all requirements are verified and complete.]\n\n" + promptText
	}

	sc := bufio.NewScanner(out)
	sc.Buffer(nil, proto.MaxLine)
	var failed error // how the latest model call ended
	for sc.Scan() {
		var ev struct {
			ID          string `json:"id"`
			Type        string `json:"type"`
			Success     *bool  `json:"success"`
			Error       string `json:"error"`
			Delta       string `json:"delta"`
			Text        string `json:"text"`
			SessionFile string `json:"sessionFile"`
			Data        struct {
				SessionFile string `json:"sessionFile"`
			} `json:"data"`
			ToolCallID string         `json:"toolCallId"`
			ToolName   string         `json:"toolName"`
			Args       map[string]any `json:"args"`
			IsError    bool           `json:"isError"`
			Result     struct {
				Content json.RawMessage `json:"content"`
			} `json:"result"`
			Update struct {
				Type  string `json:"type"`
				Delta string `json:"delta"`
			} `json:"assistantMessageEvent"`
			Message struct {
				Role         string `json:"role"`
				StopReason   string `json:"stopReason"`
				ErrorMessage string `json:"errorMessage"`
			} `json:"message"`
			WillRetry bool `json:"willRetry"`
		}
		if err = json.Unmarshal(sc.Bytes(), &ev); err != nil {
			continue
		}
		if ev.Error != "" {
			return errors.New("Pi: " + ev.Error)
		}
		if ev.ID == "1" {
			sf := ev.SessionFile
			if sf == "" {
				sf = ev.Data.SessionFile
			}
			if sf != "" && sf != t.x.RemoteID {
				if err = t.s.opts.Store.SetRemoteID(ctx, t.x.ID, sf); err != nil {
					return err
				}
			}
			req := map[string]any{"id": "2", "type": "prompt", "message": promptText}
			if t.x.Model != "" {
				req["model"] = t.x.Model
			}
			if err = send(req); err != nil {
				return err
			}
			continue
		}
		if ev.ID == "2" {
			if ev.Success != nil && !*ev.Success {
				return errors.New("Pi rejected prompt")
			}
			t.acceptPrompt()
			continue
		}
		switch ev.Type {
		case "message_start":
			t.newMessage()
		case "message_update":
			switch ev.Update.Type {
			case "text_delta":
				t.delta(ev.Update.Delta)
			case "thinking_delta":
				t.think(ev.Update.Delta)
			}
		case "tool_execution_start":
			name, args := knownTool(ev.ToolName, ev.Args)
			t.step(ev.ToolCallID, name, args)
		case "tool_execution_end":
			t.stepEnd(ev.ToolCallID, blockText(ev.Result.Content), ev.IsError)
		case "message_end":
			if ev.Message.Role == "assistant" {
				failed = nil
				if ev.Message.StopReason == "error" {
					failed = errors.New("Pi: " + or(ev.Message.ErrorMessage, "the model call failed"))
				}
			}
		case "agent_end":
			// A turn_end is one model call; tools and more calls may follow.
			if !ev.WillRetry {
				return failed
			}
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return sc.Err()
}

// ReadPiHistory reads a Pi v2/v3 JSONL session file read-only with strict
// path, file-size (10 MiB), and record limits. Never mutates the source file.
func ReadPiHistory(sessionFile, allowedDir string) (NativeThreadDetail, error) {
	var detail NativeThreadDetail
	clean, err := filepath.Abs(sessionFile)
	if err != nil {
		return detail, err
	}
	if allowedDir != "" {
		base, err := filepath.Abs(allowedDir)
		if err != nil {
			return detail, err
		}
		rel, err := filepath.Rel(base, clean)
		if err != nil || strings.HasPrefix(rel, "..") {
			return detail, errors.New("Pi history file is outside allowed directory")
		}
	}
	fi, err := os.Stat(clean)
	if err != nil {
		return detail, err
	}
	if fi.IsDir() || fi.Size() > 10<<20 {
		return detail, errors.New("Pi history file is invalid or exceeds 10 MiB")
	}
	f, err := os.Open(clean)
	if err != nil {
		return detail, err
	}
	defer f.Close()

	detail.Thread = NativeThread{
		Engine: "pi",
		ID:     clean,
		Title:  strings.TrimSuffix(filepath.Base(clean), filepath.Ext(clean)),
	}
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 2<<20)
	const maxRecords = 5000
	count := 0
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		count++
		if count > maxRecords {
			return detail, errors.New("Pi history exceeds record limit")
		}
		var rec struct {
			Type    string `json:"type"`
			Role    string `json:"role"`
			Text    string `json:"text"`
			Content string `json:"content"`
			Summary string `json:"summary"`
			Cwd     string `json:"cwd"`
			Title   string `json:"title"`
			At      int64  `json:"timestamp"`
		}
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			return detail, fmt.Errorf("corrupt Pi history at line %d: %w", count, err)
		}
		if rec.Cwd != "" && detail.Thread.Cwd == "" {
			detail.Thread.Cwd = rec.Cwd
		}
		if rec.Title != "" {
			detail.Thread.Title = rec.Title
		}
		body := rec.Text
		if body == "" {
			body = rec.Content
		}
		if body == "" && rec.Summary != "" {
			body = "[Compaction Summary]\n" + rec.Summary
		}
		if body == "" {
			continue
		}
		role := rec.Role
		if role == "" {
			if rec.Type == "user" {
				role = "user"
			} else {
				role = "assistant"
			}
		}
		detail.Messages = append(detail.Messages, NativeMessage{Role: role, Text: body, At: rec.At})
	}
	return detail, sc.Err()
}
