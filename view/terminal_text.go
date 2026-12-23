package view

import (
	"regexp"
	"strings"
)

const maxEscapeStringLen = 4096

// isTerminalTool reports whether a tool produces terminal/command output that
// should be cleaned with terminalText before display. File readers, editors,
// diffs, and search tools return false so their contents are preserved verbatim.
func isTerminalTool(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "shell", "bash", "exec", "execute",
		"exec_command", "run_command", "run_shell_command", "run_terminal_cmd", "run_terminal_command",
		"terminal_start", "terminal_read", "terminal_send", "terminal_stop", "terminal_run":
		return true
	}
	return false
}

// needsTerminalClean checks for any byte/UTF-8 sequence that terminalText
// transforms: C0 controls (other than \n and \t), DEL (0x7f), or C1 controls
// (U+0080..U+009F, encoded in UTF-8 as 0xC2 0x80..0x9F).
func needsTerminalClean(raw string) bool {
	for i := 0; i < len(raw); i++ {
		b := raw[i]
		if b < 0x20 {
			if b != '\n' && b != '\t' {
				return true
			}
		} else if b == 0x7f {
			return true
		} else if b == 0xc2 && i+1 < len(raw) && raw[i+1] >= 0x80 && raw[i+1] <= 0x9f {
			return true
		}
	}
	return false
}

// cutSequence is the rest of a color code after Ogma dropped the start of long
// output, its ESC included. Only the first characters kept can be one.
var cutSequence = regexp.MustCompile(`^(\[\d+ earlier characters omitted\]\n)\[[0-9;:]*m`)

// terminalText projects the accumulated output, never individual deltas.
// Escape sequences split over chunks are parsed once the chunks join.
// Do not run this on PTY data, patches or stored tool results.
func terminalText(raw string) string {
	raw = cutSequence.ReplaceAllString(raw, "$1")
	if !needsTerminalClean(raw) {
		return raw
	}
	var b strings.Builder
	b.Grow(len(raw))
	var line []rune
	var state rune
	strLen := 0
	cr := false

	for _, r := range raw {
	reprocess:
		switch state {
		case 'e':
			switch {
			case r == '[':
				state = 'c'
				continue
			case r == ']' || r == 'P' || r == 'X' || r == '^' || r == '_':
				state = 's'
				strLen = 0
				continue
			case r >= 0x20 && r <= 0x2f:
				state = 'i'
				continue
			case r >= 0x30 && r <= 0x7e:
				state = 0
				continue
			default:
				state = 0
				goto reprocess
			}
		case 'i':
			switch {
			case r >= 0x20 && r <= 0x2f:
				continue
			case r >= 0x30 && r <= 0x7e:
				state = 0
				continue
			default:
				state = 0
				goto reprocess
			}
		case 'c':
			switch {
			case r >= 0x30 && r <= 0x3f:
				continue
			case r >= 0x20 && r <= 0x2f:
				state = 'C'
				continue
			case r >= 0x40 && r <= 0x7e:
				state = 0
				continue
			default:
				state = 0
				goto reprocess
			}
		case 'C':
			switch {
			case r >= 0x20 && r <= 0x2f:
				continue
			case r >= 0x40 && r <= 0x7e:
				state = 0
				continue
			default:
				state = 0
				goto reprocess
			}
		case 's':
			switch {
			case r == '\x07' || r == '\u009c':
				state = 0
				continue
			case r == '\x1b':
				state = 't'
				continue
			case r == '\n':
				state = 0
				goto reprocess
			default:
				strLen++
				if strLen > maxEscapeStringLen {
					state = 0
					goto reprocess
				}
				continue
			}
		case 't':
			if r == '\\' {
				state = 0
				continue
			}
			// ESC inside OSC/DCS/PM/APC not followed by '\' aborts the string
			// and treats the ESC as starting a new escape sequence.
			state = 'e'
			goto reprocess
		}

		switch r {
		case '\x1b':
			state = 'e'
		case '\u009b':
			state = 'c'
		case '\u009d', '\u0090', '\u0098', '\u009e', '\u009f':
			state = 's'
			strLen = 0
		case '\r':
			cr = true
		case '\n':
			b.WriteString(string(line))
			b.WriteByte('\n')
			line = line[:0]
			cr = false
		case '\b':
			if !cr && len(line) > 0 {
				line = line[:len(line)-1]
			}
		default:
			if r == '\t' || (r >= 0x20 && r != 0x7f && (r < 0x80 || r >= 0xa0)) {
				if cr {
					line = line[:0]
					cr = false
				}
				line = append(line, r)
			}
		}
	}
	b.WriteString(string(line))
	return b.String()
}
