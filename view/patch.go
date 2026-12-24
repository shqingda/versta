package view

import (
	"bytes"
	"encoding/json"
	"strings"
)

// Patch is one step of the view, sent on the event stream: its ops apply in
// order to the view of revision Rev-1. A page that missed a revision reads
// the whole view again with Versta.Snapshot.
type Patch struct {
	Rev int64 `json:"rev"`
	Ops []Op  `json:"ops"`
}

// OpKind is what an op does.
type OpKind string

const (
	// OpSet replaces a singleton part of the view (Coll "app", "current",
	// "composer", ...) with Value, or clears it when Value is null.
	OpSet OpKind = "set"
	// OpUpsert puts Value under ID in the collection Coll.
	OpUpsert OpKind = "upsert"
	// OpRemove takes ID out of the collection Coll.
	OpRemove OpKind = "remove"
	// OpAppend appends Value, a string, to the field Field of ID in Coll:
	// the text of a message as it streams.
	OpAppend OpKind = "append"
	// OpOrder sets the order of the collection Coll: Value is the IDs, or a
	// Splice of those the page has.
	OpOrder OpKind = "order"
)

// Op is one change of the view.
type Op struct {
	Op    OpKind `json:"op"`
	Coll  string `json:"coll"`
	ID    string `json:"id,omitempty"`
	Field string `json:"field,omitempty"`
	Value any    `json:"value,omitempty"`
}

// Splice is a change of an order: at At, Del IDs give way to IDs. A long
// session's order is too long to send whole with every step: WebKit keeps
// each long message in memory of its own until the page collects garbage.
type Splice struct {
	At  int      `json:"at"`
	Del int      `json:"del"`
	IDs []string `json:"ids"`
}

// orderOp tells of the order that takes the place of old.
func orderOp(coll string, old, order []string) Op {
	if len(old) == 0 || len(order) == 0 {
		return Op{Op: OpOrder, Coll: coll, Value: order}
	}
	at := 0
	for at < len(old) && at < len(order) && old[at] == order[at] {
		at++
	}
	end := 0
	for end < len(old)-at && end < len(order)-at && old[len(old)-1-end] == order[len(order)-1-end] {
		end++
	}
	return Op{Op: OpOrder, Coll: coll, Value: Splice{At: at, Del: len(old) - at - end, IDs: order[at : len(order)-end]}}
}

// Collections and singletons of the view, the Coll of ops.
const (
	CollApp         = "app"
	CollCurrent     = "current"
	CollComposer    = "composer"
	CollProjects    = "projects"
	CollInspector   = "inspector"
	CollChanges     = "changes"
	CollPalette     = "palette"
	CollAutoPage    = "autoPage"
	CollAutomations = "automations"
	CollSettings    = "settings"
	CollSessions    = "sessions"
	CollItems       = "items"
	CollPermissions = "permissions"
)

// identified is a member of a collection.
type identified interface{ key() string }

// differ remembers what the page was last sent, to send it only changes.
type differ struct {
	tree    *FilesPane
	singles map[string][]byte
	colls   map[string]*collState
}

type collState struct {
	order    []string
	enc      map[string][]byte
	meta     map[string]any    // comparable snapshot for fastTexter items
	items    map[string]Item   // typed snapshot for Item collections (zero boxing)
	itemList []Item            // order-aligned snapshot for O(1)-per-item streaming diff
	text     map[string]string // the streamed text of members that have one
	big      map[string]any    // the big part of members that split
}

func newDiffer() *differ {
	return &differ{singles: map[string][]byte{}, colls: map[string]*collState{}}
}

// single adds an OpSet to ops when v differs from what was sent for coll.
func (d *differ) single(ops []Op, coll string, v any) []Op {
	// The file tree and preview are copy-on-write. Compare the small
	// inspector fields independently so a stream tick never encodes an
	// unchanged image or highlighted document.
	treeChanged := false
	compare := v
	if coll == CollInspector {
		var tree *FilesPane
		if insp, ok := v.(*InspectorView); ok && insp != nil {
			small := *insp
			tree, small.Tree = small.Tree, nil
			compare = &small
		}
		treeChanged = d.tree != tree
		d.tree = tree
	}
	b, _ := json.Marshal(compare)
	if old, ok := d.singles[coll]; ok && !treeChanged && bytes.Equal(old, b) {
		return ops
	}
	d.singles[coll] = b
	return append(ops, Op{Op: OpSet, Coll: coll, Value: v})
}

// texter is a member whose Text streams: an unchanged member whose text
// grew is sent as an OpAppend of what was added.
type texter interface {
	identified
	streamText() string
	withoutText() any
}

// fastTexter avoids json.Marshal reflection when diffing unchanged metadata.
type fastTexter interface {
	texter
	equalRest(other any) bool
}

// splitter is a member with a big part that is the same when its pointer
// is, so that telling whether the member changed does not encode it.
type splitter interface{ split() (rest, big any) }

// coll adds the ops that turn what was sent for coll into items.
func collOps[T identified](d *differ, ops []Op, coll string, items []T) []Op {
	if slice, ok := any(items).([]Item); ok {
		return itemCollOps(d, ops, coll, slice)
	}
	st := d.colls[coll]
	if st == nil {
		st = &collState{enc: map[string][]byte{}, meta: map[string]any{}, text: map[string]string{}, big: map[string]any{}}
		d.colls[coll] = st
	}
	order := make([]string, len(items))
	seen := make(map[string]bool, len(items))
	for i, it := range items {
		id := it.key()
		order[i] = id
		seen[id] = true
		if ft, ok := any(it).(fastTexter); ok {
			text := ft.streamText()
			rest := ft.withoutText()
			oldMeta, had := st.meta[id]
			oldText := st.text[id]
			st.meta[id], st.text[id] = rest, text
			if had && ft.equalRest(oldMeta) {
				switch {
				case text == oldText:
					continue
				case strings.HasPrefix(text, oldText):
					ops = append(ops, Op{Op: OpAppend, Coll: coll, ID: id, Field: "text", Value: text[len(oldText):]})
					continue
				}
			}
			ops = append(ops, Op{Op: OpUpsert, Coll: coll, ID: id, Value: it})
			continue
		}
		if t, ok := any(it).(texter); ok {
			text := t.streamText()
			rest, _ := json.Marshal(t.withoutText())
			old, had := st.enc[id]
			oldText := st.text[id]
			st.enc[id], st.text[id] = rest, text
			if had && bytes.Equal(old, rest) {
				switch {
				case text == oldText:
					continue
				case strings.HasPrefix(text, oldText):
					ops = append(ops, Op{Op: OpAppend, Coll: coll, ID: id, Field: "text", Value: text[len(oldText):]})
					continue
				}
			}
			ops = append(ops, Op{Op: OpUpsert, Coll: coll, ID: id, Value: it})
			continue
		}
		rest, big := any(it), any(nil)
		if t, ok := any(it).(splitter); ok {
			rest, big = t.split()
		}
		b, _ := json.Marshal(rest)
		if old, had := st.enc[id]; had && bytes.Equal(old, b) && st.big[id] == big {
			continue
		}
		st.enc[id], st.big[id] = b, big
		ops = append(ops, Op{Op: OpUpsert, Coll: coll, ID: id, Value: it})
	}
	for _, id := range st.order {
		if !seen[id] {
			delete(st.enc, id)
			delete(st.meta, id)
			delete(st.text, id)
			delete(st.big, id)
			ops = append(ops, Op{Op: OpRemove, Coll: coll, ID: id})
		}
	}
	if !equalStrings(st.order, order) {
		ops = append(ops, orderOp(coll, st.order, order))
		st.order = order
	}
	return ops
}

func itemCollOps(d *differ, ops []Op, coll string, items []Item) []Op {
	st := d.colls[coll]
	if st == nil {
		st = &collState{items: make(map[string]Item, len(items))}
		d.colls[coll] = st
	} else if st.items == nil {
		st.items = make(map[string]Item, len(items))
	}
	if len(items) == len(st.itemList) {
		sameOrder := true
		for i := range items {
			if items[i].ID != st.itemList[i].ID {
				sameOrder = false
				break
			}
		}
		if sameOrder {
			for i := range items {
				it := &items[i]
				old := &st.itemList[i]
				if itemEqualRest(it, old) {
					if it.Text == old.Text {
						continue
					}
					if strings.HasPrefix(it.Text, old.Text) {
						ops = append(ops, Op{Op: OpAppend, Coll: coll, ID: it.ID, Field: "text", Value: it.Text[len(old.Text):]})
						st.itemList[i] = *it
						st.items[it.ID] = *it
						continue
					}
				}
				st.itemList[i] = *it
				st.items[it.ID] = *it
				ops = append(ops, Op{Op: OpUpsert, Coll: coll, ID: it.ID, Value: *it})
			}
			return ops
		}
	}
	order := make([]string, len(items))
	seen := make(map[string]struct{}, len(items))
	nextList := make([]Item, len(items))
	for i := range items {
		it := &items[i]
		id := it.ID
		order[i] = id
		seen[id] = struct{}{}
		nextList[i] = *it
		if old, had := st.items[id]; had && itemEqualRest(it, &old) {
			if it.Text == old.Text {
				continue
			}
			if strings.HasPrefix(it.Text, old.Text) {
				ops = append(ops, Op{Op: OpAppend, Coll: coll, ID: id, Field: "text", Value: it.Text[len(old.Text):]})
				st.items[id] = *it
				continue
			}
		}
		st.items[id] = *it
		ops = append(ops, Op{Op: OpUpsert, Coll: coll, ID: id, Value: *it})
	}
	for _, id := range st.order {
		if _, ok := seen[id]; !ok {
			delete(st.items, id)
			ops = append(ops, Op{Op: OpRemove, Coll: coll, ID: id})
		}
	}
	if !equalStrings(st.order, order) {
		ops = append(ops, orderOp(coll, st.order, order))
		st.order = order
	}
	st.itemList = nextList
	return ops
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
