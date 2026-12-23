package view

import (
	"math/rand/v2"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestTerminalTextFastPath(t *testing.T) {
	unchanged := []string{
		"",
		"hello world",
		"中文🎉\n第二行\t缩进",
		"literal [0m and [31m stay intact",
		"valid replacement \ufffd stays intact",
		"nbsp \u00a0 stays intact",
	}
	for _, raw := range unchanged {
		if needsTerminalClean(raw) {
			t.Errorf("needsTerminalClean(%q) = true, want false", raw)
		}
		if got := terminalText(raw); got != raw {
			t.Errorf("terminalText(%q) = %q, want unchanged", raw, got)
		}
	}

	mustClean := []string{
		"\x1b[0m",
		"a\rb",
		"a\bb",
		"\u009b0m",
		"\u009d0;title\u009c",
		"\u0090dcs\u009c",
		"\u0098sos\u009c",
		"\u009epm\u009c",
		"\u009fapc\u009c",
		"a\x00b",
		"a\x07b",
		"a\x7fb",
	}
	for _, raw := range mustClean {
		if !needsTerminalClean(raw) {
			t.Errorf("needsTerminalClean(%q) = false, want true", raw)
		}
	}
}

func TestTerminalTextEscapes(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want string
	}{
		{
			name: "sgr colors with cjk emoji crlf and literal bracket",
			raw:  "\x1b[0m中文🎉\r\n[0m",
			want: "中文🎉\n[0m",
		},
		{
			name: "esc intermediate charset sequences never leak final byte",
			raw:  "\x1b(Bhello\x1b(B\x1b[m \x1b)0world\x1b#8!",
			want: "hello world!",
		},
		{
			name: "truncated esc intermediate does not eat newline",
			raw:  "abc\x1b(\ndef",
			want: "abc\ndef",
		},
		{
			name: "two-byte esc sequences",
			raw:  "\x1b=foo\x1b>\x1b7bar\x1b8",
			want: "foobar",
		},
		{
			name: "bare esc before newline or non-ascii does not eat rune",
			raw:  "foo\x1b\nbar\x1b中baz",
			want: "foo\nbar中baz",
		},
		{
			name: "consecutive esc followed by valid csi",
			raw:  "foo\x1b\x1b[31mbar\x1b[0m",
			want: "foobar",
		},
		{
			name: "csi with private prefix and intermediate byte",
			raw:  "\x1b[?2004h\x1b[1 qready\x1b[?2004l",
			want: "ready",
		},
		{
			name: "c1 8-bit csi",
			raw:  "\u009b32mgreen\u009b0m",
			want: "green",
		},
		{
			name: "truncated csi at eof",
			raw:  "abc\x1b[3",
			want: "abc",
		},
		{
			name: "truncated csi before newline preserves newline and next line",
			raw:  "abc\x1b[3\ndef",
			want: "abc\ndef",
		},
		{
			name: "truncated csi before non-ascii preserves rune",
			raw:  "abc\x1b[3中def",
			want: "abc中def",
		},
		{
			name: "truncated csi before next escape",
			raw:  "abc\x1b[3\x1b[0mdef",
			want: "abcdef",
		},
		{
			name: "csi intermediate followed by digits aborts cleanly",
			raw:  "abc\x1b[ 123",
			want: "abc123",
		},
		{
			name: "osc terminated by bel st or c1 st",
			raw:  "\x1b]0;title\x07ok\x1b]8;;https://example.com\x1b\\link\x1b]8;;\x1b\\\u009d0;t\u009c!",
			want: "oklink!",
		},
		{
			name: "dcs sos pm apc terminated cleanly",
			raw:  "a\x1bP1+q544e\x1b\\b\x1bXsos\x1b\\c\x1b^pm\x1b\\d\x1b_apc\x1b\\e\u0090dcs\u009cf",
			want: "abcdef",
		},
		{
			name: "unterminated osc aborts on newline and preserves remaining lines",
			raw:  "ok\x1b]0;title\nline2\nline3",
			want: "ok\nline2\nline3",
		},
		{
			name: "unterminated osc with crlf preserves newline and next line",
			raw:  "ok\x1b]0;title\r\nline2",
			want: "ok\nline2",
		},
		{
			name: "unterminated dcs aborts on newline",
			raw:  "ok\x1bP1+q544e\nline2",
			want: "ok\nline2",
		},
		{
			name: "unterminated osc followed immediately by csi",
			raw:  "ok\x1b]0;broken\x1b[31mred\x1b[0m",
			want: "okred",
		},
		{
			name: "unterminated osc with bare esc before newline",
			raw:  "ok\x1b]0;broken\x1b\nline2",
			want: "ok\nline2",
		},
		{
			name: "carriage return progress overwrite",
			raw:  "10%\r20%\r\x1b[32m100%\x1b[0m",
			want: "100%",
		},
		{
			name: "trailing carriage return keeps line",
			raw:  "done\r",
			want: "done",
		},
		{
			name: "rune-safe backspace within current line",
			raw:  "a界\bx\n🎉👍\b!\nabc\b\b\b\bdef\nline1\n\bline2",
			want: "ax\n🎉!\ndef\nline1\nline2",
		},
		{
			name: "carriage return then backspace then overwrite",
			raw:  "old\r\bnew",
			want: "new",
		},
		{
			name: "control characters stripped while tabs and newlines stay",
			raw:  "a\x00\x07\x0b\x0c\x7fb\tc\nd",
			want: "ab\tc\nd",
		},
		{
			name: "chunked escape sequences joined before cleaning",
			raw:  "\x1b[" + "38;5;196m" + "测试" + "\x1b" + "(B" + "\x1b[0m",
			want: "测试",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := terminalText(tc.raw); got != tc.want {
				t.Errorf("terminalText(%q) = %q, want %q", tc.raw, got, tc.want)
			}
		})
	}
}

func TestTerminalTextUnterminatedOSCLengthCap(t *testing.T) {
	raw := "prefix\x1b]0;" + strings.Repeat("a", maxEscapeStringLen+200) + "TAIL"
	got := terminalText(raw)
	if !strings.HasPrefix(got, "prefix") {
		t.Fatalf("missing prefix: %q", got[:min(len(got), 40)])
	}
	if !strings.HasSuffix(got, "TAIL") {
		t.Fatalf("unterminated OSC swallowed tail beyond cap: suffix=%q", got[max(0, len(got)-40):])
	}
	if strings.ContainsRune(got, '\x1b') {
		t.Fatalf("residual ESC in output")
	}
}

func TestTerminalTextEdgeCorpus(t *testing.T) {
	fragments := []string{
		"abc", "中文", "🎉", "[0m", "\n", "\r", "\r\n", "\b", "\t",
		"\x1b", "\x1b[", "\x1b[31m", "\x1b[0m", "\x1b[3", "\x1b[1 q",
		"\x1b(B", "\x1b)0", "\x1b(", "\x1b]0;title\x07", "\x1b]0;unterminated",
		"\x1bP1+q\x1b\\", "\x1bPdcs", "\x1b\\", "\u009b31m", "\u009d0;t\u009c",
		"\u0090dcs", "\x00", "\x07", "\x7f",
	}
	rng := rand.New(rand.NewPCG(42, 99))
	for i := 0; i < 300; i++ {
		var sb strings.Builder
		n := rng.IntN(16) + 1
		for j := 0; j < n; j++ {
			sb.WriteString(fragments[rng.IntN(len(fragments))])
		}
		raw := sb.String()
		got := terminalText(raw)
		if !utf8.ValidString(got) {
			t.Fatalf("case %d: invalid UTF-8 output for %q -> %q", i, raw, got)
		}
		for _, r := range got {
			if (r < 0x20 && r != '\n' && r != '\t') || r == 0x7f || (r >= 0x80 && r <= 0x9f) {
				t.Fatalf("case %d: residual control rune %U in %q -> %q", i, r, raw, got)
			}
		}
		if len(got) > len(raw) {
			t.Fatalf("case %d: output grew (%d > %d)", i, len(got), len(raw))
		}
	}
}

func TestIsTerminalTool(t *testing.T) {
	yes := []string{
		"shell",
		"SHELL",
		" run_command ",
		"bash",
		"exec",
		"execute",
		"exec_command",
		"run_shell_command",
		"run_terminal_cmd",
		"run_terminal_command",
		"terminal_start",
		"terminal_read",
		"terminal_send",
		"terminal_stop",
		"terminal_run",
	}
	for _, name := range yes {
		if !isTerminalTool(name) {
			t.Errorf("isTerminalTool(%q) = false, want true", name)
		}
	}

	no := []string{
		"",
		"read_file",
		"write_file",
		"edit_file",
		"git_diff",
		"git_status",
		"search",
		"list_dir",
		"web_fetch",
		"update_plan_step",
		"terminal_file",
	}
	for _, name := range no {
		if isTerminalTool(name) {
			t.Errorf("isTerminalTool(%q) = true, want false", name)
		}
	}
}

func TestTerminalTextDropsCutSequence(t *testing.T) {
	head := "[38063 earlier characters omitted]\n"
	for in, want := range map[string]string{
		head + "[31m行\x1b[0m1": head + "行1",
		head + "[0m行":          head + "行",
		head + "[INFO] ok":     head + "[INFO] ok",
		head + "arr[0m]":       head + "arr[0m]",
		"[0m literal":          "[0m literal",
	} {
		if got := terminalText(in); got != want {
			t.Errorf("terminalText(%q) = %q, want %q", in, got, want)
		}
	}
}
