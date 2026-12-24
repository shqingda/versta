package view

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/proto"
)

// Outgoing is a command that was sent and not answered yet. What it said is
// not kept. After a quit its id is looked up; it is never sent again.
type Outgoing struct {
	ID, Method, SessionID string
}

const outgoingCap = 64

// outgoing keeps those commands in a file, on the store's loop. It is there
// for the rare quit between a command and its answer, so failing to write it
// stops nothing.
type outgoing struct {
	dir    string
	loaded bool
	items  []Outgoing
}

// load gives c the commands the last run left, once.
func (o *outgoing) load(c *client.Client) {
	if o.dir == "" || o.loaded {
		return
	}
	o.loaded = true
	left := ReadOutgoing(o.dir)
	for _, it := range left {
		c.NoteSent(it.ID, it.Method, it.SessionID)
	}
	o.items = append(left, o.items...)
}

// note keeps the commands about to be sent that have a receipt to look up.
// A draft is saved again and again, and nobody asks what came of one save.
func (o *outgoing) note(c *client.Client, cmds []proto.Command) {
	if o.dir == "" {
		return
	}
	n := len(o.items)
	for _, cmd := range cmds {
		if !cmd.Receipt || cmd.Method == proto.MethodDraftSet {
			continue
		}
		session := c.PendingSession(cmd.ID)
		if session == "" {
			var ref struct {
				SessionID string `json:"sessionId"`
			}
			_ = json.Unmarshal(cmd.Params, &ref)
			session = ref.SessionID
		}
		o.items = append(o.items, Outgoing{ID: cmd.ID, Method: cmd.Method, SessionID: session})
	}
	if len(o.items) > n {
		o.items = o.items[max(0, len(o.items)-outgoingCap):]
		_ = WriteOutgoing(o.dir, o.items)
	}
}

// forget drops the commands with these ids.
func (o *outgoing) forget(ids []string) {
	n := len(o.items)
	o.items = slices.DeleteFunc(o.items, func(it Outgoing) bool { return slices.Contains(ids, it.ID) })
	if len(o.items) < n {
		_ = WriteOutgoing(o.dir, o.items)
	}
}

func outgoingFile(dir string) string { return filepath.Join(dir, "outgoing.json") }

// WriteOutgoing replaces the file whole. A killed process leaves what it
// wrote to the system, so nothing waits for the disk.
func WriteOutgoing(dir string, items []Outgoing) error {
	b, err := json.Marshal(items)
	if err != nil {
		return err
	}
	tmp := outgoingFile(dir) + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, outgoingFile(dir))
}

// ReadOutgoing reads the file. One that is missing or broken has nothing.
func ReadOutgoing(dir string) []Outgoing {
	b, err := os.ReadFile(outgoingFile(dir))
	if err != nil {
		return nil
	}
	var items []Outgoing
	if json.Unmarshal(b, &items) != nil {
		return nil
	}
	return items
}
