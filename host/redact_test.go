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
