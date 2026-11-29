package updater

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func buildTestZip(t *testing.T, filename string, payload []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	f, err := zw.Create(filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write(payload); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestUpdater_CheckVerifyAndFailClosedOnTamper(t *testing.T) {
	fakeExe := append([]byte("MZ"), bytes.Repeat([]byte{0x90}, 256)...)
	archive := buildTestZip(t, "vantaloom-hub.exe", fakeExe)
	sum := sha256.Sum256(archive)
	goodHex := hex.EncodeToString(sum[:])

	var tamperChecksum bool
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/Vantaloom/Vantaloom-hub-public/releases/latest":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"tag_name":     "v99.1.0",
				"body":         "Release notes",
				"published_at": "2026-11-30T00:00:00Z",
				"assets": []map[string]string{
					{
						"name":                 "vantaloom-hub_windows_amd64.zip",
						"browser_download_url": srv.URL + "/dl/vantaloom-hub_windows_amd64.zip",
					},
					{
						"name":                 "checksums.txt",
						"browser_download_url": srv.URL + "/dl/checksums.txt",
					},
				},
			})
		case "/dl/vantaloom-hub_windows_amd64.zip":
			_, _ = w.Write(archive)
		case "/dl/checksums.txt":
			h := goodHex
			if tamperChecksum {
				h = strings.Repeat("0", 64)
			}
			_, _ = fmt.Fprintf(w, "%s  vantaloom-hub_windows_amd64.zip\n", h)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	opts := Options{
		APIBaseURL: srv.URL,
		WebBaseURL: srv.URL,
		OS:         "windows",
		Arch:       "amd64",
	}

	info, err := CheckLatest(context.Background(), opts)
	if err != nil {
		t.Fatalf("CheckLatest failed: %v", err)
	}
	if !info.HasUpdate || info.LatestVersion != "99.1.0" {
		t.Fatalf("unexpected ReleaseInfo: %+v", info)
	}

	// Negative test: tampered checksum MUST fail closed
	tamperChecksum = true
	if _, _, err := DownloadAndVerify(context.Background(), info, opts); err == nil || !strings.Contains(err.Error(), "SHA-256") {
		t.Fatalf("expected SHA-256 mismatch failure, got: %v", err)
	}

	// Positive test: valid checksum extracts PE binary and atomically replaces target
	tamperChecksum = false
	bin, _, err := DownloadAndVerify(context.Background(), info, opts)
	if err != nil {
		t.Fatalf("DownloadAndVerify failed: %v", err)
	}
	if !bytes.Equal(bin, fakeExe) {
		t.Fatalf("extracted binary mismatch")
	}

	target := filepath.Join(t.TempDir(), "vantaloom-hub.exe")
	if err := os.WriteFile(target, []byte("MZ-old"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := ReplaceExecutable(target, bin); err != nil {
		t.Fatalf("ReplaceExecutable failed: %v", err)
	}
	got, err := os.ReadFile(target)
	if err != nil || !bytes.Equal(got, fakeExe) {
		t.Fatalf("replaced binary mismatch: %v", err)
	}
}
