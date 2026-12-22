package ogma

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/shqingda/versta/proto"
)

// 外部智能体的进程在两轮之间保持运行，和它们自己的客户端一样。每个会话一个，
// 空闲太久或太多时关闭；下一轮再按对方自己的会话记录恢复。

const (
	// linkIdleWait is how long a session's process is kept unused.
	linkIdleWait = 30 * time.Minute
	// maxIdleLinks is how many unused ones are kept at a time.
	maxIdleLinks = 4
	// linkExitWait is how long a process has to end once its input is closed.
	// Agents write their session down, and stop what they started, on the way
	// out; a kill would leave that running with nobody to stop it.
	linkExitWait = 3 * time.Second
)

// link is a session's process of an external agent, kept between turns.
type link interface {
	// shut ends it, in good order when it can.
	shut()
	// kill ends it with all it started.
	killNow()
	// rested marks the end of a turn; restedSince says when that was, and
	// whether the process is still there.
	rested()
	restedSince() (at time.Time, alive bool)
	// busy tells whether it still runs something for the user.
	busy() bool
}

func (s *Server) linkOf(id string) link {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.links[id]
}

// dropLink ends the session's process, if it has one.
func (s *Server) dropLink(id string) {
	s.mu.Lock()
	l := s.links[id]
	delete(s.links, id)
	s.mu.Unlock()
	if l != nil {
		l.shut()
	}
}

// killLink ends l at once: what state it is in is not known.
func (s *Server) killLink(id string, l link) {
	s.mu.Lock()
	if s.links[id] == l {
		delete(s.links, id)
	}
	s.mu.Unlock()
	l.killNow()
}

// keepLink has the session's next turn go on with l.
func (s *Server) keepLink(id string, l link) {
	s.mu.Lock()
	if s.links == nil {
		s.links = map[string]link{}
	}
	s.links[id] = l
	s.mu.Unlock()
}

// restLink is called when a turn ended: the process waits for the next one,
// and those unused for longest make room.
func (s *Server) restLink(id string, l link) {
	l.rested()
	time.AfterFunc(linkIdleWait, func() { s.reapLink(id, l) })

	type idle struct {
		id string
		l  link
		at time.Time
	}
	var all []idle
	s.mu.Lock()
	for id, l := range s.links {
		if ls := s.byVersta[id]; ls != nil && ls.running {
			continue
		}
		at, _ := l.restedSince()
		all = append(all, idle{id, l, at})
	}
	s.mu.Unlock()
	slices.SortFunc(all, func(a, b idle) int { return b.at.Compare(a.at) })
	for i := maxIdleLinks; i < len(all); i++ {
		go s.closeIdleLink(all[i].id, all[i].l)
	}
}

func (s *Server) reapLink(id string, l link) {
	at, alive := l.restedSince()
	if !alive || time.Since(at) < linkIdleWait {
		return // a later turn has a timer of its own
	}
	if !s.closeIdleLink(id, l) {
		time.AfterFunc(linkIdleWait, func() { s.reapLink(id, l) })
	}
}

// closeIdleLink ends a process nothing uses: no turn, and no command left
// running for the user, such as a dev server.
func (s *Server) closeIdleLink(id string, l link) bool {
	if l.busy() {
		return false
	}
	s.mu.Lock()
	if ls := s.byVersta[id]; ls != nil && ls.running {
		s.mu.Unlock()
		return false
	}
	if s.links[id] == l {
		delete(s.links, id)
	}
	s.mu.Unlock()
	l.shut()
	return true
}

// closeLinks ends them all, as Versta itself ends.
func (s *Server) closeLinks() {
	s.mu.Lock()
	links := s.links
	s.links = nil
	s.mu.Unlock()
	var wg sync.WaitGroup
	for _, l := range links {
		wg.Go(l.shut)
	}
	wg.Wait()
}

// ownTurn begins a turn that the session's agent started by itself, between
// the user's: it shows as one of the session. ok is false when a prompt is on
// its way, whose turn takes the rest.
func (s *Server) ownTurn(id string, l link) (t *externalTurn, ctx context.Context, cancel context.CancelFunc, ok bool) {
	bg := context.Background()
	x, err := s.host.Session(bg, id)
	if err != nil {
		return nil, nil, nil, false
	}
	s.mu.Lock()
	ls := s.byVersta[id]
	if ls == nil || ls.running || s.links[id] != l {
		s.mu.Unlock()
		return nil, nil, nil, false
	}
	ls.beginTurnLocked()
	ctx, cancel = context.WithCancel(bg)
	ls.stop = cancel
	s.mu.Unlock()
	_ = s.host.Record(bg, id, proto.EventTurnStart, proto.TurnStart{})
	return &externalTurn{s: s, ls: ls, x: x}, ctx, cancel, true
}
