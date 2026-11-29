package npmmirror

import (
	"bytes"
	"context"
	"crypto/sha1"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func makeFakeTarball(label string) (data []byte, shasum string, integrity string) {
	data = []byte("FAKE-TGZ-PAYLOAD-" + label + "-" + strings.Repeat("X", 256))
	s1 := sha1.Sum(data)
	s512 := sha512.Sum512(data)
	return data, hex.EncodeToString(s1[:]), "sha512-" + base64.StdEncoding.EncodeToString(s512[:])
}

func TestNpmMirror_DefaultOffIncrementalSyncTamperRejectAndRangeServe(t *testing.T) {
	tmp := t.TempDir()

	cliV1, cliSha1, cliInt := makeFakeTarball("cli-0.24.8")
	rtV1, rtSha1, rtInt := makeFakeTarball("rt-win32-0.24.8")
	rtV2, rtV2Sha1, rtV2Int := makeFakeTarball("rt-win32-0.25.0")

	currentVer := "0.24.8"
	var tamperDownload atomic.Bool
	var tarballDownloads atomic.Int32

	var upstream *httptest.Server
	upstream = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		escaped := r.URL.EscapedPath()
		switch {
		case escaped == "/@vantaloom%2fcli" || r.URL.Path == "/@vantaloom/cli":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"dist-tags": map[string]string{"latest": "0.24.8"},
				"versions": map[string]any{
					"0.24.8": map[string]any{
						"dist": map[string]string{
							"tarball":   upstream.URL + "/@vantaloom/cli/-/cli-0.24.8.tgz",
							"shasum":    cliSha1,
							"integrity": cliInt,
						},
					},
				},
			})
		case escaped == "/@vantaloom%2frt-win32-x64" || r.URL.Path == "/@vantaloom/rt-win32-x64":
			sh, in := rtSha1, rtInt
			if currentVer == "0.25.0" {
				sh, in = rtV2Sha1, rtV2Int
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"dist-tags": map[string]string{"latest": currentVer},
				"versions": map[string]any{
					currentVer: map[string]any{
						"dist": map[string]string{
							"tarball":   fmt.Sprintf("%s/@vantaloom/rt-win32-x64/-/rt-win32-x64-%s.tgz", upstream.URL, currentVer),
							"shasum":    sh,
							"integrity": in,
						},
					},
				},
			})
		case r.URL.Path == "/@vantaloom/cli/-/cli-0.24.8.tgz":
			tarballDownloads.Add(1)
			_, _ = w.Write(cliV1)
		case r.URL.Path == "/@vantaloom/rt-win32-x64/-/rt-win32-x64-0.24.8.tgz":
			tarballDownloads.Add(1)
			if tamperDownload.Load() {
				_, _ = w.Write([]byte("corrupted-bytes"))
				return
			}
			_, _ = w.Write(rtV1)
		case r.URL.Path == "/@vantaloom/rt-win32-x64/-/rt-win32-x64-0.25.0.tgz":
			tarballDownloads.Add(1)
			_, _ = w.Write(rtV2)
		default:
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()

	cfg := DefaultConfig()
	if cfg.Enabled {
		t.Fatal("DefaultConfig().Enabled MUST be false by default")
	}
	cfg.Platforms = []string{"win32-x64"}
	cfg.UpstreamSource = "npmjs"

	svc, err := NewService(Options{
		RootDir:        tmp,
		InitialConfig:  cfg,
		NpmRegistryURL: upstream.URL,
		MirrorRegURL:   upstream.URL,
	})
	if err != nil {
		t.Fatal(err)
	}

	// 1. Default OFF: /status returns enabled=false, packument returns 503
	rec := httptest.NewRecorder()
	svc.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/npm-mirror/status", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"enabled":false`) {
		t.Fatalf("status while disabled: %d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	svc.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/npm-mirror/@vantaloom%2fruntime-win32-x64", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("packument while disabled got %d, want 503", rec.Code)
	}

	// 2. Enable + Tamper negative test -> MUST reject corrupted tarball
	cfg.Enabled = true
	svc.ApplyConfig(cfg)
	tamperDownload.Store(true)
	if err := svc.SyncNow(context.Background()); err == nil || !strings.Contains(err.Error(), "SHA-512") {
		t.Fatalf("expected SHA-512 tamper failure, got: %v", err)
	}

	// 3. Valid sync -> pulls 0.24.8, and second sync downloads 0 bytes!
	tamperDownload.Store(false)
	tarballDownloads.Store(0)
	if err := svc.SyncNow(context.Background()); err != nil {
		t.Fatalf("SyncNow failed: %v", err)
	}
	firstCount := tarballDownloads.Load()
	if firstCount == 0 {
		t.Fatal("expected tarballs to be downloaded on initial sync")
	}
	if err := svc.SyncNow(context.Background()); err != nil {
		t.Fatalf("2nd SyncNow failed: %v", err)
	}
	if tarballDownloads.Load() != firstCount {
		t.Fatalf("expected 0 downloads when already up-to-date, got %d -> %d", firstCount, tarballDownloads.Load())
	}

	// 4. Query packument via URL-encoded @vantaloom%2fruntime-win32-x64 AND @vantaloom%2Frt-win32-x64
	for _, path := range []string{
		"/api/npm-mirror/@vantaloom%2fruntime-win32-x64",
		"/api/npm-mirror/@vantaloom%2Frt-win32-x64",
		"/api/npm-mirror/@vantaloom/cli",
	} {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		r.Host = "hub.example.test"
		rr := httptest.NewRecorder()
		svc.ServeHTTP(rr, r)
		if rr.Code != http.StatusOK {
			t.Fatalf("GET %s got %d: %s", path, rr.Code, rr.Body.String())
		}
	}

	// 5. Range resume (206 Partial Content) on cached tarball + path traversal blocked
	rangeReq := httptest.NewRequest(http.MethodGet, "/api/npm-mirror/@vantaloom/runtime-win32-x64/-/rt-win32-x64-0.24.8.tgz", nil)
	rangeReq.Header.Set("Range", "bytes=10-")
	rangeRec := httptest.NewRecorder()
	svc.ServeHTTP(rangeRec, rangeReq)
	if rangeRec.Code != http.StatusPartialContent {
		t.Fatalf("Range request got %d, want 206", rangeRec.Code)
	}
	gotSlice, _ := io.ReadAll(rangeRec.Body)
	if !bytes.Equal(gotSlice, rtV1[10:]) {
		t.Fatalf("Range slice mismatch: got %d bytes, want %d", len(gotSlice), len(rtV1[10:]))
	}

	travRec := httptest.NewRecorder()
	svc.ServeHTTP(travRec, httptest.NewRequest(http.MethodGet, "/api/npm-mirror/@vantaloom/runtime-win32-x64/-/..%2findex.json", nil))
	if travRec.Code != http.StatusNotFound {
		t.Fatalf("path traversal got %d, want 404", travRec.Code)
	}

	// 6. Upstream publishes 0.25.0 -> SyncNow pulls 0.25.0 and prunes old 0.24.8 tarball!
	currentVer = "0.25.0"
	if err := svc.SyncNow(context.Background()); err != nil {
		t.Fatalf("upgrade SyncNow failed: %v", err)
	}
	snap := svc.Snapshot()
	if snap.LatestVersion != "0.25.0" {
		t.Fatalf("expected LatestVersion 0.25.0, got %s", snap.LatestVersion)
	}
	if _, err := os.Stat(filepath.Join(tmp, "tarballs", "win32-x64", "rt-win32-x64-0.24.8.tgz")); err == nil {
		t.Fatal("expected superseded 0.24.8 tarball to be pruned from disk")
	}
}
