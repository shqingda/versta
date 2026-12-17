package view

import (
	"encoding/json"
	"strconv"
	"testing"
)

func BenchmarkS7(b *testing.B) {
	items := make([]Item, 5000)
	for i := range items {
		items[i] = Item{ID: "e" + strconv.Itoa(i), Kind: "agent_message", Text: "检查 parser.go 的边界。"}
		if i%2 == 0 {
			items[i].Kind = "user_message"
		}
	}
	b.Run("stream", func(b *testing.B) {
		items[len(items)-1].Text = "start"
		d := newDiffer()
		collOps(d, nil, CollItems, items)
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			items[len(items)-1].Text = strconv.Itoa(i)
			if len(collOps(d, nil, CollItems, items)) != 1 {
				b.Fatal("unexpected patch")
			}
		}
	})
	p := Patch{Ops: collOps(newDiffer(), nil, CollItems, items)}
	b.Run("marshal", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := json.Marshal(p); err != nil {
				b.Fatal(err)
			}
		}
	})
}
