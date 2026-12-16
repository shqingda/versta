package ogma

import "time"

// SetCodexStopTimes shortens how long a stopped Codex turn is waited for.
func SetCodexStopTimes(wait, grace time.Duration) (restore func()) {
	w, g := codexInterruptWait, codexStopGrace
	codexInterruptWait, codexStopGrace = wait, grace
	return func() { codexInterruptWait, codexStopGrace = w, g }
}
