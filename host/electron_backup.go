package host

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/proto"
)

// Only import display data. Native IDs, approvals and tool invocations from
// Electron are not valid actions in the new session.
type archivedAttachment struct {
	ID, Name, Mime string
	Size           int
}

type archivedMessage struct {
	Kind, Text, Title, State string
	CreatedAt                int64
	Attachments              []archivedAttachment
	Delivery                 struct{ Status string }
}

type electronBackup struct {
	Version int
	Session *struct {
		Title, Draft     string
		DraftAttachments []archivedAttachment
	}
	Messages, QueuedInputs []archivedMessage
	Assets                 []struct {
		Attachment archivedAttachment
		Data       []byte
	}
}

func decodeBackup(data []byte) (store.Backup, error) {
	var header struct{ Format string }
	var result store.Backup
	if err := json.Unmarshal(data, &header); err != nil {
		return result, err
	}
	if header.Format == store.BackupFormat {
		err := json.Unmarshal(data, &result)
		return result, err
	}
	if header.Format != "versta-session" || len(data) > 20<<20 {
		return result, errors.New("invalid or oversized session backup")
	}
	var old electronBackup
	if err := json.Unmarshal(data, &old); err != nil {
		return result, err
	}
	if old.Version != 1 || old.Session == nil || old.Messages == nil || old.QueuedInputs == nil || old.Assets == nil {
		return result, errors.New("incomplete or unsupported Electron backup")
	}
	assets := make(map[string]int)
	for i, item := range old.Assets {
		a := item.Attachment
		_, duplicate := assets[a.ID]
		if duplicate || a.ID == "" || a.Name == "" || a.Size != len(item.Data) {
			return result, errors.New("invalid attachment metadata")
		}
		assets[a.ID] = i
	}
	total := 0
	images := func(refs []archivedAttachment) ([]proto.Image, error) {
		var out []proto.Image
		for _, a := range refs {
			i, ok := assets[a.ID]
			if !ok || old.Assets[i].Attachment != a {
				return nil, errors.New("missing or inconsistent attachment")
			}
			bytes := old.Assets[i].Data
			total += len(bytes)
			if total > 10<<20 {
				return nil, errors.New("restored attachments exceed 10 MiB")
			}
			mime := http.DetectContentType(bytes)
			if i := strings.IndexByte(mime, ';'); i >= 0 {
				mime = strings.TrimSpace(mime[:i])
			}
			switch mime {
			case "image/png", "image/gif", "image/jpeg", "image/webp":
				out = append(out, proto.Image{ID: NewID(), Name: a.Name, Data: bytes, MediaType: mime})
			default:
				if m := strings.TrimSpace(a.Mime); m != "" && !strings.ContainsAny(m, "\r\n;") {
					mime = m
				}
				out = append(out, proto.Image{ID: NewID(), Name: a.Name, Data: bytes, MediaType: mime})
			}
		}
		return out, nil
	}
	result = store.Backup{Format: store.BackupFormat, Title: old.Session.Title, Draft: old.Session.Draft}
	var err error
	if result.Images, err = images(old.Session.DraftAttachments); err != nil {
		return result, err
	}
	var history strings.Builder
	for i, m := range append(old.Messages, old.QueuedInputs...) {
		if i >= len(old.Messages) {
			m.Kind, m.State = "unsent", "expired"
		}
		if m.Kind == "" || m.CreatedAt < 0 {
			return result, errors.New("invalid archived message")
		}
		if m.State == "pending" || m.State == "running" {
			m.State = "expired"
		}
		accepted := m.Delivery.Status == "" || m.Delivery.Status == "accepted"
		if !accepted {
			m.State = "delivery: " + m.Delivery.Status
		}
		role := proto.Assistant
		if m.Kind == "user" {
			role = proto.User
		}
		text := m.Text
		if (m.Kind != "assistant" && m.Kind != "user") || m.State != "done" {
			text = strings.TrimSpace(fmt.Sprintf("[%s · %s] %s\n%s", m.Kind, m.State, m.Title, m.Text))
		}
		msg := proto.Text(role, text)
		attachments, err := images(m.Attachments)
		if err != nil {
			return result, err
		}
		for j := range attachments {
			msg.Parts = append(msg.Parts, proto.Part{Image: &attachments[j]})
		}
		raw, err := json.Marshal(msg)
		if err != nil {
			return result, err
		}
		result.Events = append(result.Events, store.Event{Type: store.MessageEvent, Data: raw, At: time.UnixMilli(m.CreatedAt)})
		// Keep expired and undelivered messages visible, but never send them
		// back to the agent as instructions or completed tool output.
		if accepted && m.State == "done" && (m.Kind == "user" || m.Kind == "assistant" || m.Kind == "tool") {
			fmt.Fprintf(&history, "%s: %s\n", m.Kind, m.Text)
		}
	}
	// Keep only recent text in the first-turn seed. The full log stays on disk.
	seed := []rune(history.String())
	result.HistorySeed = string(seed[max(0, len(seed)-32000):])
	return result, nil
}
