-- +goose Up
-- Some databases applied the layout branch's image-prompt migration as version 15.
-- Goose records the version number, so it skips 00015_oauth_identities on those databases.
CREATE TABLE IF NOT EXISTS public.oauth_identities (
    issuer TEXT NOT NULL CHECK (issuer <> ''),
    subject TEXT NOT NULL CHECK (subject <> ''),
    user_id UUID NOT NULL REFERENCES public.users(id) ON DELETE CASCADE,
    PRIMARY KEY (issuer, subject),
    UNIQUE (user_id, issuer)
);

ALTER TABLE public.oauth_identities ENABLE ROW LEVEL SECURITY;
REVOKE ALL ON TABLE public.oauth_identities FROM PUBLIC, anon, authenticated;

-- +goose Down
-- Preserve linked accounts. Version 15 owns the table on databases that already had it.
SELECT 1;
