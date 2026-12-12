package view

import (
	"strings"

	"github.com/shqingda/versta/llm/auth"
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

// providers lists what an account can be added from, sign-ins first.
func providers() []ProviderRow {
	var signIn, keys []ProviderRow
	for _, p := range auth.Providers {
		if p.ID == "custom" || len(p.Logins) == 0 && p.KeyURL == "" {
			continue
		}
		r := ProviderRow{ID: p.ID, Name: p.Name, Logins: []Option{}, Key: p.KeyURL != "", KeyURL: p.KeyURL}
		for _, id := range p.Logins {
			if m := auth.Methods[id]; m != nil {
				r.Logins = append(r.Logins, Option{ID: id, Name: locales.SignInWith(strings.TrimPrefix(m.Label, "Sign in with "))})
				if _, ok := m.Flow.(*auth.Codex); ok {
					r.Device = true
				}
			}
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
	if p, ok := auth.Lookup(in.Provider); ok {
		v.Name = p.Name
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
