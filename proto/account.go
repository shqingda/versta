package proto

import (
	"time"
)

// 账号、登录、用量和模型。

// Account is a signed-in provider account.
type Account struct {
	ID           string `json:"id"` // provider or provider/label
	Provider     string `json:"provider"`
	Name         string `json:"name"`
	Email        string `json:"email,omitempty"`
	Subscription bool   `json:"subscription"`
	// Model is the provider's default model.
	Model string        `json:"model,omitempty"`
	Quota *AccountQuota `json:"quota,omitempty"`
}

// Provider is one that an account can be added from: by signing in, or with
// an API key.
type Provider struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	SignIn bool   `json:"signIn,omitempty"`
	Key    bool   `json:"key,omitempty"`
}

// AccountQuota holds remaining plan quota and reset timing for a subscription account.
type AccountQuota struct {
	Status       string    `json:"status,omitempty"`
	Currency     string    `json:"currency,omitempty"`
	Remaining    *float64  `json:"remaining,omitempty"`
	Total        *float64  `json:"total,omitempty"`
	RemainingPct int       `json:"remainingPct"` // 0..100, -1 if unknown
	ResetAt      time.Time `json:"resetAt,omitempty"`
	Window       string    `json:"window,omitempty"` // e.g. "5h", "7d", "monthly"
	Plan         string    `json:"plan,omitempty"`
	Detail       string    `json:"detail,omitempty"`
	UpdatedAt    time.Time `json:"updatedAt,omitempty"`
	// RefreshFailed marks an earlier good reading kept after a later read
	// failed: the figures are as of UpdatedAt.
	RefreshFailed bool `json:"refreshFailed,omitempty"`
}

// ModelsQuery lists an account's models.
type ModelsQuery struct {
	// Model narrows the request to the settings offered for this account/model.
	Model     string `json:"model,omitempty"`
	SessionID string `json:"sessionId,omitempty"`
	Account   string `json:"account"`
}

// Model is a model to pick.
type Model struct {
	Efforts       []string `json:"efforts,omitempty"`
	DefaultEffort string   `json:"defaultEffort,omitempty"`
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	Context       int      `json:"context"`
	Reasoning     bool     `json:"reasoning"`
	Images        bool     `json:"images,omitempty"` // takes images
	Default       bool     `json:"default,omitempty"`
	Input         float64  `json:"input"`                // dollars per million tokens
	Output        float64  `json:"output"`               // dollars per million tokens
	CacheRead     float64  `json:"cacheRead,omitempty"`  // dollars per million tokens
	CacheWrite    float64  `json:"cacheWrite,omitempty"` // dollars per million tokens
}

// CodeSignedOut is the error of a model list whose agent needs a sign-in
// first.
const CodeSignedOut = "signed_out"

const (
	MethodLogin       = "auth.login"  // Login → Account, once signed in
	MethodLoginCancel = "auth.cancel" // → {}; ends the sign-in under way
	// EventLogin is a sign-in's progress, of no session; not kept.
	EventLogin = "auth.progress" // LoginProgress
	// EventAccounts pushes refreshed subscription quota data to clients.
	EventAccounts = "accounts.updated" // []Account
	// EventQuota is a quota an agent reported on its own during a turn, so
	// no read was made for it; not kept.
	EventQuota = "quota.updated" // QuotaUpdate
	// EventAutomation notifies clients when a scheduled automation finishes or fails.
	EventAutomation = "automation.done" // Automation
)

// Login signs in to a provider with one of its Methods, or with Key when
// Method is empty. Device asks for a code to enter on another device.
type Login struct {
	Provider string `json:"provider"`
	Method   string `json:"method,omitempty"`
	Key      string `json:"key,omitempty"`
	Device   bool   `json:"device,omitempty"`
}

// LoginProgress is what the user has to do: a page opened in the browser,
// or a code to enter at CodeURL.
type LoginProgress struct {
	URL     string `json:"url,omitempty"`
	Code    string `json:"code,omitempty"`
	CodeURL string `json:"codeUrl,omitempty"`
}

type AccountRef struct {
	Account string `json:"account"`
}

// QuotaUpdate is one account's or engine's quota ("engine:codex"), as the
// agent reported it.
type QuotaUpdate struct {
	Account string       `json:"account"`
	Quota   AccountQuota `json:"quota"`
}
