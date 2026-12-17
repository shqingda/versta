package host

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/shqingda/versta/proto"
)

func TestDecodeElectronBackupWithFiles(t *testing.T) {
	png := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR")
	txt := []byte("hello from electron\nline 2\n")
	raw, err := json.Marshal(map[string]any{
		"format":  "versta-session",
		"version": 1,
		"session": map[string]any{
			"title": "Old Electron Session",
			"draft": "follow up",
			"draftAttachments": []map[string]any{
				{"id": "a1", "name": "notes.txt", "mime": "text/plain", "size": len(txt)},
			},
		},
		"messages": []map[string]any{
			{
				"kind": "user", "text": "check these", "state": "done", "createdAt": 1700000000000,
				"attachments": []map[string]any{
					{"id": "a2", "name": "shot.png", "mime": "image/png", "size": len(png)},
					{"id": "a1", "name": "notes.txt", "mime": "text/plain", "size": len(txt)},
				},
			},
			{"kind": "assistant", "text": "working", "state": "running", "createdAt": 1700000001000},
		},
		"queuedInputs": []map[string]any{
			{"kind": "user", "text": "later", "state": "pending", "createdAt": 1700000002000},
		},
		"assets": []map[string]any{
			{"attachment": map[string]any{"id": "a1", "name": "notes.txt", "mime": "text/plain", "size": len(txt)}, "data": txt},
			{"attachment": map[string]any{"id": "a2", "name": "shot.png", "mime": "image/png", "size": len(png)}, "data": png},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	b, err := decodeBackup(raw)
	if err != nil {
		t.Fatalf("decodeBackup failed: %v", err)
	}
	if b.Title != "Old Electron Session" || b.Draft != "follow up" {
		t.Fatalf("unexpected header: %+v", b)
	}
	if len(b.Images) != 1 || b.Images[0].Name != "notes.txt" || b.Images[0].IsImage() || !bytes.Equal(b.Images[0].Data, txt) {
		t.Fatalf("draft file attachment mismatch: %+v", b.Images)
	}
	if len(b.Events) != 3 {
		t.Fatalf("expected 3 events, got %d", len(b.Events))
	}
	var msg proto.Message
	if err := json.Unmarshal(b.Events[0].Data, &msg); err != nil {
		t.Fatal(err)
	}
	if len(msg.Parts) != 3 || msg.Parts[1].Image == nil || !msg.Parts[1].Image.IsImage() || msg.Parts[2].Image == nil || msg.Parts[2].Image.IsImage() || !bytes.Equal(msg.Parts[2].Image.Data, txt) {
		t.Fatalf("message attachments mismatch: %+v", msg.Parts)
	}
	if len(b.Queue) != 0 {
		t.Fatalf("queued inputs from Electron must not auto-queue, got %d", len(b.Queue))
	}
	if b.HistorySeed == "" {
		t.Fatal("expected non-empty HistorySeed")
	}
}

func TestElectronOnlyCompletedHistorySeedsNextTurn(t *testing.T) {
	b, err := decodeBackup([]byte(`{"format":"versta-session","version":1,"session":{"title":"import"},"messages":[
 {"kind":"user","state":"done","text":"kept"},
 {"kind":"user","state":"pending","text":"unsent"},
 {"kind":"tool","state":"running","text":"unfinished"},
 {"kind":"assistant","state":"done","delivery":{"status":"failed"},"text":"lost"}
 ],"queuedInputs":[],"assets":[]}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Events) != 4 || b.HistorySeed != "user: kept\n" {
		t.Fatalf("display events=%d seed=%q", len(b.Events), b.HistorySeed)
	}
}
