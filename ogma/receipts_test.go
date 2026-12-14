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
	st, err := store.Open(filepath.Join(t.TempDir(), "versta.db"))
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

	s.keepReceipt(t.Context(), proto.Command{ID: "saved", Method: proto.MethodSetSettings, Receipt: true})(nil)
	if got := status("saved"); got != "completed" {
		t.Errorf("a settings change is %s", got)
	}

	// 断线取消了正在执行的命令，不能说它失败了。
	conn, cancel := context.WithCancel(t.Context())
	done := s.keepReceipt(conn, proto.Command{ID: "cut", Method: proto.MethodPush, Receipt: true})
	cancel()
	done(errors.New("signal: killed"))
	if got := status("cut"); got != "accepted" {
		t.Errorf("a push cut short is %s", got)
	}

	st.Close() // 之后写库都会失败
	done = s.keepReceipt(t.Context(), proto.Command{ID: "unsaved", Method: proto.MethodPush, Receipt: true})
	if got := status("unsaved"); got != "accepted" {
		t.Errorf("while it runs it is %s", got)
	}
	done(nil)
	if got := status("unsaved"); got != "completed" {
		t.Errorf("then it is %s", got)
	}
}
