package view

import (
	"reflect"
	"strings"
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

// A step of a long session does not send the whole order again.
func TestOrderSendsOnlyWhatMoved(t *testing.T) {
	for _, tt := range []struct {
		old, now string
		want     Splice
	}{
		{"a b c", "a b c d", Splice{3, 0, []string{"d"}}},
		{"a b c", "a x b c", Splice{1, 0, []string{"x"}}},
		{"a b c d", "a d", Splice{1, 2, []string{}}},
		{"a b c", "a y z c", Splice{1, 1, []string{"y", "z"}}},
		{"a a", "a a a", Splice{2, 0, []string{"a"}}},
		{"a b", "b a", Splice{0, 2, []string{"b", "a"}}},
	} {
		op := orderOp(CollItems, strings.Fields(tt.old), strings.Fields(tt.now))
		if !reflect.DeepEqual(op.Value, tt.want) {
			t.Errorf("%s -> %s: %+v", tt.old, tt.now, op.Value)
		}
	}
	if op := orderOp(CollItems, nil, []string{"a"}); !reflect.DeepEqual(op.Value, []string{"a"}) {
		t.Errorf("first: %+v", op.Value)
	}
}
