package billing_test

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"infocraft.local/api/internal/billing"
	"infocraft.local/api/internal/billing/testkit"
	"infocraft.local/api/internal/testutil"
	"sync"
	"testing"
)

func TestConcurrentHoldsAndCappedSettlement(t *testing.T) {
	pool := testutil.Database(t)
	owner := testutil.Owner(t, pool)
	testkit.Fund(t, pool, owner, 500)
	s := testkit.Service(pool)
	ctx := context.Background()
	var jobs, projects [2]string
	var grants [2]*billing.Approval
	for i := range jobs {
		if err := pool.QueryRow(ctx, "select gen_random_uuid()::text,gen_random_uuid()::text").Scan(&jobs[i], &projects[i]); err != nil {
			t.Fatal(err)
		}
		items := []billing.Item{{Prompt: "x", Quality: "medium"}}
		q, err := s.Quote(ctx, owner.String(), projects[i], "generate", items)
		if err != nil {
			t.Fatal(err)
		}
		grants[i], err = s.Authorize(ctx, owner.String(), "generate", q.QuoteToken, items)
		if err != nil {
			t.Fatal(err)
		}
		grants[i].Key = "one"
	}
	var wg sync.WaitGroup
	var errs [2]error
	for i := range jobs {
		wg.Go(func() {
			errs[i] = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
				_, err := s.Hold(ctx, tx, owner.String(), projects[i], projects[i], jobs[i], grants[i], nil)
				return err
			})
		})
	}
	wg.Wait()
	win := 0
	if errs[0] != nil {
		win = 1
	}
	if errs[win] != nil || !errors.Is(errs[1-win], billing.InsufficientCredits) {
		t.Fatalf("race: %v", errs)
	}
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		_, err := s.Hold(ctx, tx, owner.String(), projects[win], projects[win], jobs[1-win], grants[win], nil)
		return err
	})
	if err != billing.QuoteReused {
		t.Fatalf("reused quote with low balance: %v", err)
	}
	price := int64(360)
	for range 2 {
		if err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			if err := s.Stage(ctx, tx, jobs[win], jobs[win], nil, &price, "gpt-image-2"); err != nil {
				return err
			}
			return s.Finish(ctx, tx, jobs[win], true)
		}); err != nil {
			t.Fatal(err)
		}
	}
	var a, h, count int
	if err := pool.QueryRow(ctx, "SELECT available,held,(SELECT count(*) FROM credit_entries WHERE owner_id=$1) FROM credit_accounts WHERE owner_id=$1", owner).Scan(&a, &h, &count); err != nil || a != 160 || h != 0 || count != 3 {
		t.Fatalf("balances %d %d entries %d err %v", a, h, count, err)
	}
}
