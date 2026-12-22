package ogma

import (
	_ "embed"
	"regexp"
	"strings"
)

//go:embed loomkit-prompt.txt
var loomkitPrompt string

// wantsUI is a reply asked for as something to operate. Ordinary words such as
// compare, chart or 交互 are not enough: work on code is full of them, and the
// format would only distract the agent from it.
var wantsUI = regexp.MustCompile(`(?i)\b(loomkit|versta-ui)\b|用(一个|个)?(可)?交互式?(的)?(图表|卡片|界面)|\b(with|as|using) an interactive (chart|panel|card)\b`)

// Add a rendering capability only to relevant outgoing turns. Keep history verbatim.
func uiPrompt(text string) string {
	if !wantsUI.MatchString(text) {
		return text
	}
	return "[" + strings.TrimSpace(loomkitPrompt) + "]\n\n" + text
}
