package client

import (
	"bytes"
	"encoding/json"
	"slices"
	"strconv"

	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

// 连接：发命令、收帧、配对回应，以及断线后靠回执查明结果。

// Unknown is a mutation whose outcome a disconnect left unknown.
type Unknown struct {
	ID, Method string
	// Outcome is empty until a receipt was read: then the receipt's
	// status, or "not received".
	Outcome string
}

type pending struct {
	method   string
	mutation bool
	done     func(json.RawMessage) []proto.Command
	failed   func(*proto.Error) []proto.Command
}

func (c *Client) send(method string, params any, p *pending) proto.Command {
	c.nextCmd++
	id := c.launch + "-" + strconv.Itoa(c.nextCmd)
	p.method = method
	c.pending[id] = p
	cmd := proto.Command{ID: id, Method: method}
	if params != nil {
		cmd.Params, _ = json.Marshal(params)
	}
	return cmd
}

func (c *Client) read(method string, params any, done func(json.RawMessage) []proto.Command) proto.Command {
	return c.send(method, params, &pending{done: done})
}

func (c *Client) mutate(method string, params any, done func(json.RawMessage) []proto.Command) proto.Command {
	return c.send(method, params, &pending{mutation: true, done: done})
}

func (c *Client) mutation(method string, params any, done func(json.RawMessage) []proto.Command) ([]proto.Command, error) {
	if !c.CanAct() {
		return nil, ErrNotReady
	}
	return []proto.Command{c.mutate(method, params, done)}, nil
}

// Receive applies one frame in wire order and returns the commands to send next.
func (c *Client) Receive(f proto.Frame) []proto.Command {
	switch f.Type {
	case proto.FrameReady:
		return c.ready(f)
	case proto.FrameResponse:
		return c.response(f)
	case proto.FrameEvent:
		if f.Event == nil {
			return nil
		}
		switch f.Event.Type {
		case proto.EventLogin:
			c.loginProgress(*f.Event)
			return nil
		case proto.EventAccounts:
			var accs []proto.Account
			if json.Unmarshal(f.Event.Data, &accs) == nil {
				c.keepAccounts(accs)
			}
			return nil
		case proto.EventAutomation:
			var it proto.Automation
			if json.Unmarshal(f.Event.Data, &it) == nil && it.ID != "" {
				c.AutomationAlerts = append(c.AutomationAlerts, it)
				if c.Automations != nil {
					for i := range c.Automations.Items {
						if c.Automations.Items[i].ID == it.ID {
							c.Automations.Items[i] = it
							break
						}
					}
				}
			}
			return nil
		case proto.EventMCP:
			if c.MCP != nil && c.Phase == Ready {
				return []proto.Command{c.readMCP(c.MCPFor)}
			}
			return nil
		}
		if f.Event.Type == proto.EventSession {
			c.sessionUpdated(*f.Event) // any session's: the list shows them all
		}
		if f.Event.Type == proto.EventQueue {
			c.returned(*f.Event) // any session's, kept until it is opened
		}
		if c.Current == nil || f.Event.SessionID != c.Current.ID {
			c.mark(*f.Event)
			return nil
		}
		switch c.Phase {
		case Syncing:
			if len(c.buffer) >= maxBuffered {
				c.buffer, c.overflow = nil, true
			} else if !c.overflow {
				c.buffer = append(c.buffer, *f.Event)
			}
		case Ready:
			return c.apply(*f.Event)
		}
	}
	return nil
}

func (c *Client) ready(f proto.Frame) []proto.Command {
	if f.Version != proto.Version {
		c.fail(locales.ProtocolMismatch(f.Version, proto.Version))
		return nil
	}
	c.Phase, c.Err, c.Instance = Handshaking, "", f.Instance
	c.Missing = slices.DeleteFunc(proto.AllCapabilities(), func(x proto.Capability) bool { return slices.Contains(f.Capabilities, x) })
	return []proto.Command{c.read(proto.MethodInitialize, nil, func(json.RawMessage) []proto.Command {
		cmds := []proto.Command{c.listAccounts(), c.listProviders(), c.read(proto.MethodSettings, nil, c.keepSettings()), c.listSessions(true, true)}
		return append(cmds, c.checkUnknown()...)
	})}
}

// checkUnknown asks for the receipt of each command a disconnect left unknown.
func (c *Client) checkUnknown() []proto.Command {
	var cmds []proto.Command
	for i := range c.Unknown {
		if c.Unknown[i].Outcome != "" {
			continue
		}
		id := c.Unknown[i].ID
		cmds = append(cmds, c.read(proto.MethodReceipt, proto.ReceiptRef{ID: id}, func(r json.RawMessage) []proto.Command {
			var rc proto.Receipt
			_ = json.Unmarshal(r, &rc)
			for j := range c.Unknown {
				if c.Unknown[j].ID != id {
					continue
				}
				switch {
				case rc.Status == "" || rc.Status == "unknown":
					c.Unknown[j].Outcome = "not received"
				case rc.Error != "":
					c.Unknown[j].Outcome = rc.Status + ": " + rc.Error
				default:
					c.Unknown[j].Outcome = rc.Status
				}
			}
			return nil
		}))
	}
	return cmds
}

// PreDecodeFrame decodes heavy response payloads (such as EventPage) on a
// background goroutine so Receive does not unmarshal them on the UI thread.
func PreDecodeFrame(f *proto.Frame) {
	if f == nil || f.Type != proto.FrameResponse || f.Error != nil || len(f.Result) == 0 {
		return
	}
	res := bytes.TrimSpace(f.Result)
	if !bytes.HasPrefix(res, []byte(`{"events":`)) {
		return
	}
	var page proto.EventPage
	if json.Unmarshal(res, &page) == nil {
		f.Decoded = &page
	}
}

func (c *Client) response(f proto.Frame) []proto.Command {
	p, ok := c.pending[f.ID]
	if !ok {
		return nil
	}
	delete(c.pending, f.ID)
	if f.Error != nil {
		if p.failed != nil {
			return p.failed(f.Error)
		}
		c.failed(p.method, f.Error)
		return nil
	}
	if p.done != nil {
		c.decoded = f.Decoded
		defer func() { c.decoded = nil }()
		return p.done(f.Result)
	}
	return nil
}

// failed is a request failing: it ends a connection being made, and is only
// told of after.
func (c *Client) failed(method string, e *proto.Error) {
	if c.Phase == Handshaking || c.Phase == Syncing {
		c.fail(e.Message)
		return
	}
	c.notice("fail", "%s", locales.RequestFailed(method, e.Message))
}

func (c *Client) fail(msg string) {
	c.Phase, c.Err = Disconnected, msg
}

// Disconnected records that the kernel went away. Unanswered mutations
// become unknown; nothing is resent.
func (c *Client) Disconnected(err error) {
	c.endStream()
	c.quotaReq, c.QuotaReading = "", ""
	c.olderRequest = ""
	c.searching, c.LoadingOlder = "", false // their answers are lost
	for id, p := range c.pending {
		if p.mutation {
			c.Unknown = append(c.Unknown, Unknown{ID: id, Method: p.method})
		}
	}
	clear(c.pending)
	clear(c.Answering)
	c.Busy, c.SignIn = false, nil
	c.buffer, c.overflow = nil, false
	c.Phase = Disconnected
	if err != nil {
		c.Err = err.Error()
	} else {
		c.Err = locales.KernelExited()
	}
}

// ErrNotReady is returned when the connection cannot take commands now.
var ErrNotReady error = notReady{}

type notReady struct{}

func (notReady) Error() string { return locales.NotConnected() }
