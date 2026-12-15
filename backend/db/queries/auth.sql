-- name: CreateUser :one
INSERT INTO public.users (email, password_hash, display_name, status)
VALUES ($1, $2, $3, $4)
RETURNING id, email, password_hash, display_name, status, created_at, updated_at, last_login_at;

-- name: GetUserByEmail :one
SELECT id, email, password_hash, display_name, status, created_at, updated_at, last_login_at
FROM public.users
WHERE email = $1;

-- name: GetUserByID :one
SELECT id, email, password_hash, display_name, status, created_at, updated_at, last_login_at
FROM public.users
WHERE id = $1;

-- name: LockUserForAuthentication :one
SELECT id, email, password_hash, display_name, status, created_at, updated_at, last_login_at
FROM public.users
WHERE id = $1
FOR UPDATE;

-- name: SetUserPasswordHash :exec
UPDATE public.users SET password_hash = $2 WHERE id = $1;

-- name: UpdateUserLastLogin :exec
UPDATE public.users
SET last_login_at = statement_timestamp(), updated_at = statement_timestamp()
WHERE id = $1;

-- name: CreateSession :one
INSERT INTO public.sessions (user_id, token_hash, expires_at)
VALUES ($1, $2, $3)
RETURNING id, user_id, token_hash, expires_at, created_at;

-- name: GetSessionWithUserByTokenHash :one
SELECT 
    s.id AS session_id,
    s.user_id,
    s.token_hash,
    s.expires_at,
    s.created_at AS session_created_at,
    u.id AS user_id_from_user,
    u.email,
    u.display_name,
    u.status AS user_status
FROM public.sessions s
JOIN public.users u ON u.id = s.user_id
WHERE s.token_hash = $1 AND s.expires_at > statement_timestamp();

-- name: DeleteSessionByTokenHash :exec
DELETE FROM public.sessions
WHERE token_hash = $1;

-- name: DeleteSessionsByUserID :exec
DELETE FROM public.sessions
WHERE user_id = $1;

-- name: DeleteExpiredSessions :exec
DELETE FROM public.sessions
WHERE expires_at <= statement_timestamp();
