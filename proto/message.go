package proto

import (
	"encoding/json"
	"strings"
)

// Role is who said a message.
type Role string

const (
	User      Role = "user"
	Assistant Role = "assistant"
)

// Message is one turn. Tool results travel in a user message.
type Message struct {
	Role  Role   `json:"role"`
	Parts []Part `json:"parts"`
}

// Part is one piece of a message: exactly one of its fields is set.
type Part struct {
	Text       string      `json:"text,omitempty"`
	Thinking   *Thinking   `json:"thinking,omitempty"`
	Image      *Image      `json:"image,omitempty"`
	ToolCall   *ToolCall   `json:"toolCall,omitempty"`
	ToolResult *ToolResult `json:"toolResult,omitempty"`
}

// Thinking is reasoning the model showed.
type Thinking struct {
	Text      string `json:"text,omitempty"`
	Signature string `json:"signature,omitempty"`
	Opaque    string `json:"opaque,omitempty"`
	Provider  string `json:"provider,omitempty"`
}

// Image is an inline attachment (image or file) persisted with a draft or message.
type Image struct {
	ID        string `json:"id,omitempty"`
	Name      string `json:"name,omitempty"`
	MediaType string `json:"mediaType"` // image/png, text/plain, application/pdf…
	Data      []byte `json:"data"`
	// Path is where the file is on this computer: the agent reads it there.
	// A video or a large file has only this, and no Data.
	Path string `json:"path,omitempty"`
}

// IsImage reports whether the attachment is a model-supported raster image.
func (a Image) IsImage() bool {
	switch a.MediaType {
	case "image/png", "image/jpeg", "image/gif", "image/webp":
		return true
	default:
		return false
	}
}

// ToolCall is the model asking to run a tool.
type ToolCall struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Args      json.RawMessage `json:"args"` // a JSON object
	Signature string          `json:"signature,omitempty"`
}

// ToolResult answers a ToolCall.
type ToolResult struct {
	CallID  string  `json:"callId"`
	Name    string  `json:"name"`
	Content string  `json:"content"`
	Images  []Image `json:"images,omitempty"`
	IsError bool    `json:"isError,omitempty"`
	// Skipped is a call the user declined: it did not run.
	Skipped       bool  `json:"skipped,omitempty"`
	ExitCode      *int  `json:"exitCode,omitempty"`
	ProcessExited *bool `json:"processExited,omitempty"`
}

// Text returns a message of plain text.
func Text(role Role, s string) Message { return Message{Role: role, Parts: []Part{{Text: s}}} }

// PlainText joins all text parts of a message.
func (m Message) PlainText() string {
	var b strings.Builder
	for _, p := range m.Parts {
		b.WriteString(p.Text)
	}
	return b.String()
}

// Call builds a ToolCall with JSON-encoded args.
func Call(id, name string, args any) ToolCall {
	b, _ := json.Marshal(args)
	return ToolCall{ID: id, Name: name, Args: b}
}

// Usage counts tokens of a model call or turn.
type Usage struct {
	Input      int `json:"input"`
	Output     int `json:"output"`
	CacheRead  int `json:"cacheRead,omitempty"`
	CacheWrite int `json:"cacheWrite,omitempty"`
	Reasoning  int `json:"reasoning,omitempty"`
	// Context is how much of the model's context the conversation takes, and
	// Window all of it, where an external agent says so itself.
	Context int `json:"context,omitempty"`
	Window  int `json:"window,omitempty"`
}

// Add sums usage.
func (u Usage) Add(v Usage) Usage {
	return Usage{Input: u.Input + v.Input, Output: u.Output + v.Output, CacheRead: u.CacheRead + v.CacheRead, CacheWrite: u.CacheWrite + v.CacheWrite, Reasoning: u.Reasoning + v.Reasoning}
}
