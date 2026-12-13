package proto

import (
	"time"
)

// 网页预览。桌面暂未使用，为兼容保留。

// PreviewRequest opens or refreshes a URL in the built-in browser preview.
type PreviewRequest struct {
	URL string `json:"url"`
}

// PreviewConsoleEntry is one console message or uncaught exception.
type PreviewConsoleEntry struct {
	Level  string `json:"level"`
	Text   string `json:"text"`
	Source string `json:"source,omitempty"`
	Line   int    `json:"line,omitempty"`
}

// PreviewNetworkEntry is one failed HTTP request or >=400 response.
type PreviewNetworkEntry struct {
	URL    string `json:"url"`
	Status int    `json:"status,omitempty"`
	Method string `json:"method,omitempty"`
	Error  string `json:"error,omitempty"`
}

// PreviewSnapshot is the state of the built-in browser preview.
type PreviewSnapshot struct {
	URL        string                `json:"url"`
	Title      string                `json:"title,omitempty"`
	Status     int                   `json:"status,omitempty"`
	Screenshot []byte                `json:"screenshot,omitempty"`
	Console    []PreviewConsoleEntry `json:"console,omitempty"`
	Network    []PreviewNetworkEntry `json:"network,omitempty"`
	Error      string                `json:"error,omitempty"`
	UpdatedAt  time.Time             `json:"updatedAt,omitempty"`
}
