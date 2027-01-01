package images

import "strings"

const maxIdempotencyKeyBytes = 200

// An omitted key lets the service allocate a UUID. For supplied keys the
// byte limit includes surrounding whitespace, but replay uses the trimmed key.
func normalizeIdempotencyKey(raw string) (key string, valid bool) {
	if len(raw) > maxIdempotencyKeyBytes {
		return "", false
	}
	key = strings.TrimSpace(raw)
	return key, raw == "" || key != ""
}
