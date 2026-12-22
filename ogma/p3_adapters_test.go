package ogma

import (
	"strings"
	"testing"
)

func TestGrokGoalAndPermissionArgs(t *testing.T) {
	if got := FormatGrokGoal("finish refactor", 40000); !strings.Contains(got, "/goal") || !strings.Contains(got, "40000") {
		t.Fatalf("FormatGrokGoal: %q", got)
	}
	if args := grokPermissionArgs("full"); len(args) != 1 || args[0] != "--always-approve" {
		t.Fatalf("grokPermissionArgs(full): %v", args)
	}
}
