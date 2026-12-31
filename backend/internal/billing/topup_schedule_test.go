package billing

import (
	"testing"
	"time"
)

func TestNextPaymentCheck(t *testing.T) {
	created := time.Date(2026, 1, 2, 3, 4, 0, 0, time.UTC)
	expires := created.Add(15 * time.Minute)
	deadline := created.Add(24 * time.Hour)
	notified := created.Add(time.Minute)
	qr := paymentSchedule{status: "pending", qr: true}
	inFlight := paymentSchedule{status: "pending", qr: true, notifiedAt: &notified}
	known := inFlight
	known.notifiedAtClaim = true
	retry := inFlight
	retry.failures = 1
	at := func(when time.Time) *time.Time { return &when }
	for _, test := range []struct {
		name   string
		now    time.Time
		input  paymentSchedule
		want   *time.Time
		review bool
	}{
		{"gateway", created, paymentSchedule{status: "pending"}, at(created.Add(time.Minute)), false},
		{"QR", created, qr, at(created.Add(10 * time.Second)), false},
		{"clamp to expiry", expires.Add(-time.Second), qr, &expires, false},
		{"pending at expiry", expires, qr, at(expires.Add(5 * time.Minute)), false},
		{"retry after", created, paymentSchedule{status: "pending", failures: 1, retryAfter: time.Minute}, at(created.Add(time.Minute)), false},
		{"backoff wins", created, paymentSchedule{status: "pending", failures: 2, retryAfter: time.Second}, at(created.Add(15 * time.Second)), false},
		{"backoff cap", created, paymentSchedule{status: "paid", failures: 9}, at(created.Add(5 * time.Minute)), false},
		{"retry at most until deadline", deadline.Add(-time.Second), paymentSchedule{status: "expired", failures: 1}, &deadline, false},
		{"unconfirmed timeout", deadline, paymentSchedule{status: "expired", failures: 2}, nil, true},
		{"settled timeout", deadline, paymentSchedule{status: "paid", failures: 2}, nil, false},
		{"in-flight webhook", notified, inFlight, &notified, false},
		{"known webhook", notified, known, at(notified.Add(2 * time.Second)), false},
		{"webhook at window edge", notified.Add(30 * time.Second), known, at(notified.Add(40 * time.Second)), false},
		{"webhook during backoff", notified, retry, at(notified.Add(5 * time.Second)), false},
		{"first follow-up", expires, paymentSchedule{status: "expired"}, at(created.Add(time.Hour)), false},
		{"last follow-up", created.Add(time.Hour), paymentSchedule{status: "cancelled"}, &deadline, false},
		{"follow-up complete", deadline, paymentSchedule{status: "paid"}, nil, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			input := test.input
			input.created, input.expires = created, expires
			next, review := nextPaymentCheck(test.now, deadline, input)
			if review != test.review || (next == nil) != (test.want == nil) || (next != nil && !next.Equal(*test.want)) {
				t.Fatalf("next=%v review=%v, want %v review=%v", next, review, test.want, test.review)
			}
		})
	}
}
