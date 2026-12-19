package view

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/proto"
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

// BenchmarkStreamAfterEdits is a frame of a streaming reply in a session
// with 30 finished edits; a frame has 30 ms.
func BenchmarkStreamAfterEdits(b *testing.B) {
	s := NewStore("/w", nil, func(Patch) {})
	go func() {
		for range s.out {
		}
	}()
	s.c.Phase, s.c.Settings, s.c.Busy = client.Ready, &proto.Settings{}, true
	s.c.Sessions = []proto.Session{{ID: "s", Cwd: "/w"}}
	s.c.Current = &s.c.Sessions[0]
	s.c.Turns = []client.Turn{{Seq: 1}}
	for i := range 30 {
		path := fmt.Sprintf("pkg/f%d.go", i)
		old := strings.Repeat(fmt.Sprintf("\tif err := load(%d); err != nil {\n", i), 8)
		args, _ := json.Marshal(map[string]string{"path": path, "old_text": old, "new_text": old + "\treturn nil\n"})
		s.c.Entries = append(s.c.Entries, &client.Entry{Key: i + 1, Role: client.Tool, Text: "edit_file", CallID: strconv.Itoa(i),
			Args: args, Output: "Updated " + path + " (1 replacement at line 1)", Done: true})
	}
	reply := &client.Entry{Key: 99, Role: client.Assistant}
	s.c.Entries = append(s.c.Entries, reply)
	s.flush()
	b.ReportAllocs()
	for b.Loop() {
		reply.Text += "x"
		s.flush()
	}
}
