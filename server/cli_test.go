package main

import (
	"testing"

	"github.com/vantaloom/hub/internal/ops"
)

func TestParseCommonFlags_PositionalAndExplicitPort(t *testing.T) {
	cf, err := parseCommonFlags("start", []string{"--port", "9800", "--public-port", "6058", "--data-dir", t.TempDir()})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cf.port != 9800 || cf.publicPort != 6058 {
		t.Fatalf("got port=%d publicPort=%d, want 9800 / 6058", cf.port, cf.publicPort)
	}

	cf2, err := parseCommonFlags("start", []string{"9840", "--data-dir", t.TempDir()})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cf2.port != 9840 {
		t.Fatalf("got positional port=%d, want 9840", cf2.port)
	}
}

func TestSplitListenHostPortAndLegacyOpsPort(t *testing.T) {
	h, p := splitListenHostPort("127.0.0.1:6050")
	if h != "127.0.0.1" || p != 6050 {
		t.Fatalf("got %s:%d, want 127.0.0.1:6050", h, p)
	}
	h2, p2 := splitListenHostPort(":9800")
	if h2 != ops.DefaultPublicHost || p2 != 9800 {
		t.Fatalf("got %s:%d, want %s:9800", h2, p2, ops.DefaultPublicHost)
	}

	t.Setenv("HUB_OPS_PORT", "")
	if got := resolveLegacyOpsPort(); got != 9800 {
		t.Fatalf("default ops port=%d, want 9800", got)
	}
	t.Setenv("HUB_OPS_PORT", "off")
	if got := resolveLegacyOpsPort(); got != 0 {
		t.Fatalf("disabled ops port=%d, want 0", got)
	}
	t.Setenv("HUB_OPS_PORT", "9855")
	if got := resolveLegacyOpsPort(); got != 9855 {
		t.Fatalf("custom ops port=%d, want 9855", got)
	}
}
