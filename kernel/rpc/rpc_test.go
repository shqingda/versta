package rpc

import (
	"context"
	"errors"
	"testing"

	"github.com/shqingda/versta/kernel/session"
	"github.com/shqingda/versta/proto"
)

func TestLoginCancel(t *testing.T) {
	started := make(chan struct{})
	s := &Server{Sessions: session.New(nil, nil), Login: func(ctx context.Context, q proto.Login, progress func(proto.LoginProgress)) (proto.Account, error) {
		close(started)
		<-ctx.Done()
		return proto.Account{}, ctx.Err()
	}}
	done := make(chan error, 1)
	go func() {
		_, err := s.handle(context.Background(), proto.Command{Method: proto.MethodLogin, Params: []byte(`{"provider":"codex","method":"codex"}`)})
		done <- err
	}()
	<-started
	if _, err := s.handle(context.Background(), proto.Command{Method: proto.MethodLoginCancel}); err != nil {
		t.Fatal(err)
	}
	var pe *proto.Error
	if err := <-done; !errors.As(err, &pe) || pe.Code != "cancelled" {
		t.Fatalf("cancelled login: %v", err)
	}
}
