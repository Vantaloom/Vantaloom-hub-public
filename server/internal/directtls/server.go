// Package directtls provides an optional direct TLS 1.3 HTTP/1.1 listener for Hub API and
// HMAC-signed VMH official LLM/JEV gateway endpoints (`/api/official/v1/`, `/api/`),
// pinning a persistent ECDSA P-256 SPKI SHA-256 fingerprint across restarts without any
// cross-machine relay (`/api/loom-relay`) tunneling.
package directtls

import (
	"bytes"
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"log"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/vantaloom/hub/internal/netstats"
)

type Server struct {
	mu               sync.RWMutex
	keyFile          string
	cert             tls.Certificate
	spki             string
	stats            *netstats.Tracker
	handlers         map[string]http.Handler
	directPublicAddr string
	directBoundAddr  string
	directListenSpec string
	directHTTP       *http.Server
}

func NewServer() *Server {
	return &Server{
		handlers: make(map[string]http.Handler),
	}
}

func (s *Server) SetKeyFile(path string) {
	s.mu.Lock()
	s.keyFile = path
	s.mu.Unlock()
}

func (s *Server) KeyFilePath() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.keyFile
}

func (s *Server) SetStatsTracker(tr *netstats.Tracker) {
	s.mu.Lock()
	s.stats = tr
	s.mu.Unlock()
}

func (s *Server) SetDirectHandler(pattern string, h http.Handler) {
	s.mu.Lock()
	if s.handlers == nil {
		s.handlers = make(map[string]http.Handler)
	}
	s.handlers[pattern] = h
	s.mu.Unlock()
}

func (s *Server) SPKIFingerprint() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.spki
}

func (s *Server) DirectPublicAddr() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.directPublicAddr
}

func (s *Server) DirectBoundAddr() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.directBoundAddr
}

func (s *Server) EnsureCertificate() (tls.Certificate, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.cert.Certificate) > 0 && s.spki != "" {
		return s.cert, nil
	}
	signer, err := loadOrCreateKey(s.keyFile)
	if err != nil {
		return tls.Certificate{}, err
	}
	cert, spkiHex, err := selfSignedCertFor(signer)
	if err != nil {
		return tls.Certificate{}, err
	}
	s.cert = cert
	s.spki = spkiHex
	return cert, nil
}

func (s *Server) StopDirect() {
	s.mu.Lock()
	srv := s.directHTTP
	s.directHTTP = nil
	s.directPublicAddr = ""
	s.directBoundAddr = ""
	s.directListenSpec = ""
	s.mu.Unlock()
	if srv != nil {
		_ = srv.Close()
	}
}

func (s *Server) ReconfigureDirect(ctx context.Context, listenAddr, publicAddr string) (net.Addr, error) {
	cert, err := s.EnsureCertificate()
	if err != nil {
		return nil, err
	}
	s.mu.RLock()
	sameRunning := s.directHTTP != nil && s.directListenSpec == listenAddr && s.directPublicAddr == publicAddr
	boundStr := s.directBoundAddr
	s.mu.RUnlock()
	if sameRunning && boundStr != "" {
		if tcpAddr, rErr := net.ResolveTCPAddr("tcp", boundStr); rErr == nil {
			return tcpAddr, nil
		}
	}
	s.StopDirect()

	ln, err := net.Listen("tcp", listenAddr)
	if err != nil {
		return nil, fmt.Errorf("监听 TCP %s: %w", listenAddr, err)
	}
	boundRawAddr := ln.Addr()
	s.mu.RLock()
	tr := s.stats
	handlers := make(map[string]http.Handler, len(s.handlers))
	for k, v := range s.handlers {
		handlers[k] = v
	}
	s.mu.RUnlock()
	if tr != nil {
		ln = tr.WrapListener(netstats.ChanDirectTLS, ln)
	}

	ln = &admissionListener{Listener: ln, active: make(chan struct{}, 1024)}
	mux := http.NewServeMux()
	for pattern, h := range handlers {
		mux.Handle(pattern, h)
	}
	tlsConf := &tls.Config{
		Certificates: []tls.Certificate{cert},
		NextProtos:   []string{"http/1.1"},
		MinVersion:   tls.VersionTLS13,
	}
	srv := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 6 * time.Second,
		ReadTimeout:       90 * time.Second,
		MaxHeaderBytes:    32 << 10,
		IdleTimeout:       2 * time.Minute,
		ErrorLog:          log.New(quietTLSHandshakeLogger{stats: tr}, "", 0),
	}

	s.mu.Lock()
	s.directPublicAddr = publicAddr
	s.directBoundAddr = boundRawAddr.String()
	s.directListenSpec = listenAddr
	s.directHTTP = srv
	s.mu.Unlock()

	go func() {
		<-ctx.Done()
		_ = srv.Close()
	}()
	go func() {
		serveErr := srv.Serve(tls.NewListener(ln, tlsConf))
		if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			log.Printf("[directtls] 直连 TLS 监听退出: %v", serveErr)
		}
		s.mu.Lock()
		if s.directHTTP == srv {
			s.directPublicAddr = ""
			s.directBoundAddr = ""
			s.directListenSpec = ""
			s.directHTTP = nil
		}
		s.mu.Unlock()
	}()
	return boundRawAddr, nil
}

type quietTLSHandshakeLogger struct {
	stats *netstats.Tracker
}

func (q quietTLSHandshakeLogger) Write(p []byte) (int, error) {
	if bytes.Contains(p, []byte("TLS handshake error")) {
		if q.stats != nil {
			q.stats.AddError(netstats.ChanDirectTLS)
		}
		return len(p), nil
	}
	log.Printf("[directtls] %s", bytes.TrimSpace(p))
	return len(p), nil
}

func loadOrCreateKey(path string) (crypto.Signer, error) {
	if path == "" {
		return ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	}
	data, err := os.ReadFile(path)
	if err == nil {
		block, _ := pem.Decode(data)
		if block == nil {
			return nil, fmt.Errorf("直连私钥文件 %s 不是 PEM", path)
		}
		parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
		if err != nil {
			return nil, fmt.Errorf("解析直连私钥 %s: %w", path, err)
		}
		signer, ok := parsed.(crypto.Signer)
		if !ok {
			return nil, fmt.Errorf("直连私钥 %s 不能用于签名", path)
		}
		return signer, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("读取直连私钥 %s: %w", path, err)
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, err
	}
	if dir := filepath.Dir(path); dir != "" {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, err
		}
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0o600); err != nil {
		return nil, err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return nil, err
	}
	return key, nil
}

func selfSignedCertFor(key crypto.Signer) (tls.Certificate, string, error) {
	tmpl := x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()),
		Subject:      pkix.Name{CommonName: "vantaloom-hub-direct"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(10 * 365 * 24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, key.Public(), key)
	if err != nil {
		return tls.Certificate{}, "", err
	}
	parsed, err := x509.ParseCertificate(der)
	if err != nil {
		return tls.Certificate{}, "", err
	}
	sum := sha256.Sum256(parsed.RawSubjectPublicKeyInfo)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, hex.EncodeToString(sum[:]), nil
}
