package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/shqingda/versta/kernel/perm"
	"github.com/shqingda/versta/kernel/tools"
)

// This file offers the servers' tools to the Go kernel, in its terms. It is
// all of this package that needs that kernel, and goes when it does.

// Tools are the tools of the servers cwd may use, waiting for servers
// still connecting; ones that failed are left out.
func (h *Hub) Tools(ctx context.Context, cwd string) tools.Set {
	es, _ := h.entries(cwd)
	var out tools.Set
	for _, e := range es {
		c := h.conn(cwd, e)
		select {
		case <-c.ready:
		case <-ctx.Done():
			return out
		}
		if c.err != nil {
			continue
		}
		for _, t := range c.tools {
			out = append(out, h.tool(cwd, e, c, t))
		}
	}
	return out
}

func (h *Hub) tool(cwd string, e Entry, c *conn, t *sdk.Tool) *tools.Tool {
	name := ToolName(e.Name, t.Name)
	schema, _ := json.Marshal(t.InputSchema)
	if t.InputSchema == nil {
		schema = []byte(`{"type":"object"}`)
	}
	return &tools.Tool{
		Name:        name,
		Description: t.Description,
		Schema:      schema,
		Access: func(env tools.Env, args json.RawMessage) (perm.Request, error) {
			return perm.Request{Tool: name, Kind: perm.MCP, Command: e.Name + " · " + t.Name}, nil
		},
		Run: func(ctx context.Context, env tools.Env, args json.RawMessage) (string, error) {
			if len(args) == 0 {
				args = json.RawMessage("{}")
			}
			res, err := c.session.CallTool(ctx, &sdk.CallToolParams{Name: t.Name, Arguments: args})
			if err != nil {
				if ctx.Err() == nil {
					h.drop(cwd, e, c)
				}
				return "", err
			}
			var parts []string
			for _, ct := range res.Content {
				switch ct := ct.(type) {
				case *sdk.TextContent:
					parts = append(parts, ct.Text)
				case *sdk.ImageContent:
					parts = append(parts, "[image "+ct.MIMEType+"]")
				default:
					b, _ := json.Marshal(ct)
					parts = append(parts, string(b))
				}
			}
			out := strings.Join(parts, "\n")
			if out == "" && res.StructuredContent != nil {
				b, _ := json.Marshal(res.StructuredContent)
				out = string(b)
			}
			if res.IsError {
				return "", errors.New(out)
			}
			return out, nil
		},
	}
}
