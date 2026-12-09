package credentials

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

const (
	owner      = "user-a"
	otherOwner = "user-b"
	secret     = "fake-provider-token-never-real"
)

type testStore struct {
	records map[string]Record
	fail    error
}

func (s *testStore) Create(_ context.Context, r Record) error {
	if s.fail != nil {
		return s.fail
	}
	s.records[r.Metadata.ID] = r
	return nil
}

func (s *testStore) Get(_ context.Context, ownerID, id string) (Record, error) {
	if s.fail != nil {
		return Record{}, s.fail
	}
	if r, ok := s.records[id]; ok && r.Metadata.OwnerID == ownerID {
		return r, nil
	}
	return Record{}, ErrNotFound
}

func (s *testStore) List(_ context.Context, ownerID string) ([]Metadata, error) {
	if s.fail != nil {
		return nil, s.fail
	}
	var out []Metadata
	for _, record := range s.records {
		if record.Metadata.OwnerID == ownerID {
			out = append(out, record.Metadata)
		}
	}
	return out, nil
}

func (s *testStore) Revoke(ctx context.Context, ownerID, id string, at time.Time) error {
	r, err := s.Get(ctx, ownerID, id)
	if err != nil {
		return err
	}
	if r.Metadata.RevokedAt == nil {
		r.Metadata.RevokedAt = &at
		s.records[id] = r
	}
	return nil
}

func fixture(t *testing.T) (*Vault, *testStore) {
	t.Helper()
	s := &testStore{records: map[string]Record{}}
	v, err := NewVault(s, "v1", map[string]string{"v1": key(1)})
	if err != nil {
		t.Fatal(err)
	}
	return v, s
}

func key(b byte) string {
	return base64.RawStdEncoding.EncodeToString(bytes.Repeat([]byte{b}, 32))
}

func add(t *testing.T, v *Vault, who string, provider Provider) Metadata {
	t.Helper()
	m, err := v.Add(context.Background(), who, provider, "My key", secret)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestVaultStoresOnlyEncryptedSecretsAndReturnsMetadata(t *testing.T) {
	ctx := context.Background()
	v, store := fixture(t)
	m := add(t, v, owner, ProviderOpenAI)
	n := add(t, v, owner, ProviderOpenAI)
	add(t, v, otherOwner, ProviderGemini)
	r := store.records[m.ID]
	if m.ID == n.ID || r.KeyVersion != "v1" || bytes.Contains(r.Ciphertext, []byte(secret)) ||
		bytes.Equal(r.Ciphertext[:12], store.records[n.ID].Ciphertext[:12]) {
		t.Fatal("credentials were not independently encrypted")
	}
	if err := v.Validate(ctx, owner, ProviderOpenAI, m.ID); err != nil {
		t.Fatal(err)
	}
	if got, err := v.Resolve(ctx, owner, ProviderOpenAI, m.ID); err != nil || got != secret {
		t.Fatalf("resolve failed: %v", err)
	}
	metadata, err := v.List(ctx, owner)
	if err != nil || len(metadata) != 2 {
		t.Fatalf("expected two owner credentials, error: %v", err)
	}
	for _, value := range []any{metadata, r} {
		out, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		for _, bad := range []string{secret, owner, "Ciphertext", "KeyVersion", "ciphertext", "keyVersion"} {
			if bytes.Contains(out, []byte(bad)) {
				t.Fatal("serialized record contains internal fields")
			}
		}
		if !bytes.Contains(out, []byte(`"status":"active"`)) {
			t.Fatal("status missing")
		}
	}
	empty, err := v.List(ctx, "empty-owner")
	if err != nil || !reflect.DeepEqual(empty, []Metadata{}) {
		t.Fatalf("expected empty array, error: %v", err)
	}
}

func TestVaultRejectsCrossOwnerProviderAndRevoked(t *testing.T) {
	ctx := context.Background()
	v, store := fixture(t)
	m := add(t, v, owner, ProviderGemini)
	for _, tc := range []struct {
		owner    string
		provider Provider
		id       string
	}{
		{otherOwner, ProviderGemini, m.ID},
		{owner, ProviderGPTi2, m.ID},
		{owner, ProviderGemini, "missing"},
	} {
		if got, err := v.Resolve(ctx, tc.owner, tc.provider, tc.id); got != "" || !errors.Is(err, ErrNotFound) {
			t.Fatalf("expected opaque not found, got %v", err)
		}
	}
	if err := v.Revoke(ctx, otherOwner, m.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected cross-owner revoke to fail, got %v", err)
	}
	if err := v.Revoke(ctx, owner, m.ID); err != nil {
		t.Fatal(err)
	}
	oldTimestamp := *store.records[m.ID].Metadata.RevokedAt
	if err := v.Revoke(ctx, owner, m.ID); err != nil {
		t.Fatal(err)
	}
	if changed := !oldTimestamp.Equal(*store.records[m.ID].Metadata.RevokedAt); changed {
		t.Fatal("repeated revoke changed the timestamp")
	}
	if err := v.Validate(ctx, owner, ProviderGemini, m.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("accepted revoked binding: %v", err)
	}
	if got, err := v.Resolve(ctx, owner, ProviderGemini, m.ID); got != "" || !errors.Is(err, ErrNotFound) {
		t.Fatalf("resolved revoked credential: %v", err)
	}
	out, err := json.Marshal(store.records[m.ID].Metadata)
	if err != nil || !bytes.Contains(out, []byte(`"status":"revoked"`)) {
		t.Fatalf("revoked status missing: %v", err)
	}
}

func TestVaultAuthenticatesRecordIdentityAndCiphertext(t *testing.T) {
	ctx := context.Background()
	v, store := fixture(t)
	m := add(t, v, owner, ProviderOpenAI)
	for _, field := range []string{"owner", "provider", "id", "ciphertext", "truncated"} {
		t.Run(field, func(t *testing.T) {
			r := store.records[m.ID]
			r.Ciphertext = append([]byte(nil), r.Ciphertext...)
			switch field {
			case "owner":
				r.Metadata.OwnerID = otherOwner
			case "provider":
				r.Metadata.Provider = ProviderGemini
			case "id":
				r.Metadata.ID = "different-record"
			case "ciphertext":
				r.Ciphertext[len(r.Ciphertext)-1] ^= 1
			case "truncated":
				r.Ciphertext = r.Ciphertext[:3]
			}
			targetID := r.Metadata.ID
			original, existed := store.records[targetID]
			store.records[targetID] = r
			t.Cleanup(func() {
				if existed {
					store.records[targetID] = original
				} else {
					delete(store.records, targetID)
				}
			})
			if got, err := v.Resolve(ctx, r.Metadata.OwnerID, r.Metadata.Provider, targetID); got != "" || !errors.Is(err, ErrUnavailable) {
				t.Fatalf("expected authentication failure, got %v", err)
			}
		})
	}
}

func TestVaultKeyRotationAndUnconfiguredKeyring(t *testing.T) {
	ctx := context.Background()
	before, store := fixture(t)
	old := add(t, before, owner, ProviderGPTi2)
	after, err := NewVault(store, "v2", map[string]string{"v1": key(1), "v2": key(2)})
	if err != nil {
		t.Fatal(err)
	}
	fresh := add(t, after, owner, ProviderGPTi2)
	if store.records[old.ID].KeyVersion != "v1" || store.records[fresh.ID].KeyVersion != "v2" {
		t.Fatal("unexpected persisted key versions")
	}
	if got, err := after.Resolve(ctx, owner, ProviderGPTi2, old.ID); got != secret || err != nil {
		t.Fatalf("old key not retained: %v", err)
	}
	retired, err := NewVault(store, "v2", map[string]string{"v2": key(2)})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := retired.Resolve(ctx, owner, ProviderGPTi2, old.ID); got != "" || !errors.Is(err, ErrUnavailable) {
		t.Fatalf("record remained readable after removing old key: %v", err)
	}
	for _, ring := range []map[string]string{nil, {"v1": key(1)}, {"v2": "bad-key-" + secret}} {
		if _, err := NewVault(store, "v2", ring); !errors.Is(err, ErrConfiguration) || strings.Contains(err.Error(), secret) {
			t.Fatal("invalid configuration was not rejected safely")
		}
	}
}

func TestVaultSanitizesStoreErrorsAndRejectsInvalidInput(t *testing.T) {
	ctx := context.Background()
	v, store := fixture(t)
	m := add(t, v, owner, ProviderOpenAI)
	for _, tc := range []struct{ label, token string }{
		{"", secret},
		{"Test key", secret + "\r\n"},
		{"Test key", ""},
		{secret, secret},
	} {
		if _, err := v.Add(ctx, owner, ProviderOpenAI, tc.label, tc.token); !errors.Is(err, ErrInput) {
			t.Fatal("invalid input accepted")
		}
	}
	store.fail = errors.New("adapter unexpectedly echoed " + secret)
	_, addErr := v.Add(ctx, owner, ProviderOpenAI, "My key", secret)
	_, resolveErr := v.Resolve(ctx, owner, ProviderOpenAI, m.ID)
	_, listErr := v.List(ctx, owner)
	revokeErr := v.Revoke(ctx, owner, m.ID)
	for _, err := range []error{addErr, resolveErr, listErr, revokeErr} {
		if !errors.Is(err, ErrUnavailable) || strings.Contains(err.Error(), secret) {
			t.Fatal("adapter error not sanitized")
		}
	}
}
