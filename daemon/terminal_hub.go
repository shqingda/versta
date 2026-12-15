package daemon

import (
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/shqingda/versta/host/terminal"
)

// TerminalLease tracks which local client currently owns interactive write/resize
// control of a daemon-hosted PTY tab.
type TerminalLease struct {
	ClientID  string    `json:"clientId"`
	ExpiresAt time.Time `json:"expiresAt"`
}

// TerminalSummary describes one daemon-hosted terminal session.
type TerminalSummary struct {
	ID    string `json:"id"`
	Dir   string `json:"dir"`
	Busy  bool   `json:"busy"`
	Owner string `json:"owner,omitempty"`
}

type managedShell struct {
	id    string
	dir   string
	shell *terminal.Shell
	lease TerminalLease
}

// TerminalHub owns live PTY shells inside the background daemon so interactive
// processes (including Claude Code) survive UI quit (⌘Q) and reattach cleanly
// with their buffered scrollback intact.
type TerminalHub struct {
	mu       sync.Mutex
	nextID   int
	shells   map[string]*managedShell
	leaseTTL time.Duration
}

func NewTerminalHub() *TerminalHub {
	return &TerminalHub{
		shells:   make(map[string]*managedShell),
		leaseTTL: 30 * time.Second,
	}
}

func (h *TerminalHub) Start(dir, shellBin, clientID string) (string, error) {
	sh, err := terminal.Start(dir, shellBin)
	if err != nil {
		return "", err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.nextID++
	id := fmt.Sprintf("pty-%d", h.nextID)
	var lease TerminalLease
	if clientID != "" {
		lease = TerminalLease{ClientID: clientID, ExpiresAt: time.Now().Add(h.leaseTTL)}
	}
	h.shells[id] = &managedShell{id: id, dir: dir, shell: sh, lease: lease}
	return id, nil
}

func (h *TerminalHub) AliveCount() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.shells)
}

func (h *TerminalHub) List() []TerminalSummary {
	h.mu.Lock()
	defer h.mu.Unlock()
	now := time.Now()
	out := make([]TerminalSummary, 0, len(h.shells))
	for _, m := range h.shells {
		owner := ""
		if m.lease.ClientID != "" && now.Before(m.lease.ExpiresAt) {
			owner = m.lease.ClientID
		}
		out = append(out, TerminalSummary{
			ID:    m.id,
			Dir:   m.dir,
			Busy:  m.shell.Busy(),
			Owner: owner,
		})
	}
	return out
}

// Read returns buffered scrollback from offset without requiring write control,
// so any reconnected client can inspect terminal output immediately.
func (h *TerminalHub) Read(id string, offset int64) (data string, next int64, exited bool, cols int, err error) {
	h.mu.Lock()
	m := h.shells[id]
	h.mu.Unlock()
	if m == nil {
		return "", 0, true, 0, errors.New("terminal not found")
	}
	data, next, exited, cols = m.shell.ReadSized(offset)
	return data, next, exited, cols, nil
}

// ClaimControl grants or renews write/resize control for clientID.
// When takeover is false, refuses if another client holds an active lease.
func (h *TerminalHub) ClaimControl(id, clientID string, takeover bool) error {
	if clientID == "" {
		return errors.New("empty client id")
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	m := h.shells[id]
	if m == nil {
		return errors.New("terminal not found")
	}
	now := time.Now()
	if !takeover && m.lease.ClientID != "" && m.lease.ClientID != clientID && now.Before(m.lease.ExpiresAt) {
		return fmt.Errorf("terminal controlled by another client (%s)", m.lease.ClientID)
	}
	m.lease = TerminalLease{ClientID: clientID, ExpiresAt: now.Add(h.leaseTTL)}
	return nil
}

func (h *TerminalHub) ReleaseControl(id, clientID string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if m := h.shells[id]; m != nil && m.lease.ClientID == clientID {
		m.lease = TerminalLease{}
	}
}

func (h *TerminalHub) Write(id, clientID, text string) error {
	h.mu.Lock()
	m := h.shells[id]
	if m == nil {
		h.mu.Unlock()
		return errors.New("terminal not found")
	}
	now := time.Now()
	if m.lease.ClientID != "" && m.lease.ClientID != clientID && now.Before(m.lease.ExpiresAt) {
		h.mu.Unlock()
		return errors.New("terminal controlled by another client")
	}
	if clientID != "" {
		m.lease = TerminalLease{ClientID: clientID, ExpiresAt: now.Add(h.leaseTTL)}
	}
	sh := m.shell
	h.mu.Unlock()
	return sh.Write(text)
}

func (h *TerminalHub) Resize(id, clientID string, cols, rows int) error {
	h.mu.Lock()
	m := h.shells[id]
	if m == nil {
		h.mu.Unlock()
		return errors.New("terminal not found")
	}
	if m.lease.ClientID != "" && m.lease.ClientID != clientID && time.Now().Before(m.lease.ExpiresAt) {
		h.mu.Unlock()
		return errors.New("terminal controlled by another client")
	}
	sh := m.shell
	h.mu.Unlock()
	return sh.Resize(cols, rows)
}

func (h *TerminalHub) Close(id string) {
	h.mu.Lock()
	m := h.shells[id]
	delete(h.shells, id)
	h.mu.Unlock()
	if m != nil {
		m.shell.Close()
	}
}

func (h *TerminalHub) CloseAll() {
	h.mu.Lock()
	all := make([]*managedShell, 0, len(h.shells))
	for _, m := range h.shells {
		all = append(all, m)
	}
	h.shells = make(map[string]*managedShell)
	h.mu.Unlock()
	for _, m := range all {
		m.shell.Close()
	}
}
