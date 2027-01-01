package auth

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/platform/dbgen"
	"infocraft.local/api/internal/platform/httpapi"
)

const GoogleRecoveryPath = googleLinkPath + "/google-recovery"

var (
	errGoogleRecoveryInvalid = errors.New("invalid or expired Google recovery code")
	errGoogleRecoveryLimited = errors.New("Google recovery send cooldown")
	errGoogleRecoveryMail    = errors.New("Google recovery email unavailable")
)

type RecoveryMailSender func(ctx context.Context, recipient, code string) error

func (h *Handler) SetRecoveryMailSender(sender RecoveryMailSender) {
	h.recoveryMail = sender
}

func recoveryHash(proof *googleLinkProof, code string) string {
	return HashToken(proof.Nonce + ":" + code)
}

func (s *Service) sendGoogleRecovery(ctx context.Context, proof *googleLinkProof, send RecoveryMailSender) error {
	if s.pool == nil {
		return ErrDatabaseUnavailable
	}
	user, err := s.queries.GetUserByEmail(ctx, proof.Email)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && user.Status != userActive) {
		return errGoogleRecoveryInvalid
	}
	if err != nil {
		return err
	}
	code, _, err := GenerateToken()
	if err != nil {
		return err
	}
	digest := recoveryHash(proof, code)
	count, err := s.queries.SaveGoogleRecoveryChallenge(ctx, dbgen.SaveGoogleRecoveryChallengeParams{
		UserID: user.ID, TokenHash: digest, ExpiresAt: pgtype.Timestamptz{Time: time.Unix(proof.Expires, 0), Valid: true},
	})
	if err != nil {
		return err
	}
	if count == 0 {
		return errGoogleRecoveryLimited
	}
	if err := send(ctx, user.Email, code); err != nil {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer cancel()
		_ = s.queries.RevokeGoogleRecoveryChallenge(cleanup, digest)
		return errGoogleRecoveryMail
	}
	return nil
}

func (s *Service) redeemGoogleRecovery(ctx context.Context, proof *googleLinkProof, code string) (*UserResponse, string, time.Time, error) {
	if s.pool == nil {
		return nil, "", time.Time{}, ErrDatabaseUnavailable
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, "", time.Time{}, err
	}
	defer tx.Rollback(ctx)
	q := s.queries.WithTx(tx)
	userID, err := q.ConsumeGoogleRecoveryChallenge(ctx, dbgen.ConsumeGoogleRecoveryChallengeParams{
		TokenHash: recoveryHash(proof, code), Email: proof.Email,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, "", time.Time{}, errGoogleRecoveryInvalid
	}
	if err != nil {
		return nil, "", time.Time{}, err
	}
	user, err := q.LockUserForAuthentication(ctx, userID)
	if err != nil {
		return nil, "", time.Time{}, err
	}
	if user.Status != userActive || user.Email != proof.Email {
		return nil, "", time.Time{}, errGoogleRecoveryInvalid
	}
	err = q.CreateOAuthIdentity(ctx, dbgen.CreateOAuthIdentityParams{
		Issuer: googleIssuer, Subject: proof.Subject, UserID: userID,
	})
	if uniqueViolation(err) {
		return nil, "", time.Time{}, ErrGoogleIdentityConflict
	}
	if err != nil {
		return nil, "", time.Time{}, err
	}
	if err := q.SetUserPasswordHash(ctx, dbgen.SetUserPasswordHashParams{ID: userID, PasswordHash: googleOnlyPasswordHash}); err != nil {
		return nil, "", time.Time{}, err
	}
	if err := q.DeleteSessionsByUserID(ctx, userID); err != nil {
		return nil, "", time.Time{}, err
	}
	return commitLoginSession(ctx, tx, q, user)
}

func (h *Handler) GoogleRecoveryHandler(w http.ResponseWriter, r *http.Request) {
	proof, err := h.readGoogleLinkProof(r)
	if err != nil || proof.Nonce == "" {
		httpapi.Error(w, http.StatusConflict, "google_link_expired", "Start again with Google to link this account.")
		return
	}

	var req struct {
		Action string `json:"action"`
		Code   string `json:"code"`
	}
	if !httpapi.Decode(w, r, &req) {
		return
	}
	switch req.Action {
	case "send":
		if h.recoveryMail == nil {
			err = errGoogleRecoveryMail
			break
		}
		err = h.service.sendGoogleRecovery(r.Context(), proof, h.recoveryMail)
		if err == nil {
			httpapi.JSON(w, http.StatusOK, map[string]string{responseMessage: "Recovery code sent."})
			return
		}
	case "verify":
		code := strings.TrimSpace(req.Code)
		if len(code) != 64 {
			err = errGoogleRecoveryInvalid
			break
		}
		var user *UserResponse
		var token string
		var expiresAt time.Time
		user, token, expiresAt, err = h.service.redeemGoogleRecovery(r.Context(), proof, code)
		if err == nil {
			h.clearGoogleLinkProof(w, r)
			SetSessionCookieWithSecure(w, r, token, expiresAt, h.isSecure(r))
			httpapi.JSON(w, http.StatusOK, map[string]any{responseMessage: loginSuccess, responseUser: user})
			return
		}
	default:
		httpapi.Error(w, http.StatusBadRequest, "invalid_input", "Select a Google recovery action.")
		return
	}

	switch {
	case errors.Is(err, errGoogleRecoveryInvalid):
		httpapi.Error(w, http.StatusBadRequest, "google_recovery_invalid", "Invalid or expired Google recovery code.")
	case errors.Is(err, errGoogleRecoveryLimited):
		w.Header().Set("Retry-After", "60")
		httpapi.Error(w, http.StatusTooManyRequests, "google_recovery_limited", "Wait before requesting another recovery code.")
	case errors.Is(err, ErrGoogleIdentityConflict):
		httpapi.Error(w, http.StatusConflict, "google_link_conflict", "The verified Google account cannot be linked to this account.")
	case errors.Is(err, errGoogleRecoveryMail):
		httpapi.Error(w, http.StatusServiceUnavailable, "google_recovery_unavailable", "Recovery email is temporarily unavailable.")
	default:
		httpapi.ServiceError(w, r, err)
	}
}
