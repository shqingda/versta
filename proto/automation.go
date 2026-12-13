package proto

import (
	"time"
)

// 定时任务。

// Automation is a background scheduled task (cron or interval).
type Automation struct {
	ID            string    `json:"id"`
	Name          string    `json:"name"`
	Prompt        string    `json:"prompt"`
	Cwd           string    `json:"cwd"`
	Schedule      string    `json:"schedule"` // cron expression, @hourly, @daily, or @every 30m
	Mode          string    `json:"mode,omitempty"`
	Enabled       bool      `json:"enabled"`
	LastRunAt     time.Time `json:"lastRunAt,omitempty"`
	NextRunAt     time.Time `json:"nextRunAt,omitempty"`
	LastSessionID string    `json:"lastSessionId,omitempty"`
	LastStatus    string    `json:"lastStatus,omitempty"` // running, ok, error
	LastError     string    `json:"lastError,omitempty"`
}

type AutomationList struct {
	Items []Automation `json:"items"`
}

type AutomationID struct {
	ID string `json:"id"`
}
