package billing

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/platform/dbgen"
	"time"
)

type Charge struct {
	State           string `json:"state"`
	ReservedCredits int64  `json:"reservedCredits"`
	ChargedCredits  *int64 `json:"chargedCredits"`
}

func ensureAccount(ctx context.Context, tx pgx.Tx, owner pgtype.UUID) (string, error) {
	var id string
	_, err := tx.Exec(ctx, `INSERT INTO credit_accounts(owner_id) VALUES($1) ON CONFLICT DO NOTHING`, owner)
	if err != nil {
		return "", err
	}
	err = tx.QueryRow(ctx, `SELECT customer_id FROM credit_accounts WHERE owner_id=$1`, owner).Scan(&id)
	return id, err
}
func grant(ctx context.Context, tx pgx.Tx, owner, order pgtype.UUID, amount int64) error {
	if amount <= 0 || amount > maxSafe {
		return InvalidRequest
	}
	n, err := tx.Exec(ctx, `INSERT INTO credit_entries(owner_id,order_id,kind,delta_available,delta_held)
 VALUES ($1,$2,'grant',$3,0) ON CONFLICT DO NOTHING`, owner, order, amount)
	if err != nil {
		return err
	}
	if n.RowsAffected() == 0 {
		var valid bool
		err = tx.QueryRow(ctx, `SELECT owner_id=$1 AND delta_available=$3 FROM credit_entries WHERE order_id=$2 AND kind='grant'`, owner, order, amount).Scan(&valid)
		if err != nil || !valid {
			return Unavailable
		}
		return nil
	}
	n, err = tx.Exec(ctx, `UPDATE credit_accounts SET available=available+$2, updated_at=clock_timestamp() WHERE owner_id=$1`, owner, amount)
	if err != nil || n.RowsAffected() != 1 {
		return Unavailable
	}
	return nil
}

func (s *Service) save(ctx context.Context, tx pgx.Tx, owner, project, artifact string, job, batch any, a *Approval) error {
	if a == nil || a.Owner != owner || a.ProjectID != project || a.Environment != s.cfg.Environment || len(a.Lines) == 0 || a.Key == "" {
		return QuoteMismatch
	}
	if !s.now().Before(a.ExpiresAt) {
		return QuoteExpired
	}
	n, err := tx.Exec(ctx, `INSERT INTO credit_authorizations(id,owner_id,project_id,artifact_id,operation,request_key,job_id,batch_id,approval)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) ON CONFLICT DO NOTHING`, a.ID, owner, project, artifact, a.Operation, a.Key, job, batch, a)
	if err != nil {
		return Unavailable
	}
	if n.RowsAffected() == 0 {
		var used bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM credit_authorizations WHERE id=$1)", a.ID).Scan(&used); err != nil {
			return Unavailable
		}
		if used {
			return QuoteReused
		}
		return NewError(404, "not_found")
	}
	return nil
}

// Pause new spending if the latest three delivered web jobs are all
// missing final cost. Existing jobs can still settle or time out.
func costsPaused(ctx context.Context, q dbgen.DBTX) (bool, error) {
	var paused bool
	err := q.QueryRow(ctx, `SELECT count(*)=3 AND coalesce(bool_and(state='awaiting_cost'),false)
 FROM (SELECT state FROM image_usage WHERE delivered_at IS NOT NULL ORDER BY delivered_at DESC LIMIT 3) recent`).Scan(&paused)
	return paused, err
}
func spendable(ctx context.Context, tx pgx.Tx, owner string, amount int64, approvalID string) error {
	var available int64
	var locked bool
	err := tx.QueryRow(ctx, "SELECT available,spending_locked FROM credit_accounts WHERE owner_id=$1 FOR UPDATE", owner).Scan(&available, &locked)
	if errors.Is(err, pgx.ErrNoRows) {
		return InsufficientCredits
	}
	if err != nil || locked {
		return Unavailable
	}
	if approvalID != "" {
		var used bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM credit_authorizations WHERE id=$1)", approvalID).Scan(&used); err != nil {
			return Unavailable
		}
		if used {
			return QuoteReused
		}
	}
	if paused, err := costsPaused(ctx, tx); err != nil || paused {
		return Unavailable
	}
	if available < amount {
		return InsufficientCredits
	}
	return nil
}
func (s *Service) SaveBatch(ctx context.Context, tx pgx.Tx, owner, project, artifact, batch string, a *Approval) error {
	if s == nil || !s.cfg.SpendingEnabled {
		return Unavailable
	}
	if a == nil || a.Operation != operationBatch || len(a.Lines) == 0 {
		return QuoteMismatch
	}
	if err := spendable(ctx, tx, owner, a.Lines[0].Credits, a.ID); err != nil {
		return err
	}
	return s.save(ctx, tx, owner, project, artifact, nil, batch, a)
}

// Coordinator requests are accepted only while their persisted dispatch key is current.
func (s *Service) pageApproval(ctx context.Context, tx pgx.Tx, owner, project, artifact string, page *Page) (*Approval, error) {
	var a Approval
	err := tx.QueryRow(ctx, `SELECT a.approval FROM credit_authorizations a
 JOIN generation_batch_pages p ON a.batch_id=p.batch_id
 WHERE a.batch_id=$1 AND a.project_id=$2 AND a.owner_id=$3 AND p.output_artifact_id=$4
 AND p.page_id=$5 AND p.page_index=$6 AND p.image_idempotency_key=$7 AND p.state='dispatching'
 FOR UPDATE OF p`, page.BatchID, project, owner, artifact, page.PageID, page.Index-1, page.Key).Scan(&a)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, QuoteMismatch
	}
	if err != nil {
		return nil, Unavailable
	}
	if page.Index < 1 || page.Index > len(a.Lines) || len(a.Inputs) != len(a.Lines) || a.Model != s.cfg.Model || a.Environment != s.cfg.Environment || a.Inputs[page.Index-1] != digest(s.normalize(page.Item)) {
		return nil, QuoteMismatch
	}
	return &a, nil
}
func (s *Service) Hold(ctx context.Context, tx pgx.Tx, owner, project, artifact, job string, a *Approval, page *Page) (*Charge, error) {
	if s == nil || !s.cfg.SpendingEnabled {
		return nil, Unavailable
	}
	var id pgtype.UUID
	if id.Scan(owner) != nil {
		return nil, InvalidRequest
	}
	var pageID any
	index := 0
	if page != nil {
		var err error
		a, err = s.pageApproval(ctx, tx, owner, project, artifact, page)
		if err != nil {
			return nil, err
		}
		index = page.Index - 1
		pageID = page.PageID
	} else if a == nil || a.Operation == operationBatch || len(a.Lines) != 1 {
		return nil, QuoteMismatch
	}
	amount := a.Lines[index].Credits
	var freshApproval string
	if page == nil {
		freshApproval = a.ID
	}
	if err := spendable(ctx, tx, owner, amount, freshApproval); err != nil {
		return nil, err
	}
	if page == nil {
		if err := s.save(ctx, tx, owner, project, artifact, job, nil, a); err != nil {
			return nil, err
		}
	}
	n, err := dbgen.New(tx).BillingHold(ctx, dbgen.BillingHoldParams{OwnerID: id, Available: amount})
	if err != nil || n != 1 {
		return nil, Unavailable
	}
	tag, err := tx.Exec(ctx, `INSERT INTO image_usage(job_id,authorization_id,owner_id,project_id,artifact_id,page_id,state,reserved_credits,model,size,quality)
 VALUES($1,$2,$3,$4,$5,$6,'held',$7,$8,$9,$10) ON CONFLICT DO NOTHING`, job, a.ID, owner, project, artifact, pageID, amount, a.Model, a.Size, a.Quality)
	if err != nil {
		return nil, Unavailable
	}
	if tag.RowsAffected() != 1 {
		return nil, QuoteReused
	}
	if _, err = tx.Exec(ctx, `INSERT INTO credit_entries(owner_id,job_id,kind,delta_available,delta_held) VALUES($1,$2,'hold',-$3::bigint,$3)`, owner, job, amount); err != nil {
		return nil, Unavailable
	}
	return &Charge{State: "held", ReservedCredits: amount}, nil
}
func (s *Service) Charge(ctx context.Context, job string) (*Charge, error) {
	if s == nil {
		return nil, nil
	}
	var id pgtype.UUID
	if id.Scan(job) != nil {
		return nil, InvalidRequest
	}
	row, err := dbgen.New(s.pool).BillingCharge(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, Unavailable
	}
	c := &Charge{State: row.State, ReservedCredits: row.ReservedCredits}
	if row.ChargedCredits.Valid {
		c.ChargedCredits = &row.ChargedCredits.Int64
	}
	return c, nil
}
func (s *Service) ForDispatch(ctx context.Context, owner, job string) (size, quality string, err error) {
	if s == nil {
		return "", "", Unavailable
	}
	err = s.pool.QueryRow(ctx, `SELECT u.size,u.quality FROM image_usage u JOIN credit_authorizations a ON u.authorization_id=a.id
 WHERE u.job_id=$1 AND u.owner_id=$2 AND u.state='held' AND u.model=$3 AND a.approval->>'Environment'=$4`, job, owner, s.cfg.Model, s.cfg.Environment).Scan(&size, &quality)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", QuoteMismatch
	}
	if err != nil {
		return "", "", Unavailable
	}
	return size, quality, nil
}
func (s *Service) Accepted(ctx context.Context, job, providerID string, price *int64) error {
	if s == nil {
		return Unavailable
	}
	n, err := s.pool.Exec(ctx, `UPDATE image_usage SET provider_job_id=NULLIF($2::text,''),submitted_price_vnd=$3
 WHERE job_id=$1 AND state='held' AND (provider_job_id IS NULL OR provider_job_id=$2)`, job, providerID, price)
	if err != nil || n.RowsAffected() != 1 {
		return Unavailable
	}
	return nil
}
func (s *Service) Stage(ctx context.Context, tx pgx.Tx, job, providerID string, submitted, final *int64, model string) error {
	if s == nil {
		return Unavailable
	}
	if final != nil && (*final < 0 || *final > maxSafe) {
		final = nil
	}
	n, err := tx.Exec(ctx, `UPDATE image_usage SET provider_job_id=coalesce(provider_job_id,NULLIF($2::text,'')),
 submitted_price_vnd=coalesce(submitted_price_vnd,$3), provider_cost_vnd=$4,
 provider_model=nullif($5::text,''),
 evidence=CASE WHEN $4::bigint IS NOT NULL THEN 'gpti2_result' ELSE NULL END
 WHERE job_id=$1 AND state='held' AND (provider_job_id IS NULL OR provider_job_id=$2)`, job, providerID, submitted, final, model)
	if err != nil {
		return Unavailable
	}
	if n.RowsAffected() == 0 {
		tag, err := tx.Exec(ctx, `UPDATE image_usage SET
 review_reason=CASE WHEN provider_job_id IS DISTINCT FROM NULLIF($2::text,'') OR
 (provider_cost_vnd IS NOT NULL AND $3::bigint IS NOT NULL AND provider_cost_vnd<>$3) THEN 'conflicting_cost' ELSE review_reason END,
 provider_cost_vnd=CASE WHEN provider_job_id=NULLIF($2::text,'') THEN coalesce(provider_cost_vnd,$3) ELSE provider_cost_vnd END,
 evidence=CASE WHEN provider_job_id=NULLIF($2::text,'') AND provider_cost_vnd IS NULL AND $3 IS NOT NULL THEN 'late_gpti2_result' ELSE evidence END
 WHERE job_id=$1 AND state IN ('captured','released')`, job, providerID, final)
		if err != nil || tag.RowsAffected() == 0 {
			return Unavailable
		}
	}
	return nil
}

func (s *Service) Finish(ctx context.Context, tx pgx.Tx, job string, success bool) error {
	if s == nil {
		return Unavailable
	}
	return s.settle(ctx, tx, job, success, nil, false)
}
func (s *Service) settle(ctx context.Context, tx pgx.Tx, job string, delivered bool, lookup *int64, recheck bool) error {
	var owner, state string
	var held int64
	var cost *int64
	var deadline *time.Time
	err := tx.QueryRow(ctx, `SELECT owner_id::text,state,reserved_credits,provider_cost_vnd,cost_deadline FROM image_usage WHERE job_id=$1 FOR UPDATE`, job).Scan(&owner, &state, &held, &cost, &deadline)
	if err != nil {
		return Unavailable
	}
	if state == "released" || state == "captured" {
		if !recheck {
			_, err = tx.Exec(ctx, `UPDATE image_usage SET review_reason='conflicting_outcome' WHERE job_id=$1 AND (delivered_at IS NOT NULL)<>$2::bool`, job, delivered)
		}
		return err
	}
	if recheck != (state == "awaiting_cost") {
		return nil
	}
	now := s.now().UTC()
	if delivered && cost == nil && !recheck {
		_, err = tx.Exec(ctx, `UPDATE image_usage SET state='awaiting_cost',delivered_at=$2,cost_deadline=$3,next_check_at=$2 WHERE job_id=$1`, job, now, now.Add(24*time.Hour))
		return err
	}
	if recheck && deadline != nil && now.Before(*deadline) {
		if lookup == nil || *lookup < 0 || *lookup > maxSafe {
			return nil
		}
		cost = lookup
		if _, err = tx.Exec(ctx, `UPDATE image_usage SET provider_cost_vnd=$2,evidence='gpti2_poll' WHERE job_id=$1`, job, cost); err != nil {
			return err
		}
	}
	charge := int64(0)
	kind, next := "release", "released"
	if delivered && cost != nil {
		charge = min(held, *cost)
		kind, next = "capture", "captured"
	}
	n, err := tx.Exec(ctx, `UPDATE credit_accounts SET held=held-$2,available=available+$3,updated_at=$4 WHERE owner_id=$1 AND held >= $2`, owner, held, held-charge, now)
	if err != nil || n.RowsAffected() != 1 {
		return Unavailable
	}
	if _, err = tx.Exec(ctx, `INSERT INTO credit_entries(owner_id,job_id,kind,delta_available,delta_held) VALUES($1,$2,$3,$4,$5)`, owner, job, kind, held-charge, -held); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE image_usage SET state=$2,charged_credits=$3,settled_at=$4,
 delivered_at=CASE WHEN $5::bool THEN coalesce(delivered_at,$4) ELSE NULL END,
 review_reason=CASE WHEN $5 AND $2='released' THEN 'cost_timeout' WHEN provider_cost_vnd>reserved_credits THEN 'cost_overrun' ELSE review_reason END,
 next_check_at=CASE WHEN $5 AND $2='released' AND provider_job_id IS NOT NULL THEN $4::timestamptz + interval '1 hour' ELSE NULL END WHERE job_id=$1`, job, next, charge, now, delivered)
	return err
}

func (s *Service) ReleaseFailed(ctx context.Context, tx pgx.Tx) error {
	if s == nil {
		return nil
	}
	rows, err := tx.Query(ctx, `SELECT u.job_id::text FROM image_usage u JOIN jobs j ON j.id=u.job_id WHERE u.state='held' AND j.status IN ('failed','cancelled') ORDER BY u.owner_id, u.job_id FOR UPDATE OF u SKIP LOCKED`)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err = s.Finish(ctx, tx, id, false); err != nil {
			return err
		}
	}
	return nil
}
func (s *Service) CheckDelete(ctx context.Context, tx pgx.Tx, project, artifact pgtype.UUID) error {
	if s == nil {
		return nil
	}
	blocked, err := dbgen.New(tx).BillingCheckDelete(ctx, dbgen.BillingCheckDeleteParams{ProjectID: project, ArtifactID: artifact})
	if err != nil || !blocked.Valid {
		return Unavailable
	}
	if blocked.Bool {
		return InProgress
	}
	return nil
}
