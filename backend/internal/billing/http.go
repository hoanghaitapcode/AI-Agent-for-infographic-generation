package billing

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/platform/dbgen"
	"infocraft.local/api/internal/platform/httpapi"
	"infocraft.local/api/internal/platform/identity"
	"net/http"
)

type Prepare func(context.Context, Request) ([]Item, error)

func (s *Service) Routes(r chi.Router, images, batches Prepare) {
	s.PaymentRoutes(r)
	r.Group(func(r chi.Router) {
		r.Use(httpapi.RequireUser)
		r.Get("/billing/account", s.account)
		r.Get("/billing/entries", s.entries)
		r.Post("/billing/quotes", s.quoteHandler(images, batches))
	})
}
func (s *Service) balance(ctx context.Context, owner pgtype.UUID) (dbgen.BillingAccountRow, error) {
	v, err := dbgen.New(s.pool).BillingAccount(ctx, owner)
	if errors.Is(err, pgx.ErrNoRows) {
		err = nil
	}
	if err == nil && !v.SpendingLocked && s.cfg.SpendingEnabled {
		v.SpendingLocked, err = costsPaused(ctx, s.pool)
	}
	return v, err
}
func (s *Service) account(w http.ResponseWriter, r *http.Request) {
	owner, _ := identity.UserID(r.Context())
	a, err := s.balance(r.Context(), owner)
	if err != nil {
		paymentUnavailable(w)
		return
	}
	c := s.Capabilities()
	c.SpendingEnabled = c.SpendingEnabled && !a.SpendingLocked
	httpapi.JSON(w, 200, struct {
		*Capabilities
		Available int64 `json:"available"`
		Held      int64 `json:"held"`
		Min       int64 `json:"minTopupVnd"`
		Max       int64 `json:"maxTopupVnd"`
	}{c, a.Available, a.Held, s.cfg.MinTopupVND, s.cfg.MaxTopupVND})
}
func (s *Service) entries(w http.ResponseWriter, r *http.Request) {
	limit, offset, ok := paymentPage(w, r)
	if !ok {
		return
	}
	owner, _ := identity.UserID(r.Context())
	rows, err := dbgen.New(s.pool).BillingEntries(r.Context(), dbgen.BillingEntriesParams{OwnerID: owner, Limit: limit + 1, Offset: offset})
	if err != nil {
		paymentUnavailable(w)
		return
	}
	items := make([]map[string]any, 0, len(rows))
	more := len(rows) > int(limit)
	if more {
		rows = rows[:limit]
	}
	for _, v := range rows {
		items = append(items, map[string]any{"id": v.ID, "kind": v.Kind, "deltaAvailable": v.DeltaAvailable, "deltaHeld": v.DeltaHeld, "orderId": v.OrderID, "jobId": v.JobID, "createdAt": v.CreatedAt.Time.UTC()})
	}
	httpapi.JSON(w, 200, map[string]any{"items": items, "hasMore": more})
}
func readScope(fields map[string]json.RawMessage, name string) (string, bool) {
	var text string
	var id pgtype.UUID
	if json.Unmarshal(fields[name], &text) != nil || len(text) != 36 || id.Scan(text) != nil || id.Bytes == [16]byte{} {
		return "", false
	}
	delete(fields, name)
	return id.String(), true
}
func (s *Service) quoteHandler(images, batches Prepare) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var fields map[string]json.RawMessage
		if !paymentBody(w, r, httpapi.MaxBodyBytes, &fields, false) {
			return
		}
		var req Request
		if json.Unmarshal(fields["operation"], &req.Operation) != nil {
			invalidPaymentRequest(w)
			return
		}
		delete(fields, "operation")
		prepare := images
		switch req.Operation {
		case operationGenerate, operationEdit:
		case operationBatch:
			prepare = batches
		default:
			invalidPaymentRequest(w)
			return
		}
		project, ok := readScope(fields, "projectId")
		if !ok {
			invalidPaymentRequest(w)
			return
		}
		req.ProjectID = project
		if _, exists := fields["artifactId"]; exists || req.Operation != operationGenerate {
			req.ArtifactID, ok = readScope(fields, "artifactId")
			if !ok {
				invalidPaymentRequest(w)
				return
			}
		}
		for _, name := range []string{"model", "provider", "credentialId", "imageBilling", "quoteToken", "idempotencyKey"} {
			if _, found := fields[name]; found {
				invalidPaymentRequest(w)
				return
			}
		}
		req.Input, _ = json.Marshal(fields)
		owner, _ := identity.UserID(r.Context())
		a, err := s.balance(r.Context(), owner)
		if err != nil || !s.cfg.SpendingEnabled || a.SpendingLocked || prepare == nil {
			paymentUnavailable(w)
			return
		}
		items, err := prepare(r.Context(), req)
		if err != nil {
			writeQuoteError(w, err)
			return
		}
		quote, err := s.Quote(r.Context(), owner.String(), req.ProjectID, req.Operation, items)
		if err != nil {
			writeQuoteError(w, err)
			return
		}
		httpapi.JSON(w, 200, quote)
	}
}

func writeQuoteError(w http.ResponseWriter, err error) {
	if !WriteError(w, err) {
		paymentUnavailable(w)
	}
}
