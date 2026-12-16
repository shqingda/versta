package ogma

import (
	"errors"

	"github.com/shqingda/versta/proto"
)

// CapabilityLevel documents how each external engine supports a feature.
type CapabilityLevel string

const (
	CapNative      CapabilityLevel = "native"
	CapLocal       CapabilityLevel = "local"
	CapLimited     CapabilityLevel = "limited"
	CapUnavailable CapabilityLevel = "unavailable"
	CapUnverified  CapabilityLevel = "unverified"
)

// EngineCapabilityMatrix records per-engine capability support honestly.
type EngineCapabilityMatrix struct {
	Engine       string                     `json:"engine"`
	DefaultOff   bool                       `json:"defaultOff"`
	Protected    bool                       `json:"protected"`
	StatusNote   string                     `json:"statusNote"`
	Capabilities map[string]CapabilityLevel `json:"capabilities"`
}

// OfflineAdapterSpec defines an offline-implemented, default-disabled adapter
// interface complying with VERSTA-FINAL.md §0.1 (no real CLI execution, no
// credential reads, no OAuth reuse, no outbound network).
type OfflineAdapterSpec struct {
	ID            string        `json:"id"`
	Name          string        `json:"name"`
	Transport     string        `json:"transport"` // "api", "cli-terminal", "acp", "cli-delegate", "disabled-stub"
	Enabled       bool          `json:"enabled"`
	OAuthReuse    bool          `json:"oauthReuse"` // Always false for protected accounts
	Verified      bool          `json:"verified"`
	StatusLabel   string        `json:"statusLabel"`
	StaticCatalog []proto.Model `json:"staticCatalog,omitempty"`
}

// DedicatedOfflineAdapters returns the offline-only interfaces for official
// Anthropic/Gemini APIs, official Claude Code adapter, Antigravity agy acp /
// agy -p delegation, and the disabled Ultra 3P auth stub.
func DedicatedOfflineAdapters() []OfflineAdapterSpec {
	return []OfflineAdapterSpec{
		{
			ID:          "anthropic-api",
			Name:        "Anthropic Official API",
			Transport:   "api",
			Enabled:     false,
			OAuthReuse:  false,
			Verified:    false,
			StatusLabel: "接口完成，真实账号未验证",
			StaticCatalog: []proto.Model{
				{ID: "anthropic/claude-opus-5-5", Name: "Claude Opus 5.5 (static, unverified)"},
				{ID: "anthropic/claude-sonnet-4-5", Name: "Claude Sonnet 4.5 (static, unverified)"},
			},
		},
		{
			ID:          "gemini-api",
			Name:        "Gemini Official API",
			Transport:   "api",
			Enabled:     false,
			OAuthReuse:  false,
			Verified:    false,
			StatusLabel: "接口完成，真实账号未验证",
			StaticCatalog: []proto.Model{
				{ID: "google/gemini-3-pro", Name: "Gemini 3 Pro (static, unverified)"},
				{ID: "google/gemini-2.5-pro", Name: "Gemini 2.5 Pro (static, unverified)"},
			},
		},
		{
			ID:          "claude-code",
			Name:        "Claude Code (Official CLI & Reconnectable Terminal)",
			Transport:   "cli-terminal",
			Enabled:     false,
			OAuthReuse:  false,
			Verified:    false,
			StatusLabel: "接口完成，真实账号未验证",
		},
		{
			ID:          "antigravity-acp",
			Name:        "Antigravity (agy acp / agy -p)",
			Transport:   "acp",
			Enabled:     false,
			OAuthReuse:  false,
			Verified:    false,
			StatusLabel: "接口完成，真实账号未验证",
		},
		{
			ID:          "ultra-3p-auth",
			Name:        "Google AI Ultra 3P Auth (Disabled)",
			Transport:   "disabled-stub",
			Enabled:     false,
			OAuthReuse:  false,
			Verified:    false,
			StatusLabel: "默认关闭，未启用",
		},
	}
}

// ValidateOfflineAdapterInvocation enforces §0.1: protected/dedicated adapters
// cannot be invoked unless explicitly authorized by the user and never reuse
// Claude Pro or Antigravity OAuth tokens.
func ValidateOfflineAdapterInvocation(spec OfflineAdapterSpec, userAuthorized bool) error {
	if spec.OAuthReuse {
		return errors.New("forbidden: reusing Claude Pro or Antigravity OAuth is prohibited")
	}
	if !spec.Enabled || !userAuthorized {
		return errors.New("adapter disabled or not explicitly authorized by user")
	}
	if spec.Transport == "disabled-stub" {
		return errors.New("adapter is a disabled stub")
	}
	return nil
}

// ExternalCapabilityMatrices returns the honest per-engine capability breakdown.
func ExternalCapabilityMatrices() []EngineCapabilityMatrix {
	return []EngineCapabilityMatrix{
		{
			Engine:     "codex",
			DefaultOff: true,
			StatusNote: "Codex app-server 0.177+ schema aligned",
			Capabilities: map[string]CapabilityLevel{
				"history":    CapNative,
				"fork":       CapNative,
				"compact":    CapNative,
				"steer":      CapNative,
				"interrupt":  CapNative,
				"goal":       CapNative,
				"review":     CapNative,
				"worktree":   CapLocal,
				"codeRewind": CapUnavailable,
			},
		},
		{
			Engine:     "grok",
			DefaultOff: true,
			StatusNote: "ACP + CLI billing; offline verified",
			Capabilities: map[string]CapabilityLevel{
				"history":    CapLocal,
				"fork":       CapLocal,
				"compact":    CapLocal,
				"steer":      CapUnavailable,
				"goal":       CapLimited,
				"review":     CapUnavailable,
				"worktree":   CapLocal,
				"codeRewind": CapUnavailable,
			},
		},
		{
			Engine:     "pi",
			DefaultOff: true,
			StatusNote: "Local JSONL RPC; limited native features",
			Capabilities: map[string]CapabilityLevel{
				"history":    CapLocal,
				"fork":       CapLocal,
				"compact":    CapLocal,
				"steer":      CapUnavailable,
				"goal":       CapUnavailable,
				"review":     CapUnavailable,
				"worktree":   CapLocal,
				"codeRewind": CapUnavailable,
			},
		},
		{
			Engine:     "opencode",
			DefaultOff: true,
			StatusNote: "ACP v2; real OAuth unverified",
			Capabilities: map[string]CapabilityLevel{
				"history":    CapLocal,
				"fork":       CapLocal,
				"compact":    CapLocal,
				"steer":      CapUnavailable,
				"goal":       CapUnavailable,
				"review":     CapUnavailable,
				"worktree":   CapLocal,
				"codeRewind": CapUnavailable,
			},
		},
	}
}
