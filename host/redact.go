package host

import "regexp"

var secretPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)(authorization\s*:\s*bearer\s+)[^\s"']+`),
	regexp.MustCompile(`(?i)(bearer\s+)[A-Za-z0-9._~+/=-]{12,}`),
	regexp.MustCompile(`(?i)(cookie\s*:\s*)[^\r\n]+`),
	regexp.MustCompile(`(?i)((?:api[_-]?key|access[_-]?token|refresh[_-]?token|session[_-]?token|client[_-]?secret|password)\s*[:=]\s*["']?)[^\s"',;]+`),
	regexp.MustCompile(`\b(?:sk-ant-[A-Za-z0-9_-]{12,}|sk-[A-Za-z0-9_-]{16,}|AIza[0-9A-Za-z_-]{20,}|gh[pou]_[A-Za-z0-9]{20,}|xai-[A-Za-z0-9_-]{16,})\b`),
}

// RedactSecrets masks API keys, bearer tokens, cookies, and credential pairs
// from logs, diagnostics, exports, and crash reports.
func RedactSecrets(s string) string {
	out := s
	for i, re := range secretPatterns {
		if i < 4 {
			out = re.ReplaceAllString(out, "${1}[REDACTED]")
		} else {
			out = re.ReplaceAllString(out, "[REDACTED]")
		}
	}
	return out
}
