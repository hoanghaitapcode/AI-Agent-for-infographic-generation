package billing

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/platform/dbgen"
	"infocraft.local/api/internal/platform/httpapi"
	"infocraft.local/api/internal/platform/identity"
)

// Signals carry no payment data. Every snapshot is read from the committed
// ledger with the same owner and merchant checks as GET /orders/{id}.
type orderHub struct {
	mu        sync.Mutex
	listeners map[pgtype.UUID]map[chan struct{}]struct{}
}

func newOrderHub() *orderHub {
	return &orderHub{listeners: make(map[pgtype.UUID]map[chan struct{}]struct{})}
}

func (h *orderHub) subscribe(id pgtype.UUID) (<-chan struct{}, func()) {
	ch := make(chan struct{}, 1)
	h.mu.Lock()
	if h.listeners[id] == nil {
		h.listeners[id] = make(map[chan struct{}]struct{})
	}
	h.listeners[id][ch] = struct{}{}
	h.mu.Unlock()
	return ch, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		delete(h.listeners[id], ch)
		if len(h.listeners[id]) == 0 {
			delete(h.listeners, id)
		}
	}
}

func (h *orderHub) notify(id pgtype.UUID) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.listeners[id] {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

type paymentEvent struct {
	Order     topupOrder `json:"order"`
	Available *int64     `json:"availableBalance,omitempty"`
	Held      *int64     `json:"heldBalance,omitempty"`
}

func (s *Service) orderEvents(w http.ResponseWriter, r *http.Request) {
	id, ok := httpapi.UUID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	owner, _ := identity.UserID(r.Context())
	// Subscribe before reading so a concurrent commit cannot slip through.
	changed, unsubscribe := s.events.subscribe(id)
	defer unsubscribe()
	o, err := s.ownedOrder(r, id)
	if err != nil {
		orderError(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "private, no-store, no-transform")
	w.Header().Set("X-Accel-Buffering", "no")
	controller := http.NewResponseController(w)
	// Rotate before the API's 60s write timeout. A periodic snapshot covers
	// verification on a different instance without pinning a DB connection.
	rotate := time.NewTimer(45 * time.Second)
	defer rotate.Stop()
	heartbeat := time.NewTicker(10 * time.Second)
	defer heartbeat.Stop()
	for {
		name := "payment.status"
		message := paymentEvent{Order: o}
		if o.CreditedAt != nil {
			name = "payment.credited"
			if a, err := dbgen.New(s.pool).BillingAccount(r.Context(), owner); err == nil {
				message.Available, message.Held = &a.Available, &a.Held
			}
		}
		message.Order.ServerTime = s.now().UTC()
		data, err := json.Marshal(message)
		if err != nil {
			return
		}
		if _, err = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", name, data); err != nil || controller.Flush() != nil {
			return
		}
		// Keep the last minute of notifications after QR expiry, but never
		// extend the transfer window or expose an expired QR.
		if (o.Status != orderPending && o.Status != orderExpired) || !message.Order.ServerTime.Before(o.ExpiresAt.Add(time.Minute)) {
			return
		}
		select {
		case <-r.Context().Done():
			return
		case <-rotate.C:
			return
		case <-heartbeat.C:
		case <-changed:
		}
		o, err = s.ownedOrder(r, id)
		if err != nil {
			return
		}
	}
}
