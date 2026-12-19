package proto

import "testing"

func TestClassifyError(t *testing.T) {
	cases := []struct {
		code, msg string
		wantCat   ErrorCategory
		wantAct   string
	}{
		{"draft_conflict", "草稿已在别处更改", ErrConflict, ""},
		{"duplicate", "command already received", ErrConflict, ""},
		{"", "HTTP 401 Unauthorized: invalid api key", ErrAuth, "settings"},
		{"", "429 rate limit exceeded", ErrQuota, "settings"},
		{"", "connection closed unexpectedly", ErrDisconnected, "reconnect"},
		{"uncertain", "write status uncertain", ErrUncertain, ""},
		{"", "exec: codex: executable file not found in $PATH", ErrProvider, "settings"},
		{"", "permission denied by hook", ErrPermission, ""},
		{"", "This turn failed: Current turn exceeds the context budget after system instructions, tools and output reserve.", ErrContextBudget, ""},
		{"", "Automatic summary did not reduce the request enough to fit the context budget.", ErrContextBudget, ""},
		{"", "Current turn exceeds the history capacity.", ErrContextBudget, ""},
		{"", "something unexpected happened", ErrUnknown, "retry"},
	}
	for _, tc := range cases {
		got := ClassifyError(tc.code, tc.msg)
		if got.Category != tc.wantCat || got.Action != tc.wantAct {
			t.Errorf("ClassifyError(%q, %q) = %+v, want (%s, %s)", tc.code, tc.msg, got, tc.wantCat, tc.wantAct)
		}
	}
}
