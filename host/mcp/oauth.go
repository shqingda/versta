package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/oauthex"
	"golang.org/x/oauth2"
)

// ErrNeedsLogin is a server that asks for a sign-in the user has not given.
var ErrNeedsLogin = errors.New("the server needs you to sign in")

// loginTimeout bounds how long a sign-in waits for the browser.
const loginTimeout = 5 * time.Minute

// TokenStore keeps what a sign-in to a server gave, by key: a secret, so
// the app keeps it in a file only the user can read.
type TokenStore interface {
	Get(key string) ([]byte, error)
	Set(key string, b []byte) error
	Delete(key string) error
}

// savedAuth is a server's client and token, enough to refresh it.
type savedAuth struct {
	ClientID     string           `json:"clientId"`
	ClientSecret string           `json:"clientSecret,omitempty"`
	AuthURL      string           `json:"authUrl"`
	TokenURL     string           `json:"tokenUrl"`
	AuthStyle    oauth2.AuthStyle `json:"authStyle,omitempty"`
	Scopes       []string         `json:"scopes,omitempty"`
	Token        *oauth2.Token    `json:"token"`
}

func (s savedAuth) config() *oauth2.Config {
	return &oauth2.Config{ClientID: s.ClientID, ClientSecret: s.ClientSecret, Scopes: s.Scopes,
		Endpoint: oauth2.Endpoint{AuthURL: s.AuthURL, TokenURL: s.TokenURL, AuthStyle: s.AuthStyle}}
}

// tokenKey names a server's sign-in: its name and address, so that a
// server moved elsewhere signs in again.
func tokenKey(e Entry) string { return "mcp:" + e.Name + " " + e.Server.URL }

// login is a sign-in under way: where the browser comes back to, and the
// page that starts it.
type login struct {
	ln       net.Listener
	redirect string
	mu       sync.Mutex
	url      string
}

func (l *login) URL() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.url
}

// fetch shows the sign-in page and waits for the browser to come back
// with a code.
func (h *Hub) fetch(l *login, name string) auth.AuthorizationCodeFetcher {
	return func(ctx context.Context, args *auth.AuthorizationArgs) (*auth.AuthorizationResult, error) {
		l.mu.Lock()
		l.url = args.URL
		l.mu.Unlock()
		if h.Changed != nil {
			h.Changed()
		}
		if h.OpenURL != nil {
			if err := h.OpenURL(args.URL); err != nil {
				return nil, err
			}
		}
		got := make(chan *auth.AuthorizationResult, 1)
		fail := make(chan error, 1)
		srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/callback" {
				http.NotFound(w, r)
				return
			}
			q := r.URL.Query()
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			if e := q.Get("error"); e != "" {
				fmt.Fprintf(w, "<p>%s</p>", html.EscapeString(e))
				select {
				case fail <- fmt.Errorf("sign-in to %s: %s", name, strings.TrimSpace(e+" "+q.Get("error_description"))):
				default:
				}
				return
			}
			fmt.Fprint(w, "<p>Signed in. You can go back to Versta.</p><p>已登录，可以回到 Versta 了。</p>")
			select {
			case got <- &auth.AuthorizationResult{Code: q.Get("code"), State: q.Get("state"), Iss: q.Get("iss")}:
			default:
			}
		})}
		go srv.Serve(l.ln)
		defer srv.Close()
		wait, cancel := context.WithTimeout(ctx, loginTimeout)
		defer cancel()
		select {
		case r := <-got:
			return r, nil
		case err := <-fail:
			return nil, err
		case <-wait.Done():
			return nil, fmt.Errorf("sign-in to %s: %w", name, wait.Err())
		}
	}
}

// oauth is the handler a remote server's connection signs in with: from
// the saved token when there is one, and through the browser only during
// a sign-in the user asked for. With neither it is nil, and a server that
// asks for a sign-in fails with ErrNeedsLogin.
func (h *Hub) oauth(e Entry, l *login) (auth.OAuthHandler, error) {
	key := tokenKey(e)
	initial := h.source(key)
	if initial == nil && l == nil {
		return nil, nil
	}
	redirect := "http://127.0.0.1/callback"
	if l != nil {
		redirect = l.redirect
	}
	return auth.NewAuthorizationCodeHandler(&auth.AuthorizationCodeHandlerConfig{
		RedirectURL: redirect,
		DynamicClientRegistrationConfig: &auth.DynamicClientRegistrationConfig{Metadata: &oauthex.ClientRegistrationMetadata{
			ClientName: "Versta", RedirectURIs: []string{redirect},
		}},
		AuthorizationCodeFetcher: func(ctx context.Context, args *auth.AuthorizationArgs) (*auth.AuthorizationResult, error) {
			if l == nil {
				return nil, ErrNeedsLogin
			}
			return h.fetch(l, e.Name)(ctx, args)
		},
		RequestRefreshToken: true,
		InitialTokenSource:  initial,
		NewTokenSource: func(ctx context.Context, c *oauth2.Config, t *oauth2.Token) (oauth2.TokenSource, error) {
			s := savedAuth{ClientID: c.ClientID, ClientSecret: c.ClientSecret, AuthURL: c.Endpoint.AuthURL,
				TokenURL: c.Endpoint.TokenURL, AuthStyle: c.Endpoint.AuthStyle, Scopes: c.Scopes, Token: t}
			h.save(key, s)
			return h.keep(key, s, c.TokenSource(tokenContext(), t)), nil
		},
	})
}

func (h *Hub) save(key string, s savedAuth) {
	if h.Tokens == nil {
		return
	}
	if b, err := json.Marshal(s); err == nil {
		h.Tokens.Set(key, b)
	}
}

// keep is src saving each new token it refreshes to; it becomes the
// source of that sign-in.
func (h *Hub) keep(key string, s savedAuth, src oauth2.TokenSource) oauth2.TokenSource {
	kept := &keptSource{h: h, key: key, saved: s, src: src}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.sources == nil {
		h.sources = map[string]oauth2.TokenSource{}
	}
	h.sources[key] = kept
	return kept
}

// source is the sign-in under key, from the store the first time; nil when
// the user has not signed in.
func (h *Hub) source(key string) oauth2.TokenSource {
	h.mu.Lock()
	src := h.sources[key]
	h.mu.Unlock()
	if src != nil || h.Tokens == nil {
		return src
	}
	var s savedAuth
	if b, err := h.Tokens.Get(key); err != nil || json.Unmarshal(b, &s) != nil || s.Token == nil {
		return nil
	}
	return h.keep(key, s, s.config().TokenSource(tokenContext(), s.Token))
}

// forget drops a sign-in, so that the next one starts over.
func (h *Hub) forget(key string) {
	h.mu.Lock()
	delete(h.sources, key)
	h.mu.Unlock()
	if h.Tokens != nil {
		h.Tokens.Delete(key)
	}
}

type keptSource struct {
	h     *Hub
	key   string
	mu    sync.Mutex
	saved savedAuth
	src   oauth2.TokenSource
}

func (k *keptSource) Token() (*oauth2.Token, error) {
	t, err := k.src.Token()
	if err != nil {
		return nil, err
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.saved.Token == nil || t.AccessToken != k.saved.Token.AccessToken {
		k.saved.Token = t
		k.h.save(k.key, k.saved)
	}
	return t, nil
}

// needsLogin is a connection that failed for want of a sign-in.
func needsLogin(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, ErrNeedsLogin) {
		return true
	}
	s := err.Error()
	return strings.Contains(s, "401") || strings.Contains(s, "Unauthorized") || strings.Contains(s, ErrNeedsLogin.Error())
}
