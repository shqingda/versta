package view

import (
	"reflect"
	"testing"
)

func TestCollOpsSendsOnlyChanges(t *testing.T) {
	d := newDiffer()
	a := Item{ID: "1", Kind: ItemUserMessage, Text: "hi"}
	b := Item{ID: "2", Kind: ItemAgentMessage, Text: "Hel"}

	ops := collOps(d, nil, CollItems, []Item{a, b})
	if len(ops) != 3 || ops[0].Op != OpUpsert || ops[1].Op != OpUpsert || ops[2].Op != OpOrder {
		t.Fatalf("first: %+v", ops)
	}

	// Nothing changed: nothing is sent.
	if ops := collOps(d, nil, CollItems, []Item{a, b}); len(ops) != 0 {
		t.Fatalf("unchanged: %+v", ops)
	}

	// The streaming message grew: only what was added is sent.
	b.Text = "Hello"
	ops = collOps(d, nil, CollItems, []Item{a, b})
	want := []Op{{Op: OpAppend, Coll: CollItems, ID: "2", Field: "text", Value: "lo"}}
	if !reflect.DeepEqual(ops, want) {
		t.Fatalf("append: %+v", ops)
	}

	// Text that does not extend what was sent replaces the item.
	b.Text = "Bye"
	ops = collOps(d, nil, CollItems, []Item{a, b})
	if len(ops) != 1 || ops[0].Op != OpUpsert || ops[0].Value.(Item).Text != "Bye" {
		t.Fatalf("rewrite: %+v", ops)
	}

	// A removed item is removed and the order follows.
	ops = collOps(d, nil, CollItems, []Item{b})
	if len(ops) != 2 || ops[0].Op != OpRemove || ops[0].ID != "1" || ops[1].Op != OpOrder {
		t.Fatalf("remove: %+v", ops)
	}
}

func TestSingleSendsOnChange(t *testing.T) {
	d := newDiffer()
	if ops := d.single(nil, CollApp, AppView{Connection: ConnReady}); len(ops) != 1 {
		t.Fatalf("first: %+v", ops)
	}
	if ops := d.single(nil, CollApp, AppView{Connection: ConnReady}); len(ops) != 0 {
		t.Fatalf("same: %+v", ops)
	}
	if ops := d.single(nil, CollCurrent, (*CurrentView)(nil)); len(ops) != 1 || ops[0].Value != (*CurrentView)(nil) {
		t.Fatalf("nil: %+v", ops)
	}
}
