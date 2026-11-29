package relay

import (
	"context"
	"strings"
	"testing"
)

// TestSPKIFingerprintAfterStart 验证 S2 review 2026-08-14：中继 Start 后
// SPKIFingerprint() 返回自签证书公钥的 SPKI 指纹（64 位小写 hex），供
// /api/overlay/config 下发给客户端做 TLS 钉扎；未启用（quicAddr 为空）时
// 返回空字符串（客户端据此不钉扎、向后兼容）。
func TestSPKIFingerprintAfterStart(t *testing.T) {
	// 未启用（quicAddr 为空）→ 空指纹
	notStarted := NewServer("")
	if fp := notStarted.SPKIFingerprint(); fp != "" {
		t.Fatalf("未启动时 SPKIFingerprint 应为空，got %q", fp)
	}

	s := NewServer("127.0.0.1:0")
	if err := s.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer s.Close()

	fp := s.SPKIFingerprint()
	if len(fp) != 64 {
		t.Fatalf("SPKIFingerprint 应为 64 位 hex，实际 %d 位: %q", len(fp), fp)
	}
	for _, ch := range fp {
		if !strings.ContainsRune("0123456789abcdef", ch) {
			t.Fatalf("SPKIFingerprint 含非法字符 %q（应为小写 hex）", ch)
		}
	}
}
