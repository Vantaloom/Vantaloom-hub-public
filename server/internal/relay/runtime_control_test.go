package relay

import (
	"context"
	"net/http"
	"path/filepath"
	"testing"
)

func TestEnsureCertificateAndHotReconfigureDirectWSS(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	keyPath := filepath.Join(t.TempDir(), "relay-key.pem")
	srv := NewServer("") // UDP QUIC 不开启
	srv.SetKeyFile(keyPath)
	srv.SetDirectHandler("/api/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	spki, err := srv.EnsureCertificate()
	if err != nil {
		t.Fatalf("EnsureCertificate error: %v", err)
	}
	if len(spki) != 64 {
		t.Fatalf("expected 64-hex SPKI, got %q", spki)
	}

	bound, err := srv.ReconfigureWSSDirect(ctx, "127.0.0.1:0", "203.0.113.9:443")
	if err != nil {
		t.Fatalf("ReconfigureWSSDirect start error: %v", err)
	}
	if bound == "" || srv.WSSDirectAddr() != "203.0.113.9:443" || !srv.DirectServesAPI() {
		t.Fatalf("unexpected direct state: bound=%q pub=%q servesAPI=%v", bound, srv.WSSDirectAddr(), srv.DirectServesAPI())
	}

	// 同监听规格仅改对外坐标，不应断监听
	bound2, err := srv.ReconfigureWSSDirect(ctx, "127.0.0.1:0", "203.0.113.10:443")
	if err != nil || bound2 != bound || srv.WSSDirectAddr() != "203.0.113.10:443" {
		t.Fatalf("in-place publicAddr update failed: err=%v bound2=%q pub=%q", err, bound2, srv.WSSDirectAddr())
	}

	// 热关闭
	if _, err := srv.ReconfigureWSSDirect(ctx, "", ""); err != nil {
		t.Fatalf("ReconfigureWSSDirect stop error: %v", err)
	}
	if srv.WSSDirectAddr() != "" || srv.DirectServesAPI() {
		t.Fatalf("expected direct WSS stopped, got %q", srv.WSSDirectAddr())
	}
}
