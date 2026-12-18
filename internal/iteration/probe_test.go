package iteration

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/shqingda/versta/daemon"
	"github.com/shqingda/versta/host"
	"github.com/shqingda/versta/proto"
)

type client struct {
	in  *json.Decoder
	out *json.Encoder
}

func (c client) call(method string, params, result any) error {
	return c.request(method, params, result, method == proto.MethodPrompt)
}

// A crash probe needs the prompt receipt while the turn is still active.
func (c client) request(method string, params, result any, waitForEcho bool) error {
	expected := ""
	if waitForEcho {
		expected = "echo: " + params.(proto.Prompt).Text
	}
	return c.exchange(method, params, result, expected)
}

// With a reply marker, require the matching session's successful turn end as well as its receipt.
func (c client) exchange(method string, params, result any, expected string) error {
	data, err := json.Marshal(params)
	if err != nil {
		return err
	}
	id := host.NewID()
	if err := c.out.Encode(proto.Command{ID: id, Method: method, Params: data}); err != nil {
		return err
	}
	var replied, matched bool
	done := expected == ""
	for !replied || !done {
		var f proto.Frame
		if err := c.in.Decode(&f); err != nil {
			return fmt.Errorf("%s: %w", method, err)
		}
		if f.Type == proto.FrameResponse && f.ID == id {
			if f.Error != nil {
				return fmt.Errorf("%s: %v", method, f.Error)
			}
			if result != nil {
				if err := json.Unmarshal(f.Result, result); err != nil {
					return err
				}
			}
			replied = true
		}
		if p, ok := params.(proto.Prompt); !done && ok && f.Event != nil && f.Event.SessionID == p.SessionID {
			switch f.Event.Type {
			case proto.EventMessage:
				matched = matched || bytes.Contains(f.Event.Data, []byte(expected))
			case proto.EventTurnEnd:
				var end proto.TurnEnd
				if err := json.Unmarshal(f.Event.Data, &end); err != nil {
					return err
				}
				if end.Error != "" || end.Stopped || end.Limit || !matched {
					return fmt.Errorf("offline continuation failed: %s", end.Error)
				}
				done = true
			}
		}
	}
	return nil
}

type slot struct {
	host.IsolatedPreviewConfig
	binary string
}

func (s slot) connect(pid int, work func(client) error) error {
	conn, err := net.DialTimeout("unix", s.SocketPath, time.Second)
	if err != nil {
		return err
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(25 * time.Second)); err != nil {
		return err
	}
	c := client{json.NewDecoder(conn), json.NewEncoder(conn)}
	version := "1/" + s.AppID
	if err := c.out.Encode(daemon.Handshake{Protocol: proto.Version, Version: version, Role: "desktop"}); err != nil {
		return err
	}
	var reply daemon.HandshakeReply
	if err := c.in.Decode(&reply); err != nil {
		return err
	}
	if !reply.OK || reply.PID != pid || reply.Version != version {
		return errors.New("unexpected preview daemon")
	}
	var f proto.Frame
	if err := c.in.Decode(&f); err != nil {
		return err
	}
	if f.Type != proto.FrameReady || f.Version != proto.Version {
		return errors.New("missing kernel ready")
	}
	return work(c)
}

func idle(st *daemon.StatusSnapshot) bool {
	return st.ActiveClients == 0 && st.RunningTasks == 0 && st.PendingApprovals == 0 && st.AliveTerminals == 0 && st.EnabledAutomations == 0 && len(st.ExitBlockers) == 0
}

// Only the child of this probe can receive a shutdown request.
func (s slot) probe(ctx context.Context, work func(client) error) error {
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, s.binary, "--daemon")
	cmd.Dir = s.RootDir
	cmd.Stderr = os.Stderr
	for k, v := range s.Env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	exit := make(chan error, 1)
	go func() { exit <- cmd.Wait(); close(exit) }()
	defer func() { cancel(); <-exit }()
	version := "1/" + s.AppID
	connected := false
	for {
		select {
		case err := <-exit:
			return fmt.Errorf("unexpected exit: %v", err)
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(40 * time.Millisecond):
		}
		st, err := daemon.RequestStatus(ctx, s.SocketPath, version)
		if err != nil {
			if connected {
				return err
			}
			continue
		}
		if st.PID != cmd.Process.Pid || st.Version != version {
			return errors.New("unexpected status identity")
		}
		if !connected {
			if err := s.connect(st.PID, work); err != nil {
				return err
			}
			connected = true
			continue
		}
		if idle(st) {
			if err := daemon.RequestShutdown(ctx, s.SocketPath, version); err != nil {
				return err
			}
			return <-exit
		}
	}
}

func resume(id string, send bool) func(client) error {
	return func(c client) error {
		var snap proto.Snapshot
		if err := c.call(proto.MethodSessionGet, proto.SessionRef{SessionID: id}, &snap); err != nil {
			return err
		}
		if snap.Session.ID != id || snap.Draft != "continue S4" || snap.Running {
			return errors.New("lost session or draft")
		}
		if send {
			return c.call(proto.MethodPrompt, proto.Prompt{SessionID: id, Text: "demo-offline"}, nil)
		}
		return nil
	}
}

func activate(root string, s slot) error {
	temp := filepath.Join(root, "active.new")
	if err := os.Symlink(s.RootDir, temp); err != nil {
		return err
	}
	return os.Rename(temp, filepath.Join(root, "active"))
}
