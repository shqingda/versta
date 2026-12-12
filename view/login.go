package view

import (
	"strings"

	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

// ProviderRow is a provider an account can be added from: by signing in
// (Logins) or with an API key (Key).
type ProviderRow struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Logins are its sign-ins: id the method, name "用 ChatGPT 登录".
	Logins []Option `json:"logins"`
	// Key is its taking an API key; KeyURL is where one is made.
	Key    bool   `json:"key,omitempty"`
	KeyURL string `json:"keyUrl,omitempty"`
	// Device is its sign-in also offering a code to enter on another device.
	Device bool `json:"device,omitempty"`
}

// SignInView is a sign-in under way and what the user has to do for it:
// finish it in the browser at URL, or enter Code at CodeURL.
type SignInView struct {
	Provider string `json:"provider"`
	Name     string `json:"name"`
	URL      string `json:"url,omitempty"`
	Code     string `json:"code,omitempty"`
	CodeURL  string `json:"codeUrl,omitempty"`
	Err      string `json:"err,omitempty"`
}

type providerDef struct {
	id, name, loginLabel, keyURL string
	oauth, device                bool
}

var ogmaProviders = []providerDef{
	{id: "openai", name: "OpenAI", loginLabel: "ChatGPT", keyURL: "https://platform.openai.com/api-keys", oauth: true, device: true},
	{id: "anthropic", name: "Anthropic", loginLabel: "Claude", keyURL: "https://console.anthropic.com/settings/keys", oauth: true},
	{id: "google", name: "Google", loginLabel: "Google", keyURL: "https://aistudio.google.com/apikey", oauth: true},
	{id: "xai", name: "xAI", loginLabel: "SuperGrok / X", keyURL: "https://console.x.ai/", oauth: true, device: true},
	{id: "openrouter", name: "OpenRouter", keyURL: "https://openrouter.ai/keys"},
	{id: "deepseek", name: "DeepSeek", keyURL: "https://platform.deepseek.com/api_keys"},
}

// providers lists what an account can be added from, sign-ins first.
func providers() []ProviderRow {
	var signIn, keys []ProviderRow
	for _, p := range ogmaProviders {
		r := ProviderRow{ID: p.id, Name: p.name, Logins: []Option{}, Key: p.keyURL != "", KeyURL: p.keyURL, Device: p.device}
		if p.oauth {
			r.Logins = append(r.Logins, Option{ID: "oauth", Name: locales.SignInWith(p.loginLabel)})
		}
		if len(r.Logins) > 0 {
			signIn = append(signIn, r)
		} else {
			keys = append(keys, r)
		}
	}
	return append(signIn, keys...)
}

// signInView is the sign-in under way, nil with none.
func (s *Store) signInView() *SignInView {
	in := s.c.SignIn
	if in == nil {
		return nil
	}
	v := &SignInView{Provider: in.Provider, Name: in.Provider, URL: in.URL, Code: in.Code, CodeURL: in.CodeURL, Err: in.Err}
	for _, p := range ogmaProviders {
		if p.id == in.Provider {
			v.Name = p.name
			break
		}
	}
	return v
}

// login adds an account: with key, or by method's sign-in when key is "".
func (s *Store) login(provider, method, key string, device bool) ([]proto.Command, error) {
	q := proto.Login{Provider: provider, Device: device}
	if key = strings.TrimSpace(key); key != "" {
		q.Key = key
	} else {
		q.Method = method
	}
	return s.c.Login(q)
}
