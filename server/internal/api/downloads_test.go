package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

// 模拟桌面下载仓和移动仓的 GitHub Releases 响应。
func fakeDownloadUpstream(t *testing.T, hits *atomic.Int32, fail *atomic.Bool) *httptest.Server {
	t.Helper()
	gh := "https://github.com/Vantaloom/"
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if fail.Load() {
			http.Error(w, "down", http.StatusBadGateway)
			return
		}
		switch r.URL.Path {
		case "/repos/Vantaloom/Vantaloom-releases/releases/latest":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"tag_name": "v1.0.0",
				"html_url": gh + "Vantaloom-releases/releases/tag/v1.0.0",
				"assets": []map[string]any{
					{"name": "vantaloom-seed-darwin-arm64.tar.gz", "size": 9863853,
						"browser_download_url": gh + "Vantaloom-releases/releases/download/v1.0.0/vantaloom-seed-darwin-arm64.tar.gz"},
					{"name": "vantaloom-seed-windows-amd64.zip", "size": 5171021,
						"browser_download_url": gh + "Vantaloom-releases/releases/download/v1.0.0/vantaloom-seed-windows-amd64.zip"},
				},
			})
		case "/repos/Vantaloom/Vantaloom-app/releases":
			_ = json.NewEncoder(w).Encode([]map[string]any{
				// 草稿不算，哪怕它更新。
				{"tag_name": "apk-build250-aaaaaaa", "draft": true, "assets": []map[string]any{
					{"name": "vantaloom-build250-aaaaaaa.apk", "size": 1, "browser_download_url": gh + "Vantaloom-app/releases/download/apk-build250-aaaaaaa/vantaloom-build250-aaaaaaa.apk"},
				}},
				{"tag_name": "apk-build249-f157059", "html_url": gh + "Vantaloom-app/releases/tag/apk-build249-f157059", "assets": []map[string]any{
					{"name": "vantaloom-build249-f157059.apk", "size": 81792622, "browser_download_url": gh + "Vantaloom-app/releases/download/apk-build249-f157059/vantaloom-build249-f157059.apk"},
				}},
				{"tag_name": "ios-build19-f157059", "html_url": gh + "Vantaloom-app/releases/tag/ios-build19-f157059", "assets": []map[string]any{
					{"name": "Vantaloom-ios-unsigned-nonode-build19-f157059.ipa", "size": 36081062, "browser_download_url": gh + "Vantaloom-app/releases/download/ios-build19-f157059/Vantaloom-ios-unsigned-nonode-build19-f157059.ipa"},
				}},
				{"tag_name": "apk-build248-cf4962c", "assets": []map[string]any{
					{"name": "vantaloom-build248-cf4962c.apk", "size": 2, "browser_download_url": gh + "Vantaloom-app/releases/download/apk-build248-cf4962c/vantaloom-build248-cf4962c.apk"},
				}},
			})
		default:
			http.NotFound(w, r)
		}
	}))
}

func testDownloadsCache(url string) *downloadsCache {
	c := newDownloadsCache()
	c.githubAPI = url
	return c
}

func TestLatestDownloadsWithoutRelease(t *testing.T) {
	var hits atomic.Int32
	var fail atomic.Bool
	fail.Store(true)
	up := fakeDownloadUpstream(t, &hits, &fail)
	defer up.Close()

	info := testDownloadsCache(up.URL).get(context.Background())
	if info.Version != "" || len(info.Seeds) != 0 || info.InstallPS1 != "" || info.InstallSH != "" {
		t.Fatalf("unexpected desktop release: %+v", info)
	}
}

func TestWithdrawnDesktopReleaseClearsCache(t *testing.T) {
	var hits atomic.Int32
	var fail atomic.Bool
	up := fakeDownloadUpstream(t, &hits, &fail)
	defer up.Close()
	c := testDownloadsCache(up.URL)
	if first := c.get(context.Background()); first.Windows == nil || first.InstallSH == "" {
		t.Fatal("expected initial release")
	}
	gone := httptest.NewServer(http.NotFoundHandler())
	defer gone.Close()
	c.githubAPI = gone.URL
	c.checked = time.Time{}
	info := c.get(context.Background())
	if info.Version != "" || len(info.Seeds) != 0 || info.Windows != nil || info.MacOS != nil ||
		info.InstallPS1 != "" || info.InstallSH != "" {
		t.Fatalf("withdrawn desktop release still available: %+v", info)
	}
}

func TestLatestDownloadsPicksEachPlatform(t *testing.T) {
	var hits atomic.Int32
	var fail atomic.Bool
	up := fakeDownloadUpstream(t, &hits, &fail)
	defer up.Close()

	info := testDownloadsCache(up.URL).get(context.Background())
	if info.Version != "1.0.0" {
		t.Fatalf("version = %q", info.Version)
	}
	check := func(label string, a *downloadAsset, name string) {
		t.Helper()
		if a == nil || a.Name != name {
			t.Fatalf("%s = %+v, want %s", label, a, name)
		}
		if a.Page == "" || a.Tag == "" || a.Size == 0 {
			t.Fatalf("%s missing page/tag/size: %+v", label, a)
		}
	}
	check("windows", info.Windows, "vantaloom-seed-windows-amd64.zip")
	check("macos", info.MacOS, "vantaloom-seed-darwin-arm64.tar.gz")
	check("android", info.Android, "vantaloom-build249-f157059.apk")
	check("ios", info.IOS, "Vantaloom-ios-unsigned-nonode-build19-f157059.ipa")
}

// 上游挂了：给上一份；10 分钟内不再去问（每位访客都等满超时不可接受）。
func TestLatestDownloadsKeepsLastGoodAndThrottles(t *testing.T) {
	var hits atomic.Int32
	var fail atomic.Bool
	up := fakeDownloadUpstream(t, &hits, &fail)
	defer up.Close()
	c := testDownloadsCache(up.URL)

	first := c.get(context.Background())
	if first.Windows == nil {
		t.Fatal("first fetch should succeed")
	}
	afterFirst := hits.Load()
	_ = c.get(context.Background())
	if hits.Load() != afterFirst {
		t.Fatalf("cached answer should not hit upstream again (%d → %d)", afterFirst, hits.Load())
	}

	fail.Store(true)
	c.mu.Lock()
	c.checked = time.Now().Add(-2 * downloadsFreshFor)
	c.mu.Unlock()
	stale := c.get(context.Background())
	if stale.Windows == nil || stale.Android == nil || stale.Version != "1.0.0" {
		t.Fatalf("upstream down must keep last good answer, got %+v", stale)
	}
	afterFail := hits.Load()
	_ = c.get(context.Background())
	if hits.Load() != afterFail {
		t.Fatal("a failed refresh must still throttle the next visitor")
	}
}

// 直链只认 github.com/Vantaloom/ 下的：首页按钮直接指向它。
func TestLatestDownloadsRejectsForeignURLs(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tag_name": "v1.0.0",
			"html_url": "https://evil.example/release",
			"assets": []map[string]any{
				{"name": "vantaloom-seed-windows-amd64.zip", "size": 1, "browser_download_url": "https://evil.example/x.zip"},
				{"name": "vantaloom-seed-darwin-arm64.tar.gz", "size": 1, "browser_download_url": "https://github.com/Vantaloom/Vantaloom-releases/releases/download/v1.0.0/vantaloom-seed-darwin-arm64.tar.gz"},
			},
		})
	}))
	defer up.Close()

	seeds, err := testDownloadsCache(up.URL).fetchDesktop(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	win, mac := seeds["windows-amd64"], seeds["darwin-arm64"]
	if win != nil {
		t.Fatalf("foreign download URL must be dropped, got %+v", win)
	}
	if mac == nil || mac.Page != "" {
		t.Fatalf("mac asset should survive with its foreign page dropped, got %+v", mac)
	}
}

func TestLatestDownloadsRouteIsPublic(t *testing.T) {
	var hits atomic.Int32
	var fail atomic.Bool
	up := fakeDownloadUpstream(t, &hits, &fail)
	defer up.Close()

	s := &Server{mux: http.NewServeMux(), downloads: testDownloadsCache(up.URL)}
	s.mux.HandleFunc("GET /api/downloads/latest", s.handleLatestDownloads)
	rec := httptest.NewRecorder()
	s.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/downloads/latest", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	var body downloadsInfo
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Windows == nil || body.Version == "" {
		t.Fatalf("body = %s", rec.Body.String())
	}
}
