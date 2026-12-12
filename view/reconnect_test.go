package view

import (
	"context"
	"encoding/json"
	"io"
	"testing"
	"time"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/proto"
)

type reconnectKernel struct{ started chan string }

func (k reconnectKernel) Serve(ctx context.Context, r io.Reader, w io.Writer) error {
	if err := json.NewEncoder(w).Encode(proto.Frame{Type: proto.FrameReady, Version: proto.Version}); err != nil {
		return err
	}
	var cmd proto.Command
	if err := json.NewDecoder(r).Decode(&cmd); err != nil {
		return err
	}
	k.started <- cmd.Method
	return nil
}

func TestReconnectAfterEOF(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	k := reconnectKernel{make(chan string, 2)}
	s := NewStore(t.TempDir(), nil, func(Patch) {})
	go s.Serve(ctx, k)
	for i := 0; i < 2; i++ {
		select {
		case method := <-k.started:
			if method != proto.MethodInitialize {
				t.Fatal(method)
			}
		case <-ctx.Done():
			t.Fatal("missing handshake", i)
		}
		if i == 1 {
			break
		}
		for {
			done := make(chan bool, 1)
			s.post(ctx, func() { done <- s.c.Phase == client.Disconnected })
			select {
			case ok := <-done:
				if ok {
					goto retry
				}
			case <-ctx.Done():
				t.Fatal("missing EOF")
			}
			time.Sleep(time.Millisecond)
		}
	retry:
		if err := NewService(s).Reconnect(); err != nil {
			t.Fatal(err)
		}
	}
}
