-- Proposed migration. Reserve a version with the team before placing this
-- under backend/db/migrations. Grants follow existing Supabase migrations.
-- +goose Up
CREATE TABLE public.image_credentials (
    id UUID PRIMARY KEY,
    owner_id UUID NOT NULL REFERENCES public.users(id) ON DELETE CASCADE,
    provider TEXT NOT NULL CHECK (provider IN ('openai', 'gpti2', 'gemini')),
    label TEXT NOT NULL CHECK (octet_length(label) BETWEEN 1 AND 128),
    ciphertext BYTEA NOT NULL CHECK (octet_length(ciphertext) BETWEEN 29 AND 4124),
    key_version TEXT NOT NULL CHECK (octet_length(key_version) BETWEEN 1 AND 128),
    created_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ
);

CREATE INDEX image_credentials_owner_created_idx
    ON public.image_credentials (owner_id, created_at DESC, id DESC);

ALTER TABLE public.image_credentials ENABLE ROW LEVEL SECURITY;
REVOKE ALL ON TABLE public.image_credentials FROM PUBLIC, anon, authenticated;

-- +goose Down
DROP TABLE public.image_credentials;
