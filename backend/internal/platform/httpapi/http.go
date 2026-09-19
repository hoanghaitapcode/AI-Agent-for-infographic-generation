package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/platform/identity"
)

const MaxBodyBytes = 1 << 20

func JSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if status != http.StatusNoContent {
		_ = json.NewEncoder(w).Encode(value)
	}
}

func Error(w http.ResponseWriter, status int, code, message string) {
	JSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}

func ServiceError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, pgx.ErrNoRows) {
		Error(w, 404, "not_found", "Resource not found.")
		return
	}
	slog.ErrorContext(r.Context(), "request failed", "error", err)
	Error(w, 500, "internal_error", "Unable to complete the request.")
}

func RequireUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := identity.UserID(r.Context()); !ok {
			Error(w, 401, "unauthenticated", "Authentication required.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// Decode accepts exactly one JSON value and rejects unknown request fields.
func Decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, MaxBodyBytes)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	err := decoder.Decode(dst)
	if err == nil {
		var extra any
		if next := decoder.Decode(&extra); next != io.EOF {
			if next == nil {
				next = errors.New("multiple JSON values")
			}
			err = next
		}
	}
	if err == nil {
		return true
	}
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		Error(w, 413, "payload_too_large", "Request exceeds 1 MiB.")
	} else {
		Error(w, 400, "invalid_json", "Expected a single JSON object with known fields.")
	}
	return false
}

func UUID(w http.ResponseWriter, value string) (pgtype.UUID, bool) {
	var id pgtype.UUID
	if len(value) != 36 || id.Scan(value) != nil || id.Bytes == [16]byte{} {
		Error(w, 400, "invalid_request", "Invalid resource ID.")
		return id, false
	}
	return id, true
}

func Pagination(w http.ResponseWriter, r *http.Request) (int32, int32, bool) {
	limit, offset := int64(20), int64(0)
	var err error
	if raw := r.URL.Query().Get("limit"); raw != "" {
		limit, err = strconv.ParseInt(raw, 10, 32)
	}
	if err == nil {
		if raw := r.URL.Query().Get("offset"); raw != "" {
			offset, err = strconv.ParseInt(raw, 10, 32)
		}
	}
	if err != nil || limit < 1 || limit > 100 || offset < 0 {
		Error(w, 400, "invalid_request", "limit must be 1–100 and offset must be non-negative.")
		return 0, 0, false
	}
	return int32(limit), int32(offset), true
}
