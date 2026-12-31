package client

import (
	"encoding/json"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/shqingda/versta/proto"
)

// tailSize is how many events of a session's log opening it reads; the
// rest come a page at a time with LoadOlder.
const tailSize = 400

// firstTurn is where a page read from the middle of a log starts: at its
// first turn, so that no turn shows without its beginning.
func firstTurn(events []proto.Event) int {
	return max(0, slices.IndexFunc(events, func(e proto.Event) bool { return e.Type == proto.EventTurnStart }))
}

// FirstEvent is the paging boundary of the loaded log.
func (c *Client) FirstEvent() int64 { return c.first }

// LoadOlder reads the page of the log before what is shown.
func (c *Client) LoadOlder() ([]proto.Command, error) {
	return c.loadOlder(tailSize)
}

// LoadToward batches distant jumps in a single roundtrip (up to 16,000 events)
// without enlarging ordinary scroll pages.
func (c *Client) LoadToward(seq int64) ([]proto.Command, error) {
	need := c.first - seq + 64
	return c.loadOlder(int(max(tailSize, min(16000, need))))
}

func (c *Client) loadOlder(limit int) ([]proto.Command, error) {
	if !c.Older || c.LoadingOlder || c.Current == nil || c.Phase != Ready {
		return nil, nil
	}
	c.LoadingOlder = true
	session := c.Current.ID
	q := proto.EventsQuery{SessionID: session, Before: c.first, Limit: limit}
	p := &pending{}
	cmd := c.send(proto.MethodEvents, q, p)
	c.olderRequest = cmd.ID
	p.failed = func(e *proto.Error) []proto.Command {
		if c.olderRequest == cmd.ID {
			c.LoadingOlder, c.olderRequest = false, ""
			c.failed(proto.MethodEvents, e)
		}
		return nil
	}
	p.done = func(r json.RawMessage) []proto.Command {
		if c.olderRequest != cmd.ID {
			return nil
		}
		c.LoadingOlder, c.olderRequest = false, ""
		if c.Current == nil || c.Current.ID != session {
			return nil
		}
		var page proto.EventPage
		if dp, ok := c.decoded.(*proto.EventPage); ok && dp != nil {
			page = *dp
		} else if json.Unmarshal(r, &page) != nil {
			return nil
		}
		events := page.Events
		if page.More {
			events = events[firstTurn(events):]
		}
		c.Older = page.More
		if len(events) == 0 {
			return nil
		}
		c.first = events[0].Seq
		tmp := &Client{
			nextKey: c.nextKey,
			Entries: make([]*Entry, 0, len(events)/2),
			Turns:   make([]Turn, 0, len(events)/4),
			Changes: Changes{
				Reverted:      map[int64]bool{},
				RevertedFiles: map[string]bool{},
			},
		}
		for _, e := range events {
			tmp.event(e)
		}
		c.nextKey = tmp.nextKey
		for _, e := range c.Entries {
			if e.Turn >= 0 {
				e.Turn += len(tmp.Turns)
			}
		}
		c.Entries = append(tmp.Entries, c.Entries...)
		c.Turns = append(tmp.Turns, c.Turns...)
		if tmp.Changes.SummaryPending && c.Changes.Read == 0 {
			c.Changes.SummaryPending = true
		}
		c.Usage = c.Usage.Add(tmp.Usage)
		return nil
	}
	return []proto.Command{cmd}, nil
}

// Search finds messages across sessions; only the latest query's answer
// is kept, in Hits.
func (c *Client) Search(query string) []proto.Command {
	return c.SearchScoped(query, "", 0)
}

// SearchScoped searches messages optionally scoped to a project cwd and offset cursor.
func (c *Client) SearchScoped(query, cwd string, offset int) []proto.Command {
	key := cwd + "\x00" + query
	if offset == 0 && key == c.searching {
		return nil // asked already
	}
	c.searching = key
	if utf8.RuneCountInString(query) < 2 {
		c.Hits, c.HitsFor = nil, query
		return nil
	}
	return []proto.Command{c.read(proto.MethodSearch, proto.SearchQuery{Query: query, Cwd: cwd, Limit: 20, Offset: offset}, func(r json.RawMessage) []proto.Command {
		if c.searching != key {
			return nil
		}
		var hits []proto.SearchHit
		json.Unmarshal(r, &hits)
		if offset > 0 {
			c.Hits = append(c.Hits, hits...)
		} else {
			c.Hits = hits
		}
		c.HitsFor = query
		if c.Hits == nil {
			c.Hits = []proto.SearchHit{}
		}
		return nil
	})}
}

// GraphTask is a task of a run_tasks call.
type GraphTask struct {
	ID, Description string
	After           []string
	// State is "" while it waits, then run, done, fail or skip; it is
	// known only for a call seen running.
	State string
	Steps []string // its sub-agent's tool calls, as Entry.Steps
	// Reason is why it failed, or the task whose failure kept it from
	// running; Output is what it answered.
	Reason, Output string
	Began, Ended   time.Time
}

func graphTasks(call proto.ToolCall) []*GraphTask {
	if call.Name != "run_tasks" {
		return nil
	}
	var a struct{ Tasks []*GraphTask }
	json.Unmarshal(call.Args, &a)
	return a.Tasks
}

// settleTasks sets how a finished call's tasks ended, as its result tells.
func (e *Entry) settleTasks() {
	var r struct{ Results, Failures, Skipped map[string]json.RawMessage }
	if len(e.Tasks) == 0 || json.Unmarshal([]byte(e.Output), &r) != nil {
		return
	}
	text := func(raw json.RawMessage) string {
		var s string
		if json.Unmarshal(raw, &s) != nil {
			return string(raw)
		}
		return s
	}
	for _, t := range e.Tasks {
		if out, ok := r.Results[t.ID]; ok {
			t.State, t.Output = "done", text(out)
		} else if why, ok := r.Failures[t.ID]; ok {
			t.State, t.Reason = "fail", text(why)
		} else {
			t.State, t.Reason = "skip", text(r.Skipped[t.ID])
		}
	}
}

func (e *Entry) task(id string) *GraphTask {
	for _, t := range e.Tasks {
		if id != "" && t.ID == id {
			return t
		}
	}
	return nil
}

// FindMessages searches the whole session independently of the global palette.
func (c *Client) FindMessages(q proto.SearchQuery, done func([]proto.SearchHit)) []proto.Command {
	return []proto.Command{c.read(proto.MethodSearch, q, func(r json.RawMessage) []proto.Command {
		var hits []proto.SearchHit
		_ = json.Unmarshal(r, &hits)
		done(hits)
		return nil
	})}
}
