package proto

import (
	"time"
)

// 定时任务。

// Automation is a background scheduled task (cron or interval).
type Automation struct {
	ID               string    `json:"id"`
	Name             string    `json:"name"`
	Prompt           string    `json:"prompt"`
	Cwd              string    `json:"cwd"`
	Schedule         string    `json:"schedule"` // cron expression, @hourly, @daily, or @every 30m
	Mode             string    `json:"mode,omitempty"`
	Engine           string    `json:"engine,omitempty"`
	Model            string    `json:"model,omitempty"`
	Effort           string    `json:"effort,omitempty"`
	Notify           string    `json:"notify,omitempty"`      // all (default), attention, off
	ConfirmFull      bool      `json:"confirmFull,omitempty"` // transient, never stored
	RunID            string    `json:"runId,omitempty"`
	ScheduleApproved bool      `json:"scheduleApproved,omitempty"` // persisted only after explicit opt-in
	Enabled          bool      `json:"enabled"`
	LastRunAt        time.Time `json:"lastRunAt,omitempty"`
	NextRunAt        time.Time `json:"nextRunAt,omitempty"`
	LastSessionID    string    `json:"lastSessionId,omitempty"`
	LastStatus       string    `json:"lastStatus,omitempty"` // running, ok, error
	LastError        string    `json:"lastError,omitempty"`
}

type AutomationList struct {
	Items []Automation `json:"items"`
}

type AutomationID struct {
	ID string `json:"id"`
}

type AutomationQuery struct {
	ID     string `json:"id"`
	Before int64  `json:"before,omitempty"`
}

type AutomationRun struct {
	ID      string    `json:"id"`
	Started time.Time `json:"started"`
	Status  string    `json:"status"`
	Error   string    `json:"error,omitempty"`
	Session string    `json:"session,omitempty"`
}

type AutomationHistory struct {
	Items  []AutomationRun `json:"items"`
	Before int64           `json:"before,omitempty"`
}
