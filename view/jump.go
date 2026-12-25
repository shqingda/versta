package view

import (
	"slices"
	"strconv"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/proto"
)

// A search result names a durable event. Its display key only exists after
// binding the session and reading the page containing that event.
type messageJump struct {
	session string
	seq     int64
	request int
	target  string
	before  int64
}

func (s *Store) jumpTo(id string, seq int64) ([]proto.Command, error) {
	if id == "" || seq <= 0 {
		return nil, errNoRequest
	}
	cmds, err := s.c.Open(id)
	if err != nil {
		return nil, err
	}
	s.page = PageSession
	s.jump = messageJump{session: id, seq: seq, request: s.jump.request + 1}
	return cmds, nil
}

func (s *Store) followJump() []proto.Command {
	j, c := &s.jump, s.c
	if j.session == "" || c.Phase != client.Ready {
		return nil
	}
	if c.Current == nil || c.Current.ID != j.session {
		j.session = ""
		return nil
	}
	if j.target != "" {
		return nil
	}
	for _, e := range c.Entries {
		if e.Seq == j.seq && (e.Role == client.User || e.Role == client.Assistant) {
			j.target = "e" + strconv.Itoa(e.Key)
			return nil
		}
	}
	if c.LoadingOlder {
		return nil
	}
	// Stop on deleted messages and failed or non-advancing pages.
	first := c.FirstEvent()
	if !c.Older || first <= j.seq || j.before == first {
		j.session = ""
		return nil
	}
	j.before = first
	cmds, _ := c.LoadToward(j.seq)
	return cmds
}

// JumpPrompt goes to the user's prompt before or after where they read: at
// is an item there, and on is false when they are past it, not at it.
func (v *Versta) JumpPrompt(at string, on, forward bool) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.jumpPrompt(at, on, forward) })
}

func (s *Store) jumpPrompt(at string, on, forward bool) ([]proto.Command, error) {
	items := s.items()
	i := slices.IndexFunc(items, func(it Item) bool { return it.ID == at })
	if i < 0 {
		return nil, nil
	}
	step := 1
	if !forward {
		step = -1
		if !on {
			i++ // the item itself is the one before
		}
	}
	for i += step; i >= 0 && i < len(items); i += step {
		if items[i].Kind == ItemUserMessage {
			s.page = PageSession
			s.jump = messageJump{session: s.currentID(), target: items[i].ID, request: s.jump.request + 1}
			return nil, nil
		}
	}
	if !forward && s.c.Older {
		return s.c.LoadOlder()
	}
	return nil, nil
}
