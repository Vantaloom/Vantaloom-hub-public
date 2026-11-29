package edgebridge

import (
	"net"
	"strings"
	"testing"
)

func TestParseJumpTarget_RejectsOptionInjectionAndMalformedInputs(t *testing.T) {
	badInputs := []string{
		"",
		"-oProxyCommand=calc.exe",
		"-oProxyCommand=id@example.com",
		"root@-evil.example.com",
		"root@hk.example.com:99999",
		"root@hk.example.com;rm -rf /",
		"user@a@b.com",
		"bad/user@hk.example.com",
	}
	for _, in := range badInputs {
		if _, _, err := ParseJumpTarget(in); err == nil {
			t.Fatalf("expected ParseJumpTarget(%q) to fail closed, got nil error", in)
		}
	}

	uh, port, err := ParseJumpTarget("relay@hk-edge-01.example.com:2222")
	if err != nil {
		t.Fatalf("unexpected valid ParseJumpTarget error: %v", err)
	}
	if uh != "relay@hk-edge-01.example.com" || port != 2222 {
		t.Fatalf("got (%q, %d), want (relay@hk-edge-01.example.com, 2222)", uh, port)
	}
}

func TestProbeModeDetectsLocalLanesAndBuildsCloudflaredCommand(t *testing.T) {
	ln1, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen 1: %v", err)
	}
	defer ln1.Close()
	p1 := ln1.Addr().(*net.TCPAddr).Port

	// 校验命令拼装
	cmd := BuildCloudflaredCommand(17850, 4)
	if !strings.Contains(cmd, "--edge 127.0.0.1:17851") || !strings.Contains(cmd, "--edge 127.0.0.1:17858") {
		t.Fatalf("unexpected cloudflared command: %s", cmd)
	}

	if !DetectExternalProbeOnBoot(p1 - 1) {
		t.Fatalf("expected DetectExternalProbeOnBoot(%d) to detect listening port %d", p1-1, p1)
	}
}
