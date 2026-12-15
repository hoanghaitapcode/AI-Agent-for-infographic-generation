-- name: SaveGoogleRecoveryChallenge :execrows
INSERT INTO public.google_recovery_challenges (user_id, token_hash, expires_at)
VALUES ($1, $2, $3)
ON CONFLICT (user_id) DO UPDATE
    SET token_hash = EXCLUDED.token_hash, expires_at = EXCLUDED.expires_at, sent_at = now()
    WHERE google_recovery_challenges.sent_at <= now() - interval '1 minute';

-- name: RevokeGoogleRecoveryChallenge :exec
DELETE FROM public.google_recovery_challenges WHERE token_hash = $1;

-- name: ConsumeGoogleRecoveryChallenge :one
DELETE FROM public.google_recovery_challenges AS challenge
USING public.users AS account
WHERE challenge.token_hash = $1 AND challenge.expires_at > now()
    AND account.id = challenge.user_id AND account.email = $2 AND account.status = 'active'
RETURNING challenge.user_id;
