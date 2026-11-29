package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestTopMuxRoutesShareToAPI —— 公开分享页必须在静态兜底**之前**被 API 服务
// 接走。
//
// 漏掉 `mux.Handle("/share/", apiSrv)` 的失败形态特别难查：staticWebHandler 的
// SPA 回落会把 /share/<id> 回成 index.html，**HTTP 200、没有任何报错**，只是
// 页面变成了 dashboard 的空壳。所以这里用一个能自报身份的假 API 处理器把
// 「谁接了这个请求」钉死。
func TestTopMuxRoutesShareToAPI(t *testing.T) {
	webRoot := t.TempDir()
	if err := os.WriteFile(filepath.Join(webRoot, "index.html"), []byte("STATIC-INDEX"), 0o644); err != nil {
		t.Fatalf("write index: %v", err)
	}

	api := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("API:" + r.URL.Path))
	})
	mux := newTopMux(api, webRoot)

	cases := []struct{ path, want string }{
		{"/share/abc123", "API:/share/abc123"},
		{"/api/health", "API:/api/health"},
		{"/v1/models", "API:/v1/models"},
		// 云空间落地页 + 反代子树必须也在静态兜底之前交给 API（与 /share 同一道坑：
		// 漏了 SPA 回落会把 /space/* 吞成 200 + index.html，看着正常其实整个坏掉）。
		{"/space", "API:/space"},
		{"/space/v1/ping", "API:/space/v1/ping"},
		// 静态站点照常兜底（分享/云空间子树不能把别的路径一起吞了）。
		{"/dashboard/shares", "STATIC-INDEX"},
		{"/", "STATIC-INDEX"},
	}
	for _, tc := range cases {
		rr := httptest.NewRecorder()
		mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if got := rr.Body.String(); got != tc.want {
			t.Fatalf("%s 被路由到了错误的处理器：得到 %q，期望 %q", tc.path, got, tc.want)
		}
	}
}

// TestStaticWebHandlerDeniesDotfiles —— web 根目录下的点文件/点目录一律 404。
//
// .jwt-secret、.env、hub.db 这类文件按部署约定都躺在 web 根**外面**；这道闸是
// 纵深防御的最后一条：万一哪天有敏感文件被误拷进 webRoot，也绝不能被公开吐出去。
func TestStaticWebHandlerDeniesDotfiles(t *testing.T) {
	webRoot := t.TempDir()
	if err := os.WriteFile(filepath.Join(webRoot, "index.html"), []byte("STATIC-INDEX"), 0o644); err != nil {
		t.Fatalf("write index: %v", err)
	}
	if err := os.WriteFile(filepath.Join(webRoot, ".jwt-secret"), []byte("TOP-SECRET"), 0o644); err != nil {
		t.Fatalf("write dotfile: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(webRoot, ".hidden"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(webRoot, ".hidden", "leak.txt"), []byte("TOP-SECRET"), 0o644); err != nil {
		t.Fatalf("write hidden file: %v", err)
	}

	handler := staticWebHandler(webRoot)
	for _, path := range []string{"/.jwt-secret", "/.env", "/.hidden/leak.txt", "/.hidden"} {
		rr := httptest.NewRecorder()
		handler(rr, httptest.NewRequest(http.MethodGet, path, nil))
		if rr.Code != http.StatusNotFound {
			t.Fatalf("%s 应该 404，得到 %d", path, rr.Code)
		}
		if strings.Contains(rr.Body.String(), "TOP-SECRET") {
			t.Fatalf("%s 泄露了文件内容", path)
		}
	}

	// 普通文件与 SPA 回落不受影响。
	if err := os.WriteFile(filepath.Join(webRoot, "page.html"), []byte("PAGE"), 0o644); err != nil {
		t.Fatalf("write page: %v", err)
	}
	rr := httptest.NewRecorder()
	handler(rr, httptest.NewRequest(http.MethodGet, "/page.html", nil))
	if rr.Code != http.StatusOK || rr.Body.String() != "PAGE" {
		t.Fatalf("普通文件被误挡：%d %q", rr.Code, rr.Body.String())
	}
}

// TestTopMuxRoutesPluginCatalogToAPI —— 插件目录与包下载必须由 API 服务接走，
// 不能落进静态兜底。
//
// 这条与上面那条同一个坑，但值得单独钉：staticWebHandler 的 SPA 回落会把一个
// 没注册的路径回成 **200 + index.html**。对 `/api/plugins/x.vtlx` 来说，那意味着
// 用户粘贴的安装地址能下回来一坨 HTML，本机安装器拿到它只会说「插件包无法打开
// （应为 .vtlx zip）」——一个指向完全错误方向的报错。
//
// `/api/` 前缀天然被 newTopMux 转给 apiSrv，所以今天这是真的；这条测试的作用是
// 在有人把插件下载挪到一个**非 `/api/`** 前缀（比如直接暴露 /plugins/xxx.vtlx）
// 的那一刻响亮地挂掉。
func TestTopMuxRoutesPluginCatalogToAPI(t *testing.T) {
	webRoot := t.TempDir()
	if err := os.WriteFile(filepath.Join(webRoot, "index.html"), []byte("STATIC-INDEX"), 0o644); err != nil {
		t.Fatalf("write index: %v", err)
	}
	api := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("API:" + r.URL.Path))
	})
	mux := newTopMux(api, webRoot)

	cases := []struct{ path, want string }{
		{"/api/plugins", "API:/api/plugins"},
		{"/api/plugins/", "API:/api/plugins/"},
		{"/api/plugins/dev.vantaloom.todo-demo.vtlx", "API:/api/plugins/dev.vantaloom.todo-demo.vtlx"},
		// 前端的 /plugins 页面是静态导出的一页，它**不**该被 API 接走。
		{"/plugins", "STATIC-INDEX"},
	}
	for _, tc := range cases {
		rr := httptest.NewRecorder()
		mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if got := rr.Body.String(); got != tc.want {
			t.Fatalf("%s 被路由到了错误的处理器：得到 %q，期望 %q", tc.path, got, tc.want)
		}
	}
}
