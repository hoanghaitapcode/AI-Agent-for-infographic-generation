package credentials

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"infocraft.local/api/internal/testutil"
)

func TestPostgresVaultOwnerScopeAndRevocation(t *testing.T) {
	pool := testutil.Database(t)
	a := testutil.Owner(t, pool).String()
	b := testutil.Owner(t, pool).String()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	store := NewPostgresStore(pool)
	v, err := NewVault(store, "v1", map[string]string{"v1": key(1)})
	if err != nil {
		t.Fatal(err)
	}
	record := add(t, v, a, ProviderOpenAI)
	recordB := add(t, v, b, ProviderGPTi2)
	if got, err := v.Resolve(ctx, a, ProviderOpenAI, record.ID); err != nil || got != secret {
		t.Fatalf("encrypted round-trip failed: %v", err)
	}
	if r, err := store.Get(ctx, a, record.ID); err != nil || len(r.Ciphertext) == 0 || bytes.Contains(r.Ciphertext, []byte(secret)) {
		t.Fatalf("stored credential missing or in plaintext: %v", err)
	}
	if _, err := store.Get(ctx, b, record.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-owner read result: %v", err)
	}
	if err := store.Revoke(ctx, b, record.ID, time.Now().UTC()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-owner revoke result: %v", err)
	}
	items, err := v.List(ctx, b)
	if err != nil || len(items) != 1 || items[0].ID != recordB.ID {
		t.Fatalf("incorrect scoped metadata list: %v", err)
	}
	first := time.Now().UTC().Truncate(time.Microsecond)
	if err := store.Revoke(ctx, a, record.ID, first); err != nil {
		t.Fatal(err)
	}
	if err := store.Revoke(ctx, a, record.ID, first.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	r, err := store.Get(ctx, a, record.ID)
	if err != nil || r.Metadata.RevokedAt == nil || !r.Metadata.RevokedAt.Equal(first) {
		t.Fatalf("first revoke time not preserved: %v", err)
	}
	if got, err := v.Resolve(ctx, a, ProviderOpenAI, record.ID); got != "" || !errors.Is(err, ErrNotFound) {
		t.Fatalf("revoked key was usable: %v", err)
	}
}
