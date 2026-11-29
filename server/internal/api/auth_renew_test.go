package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/vantaloom/hub/internal/auth"
)

// /api/auth/renew 的闸门（2026-09-16）。
//
// 它存在的理由：Hub 令牌 TTL 是 7 天，而运行时在此之前**没有任何一处会续期**
// ——唯一换新令牌的地方是前端页面挂载时顺带走的那一趟。于是「一直开着、没人
// 去开它网页」的机器（典型就是服务器上那一台）第 7 天令牌到期，中继开始拒
// HELLO，而信令 WS 因为只在握手时校验一次还挂着，表现成「两台机器互相看得见
// 就是连不上，重启一下又好了」。

func TestRenewTokenIssuesFreshToken(t *testing.T) {
	s, _ := newAPITestServer(t)

	req := httptest.NewRequest(http.MethodPost, "/api/auth/renew", strings.NewReader("{}"))
	req.Header.Set("Authorization", bearer(t, "user-1"))
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("续期回 %d, want 200（body=%s）", rec.Code, rec.Body.String())
	}
	var decoded struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &decoded); err != nil {
		t.Fatalf("解析响应: %v", err)
	}
	if decoded.Token == "" {
		t.Fatal("响应里没有 token")
	}
	claims, err := auth.ValidateToken(decoded.Token)
	if err != nil {
		t.Fatalf("续期发出的令牌不合法: %v", err)
	}
	if claims.UserID != "user-1" {
		t.Errorf("续期令牌的 uid = %q, want user-1——续期绝不能换账号", claims.UserID)
	}
}

// TestRenewTokenRequiresAuth 钉住它在 RequireAuth 后面：没有令牌换不到令牌。
// 这条一旦破，/api/auth/renew 就成了一个任何人都能拿账号令牌的口子。
func TestRenewTokenRequiresAuth(t *testing.T) {
	s, _ := newAPITestServer(t)

	req := httptest.NewRequest(http.MethodPost, "/api/auth/renew", strings.NewReader("{}"))
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("无令牌续期回 %d, want 401——这个端点必须在 RequireAuth 后面", rec.Code)
	}
}
