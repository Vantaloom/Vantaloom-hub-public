package auth

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// totp.go —— 双因素认证（2026-11）：RFC 6238 TOTP，任何标准验证器都能用（Microsoft
// Authenticator、Google Authenticator、1Password、Bitwarden、Authy……）。
//
// 参数取所有验证器都支持的那一组：HMAC-SHA1、6 位、30 秒一步，校验时容许前后各一步的时钟
// 偏差。同一个时间步的码只认一次（调用方存「最后用过的步」，防重放）。
//
// 密钥落库前用 AES-GCM 加密，密钥由 HUB_JWT_SECRET 派生（部署从不轮换它；轮换了所有
// 已开启双因素的账号要靠管理员关闭后重开——和「轮换 JWT 密钥让所有令牌失效」同一个代价）。
// 恢复码只存 sha256。

const (
	totpDigits = 6
	totpPeriod = 30
	totpSkew   = 1
	// TOTPIssuer 是验证器里显示的服务名。
	TOTPIssuer = "Vantaloom"
)

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

// GenerateTOTPSecret 生成一把 160 位的 base32 密钥。
func GenerateTOTPSecret() (string, error) {
	buf := make([]byte, 20)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return b32.EncodeToString(buf), nil
}

func decodeSecret(secret string) ([]byte, error) {
	cleaned := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(secret), " ", ""))
	cleaned = strings.TrimRight(cleaned, "=")
	return b32.DecodeString(cleaned)
}

// TOTPCodeAt 算某个时间步的验证码。
func TOTPCodeAt(secret string, step int64) (string, error) {
	key, err := decodeSecret(secret)
	if err != nil {
		return "", err
	}
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(step))
	mac := hmac.New(sha1.New, key)
	mac.Write(msg[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	value := binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7fffffff
	return fmt.Sprintf("%06d", value%1000000), nil
}

// TOTPStep 是某个时刻所在的时间步。
func TOTPStep(now time.Time) int64 { return now.Unix() / totpPeriod }

// NormalizeCode 去掉空格与连字符（用户常按「123 456」的样子输入）。
func NormalizeCode(code string) string {
	return strings.NewReplacer(" ", "", "-", "", "\t", "").Replace(strings.TrimSpace(code))
}

// VerifyTOTP 校验一个验证码。lastStep 是这个账号上一次成功用过的步：同一步或更早的码一律
// 拒绝（防重放）。成功时返回这次用掉的步，调用方存回去。
func VerifyTOTP(secret, code string, now time.Time, lastStep int64) (int64, bool) {
	code = NormalizeCode(code)
	if len(code) != totpDigits {
		return 0, false
	}
	current := TOTPStep(now)
	for delta := -totpSkew; delta <= totpSkew; delta++ {
		step := current + int64(delta)
		if step <= lastStep {
			continue
		}
		expected, err := TOTPCodeAt(secret, step)
		if err != nil {
			return 0, false
		}
		if subtle.ConstantTimeCompare([]byte(expected), []byte(code)) == 1 {
			return step, true
		}
	}
	return 0, false
}

// TOTPURI 是给验证器扫的 otpauth:// 地址。
func TOTPURI(secret, account string) string {
	label := url.PathEscape(TOTPIssuer + ":" + account)
	query := url.Values{}
	query.Set("secret", secret)
	query.Set("issuer", TOTPIssuer)
	query.Set("algorithm", "SHA1")
	query.Set("digits", "6")
	query.Set("period", "30")
	return "otpauth://totp/" + label + "?" + query.Encode()
}

// ── 恢复码 ──

// GenerateRecoveryCodes 生成 n 个一次性恢复码（xxxx-xxxx，去掉易混字符）。
func GenerateRecoveryCodes(n int) ([]string, error) {
	const alphabet = "abcdefghjkmnpqrstuvwxyz23456789"
	codes := make([]string, 0, n)
	buf := make([]byte, 8)
	for len(codes) < n {
		if _, err := rand.Read(buf); err != nil {
			return nil, err
		}
		var b strings.Builder
		for i, c := range buf {
			if i == 4 {
				b.WriteByte('-')
			}
			b.WriteByte(alphabet[int(c)%len(alphabet)])
		}
		codes = append(codes, b.String())
	}
	return codes, nil
}

// HashRecoveryCode 是恢复码落库的形状。
func HashRecoveryCode(code string) string {
	normalized := strings.ToLower(NormalizeCode(code))
	sum := sha256.Sum256([]byte("vantaloom-recovery:" + normalized))
	return hex.EncodeToString(sum[:])
}

// LooksLikeRecoveryCode：恢复码是 8 个字母数字（带不带连字符都行），验证码是 6 位数字。
func LooksLikeRecoveryCode(code string) bool {
	normalized := NormalizeCode(code)
	if len(normalized) != 8 {
		return false
	}
	for _, c := range normalized {
		if c >= '0' && c <= '9' {
			continue
		}
		return true
	}
	return false
}

// ── 密钥加密 ──

func totpKey() []byte {
	sum := sha256.Sum256(append([]byte("vantaloom-totp-v1:"), jwtSecret...))
	return sum[:]
}

// SealTOTPSecret 加密一把 TOTP 密钥（base64(nonce|ciphertext)）。
func SealTOTPSecret(secret string) (string, error) {
	block, err := aes.NewCipher(totpKey())
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nonce, nonce, []byte(secret), []byte("totp"))
	return base64.StdEncoding.EncodeToString(sealed), nil
}

// ErrTOTPSecretUnreadable：密钥解不开（JWT 密钥变过）。
var ErrTOTPSecretUnreadable = errors.New("totp secret unreadable")

// OpenTOTPSecret 解密 SealTOTPSecret 的结果。
func OpenTOTPSecret(sealed string) (string, error) {
	data, err := base64.StdEncoding.DecodeString(sealed)
	if err != nil {
		return "", ErrTOTPSecretUnreadable
	}
	block, err := aes.NewCipher(totpKey())
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(data) < gcm.NonceSize() {
		return "", ErrTOTPSecretUnreadable
	}
	plain, err := gcm.Open(nil, data[:gcm.NonceSize()], data[gcm.NonceSize():], []byte("totp"))
	if err != nil {
		return "", ErrTOTPSecretUnreadable
	}
	return string(plain), nil
}

func appSealKey(purpose string) []byte {
	h := sha256.New()
	h.Write([]byte("vantaloom-app-seal-v1:"))
	h.Write([]byte(purpose))
	h.Write([]byte{':'})
	h.Write(jwtSecret)
	return h.Sum(nil)
}

// SealAppValue 用按用途域隔离的 AES-GCM 密钥密封敏感运行配置（如内置 SMTP 授权码）。
func SealAppValue(purpose, plain string) (string, error) {
	block, err := aes.NewCipher(appSealKey(purpose))
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nonce, nonce, []byte(plain), []byte(purpose))
	return base64.StdEncoding.EncodeToString(sealed), nil
}

// OpenAppValue 解密 SealAppValue 密封的数据。
func OpenAppValue(purpose, sealed string) (string, error) {
	data, err := base64.StdEncoding.DecodeString(sealed)
	if err != nil {
		return "", ErrTOTPSecretUnreadable
	}
	block, err := aes.NewCipher(appSealKey(purpose))
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(data) < gcm.NonceSize() {
		return "", ErrTOTPSecretUnreadable
	}
	plain, err := gcm.Open(nil, data[:gcm.NonceSize()], data[gcm.NonceSize():], []byte(purpose))
	if err != nil {
		return "", ErrTOTPSecretUnreadable
	}
	return string(plain), nil
}
