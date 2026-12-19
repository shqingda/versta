package ogma

import (
	"context"
	"encoding/json"
	"io"
	"sync"

	"github.com/shqingda/versta/proto"
)

// maxQueuedEvents bounds the bytes of events waiting for a client to read.
const maxQueuedEvents = 16 << 20

// frameWriter 把帧按顺序写给一个客户端。send 只排队，从不等待：
// 内核发布事件时会依次通知所有连接，一个卡住的窗口不能拖住别的会话。
//
// 只有事件计入上限。回应的数量由客户端自己的请求决定。
type frameWriter struct {
	w     io.Writer
	stuck func() // called once when the client falls too far behind

	mu     sync.Mutex
	queue  []queuedFrame
	events int // bytes of the events in queue
	closed bool
	wake   chan struct{}
	done   chan struct{}
}

type queuedFrame struct {
	line  []byte
	event bool
}

func newFrameWriter(w io.Writer, stuck func()) *frameWriter {
	f := &frameWriter{w: w, stuck: stuck, wake: make(chan struct{}, 1), done: make(chan struct{})}
	go f.run()
	return f
}

func (w *frameWriter) send(f proto.Frame) {
	// Encoded under the lock: frames go out in the order they were sent.
	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		return
	}
	b, err := json.Marshal(f)
	if err != nil {
		w.mu.Unlock()
		return
	}
	q := queuedFrame{line: append(b, '\n'), event: f.Type == proto.FrameEvent}
	if q.event && w.events > maxQueuedEvents {
		w.closed, w.queue = true, nil
		w.mu.Unlock()
		w.signal()
		w.stuck()
		return
	}
	if q.event {
		w.events += len(q.line)
	}
	w.queue = append(w.queue, q)
	w.mu.Unlock()
	w.signal()
}

func (w *frameWriter) signal() {
	select {
	case w.wake <- struct{}{}:
	default:
	}
}

func (w *frameWriter) run() {
	defer close(w.done)
	for {
		w.mu.Lock()
		batch, closed := w.queue, w.closed
		w.queue = nil
		w.mu.Unlock()
		for _, q := range batch {
			if _, err := w.w.Write(q.line); err != nil {
				w.mu.Lock()
				w.closed, w.queue = true, nil
				w.mu.Unlock()
				return
			}
			if q.event {
				w.mu.Lock()
				w.events -= len(q.line)
				w.mu.Unlock()
			}
		}
		if len(batch) > 0 {
			continue
		}
		if closed {
			return
		}
		<-w.wake
	}
}

// finish takes no more frames and waits until those queued are written, or
// ctx ends.
func (w *frameWriter) finish(ctx context.Context) {
	w.mu.Lock()
	w.closed = true
	w.mu.Unlock()
	w.signal()
	select {
	case <-w.done:
	case <-ctx.Done():
	}
}
