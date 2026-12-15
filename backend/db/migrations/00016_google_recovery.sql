-- +goose Up
CREATE TABLE public.google_recovery_challenges (
    user_id UUID PRIMARY KEY REFERENCES public.users(id) ON DELETE CASCADE,
    token_hash TEXT NOT NULL UNIQUE,
    sent_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ NOT NULL
);

ALTER TABLE public.google_recovery_challenges ENABLE ROW LEVEL SECURITY;
REVOKE ALL ON TABLE public.google_recovery_challenges FROM PUBLIC, anon, authenticated;

-- +goose Down
DROP TABLE public.google_recovery_challenges;
