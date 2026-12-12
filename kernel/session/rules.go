package session

import (
	"github.com/shqingda/versta/host"
	"github.com/shqingda/versta/kernel/perm"
	"github.com/shqingda/versta/proto"
)

// ruleFor is the rule allowing a call like req.
func ruleFor(req perm.Request) proto.Rule { return host.RuleFor(call(req)) }

// allows reports whether the rule lets req run unasked.
func allows(r proto.Rule, req perm.Request) bool { return host.RuleAllows(r, call(req)) }

func call(req perm.Request) host.Call {
	return host.Call{Tool: req.Tool, Exec: req.Kind == perm.Exec, Command: req.Command, Unrestricted: req.Unrestricted}
}
