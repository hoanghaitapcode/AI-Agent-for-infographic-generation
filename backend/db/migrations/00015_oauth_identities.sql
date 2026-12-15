-- +goose Up
CREATE TABLE public.oauth_identities (
    issuer TEXT NOT NULL CHECK (issuer <> ''),
    subject TEXT NOT NULL CHECK (subject <> ''),
    user_id UUID NOT NULL REFERENCES public.users(id) ON DELETE CASCADE,
    PRIMARY KEY (issuer, subject),
    UNIQUE (user_id, issuer)
);

ALTER TABLE public.oauth_identities ENABLE ROW LEVEL SECURITY;
REVOKE ALL ON TABLE public.oauth_identities FROM PUBLIC, anon, authenticated;

-- +goose Down
DROP TABLE public.oauth_identities;
