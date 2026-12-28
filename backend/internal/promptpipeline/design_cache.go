package promptpipeline

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	designSchemaVersion = 1
	designTTL           = 24 * time.Hour
	designTimeout       = 25 * time.Second
)

type DesignSnapshot struct {
	ID     string
	Design Design
}

type DesignScope struct {
	OwnerID   string
	ProjectID string
}

type DesignCache struct {
	pool     *pgxpool.Pool
	analyzer Analyzer
}

func NewDesignCache(pool *pgxpool.Pool, analyzer Analyzer) *DesignCache {
	return &DesignCache{pool: pool, analyzer: analyzer}
}

func NormalizeInput(in Input) Input {
	in.Prompt = strings.TrimSpace(in.Prompt)
	in.Locale = strings.ToLower(strings.TrimSpace(in.Locale))
	if in.Locale == "" {
		in.Locale = "en"
	}
	in.OutputLanguage = strings.ToLower(strings.TrimSpace(in.OutputLanguage))
	return in
}

func designInputHash(in Input) string {
	body, _ := json.Marshal(NormalizeInput(in))
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:])
}

func (c *DesignCache) Resolve(ctx context.Context, sc DesignScope, in Input) (DesignSnapshot, error) {
	in = NormalizeInput(in)
	if err := ValidateInput(in); err != nil {
		return DesignSnapshot{}, err
	}
	if c == nil || c.analyzer == nil {
		return DesignSnapshot{}, ErrAnalysisUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, designTimeout)
	defer cancel()
	if c.pool == nil {
		d, err := c.analyze(ctx, in)
		return DesignSnapshot{Design: d}, err
	}
	hash := designInputHash(in)
	lockKey := sc.OwnerID + "/" + sc.ProjectID + "/" + hash
	for {
		result, ready, err := c.resolveLocked(ctx, sc, in, hash, lockKey)
		if err != nil || ready {
			return result, err
		}
		timer := time.NewTimer(80 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return DesignSnapshot{}, errors.Join(ErrAnalysisUnavailable, ctx.Err())
		case <-timer.C:
		}
	}
}

func (c *DesignCache) analyze(ctx context.Context, in Input) (Design, error) {
	d, err := c.analyzer.Analyze(ctx, in)
	if err != nil {
		return Design{}, err
	}
	if err := ValidateDesign(in, d); err != nil {
		return Design{}, err
	}
	return d, nil
}

// Lookup never starts an analysis. Pricing a legacy design may only use
// a previously prepared snapshot owned by the current project.
func (c *DesignCache) Lookup(ctx context.Context, sc DesignScope, in Input) (DesignSnapshot, error) {
	in = NormalizeInput(in)
	if err := ValidateInput(in); err != nil {
		return DesignSnapshot{}, err
	}
	if c == nil || c.pool == nil {
		return DesignSnapshot{}, ErrAnalysisUnavailable
	}
	result, ready, err := lookupDesign(ctx, c.pool, sc, in, designInputHash(in))
	if err != nil {
		return DesignSnapshot{}, err
	}
	if !ready {
		return DesignSnapshot{}, ErrAnalysisUnavailable
	}
	return result, nil
}

func lookupDesign(ctx context.Context, tx interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, sc DesignScope, in Input, hash string) (DesignSnapshot, bool, error) {
	var result DesignSnapshot
	var cached []byte
	err := tx.QueryRow(ctx, `
		SELECT a.id::text, a.design FROM public.image_design_analyses a
		JOIN public.projects p ON p.id = a.project_id AND p.owner_id = a.owner_id
		WHERE a.owner_id = $1 AND a.project_id = $2 AND a.input_hash = $3
		  AND a.schema_version = $4 AND a.expires_at > statement_timestamp()
	`, sc.OwnerID, sc.ProjectID, hash, designSchemaVersion).Scan(&result.ID, &cached)
	if err == nil && json.Unmarshal(cached, &result.Design) == nil && ValidateDesign(in, result.Design) == nil {
		return result, true, nil
	}
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return DesignSnapshot{}, false, errors.Join(ErrAnalysisUnavailable, err)
	}
	return DesignSnapshot{}, false, nil
}

func (c *DesignCache) resolveLocked(ctx context.Context, sc DesignScope, in Input, hash, lockKey string) (DesignSnapshot, bool, error) {
	tx, err := c.pool.Begin(ctx)
	if err != nil {
		return DesignSnapshot{}, false, errors.Join(ErrAnalysisUnavailable, err)
	}
	defer tx.Rollback(context.Background())

	var locked bool
	err = tx.QueryRow(ctx, `SELECT pg_try_advisory_xact_lock(hashtextextended($1, 0))`, lockKey).Scan(&locked)
	if err != nil || !locked {
		if err != nil {
			err = errors.Join(ErrAnalysisUnavailable, err)
		}
		return DesignSnapshot{}, false, err
	}

	result, ready, err := lookupDesign(ctx, tx, sc, in, hash)
	if err != nil || ready {
		return result, ready, err
	}

	var ownsProject bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM public.projects WHERE owner_id = $1 AND id = $2)`, sc.OwnerID, sc.ProjectID).Scan(&ownsProject); err != nil {
		return DesignSnapshot{}, false, errors.Join(ErrAnalysisUnavailable, err)
	}
	if !ownsProject {
		return DesignSnapshot{}, false, ErrAnalysisUnavailable
	}
	d, err := c.analyze(ctx, in)
	if err != nil {
		return DesignSnapshot{}, false, err
	}
	body, err := json.Marshal(d)
	if err != nil {
		return DesignSnapshot{}, false, errors.Join(ErrAnalysisUnavailable, err)
	}
	err = tx.QueryRow(ctx, `
		INSERT INTO public.image_design_analyses (owner_id, project_id, input_hash, schema_version, design, expires_at)
		SELECT owner_id, id, $3, $4, $5, statement_timestamp() + $6::integer * interval '1 second'
		FROM public.projects WHERE owner_id = $1 AND id = $2
		ON CONFLICT (owner_id, project_id, input_hash, schema_version) DO UPDATE
		SET id = gen_random_uuid(), design = excluded.design, created_at = excluded.created_at, expires_at = excluded.expires_at
		RETURNING id::text
	`, sc.OwnerID, sc.ProjectID, hash, designSchemaVersion, body, int(designTTL.Seconds())).Scan(&result.ID)
	if err != nil {
		return DesignSnapshot{}, false, errors.Join(ErrAnalysisUnavailable, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return DesignSnapshot{}, false, errors.Join(ErrAnalysisUnavailable, err)
	}
	result.Design = d
	return result, true, nil
}
