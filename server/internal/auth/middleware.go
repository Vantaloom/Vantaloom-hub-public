package auth

import (
	"context"
	"log"
	"net/http"
	"strings"
	"sync/atomic"
)

type contextKey string

const (
	userIDKey contextKey = "userID"
	claimsKey contextKey = "claims"
)

// accountChecker 让「删号 = 吊销令牌」成立：JWT 签名有效但账号已被删掉的请求一律 401。
// 在此之前中间件只验签名，被删账号手里的令牌在 7 天内照样能用、还能经
// /api/auth/renew 无限续期（2026-10-18 清理探测号时发现，Vantaloom-hub#1）。
var accountChecker atomic.Pointer[func(userID string) (bool, error)]

// SetAccountChecker 装上「账号还在不在」的查询（生产接 store.UserExists）。
// 未装时只验签名（测试与旧行为）。
func SetAccountChecker(fn func(userID string) (bool, error)) {
	if fn == nil {
		accountChecker.Store(nil)
		return
	}
	accountChecker.Store(&fn)
}

// accountGone 报告令牌对应的账号是否已不存在。查询出错时**放行**：
// SQLite 偶发 BUSY 时把所有人踢下线，比放过一个被删账号的一次请求代价大得多。
func accountGone(userID string) bool {
	p := accountChecker.Load()
	if p == nil {
		return false
	}
	exists, err := (*p)(userID)
	if err != nil {
		log.Printf("[auth] account check for %s failed (allowing): %v", userID, err)
		return false
	}
	return !exists
}

// RequireAuth is a middleware that validates the JWT token from the
// Authorization header and injects the user ID into the request context.
func RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authHeader := r.Header.Get("Authorization")
		if authHeader == "" {
			http.Error(w, `{"error":"missing authorization header"}`, http.StatusUnauthorized)
			return
		}

		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			http.Error(w, `{"error":"invalid authorization header format"}`, http.StatusUnauthorized)
			return
		}

		claims, err := ValidateToken(parts[1])
		if err != nil {
			http.Error(w, `{"error":"invalid or expired token"}`, http.StatusUnauthorized)
			return
		}
		if accountGone(claims.UserID) {
			http.Error(w, `{"error":"account no longer exists"}`, http.StatusUnauthorized)
			return
		}

		ctx := context.WithValue(r.Context(), userIDKey, claims.UserID)
		ctx = context.WithValue(ctx, claimsKey, claims)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// RequireAdmin is a middleware that validates the JWT token and checks
// that the user has admin privileges via the provided callback.
func RequireAdmin(isAdmin func(userID string) bool, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authHeader := r.Header.Get("Authorization")
		if authHeader == "" {
			http.Error(w, `{"error":"missing authorization header"}`, http.StatusUnauthorized)
			return
		}

		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			http.Error(w, `{"error":"invalid authorization header format"}`, http.StatusUnauthorized)
			return
		}

		claims, err := ValidateToken(parts[1])
		if err != nil {
			http.Error(w, `{"error":"invalid or expired token"}`, http.StatusUnauthorized)
			return
		}

		if accountGone(claims.UserID) {
			http.Error(w, `{"error":"account no longer exists"}`, http.StatusUnauthorized)
			return
		}
		// 机器令牌（接入码接入的机器）永远进不了管理后台，哪怕账号本身是管理员。
		if claims.MachineID != "" {
			http.Error(w, `{"error":"admin access required"}`, http.StatusForbidden)
			return
		}
		if !isAdmin(claims.UserID) {
			http.Error(w, `{"error":"admin access required"}`, http.StatusForbidden)
			return
		}

		ctx := context.WithValue(r.Context(), userIDKey, claims.UserID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// UserIDFromContext extracts the authenticated user ID from the request context.
func UserIDFromContext(ctx context.Context) string {
	v, _ := ctx.Value(userIDKey).(string)
	return v
}

// ClaimsFromContext returns the validated token claims (nil outside RequireAuth).
func ClaimsFromContext(ctx context.Context) *Claims {
	v, _ := ctx.Value(claimsKey).(*Claims)
	return v
}

// TokenMachineID returns the machine a machine-bound token belongs to ("" for
// an ordinary account token).
func TokenMachineID(ctx context.Context) string {
	if c := ClaimsFromContext(ctx); c != nil {
		return c.MachineID
	}
	return ""
}
