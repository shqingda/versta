package daemon

import (
	"context"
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
	input sync.Mutex // serialize resize + input without holding the hub across a blocking PTY write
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

// Attach returns the live shell kept under key, taking control for clientID,
// or starts one in dir when there is none or it has ended. The desktop keys a
// tab by its project folder and tab id, so a window that reopens finds the
// same shell, with its scrollback and whatever runs in it.
func (h *TerminalHub) Attach(key, dir, shellBin, clientID string) (created bool, err error) {
	if key == "" {
		return false, errors.New("empty terminal key")
	}
	h.mu.Lock()
	m := h.shells[key]
	if m != nil && !m.shell.Exited() {
		if clientID != "" {
			m.lease = TerminalLease{ClientID: clientID, ExpiresAt: time.Now().Add(h.leaseTTL)}
		}
		h.mu.Unlock()
		return false, nil
	}
	delete(h.shells, key)
	h.mu.Unlock()
	if m != nil {
		m.shell.Close()
	}
	sh, err := terminal.Start(dir, shellBin)
	if err != nil {
		return false, err
	}
	var lease TerminalLease
	if clientID != "" {
		lease = TerminalLease{ClientID: clientID, ExpiresAt: time.Now().Add(h.leaseTTL)}
	}
	h.mu.Lock()
	if old := h.shells[key]; old != nil { // raced with another Attach: keep the first
		h.mu.Unlock()
		sh.Close()
		return false, nil
	}
	h.shells[key] = &managedShell{id: key, dir: dir, shell: sh, lease: lease}
	h.mu.Unlock()
	return true, nil
}

func (h *TerminalHub) get(id string) *terminal.Shell {
	h.mu.Lock()
	defer h.mu.Unlock()
	if m := h.shells[id]; m != nil {
		return m.shell
	}
	return nil
}

// Busy says whether the shell runs a program or has jobs.
func (h *TerminalHub) Busy(id string) bool {
	if sh := h.get(id); sh != nil {
		return sh.Busy()
	}
	return false
}

// Directory is the shell's working directory, "" when unknown.
func (h *TerminalHub) Directory(ctx context.Context, id string) string {
	if sh := h.get(id); sh != nil {
		return sh.Directory(ctx)
	}
	return ""
}

// Retain closes the idle shells whose key is not in keys: tabs a desktop that
// crashed or was killed could not close. A shell still running something is
// kept; it ends with the background.
func (h *TerminalHub) Retain(keys []string) (closed int) {
	keep := make(map[string]bool, len(keys))
	for _, k := range keys {
		keep[k] = true
	}
	h.mu.Lock()
	var drop []*managedShell
	for id, m := range h.shells {
		if !keep[id] && (m.shell.Exited() || !m.shell.Busy()) {
			drop = append(drop, m)
			delete(h.shells, id)
		}
	}
	h.mu.Unlock()
	for _, m := range drop {
		m.shell.Close()
	}
	return len(drop)
}

// AliveCount counts the shells that have not ended.
func (h *TerminalHub) AliveCount() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	n := 0
	for _, m := range h.shells {
		if !m.shell.Exited() {
			n++
		}
	}
	return n
}

// BusyCount counts the shells running a program or holding jobs: the work an
// idle exit would cut off. A shell at its prompt does not keep the
// background alive.
func (h *TerminalHub) BusyCount() int {
	h.mu.Lock()
	all := make([]*terminal.Shell, 0, len(h.shells))
	for _, m := range h.shells {
		all = append(all, m.shell)
	}
	h.mu.Unlock()
	n := 0
	for _, sh := range all {
		if sh.Busy() {
			n++
		}
	}
	return n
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
func (h *TerminalHub) Read(id string, offset int64) (data string, next int64, exited bool, cols int, more bool, err error) {
	h.mu.Lock()
	m := h.shells[id]
	h.mu.Unlock()
	if m == nil {
		return "", 0, true, 0, false, errors.New("terminal not found")
	}
	data, next, exited, cols, more = m.shell.ReadSized(offset)
	return data, next, exited, cols, more, nil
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
	return h.input(id, clientID, text, 0, 0, false)
}

func (h *TerminalHub) Resize(id, clientID string, cols, rows int) error {
	return h.input(id, clientID, "", cols, rows, false)
}

// An explicit desktop keystroke can take over the tab, including its size.
// Passive resize notifications must not steal the other window's lease.
func (h *TerminalHub) input(id, clientID, text string, cols, rows int, takeover bool) error {
	h.mu.Lock()
	m := h.shells[id]
	h.mu.Unlock()
	if m == nil {
		return errors.New("terminal not found")
	}
	m.input.Lock()
	defer m.input.Unlock()
	h.mu.Lock()
	if h.shells[id] != m {
		h.mu.Unlock()
		return errors.New("terminal closed")
	}
	now := time.Now()
	if m.lease.ClientID != "" && m.lease.ClientID != clientID && now.Before(m.lease.ExpiresAt) && !(takeover && clientID != "" && text != "") {
		h.mu.Unlock()
		return errors.New("terminal controlled by another client")
	}
	if clientID != "" && text != "" {
		m.lease = TerminalLease{ClientID: clientID, ExpiresAt: now.Add(h.leaseTTL)}
	}
	h.mu.Unlock()
	if cols > 0 && rows > 0 {
		if err := m.shell.Resize(cols, rows); err != nil {
			return err
		}
	}
	if text == "" {
		return nil
	}
	return m.shell.Write(text)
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

// CloseAll ends every shell and waits, until ctx, for each to exit (a shell
// that ignores SIGHUP is killed after a second). It returns the shells still
// running when ctx ended, never reporting a stop that did not happen.
func (h *TerminalHub) CloseAll(ctx context.Context) (residue []string) {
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
	for _, m := range all {
		if m.shell.Wait(ctx) != nil {
			residue = append(residue, fmt.Sprintf("terminal %s (pid %d)", m.id, m.shell.PID()))
		}
	}
	return residue
}
