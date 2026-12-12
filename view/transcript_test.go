package view

import (
	"testing"
	"time"

	"github.com/shqingda/versta/client"
)

// A running step says when it began, for its seconds; a finished one not.
func TestRunningSince(t *testing.T) {
	began := time.UnixMilli(1_700_000_000_000)
	e := &client.Entry{Role: client.Tool, Text: "shell", Detail: "go test ./...", Began: began}
	if tc := toolCall(e); tc.Status != ToolInProgress || tc.Since != began.UnixMilli() {
		t.Errorf("running %+v", tc)
	}
	e.Done = true
	if tc := toolCall(e); tc.Since != 0 {
		t.Errorf("finished %+v", tc)
	}
}
