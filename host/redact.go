package host

import (
	"regexp"
	"strings"
)

var secretPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)(authorization\s*:\s*bearer\s+)[^\s"']+`),
	regexp.MustCompile(`(?i)(bearer\s+)[A-Za-z0-9._~+/=-]{12,}`),
	regexp.MustCompile(`(?i)(cookie\s*:\s*)[^\r\n]+`),
	regexp.MustCompile(`(?i)((?:(?:api[_-]?key|access[_-]?token|refresh[_-]?token|session[_-]?token|auth[_-]?token|client[_-]?secret|password)|\btoken)\s*[:=]\s*["']?)[^\s"',;]+`),
	regexp.MustCompile(`\b(?:sk-ant-[A-Za-z0-9_-]{12,}|sk-[A-Za-z0-9_-]{16,}|AIza[0-9A-Za-z_-]{20,}|gh[pou]_[A-Za-z0-9]{20,}|xai-[A-Za-z0-9_-]{16,})\b`),
}

// RedactSecrets masks API keys, bearer tokens, cookies, and credential pairs
// from logs, diagnostics, exports, and crash reports. ANSI escape sequences
// are stripped beforehand so terminal color codes cannot split secrets across
// pattern boundaries.
func RedactSecrets(s string) string {
	out := stripANSIForRedaction(s)
	for i, re := range secretPatterns {
		if i < 4 {
			out = re.ReplaceAllString(out, "${1}[REDACTED]")
		} else {
			out = re.ReplaceAllString(out, "[REDACTED]")
		}
	}
	return out
}

const maxStringSeqRunes = 4096

// stripANSIForRedaction removes ANSI/VT100 escape sequences safely without
// altering ordinary text, line breaks, Unicode, or literal bracketed strings
// like "[0m". Malformed or unterminated CSI/OSC sequences abort at newline or
// invalid bytes instead of swallowing subsequent output.
func stripANSIForRedaction(raw string) string {
	if !strings.ContainsAny(raw, "\x1b\u009b\u009d\u0090\u0098\u009e\u009f") {
		return raw
	}
	const (
		stNormal = iota
		stEsc
		stEscInterm
		stCSI
		stString
		stStringEsc
	)
	var b strings.Builder
	b.Grow(len(raw))
	state := stNormal
	strLen := 0
	for _, r := range raw {
	reprocess:
		switch state {
		case stNormal:
			switch r {
			case '\x1b':
				state = stEsc
			case '\u009b':
				state = stCSI
			case '\u009d', '\u0090', '\u0098', '\u009e', '\u009f':
				state = stString
				strLen = 0
			default:
				b.WriteRune(r)
			}
		case stEsc:
			switch {
			case r == '[':
				state = stCSI
			case r == ']' || r == 'P' || r == 'X' || r == '^' || r == '_':
				state = stString
				strLen = 0
			case r >= 0x20 && r <= 0x2f:
				// Intermediate bytes such as ESC ( B, ESC ) 0, ESC # 8.
				state = stEscInterm
			case r >= 0x30 && r <= 0x7e:
				state = stNormal
			default:
				state = stNormal
				goto reprocess
			}
		case stEscInterm:
			switch {
			case r >= 0x20 && r <= 0x2f:
				// Additional intermediate bytes.
			case r >= 0x30 && r <= 0x7e:
				state = stNormal
			default:
				state = stNormal
				goto reprocess
			}
		case stCSI:
			switch {
			case (r >= 0x30 && r <= 0x3f) || (r >= 0x20 && r <= 0x2f):
				// CSI parameter or intermediate bytes.
			case r >= 0x40 && r <= 0x7e:
				state = stNormal
			default:
				// Truncated/invalid CSI: abort and keep this rune (e.g. '\n').
				state = stNormal
				goto reprocess
			}
		case stString:
			switch {
			case r == '\x07' || r == '\u009c':
				state = stNormal
			case r == '\x1b':
				state = stStringEsc
			case r == '\n':
				// Unterminated OSC/DCS must not swallow following lines.
				state = stNormal
				goto reprocess
			default:
				strLen++
				if strLen > maxStringSeqRunes {
					state = stNormal
					goto reprocess
				}
			}
		case stStringEsc:
			if r == '\\' {
				state = stNormal
			} else {
				state = stEsc
				goto reprocess
			}
		}
	}
	return b.String()
}
