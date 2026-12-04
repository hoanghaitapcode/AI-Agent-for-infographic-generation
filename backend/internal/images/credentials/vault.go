// Package credentials stores authenticated, application-encrypted provider
// credentials and exposes metadata separately from execution-time resolution.
package credentials

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type Provider string

const (
	ProviderOpenAI Provider = "openai"
	ProviderGPTi2  Provider = "gpti2"
	ProviderGemini Provider = "gemini"
)

var (
	// ErrNotFound is shared by missing, revoked, and mismatched credentials.
	ErrNotFound      = errors.New("image credential not found")
	ErrInput         = errors.New("invalid image credential input")
	ErrConfiguration = errors.New("image credential encryption is not configured")
	ErrUnavailable   = errors.New("image credential is unavailable")
)

type Metadata struct {
	ID        string     `json:"id"`
	OwnerID   string     `json:"-"`
	Provider  Provider   `json:"provider"`
	Label     string     `json:"label"`
	CreatedAt time.Time  `json:"createdAt"`
	RevokedAt *time.Time `json:"revokedAt,omitempty"`
}

func (m Metadata) MarshalJSON() ([]byte, error) {
	type fields Metadata
	status := "active"
	if m.RevokedAt != nil {
		status = "revoked"
	}
	return json.Marshal(struct {
		fields
		Status string `json:"status"`
	}{fields(m), status})
}

// Record is persisted by a Store. Ciphertext starts with a random nonce.
// Store adapters must not include it, KeyVersion, or provider tokens in logs.
type Record struct {
	Metadata   Metadata `json:"metadata"`
	Ciphertext []byte   `json:"-"`
	KeyVersion string   `json:"-"`
}

// Store must scope Get, List and Revoke to ownerID at the storage boundary.
// Revoke atomically sets the timestamp once, succeeds if the same owner's
// credential is already revoked, and returns ErrNotFound for an absent row.
// Create must not overwrite an existing credential.
type Store interface {
	Create(ctx context.Context, record Record) error
	Get(ctx context.Context, ownerID, credentialID string) (Record, error)
	List(ctx context.Context, ownerID string) ([]Metadata, error)
	Revoke(ctx context.Context, ownerID, credentialID string, at time.Time) error
}

// Vault may be shared across requests. Its keyring is prepared once and never
// mutated. This protects stored credentials, not credentials actively in use.
type Vault struct {
	store         Store
	activeVersion string
	keys          map[string]cipher.AEAD
}

// NewVault accepts standard base64 (padded or unpadded) AES-256 keys from app
// configuration. Keep old keys available for reads during key rotation.
func NewVault(store Store, activeVersion string, base64Keys map[string]string) (*Vault, error) {
	if store == nil || !validID(activeVersion) {
		return nil, ErrConfiguration
	}
	v := &Vault{store: store, activeVersion: activeVersion, keys: make(map[string]cipher.AEAD, len(base64Keys))}
	for version, encoded := range base64Keys {
		if !validID(version) {
			return nil, ErrConfiguration
		}
		raw, err := base64.StdEncoding.Strict().DecodeString(encoded)
		if err != nil {
			raw, err = base64.RawStdEncoding.Strict().DecodeString(encoded)
		}
		if err != nil || len(raw) != 32 {
			return nil, ErrConfiguration
		}
		block, err := aes.NewCipher(raw)
		if err != nil {
			return nil, ErrConfiguration
		}
		aead, err := cipher.NewGCM(block)
		if err != nil {
			return nil, ErrConfiguration
		}
		v.keys[version] = aead
	}
	if _, ok := v.keys[activeVersion]; !ok {
		return nil, ErrConfiguration
	}
	return v, nil
}

func (v *Vault) Add(ctx context.Context, ownerID string, provider Provider, label, secret string) (Metadata, error) {
	label = strings.TrimSpace(label)
	if !validID(ownerID) || !validProvider(provider) || !validText(label, 128) ||
		!validText(secret, 4096) || strings.IndexFunc(secret, unicode.IsSpace) >= 0 ||
		strings.Contains(label, secret) {
		return Metadata{}, ErrInput
	}
	id, err := newID()
	if err != nil {
		return Metadata{}, ErrUnavailable
	}
	m := Metadata{ID: id, OwnerID: ownerID, Provider: provider, Label: label, CreatedAt: time.Now().UTC()}
	aead := v.keys[v.activeVersion]
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return Metadata{}, ErrUnavailable
	}
	sealed := aead.Seal(nonce, nonce, []byte(secret), associatedData(m, v.activeVersion))
	record := Record{Metadata: m, Ciphertext: sealed, KeyVersion: v.activeVersion}
	if err := v.store.Create(ctx, record); err != nil {
		return Metadata{}, ErrUnavailable
	}
	return m, nil
}

func (v *Vault) List(ctx context.Context, ownerID string) ([]Metadata, error) {
	if !validID(ownerID) {
		return nil, ErrInput
	}
	records, err := v.store.List(ctx, ownerID)
	if err != nil {
		return nil, ErrUnavailable
	}
	result := make([]Metadata, 0, len(records))
	for _, item := range records {
		if item.OwnerID != ownerID {
			return nil, ErrUnavailable
		}
		result = append(result, item)
	}
	return result, nil
}

func (v *Vault) Revoke(ctx context.Context, ownerID, credentialID string) error {
	if !validID(ownerID) || !validID(credentialID) {
		return ErrInput
	}
	if err := v.store.Revoke(ctx, ownerID, credentialID, time.Now().UTC()); err != nil {
		if errors.Is(err, ErrNotFound) {
			return ErrNotFound
		}
		return ErrUnavailable
	}
	return nil
}

// Validate checks ownership, provider binding, revocation, and keyring
// availability when accepting a new job without decrypting the provider key.
func (v *Vault) Validate(ctx context.Context, ownerID string, provider Provider, credentialID string) error {
	_, _, err := v.activeRecord(ctx, ownerID, provider, credentialID)
	return err
}

// Resolve returns plaintext only to the dispatch caller. Call it for each new
// provider request immediately before dispatch, not when enqueueing or when
// replaying an existing job. Never persist, cache, log or return the result
// to a client. Revocation cannot cancel work already sent to a provider.
func (v *Vault) Resolve(ctx context.Context, ownerID string, provider Provider, credentialID string) (string, error) {
	record, aead, err := v.activeRecord(ctx, ownerID, provider, credentialID)
	if err != nil {
		return "", err
	}
	nonce, ciphertext := record.Ciphertext[:aead.NonceSize()], record.Ciphertext[aead.NonceSize():]
	raw, err := aead.Open(nil, nonce, ciphertext, associatedData(record.Metadata, record.KeyVersion))
	if err != nil {
		return "", ErrUnavailable
	}
	return string(raw), nil
}

func (v *Vault) activeRecord(ctx context.Context, ownerID string, provider Provider, credentialID string) (Record, cipher.AEAD, error) {
	if !validID(ownerID) || !validID(credentialID) || !validProvider(provider) {
		return Record{}, nil, ErrInput
	}
	record, err := v.store.Get(ctx, ownerID, credentialID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return Record{}, nil, ErrNotFound
		}
		return Record{}, nil, ErrUnavailable
	}
	m := record.Metadata
	if m.OwnerID != ownerID || m.Provider != provider || m.ID != credentialID || m.RevokedAt != nil {
		return Record{}, nil, ErrNotFound
	}
	aead, ok := v.keys[record.KeyVersion]
	if !ok || len(record.Ciphertext) < aead.NonceSize()+aead.Overhead() {
		return Record{}, nil, ErrUnavailable
	}
	return record, aead, nil
}

func validProvider(p Provider) bool {
	switch p {
	case ProviderOpenAI, ProviderGPTi2, ProviderGemini:
		return true
	default:
		return false
	}
}

func validID(s string) bool {
	return validText(s, 128) && strings.IndexFunc(s, unicode.IsSpace) < 0
}

func validText(s string, maxBytes int) bool {
	return len(s) > 0 && len(s) <= maxBytes && utf8.ValidString(s) && strings.IndexFunc(s, unicode.IsControl) < 0
}

func newID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	s := hex.EncodeToString(b[:])
	return s[0:8] + "-" + s[8:12] + "-" + s[12:16] + "-" + s[16:20] + "-" + s[20:], nil
}

func associatedData(m Metadata, version string) []byte {
	data := []byte("infocraft/image-credential/aad-v1")
	for _, field := range []string{m.OwnerID, string(m.Provider), m.ID, version} {
		var size [4]byte
		binary.BigEndian.PutUint32(size[:], uint32(len(field)))
		data = append(data, size[:]...)
		data = append(data, field...)
	}
	return data
}
