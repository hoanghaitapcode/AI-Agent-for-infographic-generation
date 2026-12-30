package billing

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/platform/identity"
	"infocraft.local/api/internal/testutil"
)

func TestQRPaymentStream(t *testing.T) {
	s, owner, o, _, api := qrFixture(t)
	path := paymentEndpoint + "/" + o.ID.String() + "/events"
	if r := paymentCall(s, testutil.Owner(t, s.pool), "GET", path, ""); r.Code != 404 || strings.Contains(r.Body.String(), o.Invoice) {
		t.Fatal("wrong owner", r.Code)
	}
	router := chi.NewRouter()
	router.Route("/api/v1", s.PaymentRoutes)
	guest := httptest.NewRecorder()
	router.ServeHTTP(guest, httptest.NewRequest("GET", path, nil))
	if guest.Code != 401 {
		t.Fatal(guest.Code)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		router.ServeHTTP(w, r.WithContext(identity.WithUserID(r.Context(), owner)))
	}))
	defer server.Close()
	client := server.Client()
	client.Timeout = 5 * time.Second
	resp, err := client.Get(server.URL + path)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.Header.Get("Content-Type") != "text/event-stream" || resp.Header.Get("X-Accel-Buffering") != "no" {
		t.Fatal(resp.Header)
	}
	scan := bufio.NewScanner(resp.Body)
	read := func(event, status string) {
		t.Helper()
		if !scan.Scan() || scan.Text() != "event: "+event || !scan.Scan() {
			t.Fatalf("missing %s, got %q %v", event, scan.Text(), scan.Err())
		}
		var message struct {
			Order struct {
				ID, Status, ServerTime string
				CreditedAt             *time.Time
			}
			AvailableBalance *int64
		}
		if err := json.Unmarshal([]byte(strings.TrimPrefix(scan.Text(), "data: ")), &message); err != nil || message.Order.ID != o.ID.String() || message.Order.Status != status || message.Order.ServerTime == "" {
			t.Fatal(scan.Text(), err)
		}
		if status == "paid" && (message.Order.CreditedAt == nil || message.AvailableBalance == nil || *message.AvailableBalance != 37500) {
			t.Fatal("uncommitted credit", scan.Text())
		}
		if !scan.Scan() || scan.Text() != "" {
			t.Fatal("missing SSE frame boundary")
		}
	}
	read("payment.status", "pending")
	api.body = bankReceipt(o.Invoice, "2026-01-02 10:04:00")
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { defer close(done); s.runPayments(ctx, api) }()
	defer func() { cancel(); <-done }()
	notifyQR(t, s, o)
	read("payment.credited", "paid")
	if scan.Scan() || scan.Err() != nil {
		t.Fatal("terminal stream should close", scan.Err())
	}
	replay := paymentCall(s, owner, "GET", path, "")
	if !strings.Contains(replay.Body.String(), "event: payment.credited") {
		t.Fatal("reconnect missed receipt")
	}
}

func TestOrderHubIsolation(t *testing.T) {
	h := newOrderHub()
	first := pgtype.UUID{Bytes: [16]byte{1}, Valid: true}
	second := pgtype.UUID{Bytes: [16]byte{2}, Valid: true}
	a, stopA := h.subscribe(first)
	b, stopB := h.subscribe(first)
	c, stopC := h.subscribe(second)
	h.notify(first)
	h.notify(first)
	if len(a) != 1 || len(b) != 1 || len(c) != 0 {
		t.Fatal("wrong fanout")
	}
	stopA()
	<-a
	h.notify(first)
	if len(a) != 0 {
		t.Fatal("listener leaked")
	}
	stopB()
	stopC()
	if len(h.listeners) != 0 {
		t.Fatal("order leaked")
	}
}
