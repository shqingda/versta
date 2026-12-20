package ogma

import (
	_ "embed"
	"regexp"
	"strings"
)

//go:embed loomkit-prompt.txt
var loomkitPrompt string

var wantsUI = regexp.MustCompile(`(?i)交互|可视化|比较|对比|图表|图文|流程图|模拟器|计算器|\b(interactive|compare|comparison|visualize|chart|calculator|loomkit|versta-ui)\b`)

// Add a rendering capability only to relevant outgoing turns. Keep history verbatim.
func uiPrompt(text string) string {
	if !wantsUI.MatchString(text) {
		return text
	}
	return "[" + strings.TrimSpace(loomkitPrompt) + "]\n\n" + text
}
