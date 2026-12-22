package ogma

import (
	"slices"
	"testing"
)

// The levels are those of Pi's own getSupportedThinkingLevels.
func TestPiLevels(t *testing.T) {
	on := "on"
	for _, tc := range []struct {
		m    piModel
		want []string
		high string // what Pi makes of high
	}{
		{piModel{}, nil, ""},
		{piModel{Reasoning: true}, []string{"off", "minimal", "low", "medium", "high"}, "high"},
		{piModel{Reasoning: true, ThinkingLevelMap: map[string]*string{"off": nil, "minimal": nil, "max": &on}}, []string{"low", "medium", "high", "max"}, "high"},
		{piModel{Reasoning: true, ThinkingLevelMap: map[string]*string{"high": nil, "xhigh": &on}}, []string{"off", "minimal", "low", "medium", "xhigh"}, "xhigh"},
		{piModel{Reasoning: true, ThinkingLevelMap: map[string]*string{"high": nil, "medium": nil}}, []string{"off", "minimal", "low"}, "low"},
	} {
		got := tc.m.levels()
		if !slices.Equal(got, tc.want) || piClamp(got, "high") != tc.high {
			t.Errorf("%v: %v, high is %q; want %v, %q", tc.m.ThinkingLevelMap, got, piClamp(got, "high"), tc.want, tc.high)
		}
	}
}
