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
	// Local is a server on this computer, whose key is optional.
	Local bool `json:"local,omitempty"`
}

// localProviders are servers on this computer (Ogma's Ollama and LM Studio):
// they take any key, so connecting without one sends a placeholder.
var localProviders = map[string]bool{"ollama": true, "lmstudio": true}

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

// signInNames are what signing in to a provider is done with, where it is
// not called as the provider is.
var signInNames = map[string]string{"openai": "ChatGPT", "xai": "SuperGrok / X", "kimi-coding": "Kimi Code"}

// keyURLs are the pages that make a provider's API keys.
var keyURLs = map[string]string{
	"openai":        "https://platform.openai.com/api-keys",
	"anthropic":     "https://console.anthropic.com/settings/keys",
	"google":        "https://aistudio.google.com/apikey",
	"xai":           "https://console.x.ai/",
	"openrouter":    "https://openrouter.ai/keys",
	"deepseek":      "https://platform.deepseek.com/api_keys",
	"groq":          "https://console.groq.com/keys",
	"huggingface":   "https://huggingface.co/settings/tokens",
	"moonshotai-cn": "https://platform.moonshot.cn/console/api-keys",
	"mistral":       "https://console.mistral.ai/api-keys",
	"command-code":  "https://commandcode.ai/settings/keys",
	"alibaba":       "https://modelstudio.console.alibabacloud.com/",
	"alibaba-cn":    "https://bailian.console.aliyun.com/",
}

// providers lists what an account can be added from, sign-ins first.
func (s *Store) providers() []ProviderRow {
	signIn, keys := []ProviderRow{}, []ProviderRow{}
	for _, p := range s.c.Providers {
		r := ProviderRow{ID: p.ID, Name: p.Name, Logins: []Option{}, Key: p.Key, KeyURL: keyURLs[p.ID], Local: localProviders[p.ID]}
		if p.SignIn {
			r.Logins = append(r.Logins, Option{ID: "oauth", Name: locales.SignInWith(or(signInNames[p.ID], p.Name))})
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
	for _, p := range s.c.Providers {
		if p.ID == in.Provider {
			v.Name = p.Name
			break
		}
	}
	return v
}

// login adds an account: with key, or by method's sign-in when key is "".
func (s *Store) login(provider, method, key string, device bool) ([]proto.Command, error) {
	q := proto.Login{Provider: provider, Device: device}
	key = strings.TrimSpace(key)
	if key == "" && method == "" && localProviders[provider] {
		key = "local"
	}
	if key != "" {
		q.Key = key
	} else {
		q.Method = method
	}
	cmds, err := s.c.Login(q)
	if err == nil {
		s.openLoginPage = q.Key == ""
	}
	return cmds, err
}

// Open once per login, even if multiple windows show the same progress.
func (s *Store) openSignIn(open func(string) error) {
	in := s.c.SignIn
	if !s.openLoginPage || in == nil || in.Err != "" {
		return
	}
	if url := or(in.CodeURL, in.URL); url != "" {
		s.openLoginPage = false
		if err := open(url); err != nil {
			s.err = err.Error()
		}
	}
}
