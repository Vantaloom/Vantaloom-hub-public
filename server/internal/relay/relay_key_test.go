package relay

import (
	"context"
	"crypto/tls"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 私钥落盘 ⇒ 同一个文件起几次都是同一个 SPKI 指纹（运行时内置的就是它）；
// 不给文件的仍然每次一把临时密钥。
func TestRelayKeyFileKeepsSPKIAcrossRestarts(t *testing.T) {
	keyFile := filepath.Join(t.TempDir(), "hub", "relay-key.pem")
	start := func(key string) string {
		t.Helper()
		s := NewServer("127.0.0.1:0")
		s.SetKeyFile(key)
		if err := s.Start(context.Background()); err != nil {
			t.Fatalf("Start: %v", err)
		}
		defer s.Close()
		spki := s.SPKIFingerprint()
		if len(spki) != 64 {
			t.Fatalf("SPKI = %q", spki)
		}
		return spki
	}
	first := start(keyFile)
	if _, err := os.Stat(keyFile); err != nil {
		t.Fatalf("私钥没落盘: %v", err)
	}
	if again := start(keyFile); again != first {
		t.Fatalf("同一个私钥文件，指纹却变了: %s → %s", first, again)
	}
	if ephemeral := start(""); ephemeral == first {
		t.Fatal("没给私钥文件也拿到了同一个指纹")
	}

	if err := os.WriteFile(keyFile, []byte("not a pem"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := NewServer("127.0.0.1:0")
	s.SetKeyFile(keyFile)
	if err := s.Start(context.Background()); err == nil {
		s.Close()
		t.Fatal("坏掉的私钥文件不该被悄悄换成一把新钥匙（那会让内置指纹的客户端全部失效）")
	}
}

// 直连入口挂上整棵 /api/ 之后：中继与更具体的加挂路由照旧优先，其余 /api/* 落到 API；
// DirectServesAPI 只在挂了 /api/ 且真的在监听时为真。
func TestDirectEntranceServesAPIAlongsideRelay(t *testing.T) {
	s := NewServer("127.0.0.1:0")
	if err := s.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer s.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	s.SetDirectHandler("GET /api/extra", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "extra")
	}))
	api := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "api "+r.Host+" "+r.URL.Path)
	})
	s.SetDirectHandler("/api/", api)
	s.SetDirectHandler("/v1/", api)
	if s.DirectServesAPI() {
		t.Fatal("还没监听就声明直连入口提供 API")
	}
	bound, err := s.ServeWSSDirect(ctx, "127.0.0.1:0", "203.0.113.5:443")
	if err != nil {
		t.Fatalf("ServeWSSDirect: %v", err)
	}
	if !s.DirectServesAPI() {
		t.Fatal("挂了 /api/ 且在监听，DirectServesAPI 应为真")
	}

	client := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
	get := func(path, host string) (int, string) {
		t.Helper()
		req, _ := http.NewRequest(http.MethodGet, "https://"+bound.String()+path, nil)
		if host != "" {
			req.Host = host
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(body)
	}
	if code, body := get("/api/auth/me", "vanta.example"); code != http.StatusOK || body != "api vanta.example /api/auth/me" {
		t.Fatalf("/api/auth/me → %d %q（Host 要原样交给 API）", code, body)
	}
	if code, body := get("/v1/something", ""); code != http.StatusOK || !strings.HasPrefix(body, "api ") {
		t.Fatalf("/v1/ 没落到 API: %d %q", code, body)
	}
	if _, body := get("/api/extra", ""); body != "extra" {
		t.Fatalf("更具体的加挂路由被 /api/ 抢了: %q", body)
	}
	// 中继端点仍归中继：不带升级头的 GET 由中继的 WebSocket 处理器拒掉，而不是落到 API。
	if _, body := get("/api/loom-relay", ""); strings.HasPrefix(body, "api ") {
		t.Fatalf("/api/loom-relay 被 /api/ 抢了: %q", body)
	}

	cancel()
}
