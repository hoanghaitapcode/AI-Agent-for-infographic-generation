package promptpipeline

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"infocraft.local/api/internal/testutil"
)

type countedAnalysis struct{ calls atomic.Int32 }

func (a *countedAnalysis) Analyze(ctx context.Context, in Input) (Design, error) {
	a.calls.Add(1)
	return (MockAnalyzer{}).Analyze(ctx, in)
}

func TestIntegrationDesignCacheScopeConcurrencyAndExpiry(t *testing.T) {
	pool := testutil.Database(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	a := &countedAnalysis{}
	one := NewDesignCache(pool, a)
	two := NewDesignCache(pool, a)
	newScope := func() DesignScope {
		owner := testutil.Owner(t, pool)
		var projectID string
		err := pool.QueryRow(ctx, "INSERT INTO projects(owner_id,name) VALUES ($1,'Design cache fixture') RETURNING id::text", owner).Scan(&projectID)
		if err != nil {
			t.Fatal(err)
		}
		return DesignScope{OwnerID: testutil.ID(owner), ProjectID: projectID}
	}
	sc := newScope()
	stranger := newScope()
	input := Input{Locale: "vi", Prompt: "Tổng quan hoạt động tái chế. 120 hộ gia đình tham gia."}
	var wg sync.WaitGroup
	var records [2]DesignSnapshot
	var errs [2]error
	for i, c := range []*DesignCache{one, two} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			records[i], errs[i] = c.Resolve(ctx, sc, input)
		}()
	}
	wg.Wait()
	if errs[0] != nil || errs[1] != nil || records[0].ID == "" || records[0].ID != records[1].ID || a.calls.Load() != 1 {
		t.Fatalf("same design should be prepared once: %v, %v, count %d", errs[0], errs[1], a.calls.Load())
	}
	persisted, err := NewDesignCache(pool, a).Resolve(ctx, sc, input)
	if err != nil || persisted.ID != records[0].ID || a.calls.Load() != 1 {
		t.Fatalf("reload lost cached analysis: %v", err)
	}
	other, err := one.Resolve(ctx, stranger, input)
	if err != nil || other.ID == "" || other.ID == persisted.ID || a.calls.Load() != 2 {
		t.Fatalf("cache crossed owners: %v", err)
	}
	input.Prompt += " Có 3 điểm thu gom."
	changed, err := one.Resolve(ctx, sc, input)
	if err != nil || changed.ID == persisted.ID || a.calls.Load() != 3 {
		t.Fatalf("prompt change returned stale analysis: %v", err)
	}
	if _, err := pool.Exec(ctx, "UPDATE image_design_analyses SET created_at=now()-interval '2 days', expires_at=now()-interval '1 day' WHERE id=$1", changed.ID); err != nil {
		t.Fatal(err)
	}
	refreshed, err := two.Resolve(ctx, sc, input)
	if err != nil || refreshed.ID == changed.ID || a.calls.Load() != 4 {
		t.Fatalf("expired analysis was reused: %v", err)
	}
	_, err = two.Resolve(ctx, DesignScope{OwnerID: stranger.OwnerID, ProjectID: sc.ProjectID}, input)
	if !errors.Is(err, ErrAnalysisUnavailable) || a.calls.Load() != 4 {
		t.Fatalf("mismatched ownership: %v", err)
	}
}
