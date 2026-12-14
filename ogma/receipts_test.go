package ogma

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"testing"

	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/proto"
)

// 查不到回执会被说成“没有执行”，所以执行过的一定要查得到。
func TestReceiptsNeverLoseACommand(t *testing.T) {
	path := filepath.Join(t.TempDir(), "versta.db")
	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	s := New(Options{Store: st, Command: []string{"/usr/bin/false"}, Home: t.TempDir(), UserDir: t.TempDir(), Stderr: io.Discard})
	status := func(id string) string {
		t.Helper()
		r, err := s.receipt(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		return r.Status
	}

	cmd := proto.Command{ID: "saved", Method: proto.MethodSetSettings, Receipt: true}
	done, err := s.keepReceipt(t.Context(), cmd)
	if err != nil {
		t.Fatal(err)
	}
	done(nil)
	for _, code := range []string{"duplicate", "id_conflict"} {
		if _, err := s.keepReceipt(t.Context(), cmd); err == nil || asProtoError(err).Code != code {
			t.Fatalf("%s: %v", code, err)
		}
		cmd.Params = []byte("{}")
	}
	if got := status("saved"); got != "completed" {
		t.Errorf("a settings change is %s", got)
	}

	// 断线取消了正在执行的命令，不能说它失败了。
	conn, cancel := context.WithCancel(t.Context())
	done, err = s.keepReceipt(conn, proto.Command{ID: "cut", Method: proto.MethodPush, Receipt: true})
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	done(errors.New("signal: killed"))
	if got := status("cut"); got != "accepted" {
		t.Errorf("a push cut short is %s", got)
	}

	done, err = s.keepReceipt(t.Context(), proto.Command{ID: "unsaved", Method: proto.MethodPush, Receipt: true})
	if err != nil {
		t.Fatal(err)
	}
	if got := status("unsaved"); got != "accepted" {
		t.Errorf("while it runs it is %s", got)
	}
	st.Close()
	if _, err := s.keepReceipt(t.Context(), proto.Command{ID: "blocked", Method: proto.MethodPush, Receipt: true}); err == nil {
		t.Fatal("command accepted without durable receipt")
	}
	done(nil)
	if got := status("unsaved"); got != "completed" {
		t.Errorf("then it is %s", got)
	}
	reopened, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	if err = reopened.Acknowledge(t.Context(), "saved"); err != nil {
		t.Fatal(err)
	}
	remaining, err := reopened.UnseenReceipts(t.Context())
	if err != nil || len(remaining) != 2 {
		t.Fatalf("unacknowledged: %v %v", remaining, err)
	}
	r, err := reopened.GetReceipt(t.Context(), "unsaved")
	if err != nil || r.Status != "accepted" {
		t.Fatalf("lost receipt: %+v %v", r, err)
	}
}
