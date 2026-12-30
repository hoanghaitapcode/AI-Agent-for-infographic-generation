// Package billing owns the prepaid ledger. All mutations participate in the caller's transaction.
package billing

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5/pgxpool"
	"infocraft.local/api/internal/billing/sepay"
	"infocraft.local/api/internal/platform/httpapi"
	"net/http"
	"time"
)

type PaymentConfig = sepay.Config

type Config struct {
	PaymentConfig
	QR                   QRConfig
	SpendingEnabled      bool
	Model, Size, Quality string
	QuoteKey             []byte
	Pricing              func(context.Context) (*Prices, error)
	FormatPrompt         func(string, bool) string
	LookupCost           func(context.Context, string) (*int64, error)
}
type Service struct {
	events      *orderHub
	paymentWake chan struct{}
	pool        *pgxpool.Pool
	cfg         Config
	now         func() time.Time
}

func New(pool *pgxpool.Pool, cfg Config) *Service {
	return &Service{events: newOrderHub(), paymentWake: make(chan struct{}, 1), pool: pool, cfg: cfg, now: time.Now}
}
func (s *Service) Enabled() bool { return s != nil }

type Capabilities struct {
	Environment     string `json:"paymentEnvironment"`
	TopupsEnabled   bool   `json:"topupsEnabled"`
	SpendingEnabled bool   `json:"spendingEnabled"`
}

func (s *Service) Capabilities() *Capabilities {
	if s == nil {
		return nil
	}
	return &Capabilities{s.cfg.Environment, s.acceptsTopups(), s.cfg.SpendingEnabled}
}

type Error struct {
	Status        int
	Code, Message string
}

func (e *Error) Error() string                { return e.Code }
func NewError(status int, code string) *Error { return &Error{status, code, http.StatusText(status)} }

var (
	InvalidRequest      = NewError(400, "invalid_request")
	Unavailable         = NewError(503, "billing_unavailable")
	InsufficientCredits = &Error{409, "insufficient_credits", "Không đủ credit để tạo ảnh."}
	QuoteMismatch       = NewError(409, "quote_mismatch")
	QuoteExpired        = NewError(409, "quote_expired")
	QuoteRequired       = NewError(400, "quote_required")
	QuoteReused         = NewError(409, "quote_reused")
	PricingUnavailable  = NewError(503, "pricing_unavailable")
	InProgress          = NewError(409, "billing_in_progress")
)

func WriteError(w http.ResponseWriter, err error) bool {
	var e *Error
	if !errors.As(err, &e) {
		return false
	}
	httpapi.Error(w, e.Status, e.Code, e.Message)
	return true
}
