package billing

import "time"

const (
	paymentVerificationWindow = 24 * time.Hour
	firstPaymentFollowUp      = time.Hour
	webhookWakeWindow         = 30 * time.Second
	webhookPollInterval       = 2 * time.Second
	qrPollInterval            = 10 * time.Second
	gatewayPollInterval       = time.Minute
	postExpiryPollInterval    = 5 * time.Minute
)

type paymentSchedule struct {
	status           string
	created, expires time.Time
	qr               bool
	notifiedAt       *time.Time
	notifiedAtClaim  bool
	failures         int
	retryAfter       time.Duration
}

// A nil next check stops reconciliation. Only unsettled orders need review
// when repeated gateway failures exhaust the verification window.
func nextPaymentCheck(now, deadline time.Time, order paymentSchedule) (next *time.Time, needsReview bool) {
	unsettled := order.status == orderPending || order.status == orderExpired
	firstFollowUp := order.created.Add(firstPaymentFollowUp)
	var at time.Time
	switch {
	case order.failures > 0:
		if !now.Before(deadline) {
			return nil, unsettled
		}
		backoff := [...]time.Duration{5 * time.Second, 15 * time.Second, 30 * time.Second, time.Minute, 2 * time.Minute, 5 * time.Minute}
		delay := backoff[min(order.failures-1, len(backoff)-1)]
		at = now.Add(max(order.retryAfter, delay))
	case unsettled && order.notifiedAt != nil && now.Before(order.notifiedAt.Add(webhookWakeWindow)):
		// An empty lookup must not overwrite a webhook received in flight.
		at = now
		if order.notifiedAtClaim {
			at = now.Add(webhookPollInterval)
		}
	case order.status == orderPending && !now.Before(order.expires):
		at = now.Add(postExpiryPollInterval)
	case order.status == orderPending:
		at = now.Add(gatewayPollInterval)
		if order.qr {
			at = now.Add(qrPollInterval)
		}
		if at.After(order.expires) {
			at = order.expires
		}
	case now.Before(firstFollowUp):
		at = firstFollowUp
	case now.Before(deadline):
		at = deadline
	default:
		return nil, false
	}
	if at.After(deadline) {
		at = deadline
	}
	return &at, false
}
