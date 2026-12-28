package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"clouddrive/server/internal/cache"
	"clouddrive/server/internal/db"
	"clouddrive/shared/contract"
)

type ctxKey string

const (
	deviceCtxKey ctxKey = "auth_device"
	userCtxKey   ctxKey = "auth_user"
)

func deviceFromContext(ctx context.Context) (db.Device, bool) {
	d, ok := ctx.Value(deviceCtxKey).(db.Device)
	return d, ok
}

func userFromContext(ctx context.Context) (db.User, bool) {
	u, ok := ctx.Value(userCtxKey).(db.User)
	return u, ok
}

func isReservedUsersDir(relPath string) bool {
	norm := strings.ToLower(strings.TrimLeft(strings.ReplaceAll(relPath, `\`, `/`), "/"))
	return norm == "users" || strings.HasPrefix(norm, "users/")
}

// inScope enforces strict isolation: regular users stay inside their root_prefix,
// while superadmin (root_prefix == "") cannot see or touch users/ via the app.
func inScope(u db.User, serverRelPath string) bool {
	if u.RootPrefix == "" {
		return !isReservedUsersDir(serverRelPath)
	}
	return strings.HasPrefix(serverRelPath, u.RootPrefix+"/")
}

func scopePath(u db.User, clientRelPath string) (string, bool) {
	if u.RootPrefix == "" {
		if isReservedUsersDir(clientRelPath) {
			return "", false
		}
		return clientRelPath, true
	}
	return u.RootPrefix + "/" + strings.TrimLeft(clientRelPath, "/"), true
}

func stripScope(u db.User, serverRelPath string) string {
	if u.RootPrefix == "" {
		return serverRelPath
	}
	return strings.TrimPrefix(serverRelPath, u.RootPrefix+"/")
}

func (s *Server) checkUserQuota(ctx context.Context, u db.User, deltaBytes int64) error {
	if u.QuotaBytes <= 0 || deltaBytes <= 0 {
		return nil
	}
	_, used, err := s.db.GetPrefixUsageBytes(ctx, u.RootPrefix)
	if err != nil {
		return err
	}
	if used+deltaBytes > u.QuotaBytes {
		return errQuotaExceeded
	}
	return nil
}

func (s *Server) requireSuperAdmin(next http.HandlerFunc) http.HandlerFunc {
	return s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		u, ok := userFromContext(r.Context())
		if !ok || u.Role != "superadmin" {
			writeError(w, http.StatusForbidden, "FORBIDDEN", "akses super admin diperlukan", false)
			return
		}
		next(w, r)
	})
}

func hashAPIKey(rawKey string) string {
	sum := sha256.Sum256([]byte(rawKey))
	return hex.EncodeToString(sum[:])
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Frame-Options", "DENY")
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

		u, err := s.db.GetUserByID(r.Context(), dev.UserID)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "user no longer exists", false)
			return
		}
		if u.IsSuspended {
			writeError(w, http.StatusForbidden, "ACCOUNT_SUSPENDED", "akun Anda sedang dinonaktifkan oleh admin", false)
			return
		}

		_ = s.db.TouchDeviceLastSeen(r.Context(), dev.ClientID)
		ctx := context.WithValue(r.Context(), deviceCtxKey, dev)
		ctx = context.WithValue(ctx, userCtxKey, u)
		next(w, r.WithContext(ctx))
	}
}

type rateEntry struct {
	hits         []time.Time
	blockedUntil time.Time
	strikes      int
}

// ipRateLimiter tracks sliding-window events with progressive lockout (1m -> 5m -> 15m)
// and automatic stale-key eviction to prevent unbounded memory growth.
type ipRateLimiter struct {
	mu          sync.Mutex
	limit       int
	window      time.Duration
	progressive bool
	entries     map[string]*rateEntry
	redis       *cache.Client
	namespace   string
}

func (rl *ipRateLimiter) attachRedis(c *cache.Client, namespace string) {
	rl.mu.Lock()
	rl.redis = c
	rl.namespace = namespace
	rl.mu.Unlock()
}

func (rl *ipRateLimiter) redisKeys(key string) (lockKey, failKey, strikeKey string) {
	base := "cd:rl:" + rl.namespace + ":" + key
	return base + ":lock", base + ":fail", base + ":strikes"
}

func newIPRateLimiter(limitPerMinute int) *ipRateLimiter {
	return newProgressiveLimiter(limitPerMinute, time.Minute, true)
}

func newProgressiveLimiter(limit int, window time.Duration, progressive bool) *ipRateLimiter {
	if limit <= 0 {
		limit = 5
	}
	return &ipRateLimiter{
		limit:       limit,
		window:      window,
		progressive: progressive,
		entries:     make(map[string]*rateEntry),
	}
}

func (rl *ipRateLimiter) evictLocked(now time.Time) {
	if len(rl.entries) <= 1024 {
		return
	}
	cutoff := now.Add(-rl.window)
	for k, e := range rl.entries {
		if now.After(e.blockedUntil) && (len(e.hits) == 0 || e.hits[len(e.hits)-1].Before(cutoff)) {
			delete(rl.entries, k)
		}
	}
}

func (rl *ipRateLimiter) pruneHitsLocked(e *rateEntry, cutoff time.Time) {
	kept := e.hits[:0]
	for _, t := range e.hits {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	e.hits = kept
}

// check returns (allowed, retryAfterSeconds) without recording a failure.
func (rl *ipRateLimiter) check(key string) (bool, int) {
	if rl.redis != nil && rl.redis.IsAvailable() {
		lockKey, failKey, _ := rl.redisKeys(key)
		if ttl, ok := rl.redis.TTL(lockKey); ok && ttl > 0 {
			return false, ttl
		}
		if raw, ok := rl.redis.Get(failKey); ok {
			if n, err := strconv.Atoi(raw); err == nil && n >= rl.limit {
				return false, int(rl.window.Seconds())
			}
		}
	}

	now := time.Now()
	rl.mu.Lock()
	defer rl.mu.Unlock()
	e, ok := rl.entries[key]
	if !ok {
		return true, 0
	}
	if now.Before(e.blockedUntil) {
		sec := int(time.Until(e.blockedUntil).Seconds())
		if sec < 1 {
			sec = 1
		}
		return false, sec
	}
	rl.pruneHitsLocked(e, now.Add(-rl.window))
	if len(e.hits) >= rl.limit {
		return false, int(rl.window.Seconds())
	}
	return true, 0
}

// recordFailure records a failed auth attempt and triggers progressive lockout once limit is reached.
func (rl *ipRateLimiter) recordFailure(key string) {
	if rl.redis != nil && rl.redis.IsAvailable() {
		lockKey, failKey, strikeKey := rl.redisKeys(key)
		if count, err := rl.redis.IncrWithTTL(failKey, rl.window); err == nil {
			if count >= int64(rl.limit) && rl.progressive {
				strikes, _ := rl.redis.IncrWithTTL(strikeKey, 24*time.Hour)
				var lockDur time.Duration
				switch strikes {
				case 1:
					lockDur = time.Minute
				case 2:
					lockDur = 5 * time.Minute
				default:
					lockDur = 15 * time.Minute
				}
				_ = rl.redis.SetEX(lockKey, "1", lockDur)
				_ = rl.redis.Del(failKey)
			}
			return
		}
	}

	now := time.Now()
	rl.mu.Lock()
	defer rl.mu.Unlock()
	rl.evictLocked(now)

	e, ok := rl.entries[key]
	if !ok {
		e = &rateEntry{}
		rl.entries[key] = e
	}
	rl.pruneHitsLocked(e, now.Add(-rl.window))
	e.hits = append(e.hits, now)
	if len(e.hits) >= rl.limit && rl.progressive {
		e.strikes++
		var lockDur time.Duration
		switch e.strikes {
		case 1:
			lockDur = time.Minute
		case 2:
			lockDur = 5 * time.Minute
		default:
			lockDur = 15 * time.Minute
		}
		e.blockedUntil = now.Add(lockDur)
		e.hits = nil
	}
}

func (rl *ipRateLimiter) reset(key string) {
	if rl.redis != nil && rl.redis.IsAvailable() {
		lockKey, failKey, strikeKey := rl.redisKeys(key)
		_ = rl.redis.Del(lockKey, failKey, strikeKey)
	}
	rl.mu.Lock()
	delete(rl.entries, key)
	rl.mu.Unlock()
}

// allow combines check + hit recording (used for general request throttling).
func (rl *ipRateLimiter) allow(key string) bool {
	now := time.Now()
	rl.mu.Lock()
	defer rl.mu.Unlock()
	rl.evictLocked(now)

	e, ok := rl.entries[key]
	if !ok {
		e = &rateEntry{}
		rl.entries[key] = e
	}
	if now.Before(e.blockedUntil) {
		return false
	}
	rl.pruneHitsLocked(e, now.Add(-rl.window))
	if len(e.hits) >= rl.limit {
		return false
	}
	e.hits = append(e.hits, now)
	return true
}

// RealClientIP extracts the visitor IP, trusting X-Forwarded-For / X-Real-IP
// only when the immediate peer is loopback (local reverse proxy like Apache/Caddy).
func RealClientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
			first, _, _ := strings.Cut(xff, ",")
			if first = strings.TrimSpace(first); first != "" {
				return first
			}
		}
		if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
			return xri
		}
	}
	return host
}

func clientIP(r *http.Request) string {
	return RealClientIP(r)
}

func writeRateLimited(w http.ResponseWriter, retryAfterSec int, msg string) {
	if retryAfterSec < 1 {
		retryAfterSec = 60
	}
	w.Header().Set("Retry-After", strconv.Itoa(retryAfterSec))
	writeError(w, http.StatusTooManyRequests, "RATE_LIMITED", msg, true)
}
