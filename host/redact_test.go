package host

import (
	"strings"
	"testing"
)

func TestRedactSecrets(t *testing.T) {
	in := strings.Join([]string{
		"Authorization: Bearer eyJhbGciOiJIUzI1NiJ9.secretpayload.sig",
		"Cookie: sessionKey=sk-ant-sid01-abcdef1234567890",
		"ANTHROPIC_API_KEY=sk-ant-api03-1234567890abcdef",
		"OPENAI_API_KEY=sk-proj-1234567890abcdef1234",
		"GEMINI_API_KEY=AIzaSyD1234567890abcdef1234567890",
		"GH=ghp_1234567890abcdef1234567890abcd",
		"XAI=xai-1234567890abcdef1234",
		"api_key=my_secret_value_123",
		"refresh_token: rt_secret_98765",
		"normal text stays intact",
	}, "\n")

	out := RedactSecrets(in)
	for _, leaked := range []string{
		"secretpayload",
		"sk-ant-sid01",
		"sk-ant-api03",
		"sk-proj-1234",
		"AIzaSyD1234",
		"ghp_12345678",
		"xai-12345678",
		"my_secret_value_123",
		"rt_secret_98765",
	} {
		if strings.Contains(out, leaked) {
			t.Fatalf("secret leaked in redacted output: %q\n%s", leaked, out)
		}
	}
	if !strings.Contains(out, "normal text stays intact") {
		t.Fatalf("non-secret text was corrupted:\n%s", out)
	}
}

func TestRedactSecretsANSISplit(t *testing.T) {
	in := strings.Join([]string{
		"token=\x1b[31msecret_value_123\x1b[0m",
		"Authorization: Bearer \x1b[1meyJhbGciOiJIUzI1NiJ9.ansi_split_payload.sig\x1b[0m",
		"sk-ant-\x1b[32mapi03-1234567890abcdef\x1b[0m",
		"api_key=\x1b[33mcolor_key_9876\x1b[0m",
		"\x1b(Bcharset normal",
		"ok\x1b]0;unterminated-title\nline2 token=after_osc_secret",
		"abc\x1b[3\ndef",
		"literal [0m and 中文日志 🎉 max_tokens=4096 tokens: 100",
	}, "\n")

	out := RedactSecrets(in)
	for _, leaked := range []string{
		"secret_value_123",
		"ansi_split_payload",
		"api03-1234567890abcdef",
		"color_key_9876",
		"after_osc_secret",
		"\x1b",
	} {
		if strings.Contains(out, leaked) {
			t.Fatalf("leaked %q in redacted output:\n%s", leaked, out)
		}
	}
	for _, want := range []string{
		"token=[REDACTED]",
		"charset normal",
		"ok\nline2 token=[REDACTED]",
		"abc\ndef",
		"literal [0m and 中文日志 🎉 max_tokens=4096 tokens: 100",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected %q in redacted output:\n%s", want, out)
		}
	}
	if strings.Contains(out, "Bcharset") {
		t.Fatalf("ESC ( B leaked 'B':\n%s", out)
	}
}
