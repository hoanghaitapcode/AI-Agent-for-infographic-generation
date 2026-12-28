package billing

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"log/slog"
	"time"
)

// recoverCost leases a read-only status check. Only settle() can move funds,
// after locking and rechecking the usage row in a fresh transaction.
func (s *Service) recoverCost(ctx context.Context) (bool, error) {
	now := s.now().UTC()
	var job string
	var providerID *string
	var deadline time.Time
	var late bool
	err := s.pool.QueryRow(ctx, `WITH due AS (
 SELECT job_id FROM image_usage WHERE state IN ('awaiting_cost','released') AND next_check_at <= $1
 ORDER BY next_check_at FOR UPDATE SKIP LOCKED LIMIT 1
 )
 UPDATE image_usage u SET next_check_at=CASE WHEN u.state='released' THEN NULL WHEN u.cost_deadline<=$1 THEN $2 ELSE LEAST(u.cost_deadline,$2) END
 FROM due WHERE u.job_id=due.job_id RETURNING u.job_id::text,u.provider_job_id,u.cost_deadline,u.state='released'`, now, now.Add(5*time.Minute)).Scan(&job, &providerID, &deadline, &late)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var price *int64
	if late || now.Before(deadline) {
		if providerID == nil || s.cfg.LookupCost == nil {
			return true, nil
		}
		poll, cancel := context.WithTimeout(ctx, 10*time.Second)
		price, err = s.cfg.LookupCost(poll, *providerID)
		cancel()
		if err != nil || price == nil {
			return true, nil
		}
	}
	if late {
		if price != nil && *price >= 0 && *price <= maxSafe {
			_, err = s.pool.Exec(ctx, `UPDATE image_usage SET provider_cost_vnd=$2,evidence='late_gpti2_poll' WHERE job_id=$1 AND state='released' AND provider_cost_vnd IS NULL`, job, price)
		}
		return true, err
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error { return s.settle(ctx, tx, job, true, price, true) })
	return true, err
}

// Compare both balance columns to the append-only journal. Alert only. An
// automated corrective grant would obscure the original accounting error.
func (s *Service) audit(ctx context.Context) {
	var wallets, orders, usage, reviews, stale int64
	err := s.pool.QueryRow(ctx, `WITH balances AS (
 SELECT owner_id,sum(delta_available) available,sum(delta_held) held FROM credit_entries GROUP BY owner_id)
 SELECT
 (SELECT count(*) FROM credit_accounts a LEFT JOIN balances b USING(owner_id)
 WHERE a.available<>coalesce(b.available,0) OR a.held<>coalesce(b.held,0)),
 (SELECT count(*) FROM payment_orders o LEFT JOIN credit_entries e ON e.order_id=o.id
 WHERE (o.credited_at IS NOT NULL)<>(e.id IS NOT NULL) OR e.delta_available<>o.credits OR e.owner_id<>o.owner_id),
 (SELECT count(*) FROM image_usage u LEFT JOIN credit_entries h ON h.job_id=u.job_id AND h.kind='hold'
 LEFT JOIN credit_entries f ON f.job_id=u.job_id AND f.kind IN ('capture','release')
 WHERE h.id IS NULL OR h.delta_held<>u.reserved_credits OR (u.settled_at IS NOT NULL)<>(f.id IS NOT NULL)
 OR f.delta_available<>u.reserved_credits-u.charged_credits OR f.delta_held<>-u.reserved_credits),
 (SELECT count(*) FROM image_usage WHERE review_reason IS NOT NULL),
 (SELECT count(*) FROM image_usage WHERE state='awaiting_cost' OR (state='held' AND created_at<now()-interval '1 hour'))`).Scan(&wallets, &orders, &usage, &reviews, &stale)
	if err != nil {
		if ctx.Err() == nil {
			slog.WarnContext(ctx, "credit reconciliation unavailable")
		}
	} else if wallets+orders+usage+reviews+stale > 0 {
		slog.WarnContext(ctx, "credit reconciliation needs attention", "balance_mismatches", wallets, "grant_mismatches", orders, "usage_mismatches", usage, "reviews", reviews, "open_costs_or_stale_holds", stale)
	}
}
func (s *Service) RunCosts(ctx context.Context) {
	timer := time.NewTimer(0)
	audit := time.NewTicker(15 * time.Minute)
	defer timer.Stop()
	defer audit.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-audit.C:
			s.audit(ctx)
		case <-timer.C:
			worked, err := s.recoverCost(ctx)
			if err != nil && ctx.Err() == nil {
				slog.WarnContext(ctx, "credit cost check unavailable")
			}
			if worked && err == nil {
				timer.Reset(100 * time.Millisecond)
			} else {
				timer.Reset(10 * time.Second)
			}
		}
	}
}
