package host

import (
	"strings"
	"unicode"

	"github.com/shqingda/versta/proto"
)

// Call is what a rule looks at in a tool call that asks for permission.
type Call struct {
	Tool         string
	Exec         bool   // it runs Command
	Command      string // the command line, when Exec
	Unrestricted bool   // it runs outside the sandbox
}

// RuleFor is the rule allowing a call like c: a command by its program
// and, for those that have them, its subcommand.
func RuleFor(c Call) proto.Rule {
	r := proto.Rule{Tool: c.Tool, Unrestricted: c.Unrestricted}
	if c.Exec {
		r.Prefix = CommandPrefix(c.Command)
	}
	return r
}

// CommandPrefix is a command line's program and, for programs made of
// subcommands, the subcommand: "go test", "npm run", "mkdir".
func CommandPrefix(cmd string) string {
	f := strings.Fields(cmd)
	if len(f) == 0 {
		return ""
	}
	if len(f) > 1 && subcommands[f[0]] && isWord(f[1]) {
		return f[0] + " " + f[1]
	}
	return f[0]
}

var subcommands = map[string]bool{"go": true, "git": true, "npm": true, "pnpm": true, "yarn": true, "bun": true, "cargo": true,
	"docker": true, "kubectl": true, "brew": true, "pip": true, "pip3": true, "uv": true, "poetry": true, "swift": true, "make": true, "gh": true}

func isWord(s string) bool {
	if s == "" || s[0] == '-' {
		return false
	}
	for _, r := range s {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '-' && r != '_' {
			return false
		}
	}
	return true
}

// chained are what make a command line run more than its first command,
// which no rule covers.
const chained = ";&|`$<>\n()"

// RuleAllows reports whether the rule lets c run unasked.
func RuleAllows(r proto.Rule, c Call) bool {
	if r.Tool != c.Tool || r.Unrestricted != c.Unrestricted {
		return false
	}
	if !c.Exec {
		return r.Prefix == ""
	}
	cmd := strings.TrimSpace(c.Command)
	if r.Prefix == "" || strings.ContainsAny(cmd, chained) {
		return false
	}
	return cmd == r.Prefix || strings.HasPrefix(cmd, r.Prefix+" ")
}
