package proto

import (
	"regexp"
	"strings"
)

// ErrorCategory classifies user-visible errors for consistent guidance and recovery.
type ErrorCategory string

const (
	ErrAuth          ErrorCategory = "auth"
	ErrQuota         ErrorCategory = "quota"
	ErrDisconnected  ErrorCategory = "disconnected"
	ErrUncertain     ErrorCategory = "uncertain"
	ErrConflict      ErrorCategory = "conflict"
	ErrProvider      ErrorCategory = "provider"
	ErrPermission    ErrorCategory = "permission"
	ErrContextBudget ErrorCategory = "context_budget"
	ErrServer        ErrorCategory = "server" // the model's own server, for now
	ErrUnknown       ErrorCategory = "unknown"
)

// ErrorInfo is the classified view of an error, with a safe suggested action.
type ErrorInfo struct {
	Category ErrorCategory `json:"category"`
	Action   string        `json:"action,omitempty"` // "reconnect", "settings", "retry"
	Detail   string        `json:"detail,omitempty"`
}

// serverError is a model service that fails or is too busy for the moment.
var serverError = regexp.MustCompile(`\b(500|502|503|504|529)\b|bad gateway|service unavailable|internal server error|gateway time-?out|overloaded`)

// ClassifyError maps a protocol error code and message to a stable category
// and safe recovery action. Uncertain writes never suggest automatic retry.
func ClassifyError(code, msg string) ErrorInfo {
	c := strings.ToLower(strings.TrimSpace(code))
	m := strings.ToLower(strings.TrimSpace(msg))

	if c == "context_budget" || containsAny(m, "context budget", "exceeds the history capacity", "exceed the history capacity", "summary exceeded its budget") {
		return ErrorInfo{Category: ErrContextBudget, Detail: msg}
	}
	switch c {
	case "draft_conflict", "duplicate", "id_conflict", "busy", "busy_terminals":
		return ErrorInfo{Category: ErrConflict, Detail: msg}
	case "auth", "unauthorized":
		return ErrorInfo{Category: ErrAuth, Action: "settings", Detail: msg}
	case "quota", "rate_limit", "subscription":
		return ErrorInfo{Category: ErrQuota, Action: "settings", Detail: msg}
	case "disconnected":
		return ErrorInfo{Category: ErrDisconnected, Action: "reconnect", Detail: msg}
	case "uncertain":
		return ErrorInfo{Category: ErrUncertain, Detail: msg}
	case "provider", "not_found":
		if strings.Contains(m, "cli") || strings.Contains(m, "codex") || strings.Contains(m, "acp") || strings.Contains(m, "executable") {
			return ErrorInfo{Category: ErrProvider, Action: "settings", Detail: msg}
		}
	case "permission", "forbidden":
		return ErrorInfo{Category: ErrPermission, Detail: msg}
	}

	switch {
	case containsAny(m, "401", "unauthorized", "invalid api key", "authentication", "not signed in", "token expired", "登录", "认证"):
		return ErrorInfo{Category: ErrAuth, Action: "settings", Detail: msg}
	case containsAny(m, "429", "rate limit", "quota", "insufficient_quota", "billing", "subscription", "额度", "限流"):
		return ErrorInfo{Category: ErrQuota, Action: "settings", Detail: msg}
	case serverError.MatchString(m):
		return ErrorInfo{Category: ErrServer, Action: "retry", Detail: msg}
	case containsAny(m, "disconnected", "connection closed", "broken pipe", "eof", "connection reset", "断线", "连接中断"):
		return ErrorInfo{Category: ErrDisconnected, Action: "reconnect", Detail: msg}
	case containsAny(m, "uncertain", "check its receipt", "结果未知", "回执"):
		return ErrorInfo{Category: ErrUncertain, Detail: msg}
	case containsAny(m, "draft_conflict", "draft was changed elsewhere", "草稿已在别处更改", "busy_terminals", "conflict", "already received"):
		return ErrorInfo{Category: ErrConflict, Detail: msg}
	case containsAny(m, "executable file not found", "no such file", "codex:", "expected acp", "cli not found"):
		return ErrorInfo{Category: ErrProvider, Action: "settings", Detail: msg}
	case containsAny(m, "permission denied", "forbidden", "blocked by hook", "权限"):
		return ErrorInfo{Category: ErrPermission, Detail: msg}
	default:
		return ErrorInfo{Category: ErrUnknown, Action: "retry", Detail: msg}
	}
}

func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}
