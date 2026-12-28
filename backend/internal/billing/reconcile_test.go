package billing

import (
	"context"
	"github.com/jackc/pgx/v5"
	"infocraft.local/api/internal/testutil"
	"testing"
	"time"
)

func TestAwaitingCostRecovery(t *testing.T) {
	ctx := context.Background()
	db := testutil.Database(t)
	id := testutil.Owner(t, db)
	owner := id.String()
	s := fixture()
	s.pool = db
	t.Cleanup(func() {
		for _, name := range []string{"image_usage", "credit_authorizations", "credit_entries", "credit_accounts"} {
			if _, err := db.Exec(ctx, "DELETE FROM "+name+" WHERE owner_id=$1", id); err != nil {
				t.Error(err)
			}
		}
	})
	if _, err := db.Exec(ctx, "INSERT INTO credit_accounts(owner_id,available) VALUES($1,500)", owner); err != nil {
		t.Fatal(err)
	}
	var calls int
	s.cfg.LookupCost = func(_ context.Context, key string) (*int64, error) {
		calls++
		v := int64(30)
		return &v, nil
	}
	for idx := range 2 {
		var job string
		if err := db.QueryRow(ctx, "SELECT gen_random_uuid()::text").Scan(&job); err != nil {
			t.Fatal(err)
		}
		items := []Item{{Prompt: "x"}}
		q, err := s.Quote(ctx, owner, owner, "generate", items)
		if err != nil {
			t.Fatal(err)
		}
		a, err := s.Authorize(ctx, owner, "generate", q.QuoteToken, items)
		if err != nil {
			t.Fatal(err)
		}
		a.Key = job
		if err = pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
			if _, err := s.Hold(ctx, tx, owner, owner, owner, job, a, nil); err != nil {
				return err
			}
			v := int64(50)
			if err := s.Stage(ctx, tx, job, job, &v, nil, "gpt-image-2"); err != nil {
				return err
			}
			return s.Finish(ctx, tx, job, true)
		}); err != nil {
			t.Fatal(err)
		}
		c, err := s.Charge(ctx, job)
		if err != nil || c.State != "awaiting_cost" || c.ChargedCredits != nil {
			t.Fatal("must wait for verified cost")
		}
		if idx == 1 {
			s.now = func() time.Time { return time.Now().Add(25 * time.Hour) }
		}
		if ok, err := s.recoverCost(ctx); !ok || err != nil {
			t.Fatal(ok, err)
		}
		c, err = s.Charge(ctx, job)
		if err != nil || idx == 0 && (c.State != "captured" || *c.ChargedCredits != 30) || idx == 1 && (c.State != "released" || *c.ChargedCredits != 0) {
			t.Fatal(c, err)
		}
	}
	if _, err := db.Exec(ctx, "UPDATE image_usage SET next_check_at=now() WHERE state='released' AND owner_id=$1", id); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.recoverCost(ctx); !ok || err != nil {
		t.Fatalf("record late provider evidence: %t %v", ok, err)
	}
	var n int
	if err := db.QueryRow(ctx, "SELECT count(*) FROM image_usage WHERE owner_id=$1 AND state='released' AND evidence='late_gpti2_poll' AND provider_cost_vnd=30 AND charged_credits=0", id).Scan(&n); err != nil || n != 1 {
		t.Fatalf("late price lost: %v", err)
	}
	a, err := s.balance(ctx, id)
	if err != nil || a.Available != 470 || a.Held != 0 || calls != 2 {
		t.Fatal(a, err, calls)
	}
}
func TestMissingPricePause(t *testing.T) {
	db := testutil.Database(t)
	ctx := context.Background()
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	owner := testutil.Owner(t, db)
	var id string
	if _, err = tx.Exec(ctx, "INSERT INTO credit_accounts(owner_id) VALUES ($1)", owner); err != nil {
		t.Fatal(err)
	}
	err = tx.QueryRow(ctx, `INSERT INTO credit_authorizations(id,owner_id,project_id,artifact_id,operation,request_key,job_id,approval)
 VALUES(gen_random_uuid(),$1,gen_random_uuid(),gen_random_uuid(),'edit','test',gen_random_uuid(),'{}') RETURNING id::text`, owner).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 3; i++ {
		_, err = tx.Exec(ctx, `INSERT INTO image_usage(job_id,authorization_id,owner_id,project_id,artifact_id,state,reserved_credits,model,size,quality,delivered_at)
 VALUES(gen_random_uuid(),$1,$2,gen_random_uuid(),gen_random_uuid(),'awaiting_cost',50,'test','test','low',clock_timestamp())`, id, owner)
		if err != nil {
			t.Fatal(err)
		}
		if paused, err := costsPaused(ctx, tx); err != nil || paused != (i == 3) {
			t.Fatalf("after %d missing prices: pause %t err %v", i, paused, err)
		}
	}
}
