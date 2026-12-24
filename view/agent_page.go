package view

import (
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/shqingda/versta/host/pages"
	"github.com/shqingda/versta/proto"
)

// The pages agents look at, each session's its own and none of the user's
// tabs: what an agent does there takes nothing from the user's hands. What is
// said here is for the agent, and so in English.

// AgentJob is a step in the page of a session's agent.
type AgentJob struct {
	proto.PageStep
	Address string // open: what to load
}

// AgentPage is how the page is after a step.
type AgentPage struct {
	State  json.RawMessage // what the page's reader says, see pageRead
	Errors []string
	Notes  []string // what else the agent should know
	Image  []byte
	Err    string
}

// pageRead is a page as text.
type pageRead struct {
	Title, URL, Text                  string
	Width, Height, Scroll, Full, Wide int
	Status                            int
}

// answerPages has the pane take the steps agents asked for.
func (s *Store) answerPages() {
	asks := s.c.PageAsks
	s.c.PageAsks = nil
	for _, ask := range asks {
		pane := s.web.pane
		go func() {
			a := s.agentStep(pane, ask)
			a.ID = ask.ID
			s.call(func() { s.send(s.c.AnswerPage(a)) })
		}()
	}
}

// agentStep takes one step, off the loop.
func (s *Store) agentStep(pane WebPane, ask proto.PageAsk) proto.PageAnswer {
	failed := func(why string) proto.PageAnswer { return proto.PageAnswer{Error: why} }
	if pane == nil {
		return failed("This window has no browser.")
	}
	job := AgentJob{PageStep: ask.PageStep}
	if ask.Width != 0 && (ask.Width < 320 || ask.Width > 1920) {
		return failed("width must be from 320 to 1920.")
	}
	switch ask.Action {
	case proto.PageOpen:
		address, err := agentAddress(&s.web.agents, ask.Cwd, ask.Target)
		if err != nil {
			return failed(err.Error())
		}
		job.Address = address
	case proto.PageClick, proto.PageType:
		if ask.Ref < 1 {
			return failed(ask.Action + " needs the ref of a control: the number that read gives it.")
		}
	case proto.PagePress:
		if ask.Text == "" {
			return failed("press needs the key in text, such as Enter.")
		}
	case proto.PageRead, proto.PageScreenshot:
	default:
		return failed("action must be one of " + strings.Join(proto.PageActions(), ", ") + ".")
	}
	done := make(chan AgentPage, 1)
	pane.Work(ask.SessionID, job, func(p AgentPage) { done <- p })
	return pageAnswer(<-done, &s.web.agents)
}

// agentAddress is where target is: a page of the folder cwd, served from this
// machine, or an address on it.
func agentAddress(server *pages.Server, cwd, target string) (string, error) {
	target = strings.TrimSpace(target)
	if target == "" {
		return "", fmt.Errorf("open needs a target: an HTML file of the workspace, or an http address on this machine.")
	}
	if name, _, err := net.SplitHostPort(strings.SplitN(target, "/", 2)[0]); err == nil && !strings.Contains(target, "://") && thisMachine(name) {
		target = "http://" + target
	}
	if u, err := url.Parse(target); err == nil && u.Host != "" {
		if u.Scheme != "http" && u.Scheme != "https" || !thisMachine(u.Hostname()) {
			return "", fmt.Errorf("Only addresses on this machine open here, not %s.", u.Host)
		}
		at := u.Host
		if u.Port() == "" {
			at = net.JoinHostPort(u.Hostname(), map[string]string{"http": "80", "https": "443"}[u.Scheme])
		}
		conn, err := net.DialTimeout("tcp", at, 3*time.Second)
		if err != nil {
			return "", fmt.Errorf("Nothing answers at %s. Start the server first, and leave it running in the background.", u.Host)
		}
		conn.Close()
		return u.String(), nil
	}
	file := strings.TrimPrefix(target, "file://")
	if !filepath.IsAbs(file) {
		file = filepath.Join(cwd, file)
	}
	rel, err := filepath.Rel(cwd, file)
	if err == nil {
		_, ok := inside(rel)
		if !ok {
			err = os.ErrPermission
		}
	}
	if err != nil {
		return "", fmt.Errorf("%s is outside the workspace.", target)
	}
	if !isPage(file) {
		return "", fmt.Errorf("%s is not an HTML file.", target)
	}
	if info, err := os.Stat(file); err != nil || !info.Mode().IsRegular() {
		return "", fmt.Errorf("There is no file %s.", rel)
	}
	return server.Address(file)
}

func thisMachine(name string) bool {
	return name == "localhost" || strings.HasSuffix(name, ".localhost") || net.ParseIP(name).IsLoopback()
}

// OnThisMachine reports whether an agent's page may go to address.
func OnThisMachine(address string) bool {
	u, err := url.Parse(address)
	if err != nil {
		return false
	}
	switch u.Scheme {
	case "http", "https":
		return thisMachine(u.Hostname())
	case "about", "blob", "data":
		return true
	}
	return false
}

// pageAnswer tells the agent how the page is.
func pageAnswer(p AgentPage, server *pages.Server) proto.PageAnswer {
	var b strings.Builder
	if p.Err != "" {
		b.WriteString(p.Err)
	}
	var r pageRead
	if len(p.State) > 0 && json.Unmarshal(p.State, &r) == nil {
		at := r.URL
		if file, ok := server.File(at); ok {
			at = filepath.Base(file)
		}
		fmt.Fprintf(&b, "%s — %s\nwindow %d×%d", plainLine(r.Title, 200), plainLine(at, 300), r.Width, r.Height)
		if r.Full > r.Height {
			fmt.Fprintf(&b, ", page %d high, scrolled to %d", r.Full, r.Scroll)
		}
		if r.Wide > 0 {
			fmt.Fprintf(&b, "\nProblem: the page is %d wider than the window, so it scrolls sideways.", r.Wide)
		}
		if r.Status >= 400 {
			fmt.Fprintf(&b, "\nProblem: the server answered %d.", r.Status)
		}
	}
	for _, note := range p.Notes {
		b.WriteString("\n" + note)
	}
	if len(p.Errors) > 0 {
		b.WriteString("\nScript errors since the last step:")
		for _, e := range p.Errors {
			b.WriteString("\n- " + plainLine(e, 400))
		}
	}
	if p.Err != "" {
		return proto.PageAnswer{Error: strings.TrimSpace(b.String())}
	}
	if r.Text != "" {
		b.WriteString("\n\n" + r.Text)
	}
	return proto.PageAnswer{Text: strings.TrimSpace(b.String()), Image: p.Image}
}
