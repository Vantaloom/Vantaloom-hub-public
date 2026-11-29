package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

var jwtSecret []byte

// TokenStateProvider 提供账号与全局令牌代际查询与校验（删号、禁用、单账号吊销、全站吊销）。
// 挂载后由 GenerateToken* 自动写入当前代际，并由 ValidateToken 在验签后统一执行吊销/封禁检查，
// 确保 HTTP、管理员、WebSocket 信令、中继与云空间使用完全一致的准入判据。
type TokenStateProvider interface {
	CurrentTokenVersions(userID string) (userVer int64, globalVer int64, err error)
	ValidateClaimsState(claims *Claims) (allowed bool, reason string, err error)
}

var tokenStateProvider atomic.Pointer[TokenStateProvider]

// SetTokenStateProvider 安装令牌状态提供方（生产接 *store.Store）。传 nil 恢复纯签名校验（单测用）。
func SetTokenStateProvider(p TokenStateProvider) {
	if p == nil {
		tokenStateProvider.Store(nil)
		return
	}
	tokenStateProvider.Store(&p)
}

var ErrAccountRevoked = errors.New("account disabled or session revoked")

func InitJWTSecret(secret string) {
	if secret == "" {
		// Generate random secret if not provided
		b := make([]byte, 32)
		rand.Read(b)
		jwtSecret = b
	} else {
		jwtSecret = []byte(secret)
	}
}

type Claims struct {
	UserID string `json:"uid"`
	// MachineID 非空 = 这是一张**绑定到某台机器**的令牌（机器隔离，2026-10）：
	// 用一次性接入码接入的机器只拿到这种令牌，Hub 据此认出「是哪台机器在说话」
	// 并按那台机器的隔离状态执法。普通登录 / 普通设备配对签的令牌不带它，
	// 行为与从前完全一致。
	MachineID string `json:"mid,omitempty"`
	// Enrolled 表示这张机器令牌出自一次性接入码。机器行被删掉之后它立刻失效
	// （删机器 = 撤销接入）；普通令牌没有这个语义。
	Enrolled bool `json:"enr,omitempty"`
	// TokenVer / GlobalVer 为单账号与全站令牌代际（禁用账号、重置密码或应急全站吊销时递增，
	// 无需轮换 HUB_JWT_SECRET，避免破坏 AES-GCM 封装的 2FA 密钥）。
	TokenVer  int64 `json:"tv,omitempty"`
	GlobalVer int64 `json:"gv,omitempty"`
	jwt.RegisteredClaims
}

const defaultTokenTTL = 7 * 24 * time.Hour

func GenerateToken(userID string) (string, error) {
	return GenerateTokenWithTTL(userID, defaultTokenTTL)
}

// GenerateTokenWithTTL mints a JWT with a caller-chosen expiry. Interactive
// sessions keep the 7-day default (GenerateToken); rotating the Hub JWT secret
// invalidates every token regardless of TTL.
func GenerateTokenWithTTL(userID string, ttl time.Duration) (string, error) {
	return signClaims(&Claims{UserID: userID}, ttl)
}

// GenerateMachineToken 签一张绑定到 machineID 的令牌（接入码接入的机器用它）。
func GenerateMachineToken(userID, machineID string) (string, error) {
	return signClaims(&Claims{UserID: userID, MachineID: machineID, Enrolled: true}, defaultTokenTTL)
}

// RenewToken 用旧令牌的身份签一张新的：机器绑定与接入标记原样带过去——
// 续期绝不能把一张机器令牌换成账号级的通行证。
func RenewToken(old *Claims) (string, error) {
	return signClaims(&Claims{UserID: old.UserID, MachineID: old.MachineID, Enrolled: old.Enrolled}, defaultTokenTTL)
}

func signClaims(claims *Claims, ttl time.Duration) (string, error) {
	if p := tokenStateProvider.Load(); p != nil && claims.UserID != "" {
		if uv, gv, err := (*p).CurrentTokenVersions(claims.UserID); err == nil {
			claims.TokenVer = uv
			claims.GlobalVer = gv
		}
	}
	claims.RegisteredClaims = jwt.RegisteredClaims{
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(ttl)),
		IssuedAt:  jwt.NewNumericDate(time.Now()),
		Issuer:    "vantaloom-hub",
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(jwtSecret)
}

func ValidateToken(tokenString string) (*Claims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &Claims{}, func(token *jwt.Token) (any, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return jwtSecret, nil
	})
	if err != nil {
		return nil, err
	}

	claims, ok := token.Claims.(*Claims)
	if !ok || !token.Valid {
		return nil, fmt.Errorf("invalid token")
	}

	if p := tokenStateProvider.Load(); p != nil && claims.UserID != "" {
		allowed, reason, stateErr := (*p).ValidateClaimsState(claims)
		if stateErr == nil && !allowed {
			if reason != "" {
				return nil, fmt.Errorf("%w: %s", ErrAccountRevoked, reason)
			}
			return nil, ErrAccountRevoked
		}
	} else if accountGone(claims.UserID) {
		return nil, ErrAccountRevoked
	}

	return claims, nil
}

func HashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(hash), nil
}

func CheckPassword(password, hash string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

func HashAPIKey(key string) string {
	h := sha256.Sum256([]byte(key))
	return hex.EncodeToString(h[:])
}

// ServiceTokenValid reports whether the supplied bearer value equals the Hub's
// JWT secret itself. This lets operator tooling that already holds the secret
// (e.g. a diagnostics puller) authenticate without a user login. The compare is
// constant-time. An empty secret or empty token is always rejected.
func ServiceTokenValid(token string) bool {
	if len(jwtSecret) == 0 || token == "" {
		return false
	}
	return hmac.Equal([]byte(token), jwtSecret)
}

func GenerateAPIKey() (string, string) {
	b := make([]byte, 24)
	rand.Read(b)
	key := "vtl_sk_" + hex.EncodeToString(b)
	prefix := key[:14] // vtl_sk_XXXXXXX
	return key, prefix
}
