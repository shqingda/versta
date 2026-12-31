package host

import (
	"crypto/sha256"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/shqingda/versta/proto"
)

// Call is the exact operation offered by the current ACP permission request.
type Call struct {
	Tool, Project string
	Service       string
	Exec          bool
	Command       string
	Args          []byte
	Unrestricted  bool
}

// RuleFor never saves argument values or shell text. The program name is a
// display hint only. Missing context and requests outside the sandbox are
// intentionally one-off. A difference in JSON spelling can only ask again.
func RuleFor(c Call) proto.Rule {
	if c.Tool == "" || !filepath.IsAbs(c.Project) || c.Unrestricted ||
		(c.Exec && strings.TrimSpace(c.Command) == "") ||
		(!c.Exec && (len(c.Args) == 0 || (string(c.Args) == "{}" && c.Service == ""))) ||
		(strings.HasPrefix(c.Tool, "mcp__") && c.Service == "") {
		return proto.Rule{}
	}
	r := proto.Rule{Project: filepath.Clean(c.Project), Tool: c.Tool}
	if c.Exec {
		name := strings.Fields(c.Command)[0]
		// Do not expose environment assignments, paths or inline secrets.
		if len(name) <= 48 && !strings.ContainsAny(name, "=/\\`$'\"") {
			r.Prefix = name
		}
	}
	h := sha256.New()
	fmt.Fprintf(h, "%t:%d:%s%d:%s", c.Exec, len(c.Command), c.Command, len(c.Service), c.Service)
	h.Write(c.Args)
	r.Operation = fmt.Sprintf("%x", h.Sum(nil))
	return r
}

// Old prefix-only grants lack an operation and a project. Keep them visible
// for removal, but never infer a broader permission from them.
func RuleAllows(r proto.Rule, c Call) bool {
	return r.Operation != "" && r.Project != "" && r == RuleFor(c)
}
