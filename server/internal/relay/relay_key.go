package relay

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"time"
)

// 中继 / 直连入口的私钥落盘（2026-11-14，主仓 0.23.17）。
//
// 以前每次启动都现生成一把临时密钥：已经连上过的客户端每次从 /api/overlay/config
// 拿新指纹，没问题。但直连入口现在也提供 Hub API（wss_direct.go 的 SetDirectHandler
// "/api/"），给的是**连不上 Cloudflare 的网络**用的——那些机器一次都没从
// /api/overlay/config 拿到过指纹，只能用运行时里内置的那一个。指纹每次重启都变，
// 内置就没有意义。所以密钥落盘：同一个文件 = 同一个 SPKI 指纹，跨重启不变。
//
// 证书本身仍然每次启动重签（同一把密钥）：客户端只钉公钥指纹，不看有效期。
// 这把私钥丢了 / 换了 ⇒ 指纹变 ⇒ 内置指纹的运行时连不上直连入口（经 Cloudflare 能连
// 上的机器不受影响，它们会从 overlay 配置学到新指纹）。

// SetKeyFile 指定中继私钥文件（PEM，PKCS#8）。必须在 Start 之前调用。
// 空串 = 不落盘，每次启动生成临时密钥（单测与没配置的自建部署）。
func (s *Server) SetKeyFile(path string) {
	s.mu.Lock()
	s.keyFile = path
	s.mu.Unlock()
}

// loadOrCreateKey 读 path 里的私钥；文件不存在就生成一把写进去（0600）。
// path 为空时只生成、不落盘。
func loadOrCreateKey(path string) (crypto.Signer, error) {
	if path == "" {
		return ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	}
	data, err := os.ReadFile(path)
	if err == nil {
		block, _ := pem.Decode(data)
		if block == nil {
			return nil, fmt.Errorf("中继私钥文件 %s 不是 PEM", path)
		}
		parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
		if err != nil {
			return nil, fmt.Errorf("解析中继私钥 %s: %w", path, err)
		}
		signer, ok := parsed.(crypto.Signer)
		if !ok {
			return nil, fmt.Errorf("中继私钥 %s 不能用来签名", path)
		}
		return signer, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("读取中继私钥 %s: %w", path, err)
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("生成私钥: %w", err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, fmt.Errorf("编码私钥: %w", err)
	}
	if dir := filepath.Dir(path); dir != "" {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, fmt.Errorf("创建私钥目录: %w", err)
		}
	}
	// 先写临时文件再改名：写到一半崩了不能留下一个解析不了的私钥（下次启动会拒绝起中继）。
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0o600); err != nil {
		return nil, fmt.Errorf("写入中继私钥: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return nil, fmt.Errorf("写入中继私钥: %w", err)
	}
	return key, nil
}

// selfSignedCertFor 用给定私钥签一张自签证书。有效期给足十年：客户端只钉公钥指纹，
// 有效期只是格式要求；但真有哪个客户端看了有效期，也别让一个一年不重启的 Hub 撞上过期。
func selfSignedCertFor(key crypto.Signer) (tls.Certificate, error) {
	tmpl := x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()),
		Subject:      pkix.Name{CommonName: "vantaloom-relay"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(10 * 365 * 24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, key.Public(), key)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("签发证书: %w", err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, nil
}
