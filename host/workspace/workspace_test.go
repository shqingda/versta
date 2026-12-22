package workspace

import (
	"testing"
)

func TestSensitive(t *testing.T) {
	for path, want := range map[string]bool{
		"/w/.git/config":      true,
		"/w/.env":             true,
		"/w/.env.local":       true,
		"/h/.ssh/id_ed25519":  true,
		"/w/certs/server.pem": true,
		"/w/api_token.txt":    true,
		"/w/main.go":          false,
		"/w/docs/environment": false,
		"/w/src/keyboard.go":  false,
		"/w/.github/ci.yml":   false,
	} {
		if got := Sensitive(path); got != want {
			t.Errorf("%s: %v", path, got)
		}
	}
}
