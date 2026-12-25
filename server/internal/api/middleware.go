package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"clouddrive/server/internal/db"
	"clouddrive/shared/contract"
)

type ctxKey string

const deviceCtxKey ctxKey = "auth_device"

func deviceFromContext(ctx context.Context) (db.Device, bool) {
	d, ok := ctx.Value(deviceCtxKey).(db.Device)
	return d, ok
}

func hashAPIKey(rawKey string) string {
	sum := sha256.Sum256([]byte(rawKey))
	return hex.EncodeToString(sum[:])
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, message string, retryable bool) {
	writeJSON(w, status, contract.ErrorResponse{
		Error: contract.APIError{
			Code:      code,
			Message:   message,
			Retryable: retryable,
		},
	})
}

func (s *Server) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		authHeader := r.Header.Get("Authorization")
		if !strings.HasPrefix(authHeader, "Bearer ") {
			writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "missing bearer token", false)
			return
		}
		rawKey := strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
		if rawKey == "" {
			writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "empty bearer token", false)
			return
		}

		dev, err := s.db.GetActiveDeviceByKeyHash(r.Context(), hashAPIKey(rawKey))
		if err != nil {
			writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "invalid or revoked device token", false)
			return
		}

		if headerCID := strings.TrimSpace(r.Header.Get("X-Client-ID")); headerCID != "" && headerCID != dev.ClientID {
			writeError(w, http.StatusForbidden, "FORBIDDEN", "X-Client-ID does not match token", false)
			return
		}

		_ = s.db.TouchDeviceLastSeen(r.Context(), dev.ClientID)
		ctx := context.WithValue(r.Context(), deviceCtxKey, dev)
		next(w, r.WithContext(ctx))
	}
}

type ipRateLimiter struct {
	mu      sync.Mutex
	limit   int
	window  time.Duration
	entries map[string][]time.Time
}

func newIPRateLimiter(limitPerMinute int) *ipRateLimiter {
	if limitPerMinute <= 0 {
		limitPerMinute = 10
	}
	return &ipRateLimiter{
		limit:   limitPerMinute,
		window:  time.Minute,
		entries: make(map[string][]time.Time),
	}
}

func (rl *ipRateLimiter) allow(ip string) bool {
	now := time.Now()
	cutoff := now.Add(-rl.window)

	rl.mu.Lock()
	defer rl.mu.Unlock()

	if len(rl.entries) > 1024 {
		for k, times := range rl.entries {
			if len(times) == 0 || times[len(times)-1].Before(cutoff) {
				delete(rl.entries, k)
			}
		}
	}

	hist := rl.entries[ip]
	kept := hist[:0]
	for _, t := range hist {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	if len(kept) >= rl.limit {
		rl.entries[ip] = kept
		return false
	}
	rl.entries[ip] = append(kept, now)
	return true
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
