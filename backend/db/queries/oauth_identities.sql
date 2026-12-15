-- name: GetOAuthUserID :one
SELECT user_id FROM public.oauth_identities
WHERE issuer = $1 AND subject = $2;

-- name: CreateOAuthIdentity :exec
INSERT INTO public.oauth_identities (issuer, subject, user_id)
VALUES ($1, $2, $3);

-- name: CreateOAuthIdentityIfUnlinked :execrows
INSERT INTO public.oauth_identities (issuer, subject, user_id)
VALUES ($1, $2, $3)
ON CONFLICT DO NOTHING;
