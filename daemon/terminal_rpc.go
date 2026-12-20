package daemon

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net"
	"sync"
	"time"

	"github.com/shqingda/versta/proto"
)

// Terminal RPC: a connection that hands-shakes with Role "terminal" then
// sends one TerminalRequest per line and reads one TerminalReply per line,
// in order. The PTYs live in the background's TerminalHub, so they outlive
// the window; the desktop attaches to them again by key.

type TerminalRequest struct {
	Op       string   `json:"op"` // attach, read, write, resize, busy, dir, close, retain
	Key      string   `json:"key,omitempty"`
	Dir      string   `json:"dir,omitempty"`
	Shell    string   `json:"shell,omitempty"`
	Client   string   `json:"client,omitempty"`
	Offset   int64    `json:"offset,omitempty"`
	Text     string   `json:"text,omitempty"`
	Cols     int      `json:"cols,omitempty"`
	Rows     int      `json:"rows,omitempty"`
	Keys     []string `json:"keys,omitempty"`
	Takeover bool     `json:"takeover,omitempty"`
}

type TerminalReply struct {
	Error   string `json:"error,omitempty"`
	Created bool   `json:"created,omitempty"`
	Data    string `json:"data,omitempty"`
	Next    int64  `json:"next,omitempty"`
	Exited  bool   `json:"exited,omitempty"`
	Cols    int    `json:"cols,omitempty"`
	More    bool   `json:"more,omitempty"`
	Busy    bool   `json:"busy,omitempty"`
	Dir     string `json:"dir,omitempty"`
	Closed  int    `json:"closed,omitempty"`
}

func (s *Server) serveTerminals(ctx context.Context, rd *bufio.Reader, conn net.Conn) {
	enc := json.NewEncoder(conn)
	if s.Terminals == nil {
		_ = enc.Encode(HandshakeReply{OK: false, Version: s.version, Error: "this daemon hosts no terminals"})
		return
	}
	if err := enc.Encode(HandshakeReply{OK: true, Version: s.version, InstanceID: s.instanceID, Terminals: true}); err != nil {
		return
	}
	hub := s.Terminals
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	for {
		line, err := rd.ReadBytes('\n')
		if err != nil {
			return
		}
		var req TerminalRequest
		var rep TerminalReply
		if err := json.Unmarshal(line, &req); err != nil {
			rep.Error = "bad request"
		} else {
			switch req.Op {
			case "attach":
				rep.Created, err = hub.Attach(req.Key, req.Dir, req.Shell, req.Client)
			case "read":
				rep.Data, rep.Next, rep.Exited, rep.Cols, rep.More, err = hub.Read(req.Key, req.Offset)
			case "write":
				err = hub.input(req.Key, req.Client, req.Text, req.Cols, req.Rows, req.Takeover)
			case "resize":
				err = hub.Resize(req.Key, req.Client, req.Cols, req.Rows)
			case "busy":
				rep.Busy = hub.Busy(req.Key)
			case "dir":
				dctx, cancel := context.WithTimeout(ctx, time.Second)
				rep.Dir = hub.Directory(dctx, req.Key)
				cancel()
			case "close":
				hub.Close(req.Key)
			case "retain":
				rep.Closed = hub.Retain(req.Keys)
			default:
				err = errors.New("unknown terminal op " + req.Op)
			}
			if err != nil {
				rep.Error = err.Error()
			}
		}
		if enc.Encode(rep) != nil {
			return
		}
	}
}

// TerminalClient keeps long polls off the connection used for input and resize.
// Each connection carries one request at a time, with no protocol changes.
type TerminalClient struct {
	SocketPath string
	Version    string
	// CurrentVersion, when set, is used for Version: a background that was
	// started again may be another build.
	CurrentVersion func() string
	// ClientID names this desktop in the terminals' control leases.
	ClientID string

	control, reader terminalConn
}

type terminalConn struct {
	mu   sync.Mutex
	conn net.Conn
	rd   *bufio.Reader
}

func (c *terminalConn) dial(client *TerminalClient) error {
	conn, err := net.DialTimeout("unix", client.SocketPath, 2*time.Second)
	if err != nil {
		return err
	}
	version := client.Version
	if client.CurrentVersion != nil {
		version = client.CurrentVersion()
	}
	if err := json.NewEncoder(conn).Encode(Handshake{Protocol: proto.Version, Version: version, Role: "terminal"}); err != nil {
		conn.Close()
		return err
	}
	rd := bufio.NewReaderSize(conn, 256<<10)
	line, err := rd.ReadBytes('\n')
	if err != nil {
		conn.Close()
		return err
	}
	var hs HandshakeReply
	if err := json.Unmarshal(line, &hs); err != nil || !hs.OK || !hs.Terminals {
		conn.Close()
		switch {
		case err != nil:
		case !hs.OK:
			err = errors.New(hs.Error)
		default:
			err = errors.New("the running background predates terminal support; quit it to restart it")
		}
		return err
	}
	c.conn, c.rd = conn, rd
	return nil
}

func (c *TerminalClient) call(req TerminalRequest) (TerminalReply, error) {
	req.Client = c.ClientID
	ch := &c.control
	if req.Op == "read" {
		ch = &c.reader
		// A tab switch can leave the previous screen's last read pending.
		if !ch.mu.TryLock() {
			ch = &terminalConn{}
			defer ch.close()
		} else {
			defer ch.mu.Unlock()
		}
	} else {
		ch.mu.Lock()
		defer ch.mu.Unlock()
	}
	return ch.exchange(c, req)
}

func (c *terminalConn) exchange(client *TerminalClient, req TerminalRequest) (TerminalReply, error) {
	var rep TerminalReply
	for attempt := 0; attempt < 2; attempt++ {
		if c.conn == nil {
			if err := c.dial(client); err != nil {
				return rep, err
			}
		}
		_ = c.conn.SetDeadline(time.Now().Add(5 * time.Second))
		err := json.NewEncoder(c.conn).Encode(req)
		sent := err == nil
		var line []byte
		if err == nil {
			line, err = c.rd.ReadBytes('\n')
		}
		if err != nil {
			// The background restarted or the connection broke: try once
			// more on a new connection, except input that already went out,
			// which must not reach the shell twice.
			c.conn.Close()
			c.conn, c.rd = nil, nil
			if sent && req.Op == "write" {
				return rep, err
			}
			continue
		}
		if err := json.Unmarshal(line, &rep); err != nil {
			return rep, err
		}
		if rep.Error != "" {
			return rep, errors.New(rep.Error)
		}
		return rep, nil
	}
	return rep, errors.New("background terminals unreachable")
}

// Close drops both connections; the shells go on in the background.
func (c *TerminalClient) Close() {
	c.control.close()
	c.reader.close()
}

func (c *terminalConn) close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn != nil {
		c.conn.Close()
		c.conn, c.rd = nil, nil
	}
}

// Attach returns the background shell under key, starting it in dir if it
// is not running.
func (c *TerminalClient) Attach(key, dir, shell string) (*RemoteShell, bool, error) {
	rep, err := c.call(TerminalRequest{Op: "attach", Key: key, Dir: dir, Shell: shell})
	if err != nil {
		return nil, false, err
	}
	return &RemoteShell{c: c, key: key}, rep.Created, nil
}

// Retain closes the background's idle shells whose keys are not in keys.
func (c *TerminalClient) Retain(keys []string) (int, error) {
	rep, err := c.call(TerminalRequest{Op: "retain", Keys: keys})
	return rep.Closed, err
}

// RemoteShell is one background shell, with the methods of terminal.Shell
// the desktop uses.
type RemoteShell struct {
	c          *TerminalClient
	key        string
	input      sync.Mutex
	cols, rows int
}

func (r *RemoteShell) ReadSized(offset int64) (string, int64, bool, int, bool) {
	rep, err := r.c.call(TerminalRequest{Op: "read", Key: r.key, Offset: offset})
	if err != nil {
		return "", offset, true, 0, false
	}
	return rep.Data, rep.Next, rep.Exited, rep.Cols, rep.More
}

func (r *RemoteShell) Write(text string) error {
	r.input.Lock()
	defer r.input.Unlock()
	_, err := r.c.call(TerminalRequest{Op: "write", Key: r.key, Text: text, Takeover: true, Cols: r.cols, Rows: r.rows})
	return err
}

func (r *RemoteShell) Resize(cols, rows int) error {
	r.input.Lock()
	defer r.input.Unlock()
	// Remember even a refused resize for this window's next keystroke.
	r.cols, r.rows = cols, rows
	_, err := r.c.call(TerminalRequest{Op: "resize", Key: r.key, Cols: cols, Rows: rows})
	return err
}

func (r *RemoteShell) Busy() bool {
	rep, err := r.c.call(TerminalRequest{Op: "busy", Key: r.key})
	return err == nil && rep.Busy
}

func (r *RemoteShell) Directory(context.Context) string {
	rep, _ := r.c.call(TerminalRequest{Op: "dir", Key: r.key})
	return rep.Dir
}

func (r *RemoteShell) Close() {
	_, _ = r.c.call(TerminalRequest{Op: "close", Key: r.key})
}
