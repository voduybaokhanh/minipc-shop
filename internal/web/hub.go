// Package web is the public demo front: static UI, demo JWT minting and a sanitized live
// view of the saga events (ring buffer + SSE). It never exposes customer data or amounts.
package web

import (
	"encoding/json"
	"strings"
	"sync"
	"time"

	"minipc-shop/internal/platform/mq"
)

const (
	ringSize  = 1000
	subBuffer = 64
)

// PublicEvent is the only shape that leaves this service: no customerId, items or amounts.
type PublicEvent struct {
	ID      string            `json:"id"`
	Type    string            `json:"type"`
	OrderID string            `json:"orderId"`
	At      string            `json:"at"`
	TraceID string            `json:"traceId"`
	Detail  map[string]string `json:"detail"`
}

// Sanitize maps a wire event to its public view; now is used when OccurredAt is zero.
// eventTimeLayout keeps milliseconds: the UI shows per-step latency, and second precision
// collapses every Saga step of a fast order to "+0 ms".
const eventTimeLayout = "2006-01-02T15:04:05.000Z07:00"

func Sanitize(ev mq.Event, now time.Time) PublicEvent {
	var d struct {
		OrderID   string `json:"orderId"`
		Reason    string `json:"reason"`
		PaymentID string `json:"paymentId"`
	}
	_ = json.Unmarshal(ev.Data, &d) // malformed payload -> empty orderId, still shown
	at := ev.OccurredAt
	if at.IsZero() {
		at = now
	}
	pe := PublicEvent{ID: ev.ID, Type: ev.Type, OrderID: d.OrderID, At: at.UTC().Format(eventTimeLayout), Detail: map[string]string{}}
	if parts := strings.Split(ev.Traceparent, "-"); len(parts) >= 2 {
		pe.TraceID = parts[1]
	}
	switch ev.Type {
	case mq.TypeStockRejected, mq.TypePaymentFailed, mq.TypeOrderFailed:
		if d.Reason != "" {
			pe.Detail["reason"] = d.Reason
		}
	case mq.TypePaymentSucceeded:
		if d.PaymentID != "" {
			pe.Detail["paymentId"] = d.PaymentID
		}
	}
	return pe
}

// Hub keeps the last ringSize events and fans new ones out to SSE subscribers.
type Hub struct {
	mu   sync.Mutex
	ring []PublicEvent
	subs map[chan PublicEvent]struct{}
}

func NewHub() *Hub { return &Hub{subs: map[chan PublicEvent]struct{}{}} }

// Publish stores ev and offers it to every subscriber without ever blocking: a subscriber
// whose buffer is full is dropped and its channel closed.
func (h *Hub) Publish(ev PublicEvent) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.ring) == ringSize {
		copy(h.ring, h.ring[1:])
		h.ring = h.ring[:ringSize-1]
	}
	h.ring = append(h.ring, ev)
	for ch := range h.subs {
		select {
		case ch <- ev:
		default:
			delete(h.subs, ch)
			close(ch)
		}
	}
}

// Subscribe returns the last replay events (oldest first) and a channel of newer ones, taken
// atomically so nothing is missed or duplicated. The channel is closed if the client is dropped.
func (h *Hub) Subscribe(replay int) ([]PublicEvent, chan PublicEvent) {
	h.mu.Lock()
	defer h.mu.Unlock()
	start := max(len(h.ring)-replay, 0)
	snap := append([]PublicEvent(nil), h.ring[start:]...)
	ch := make(chan PublicEvent, subBuffer)
	h.subs[ch] = struct{}{}
	return snap, ch
}

// Unsubscribe is safe after the hub already dropped the channel.
func (h *Hub) Unsubscribe(ch chan PublicEvent) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.subs[ch]; ok {
		delete(h.subs, ch)
		close(ch)
	}
}

// ByOrder returns up to limit events for an order, oldest first.
func (h *Hub) ByOrder(orderID string, limit int) []PublicEvent {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := []PublicEvent{}
	for _, e := range h.ring {
		if e.OrderID == orderID {
			out = append(out, e)
		}
	}
	if len(out) > limit {
		out = out[len(out)-limit:]
	}
	return out
}
