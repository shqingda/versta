package main

import (
	"context"
	"io"
	"log"
	"os"
	"runtime/debug"
	"runtime/metrics"
	"sync"
	"sync/atomic"
	"time"

	"github.com/shqingda/versta/daemon"
	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/view"
)

// backgroundKernel is the background as the desktop's kernel. Connecting
// again starts one if it is gone.
type backgroundKernel struct {
	demo     string
	quitting atomic.Bool

	mu       sync.Mutex
	kernel   *daemon.SocketKernel
	fresh    bool      // kernel has not been connected to yet
	failed   bool      // the last try to start one did not work
	restored time.Time // when restore last brought it back
}

func newBackgroundKernel(demo string, kernel *daemon.SocketKernel) *backgroundKernel {
	return &backgroundKernel{demo: demo, kernel: kernel, fresh: true}
}

// version is that of the background in use, which may be an older build's.
func (k *backgroundKernel) version() string {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.kernel.Version
}

func (k *backgroundKernel) Serve(ctx context.Context, r io.Reader, w io.Writer) error {
	k.mu.Lock()
	kernel, fresh := k.kernel, k.fresh
	k.fresh = false
	k.mu.Unlock()
	if !fresh {
		next, err := ensureDaemonRunning(k.demo)
		k.mu.Lock()
		k.failed = err != nil
		if err == nil {
			k.kernel, kernel = next, next
		}
		k.mu.Unlock()
		if err != nil {
			log.Printf("background: %s", diagnosticError(err))
			return err
		}
	}
	return kernel.Serve(ctx, r, w)
}

type loss int

const (
	lostConnection loss = iota // the background still runs
	lostCrashed
	lostCrashedAgain // soon after it was brought back, or it did not start
	lostStopped      // it was told to stop
)

// why tells how the background was lost. One that stops removes its socket;
// one that crashes leaves it.
func (k *backgroundKernel) why(now time.Time) loss {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	sock := daemonSocketPath(k.demo)
	if _, err := daemon.RequestStatus(ctx, sock, runningVersion(ctx, k.demo)); err == nil {
		return lostConnection
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.failed {
		return lostCrashedAgain
	}
	if _, err := os.Stat(sock); err != nil {
		return lostStopped
	}
	if !k.restored.IsZero() && now.Sub(k.restored) < time.Minute {
		return lostCrashedAgain
	}
	return lostCrashed
}

// restore connects again with no window there to ask for it, and reports
// whether it did. Store.watch tells the user what a crash cut off.
func (k *backgroundKernel) restore(store *view.Store) bool {
	if k.quitting.Load() {
		return false
	}
	switch k.why(time.Now()) {
	case lostStopped:
		return false
	case lostCrashedAgain:
		log.Print("background: crashed again, left stopped")
		newHost().Notify("", "Versta", locales.BackgroundStopped())
		return false
	case lostConnection:
		// Never in a tight loop, should it refuse again and again.
		k.mu.Lock()
		wait := time.Until(k.restored.Add(5 * time.Second))
		k.mu.Unlock()
		time.Sleep(wait)
	}
	k.mu.Lock()
	k.restored = time.Now()
	k.mu.Unlock()
	log.Print("background: connecting again")
	return store.Reconnect() == nil
}

// baseMemory keeps an idle background compact.
const baseMemory = 24 << 20

// memoryLimit is the soft limit for a background with live bytes in use.
// Near its limit the collector runs without end, so it grows with them:
// terminals keep up to 1 MB of output each, and slow windows have a queue.
func memoryLimit(live uint64) int64 {
	return max(baseMemory, int64(live+live/2)+8<<20)
}

// fitMemory applies memoryLimit to what the last collection found in use.
func fitMemory() {
	s := []metrics.Sample{{Name: "/gc/heap/live:bytes"}}
	metrics.Read(s)
	if s[0].Value.Kind() == metrics.KindUint64 {
		debug.SetMemoryLimit(memoryLimit(s[0].Value.Uint64()))
	}
}
