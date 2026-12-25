package host

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/proto"
)

// Subscribe receives every event of every session until the returned
// function is called. fn must not block.
func (h *Host) Subscribe(fn func(proto.Event)) (cancel func()) {
	h.subMu.Lock()
	defer h.subMu.Unlock()
	if h.subs == nil {
		h.subs = map[int]func(proto.Event){}
	}
	id := h.nextS
	h.nextS++
	h.subs[id] = fn
	return func() {
		h.subMu.Lock()
		delete(h.subs, id)
		h.subMu.Unlock()
	}
}

// Watched reports whether anyone subscribes, as a window does.
func (h *Host) Watched() bool {
	h.subMu.Lock()
	defer h.subMu.Unlock()
	return len(h.subs) > 0
}

// Publish sends an event to every subscriber.
func (h *Host) Publish(e proto.Event) {
	h.subMu.Lock()
	subs := make([]func(proto.Event), 0, len(h.subs))
	for _, fn := range h.subs {
		subs = append(subs, fn)
	}
	h.subMu.Unlock()
	for _, fn := range subs {
		fn(e)
	}
}

// Record appends a durable event and publishes it.
func (h *Host) Record(ctx context.Context, sessionID, typ string, data any) error {
	ev, err := h.Store.Append(context.WithoutCancel(ctx), sessionID, typ, data)
	if err != nil {
		return err
	}
	h.Publish(ToProto(ev))
	h.taskEvent(ctx, ev)
	h.stirred(ctx, ev)
	return nil
}

// Broadcast publishes an event of no session, not kept.
func (h *Host) Broadcast(typ string, data any) { h.Stream("", typ, data) }

// Stream publishes an event that is not kept.
func (h *Host) Stream(sessionID, typ string, data any) {
	b, _ := json.Marshal(data)
	h.Publish(proto.Event{SessionID: sessionID, Type: typ, Data: b, At: time.Now()})
}

// ToProto is a kept event as clients see it.
func ToProto(e store.Event) proto.Event {
	return proto.Event{SessionID: e.SessionID, Seq: e.Seq, Type: e.Type, Data: e.Data, At: e.At}
}

// Events reads a page of a session's log, after or before a point.
func (h *Host) Events(ctx context.Context, q proto.EventsQuery) (proto.EventPage, error) {
	if q.Before != 0 {
		return h.EventsBefore(ctx, q)
	}
	limit := historyLimit(q.Limit)
	evs, err := h.Store.Events(ctx, q.SessionID, q.After, limit+1)
	if err != nil {
		return proto.EventPage{}, err
	}
	page := proto.EventPage{Events: make([]proto.Event, 0, len(evs))}
	if len(evs) > limit {
		evs, page.More = evs[:limit], true
	}
	for _, e := range evs {
		page.Events = append(page.Events, ToProto(e))
	}
	return page, nil
}

// EventsBefore reads the page of a session's log that ends at q.Before.
func (h *Host) EventsBefore(ctx context.Context, q proto.EventsQuery) (proto.EventPage, error) {
	if q.Before <= 0 || q.After != 0 {
		return proto.EventPage{}, proto.Errorf("bad_request", "before must be positive and cannot be combined with after")
	}
	limit := historyBeforeLimit(q.Limit)
	events, err := h.Store.EventsBefore(ctx, q.SessionID, q.Before, limit+1)
	if err != nil {
		return proto.EventPage{}, err
	}
	page := proto.EventPage{Events: make([]proto.Event, 0, len(events))}
	if len(events) > limit {
		events = events[1:]
		page.More = true
	}
	for _, event := range events {
		page.Events = append(page.Events, ToProto(event))
	}
	return page, nil
}

// Search finds text in what was said in sessions.
func (h *Host) Search(ctx context.Context, q proto.SearchQuery) ([]proto.SearchHit, error) {
	hits, err := h.Store.SearchScoped(ctx, q.Query, q.SessionID, q.Cwd, historyLimit(q.Limit), q.Offset)
	if err != nil {
		return nil, err
	}
	out := make([]proto.SearchHit, 0, len(hits))
	for _, hit := range hits {
		out = append(out, proto.SearchHit{SessionID: hit.SessionID, Seq: hit.Seq, Role: hit.Role, Snippet: hit.Snippet, At: hit.At})
	}
	return out, nil
}

// Receipt says what became of a command.
func (h *Host) Receipt(ctx context.Context, id string) (proto.Receipt, error) {
	r, err := h.Store.GetReceipt(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return proto.Receipt{ID: id, Status: "unknown"}, nil
	}
	if err != nil {
		return proto.Receipt{}, err
	}
	return proto.Receipt{ID: r.ID, Method: r.Method, Status: r.Status, Error: r.Error}, nil
}

func historyLimit(limit int) int {
	if limit <= 0 || limit > 2000 {
		return 500
	}
	return limit
}

func historyBeforeLimit(limit int) int {
	if limit <= 0 || limit > 16000 {
		return 500
	}
	return limit
}
