package api

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// writeTestVtlx 造一个最小可用的 .vtlx（zip 根部一个 plugin.json + 一个 index.js）。
func writeTestVtlx(t *testing.T, dir, file, manifest string) string {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range map[string]string{
		"plugin.json": manifest,
		"index.js":    "// test\n",
	} {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip create %s: %v", name, err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatalf("zip write %s: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	p := filepath.Join(dir, file)
	if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
		t.Fatalf("write %s: %v", p, err)
	}
	return p
}

func sha256OfFile(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// 索引是**派生**的：id / 名称 / 版本 / 权限 / 工具全部来自包里的 plugin.json，
// 而 sha256 与字节数来自文件本身。这条钉住派生链没断。
func TestPluginCatalogDerivesFromPackage(t *testing.T) {
	dir := t.TempDir()
	manifest := `{
	  "id": "dev.vantaloom.sample",
	  "version": "1.2.3",
	  "name": "示例插件",
	  "description": "一个用来测试索引派生的插件。",
	  "author": "vantaloom",
	  "minHostVersion": "0.16.2",
	  "runtime": "js",
	  "entry": "index.js",
	  "permissions": {"network": ["example.com"], "emitEvents": true, "process": false},
	  "tools": [{"name": "sample_tool"}],
	  "views": [{"id": "v1", "title": "样例视图"}],
	  "slashCommands": [{"name": "sample"}],
	  "contributes": {"contextBlock": {"title": "x"}}
	}`
	path := writeTestVtlx(t, dir, "dev.vantaloom.sample.vtlx", manifest)

	s := &Server{pluginsDir: dir, pluginCache: newPluginCatalogCache()}
	items := s.buildPluginCatalog("https://hub.example")
	if len(items) != 1 {
		t.Fatalf("索引条数 = %d，期望 1", len(items))
	}
	got := items[0]
	if got.Error != "" {
		t.Fatalf("不该有错误: %s", got.Error)
	}
	if got.ID != "dev.vantaloom.sample" || got.Name != "示例插件" || got.Version != "1.2.3" {
		t.Fatalf("清单字段没派生对: %+v", got)
	}
	if got.Runtime != "js" || got.MinHostVersion != "0.16.2" || got.Author != "vantaloom" {
		t.Fatalf("清单字段没派生对: %+v", got)
	}
	if got.File != "dev.vantaloom.sample.vtlx" {
		t.Fatalf("File = %q", got.File)
	}
	// 安装地址必须是能直接粘贴的绝对 URL。
	if got.InstallURL != "https://hub.example/api/plugins/dev.vantaloom.sample.vtlx" {
		t.Fatalf("InstallURL = %q", got.InstallURL)
	}
	// sha256 与字节数必须与磁盘上的文件一致（这是整个索引最要紧的一条断言）。
	if want := sha256OfFile(t, path); got.SHA256 != want {
		t.Fatalf("sha256 = %s，磁盘上是 %s", got.SHA256, want)
	}
	st, _ := os.Stat(path)
	if got.Bytes != st.Size() {
		t.Fatalf("Bytes = %d，磁盘上是 %d", got.Bytes, st.Size())
	}
	// permissions 只给键名，且 false 的键不算「声明了」。
	if strings.Join(got.Permissions, ",") != "emitEvents,network" {
		t.Fatalf("Permissions = %v（process:false 不该出现）", got.Permissions)
	}
	if strings.Join(got.Tools, ",") != "sample_tool" {
		t.Fatalf("Tools = %v", got.Tools)
	}
	if strings.Join(got.Views, ",") != "样例视图" {
		t.Fatalf("Views = %v", got.Views)
	}
	if strings.Join(got.SlashCommands, ",") != "/sample" {
		t.Fatalf("SlashCommands = %v", got.SlashCommands)
	}
	if strings.Join(got.Contributes, ",") != "contextBlock" {
		t.Fatalf("Contributes = %v", got.Contributes)
	}
}

// 真正托管的那几个包：索引给出的 sha256 必须逐个等于文件内容的 sha256。
//
// 这条是**本次改动的核心承诺**——网页上显示的校验和是用来核对下载到的字节的，
// 一个对不上的校验和比没有校验和更糟。目录在仓里（server/plugins），所以找不到
// 就是硬失败，不 skip。
func TestHostedPackagesSHA256MatchesContent(t *testing.T) {
	dir := filepath.Join("..", "..", "plugins")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("托管目录读不到（server/plugins 应当随仓提交）: %v", err)
	}
	s := &Server{pluginsDir: dir, pluginCache: newPluginCatalogCache()}
	items := s.buildPluginCatalog("https://vanta.timefiles.online")

	packages := 0
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".vtlx") {
			packages++
		}
	}
	if packages == 0 {
		t.Fatal("server/plugins 里一个 .vtlx 都没有")
	}
	if len(items) != packages {
		t.Fatalf("索引 %d 条，目录里有 %d 个包", len(items), packages)
	}

	for _, item := range items {
		if item.Error != "" {
			t.Errorf("%s: 索引报错 %s", item.File, item.Error)
			continue
		}
		if want := sha256OfFile(t, filepath.Join(dir, item.File)); item.SHA256 != want {
			t.Errorf("%s: 索引 sha256=%s，文件实际 sha256=%s", item.File, item.SHA256, want)
		}
		// 文件名与清单 id 必须对得上——安装地址里那一段就是 id，对不上等于
		// 索引在说一个不存在的包。
		if item.File != item.ID+".vtlx" {
			t.Errorf("%s: 文件名与清单 id 不一致（清单说 %q）", item.File, item.ID)
		}
		if item.Version == "" || item.Name == "" || item.Runtime == "" {
			t.Errorf("%s: 清单字段缺失 %+v", item.File, item)
		}
		// runtime=remote 的包装不上（ParseManifestForHost 硬拒），不该被托管。
		if item.Runtime == "remote" {
			t.Errorf("%s: runtime=remote 的包装不上，不该托管", item.File)
		}
	}
}

// 读不出来的包**必须照样出现在索引里**，带着错误。
//
// 「解析失败就 continue」会让一个坏包从目录里安静消失：运维看到的是「我明明放上
// 去了」，而接口一声不吭。带错误列出来，坏掉这件事是可见的。
func TestPluginCatalogSurfacesBrokenPackage(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "broken.vtlx"), []byte("这不是一个 zip"), 0o644); err != nil {
		t.Fatal(err)
	}
	// 一个 zip，但根部没有 plugin.json。
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create("nested/plugin.json")
	w.Write([]byte(`{"id":"x"}`))
	zw.Close()
	if err := os.WriteFile(filepath.Join(dir, "nested.vtlx"), buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	// 非 .vtlx 的邻居不该进索引。
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("# 说明"), 0o644); err != nil {
		t.Fatal(err)
	}

	s := &Server{pluginsDir: dir, pluginCache: newPluginCatalogCache()}
	items := s.buildPluginCatalog("https://hub.example")
	if len(items) != 2 {
		t.Fatalf("索引条数 = %d，期望 2（两个坏包都要在，README 不该在）", len(items))
	}
	for _, item := range items {
		if item.Error == "" {
			t.Fatalf("%s: 坏包必须带错误说明", item.File)
		}
		// 坏包也要有 sha256/体积：它们只跟文件字节有关，与清单读不读得出无关。
		if item.SHA256 == "" || item.Bytes == 0 {
			t.Fatalf("%s: 坏包也该有 sha256 与体积: %+v", item.File, item)
		}
	}
	if !strings.Contains(items[1].Error, "根部 plugin.json") {
		t.Fatalf("套了一层目录的包应当明说缺根部清单，得到: %q", items[1].Error)
	}
}

// 空目录 / 未配置目录 → 空索引，不是错误（与 skills 一致）。
func TestPluginCatalogEmptyIsNotAnError(t *testing.T) {
	for _, s := range []*Server{
		{pluginsDir: t.TempDir(), pluginCache: newPluginCatalogCache()},
		{pluginsDir: filepath.Join(t.TempDir(), "不存在"), pluginCache: newPluginCatalogCache()},
		{pluginsDir: "", pluginCache: newPluginCatalogCache()},
	} {
		rec := httptest.NewRecorder()
		s.handleListPlugins(rec, httptest.NewRequest(http.MethodGet, "/api/plugins", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("状态码 = %d", rec.Code)
		}
		var body struct {
			Count   int   `json:"count"`
			Plugins []any `json:"plugins"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("不是合法 JSON: %v", err)
		}
		if body.Count != 0 || body.Plugins == nil {
			// plugins 必须是 []，不是 null——前端会直接 .map 它。
			t.Fatalf("空目录应当回 count=0 + 空数组，得到 %s", rec.Body.String())
		}
	}
}

// 路由必须真的挂上，而且三条路径各自落到该落的处理器上。
//
// 特别要钉的是裸 `/api/plugins/`：{file} 通配符匹配不到空段，漏接的话它会落进
// `s.mux.Handle("/", RequireAuth(protected))` 的兜底变成 401，让人以为是「没登录」
// ——而真相是链接被截断了。这与 share.go 为 `/share/{$}` 加那条路由是同一个坑。
func TestPluginRoutesRegisteredAndPrecedence(t *testing.T) {
	dir := t.TempDir()
	writeTestVtlx(t, dir, "dev.vantaloom.sample.vtlx", `{"id":"dev.vantaloom.sample","version":"1.0.0","name":"S","runtime":"js","entry":"index.js"}`)

	mux := http.NewServeMux()
	s := &Server{mux: mux, pluginsDir: dir, pluginCache: newPluginCatalogCache()}
	s.mux.HandleFunc("GET /api/plugins", s.handleListPlugins)
	s.mux.HandleFunc("GET /api/plugins/{$}", s.handleListPlugins)
	s.mux.HandleFunc("GET /api/plugins/{file}", s.handleGetPlugin)
	s.mux.HandleFunc("GET /api/plugins/by-id/{id}", s.handleGetPluginByID)
	// 兜底鉴权路由的替身：任何落到它身上的请求都是**路由漏了**。
	s.mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "FELL-THROUGH-TO-AUTH", http.StatusUnauthorized)
	})

	for _, tc := range []struct {
		path     string
		wantType string
	}{
		{"/api/plugins", "application/json"},
		{"/api/plugins/", "application/json"},
		{"/api/plugins/dev.vantaloom.sample.vtlx", "application/zip"},
		{"/api/plugins/by-id/dev.vantaloom.sample", "application/json"},
	} {
		rec := httptest.NewRecorder()
		// ServeHTTP 会给每个请求预设 application/json；这里照做，好让
		// 「.vtlx 那条必须把 Content-Type 改成 application/zip」被真的验到。
		rec.Header().Set("Content-Type", "application/json")
		s.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: 状态码 = %d，正文 %s", tc.path, rec.Code, rec.Body.String())
		}
		if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, tc.wantType) {
			t.Fatalf("%s: Content-Type = %q，期望前缀 %q", tc.path, ct, tc.wantType)
		}
	}

	// 下载回来的必须是真的那个包（字节逐一相同）。
	rec := httptest.NewRecorder()
	s.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/plugins/dev.vantaloom.sample.vtlx", nil))
	want, err := os.ReadFile(filepath.Join(dir, "dev.vantaloom.sample.vtlx"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(rec.Body.Bytes(), want) {
		t.Fatalf("下载到的字节与磁盘上的包不一致（%d vs %d 字节）", rec.Body.Len(), len(want))
	}
	if etag := rec.Header().Get("ETag"); !strings.Contains(etag, sha256OfFile(t, filepath.Join(dir, "dev.vantaloom.sample.vtlx"))) {
		t.Fatalf("ETag 应当带内容哈希，得到 %q", etag)
	}
}

// {file} 是不可信输入：穿越、分隔符、错后缀一律挡掉；不存在 → 404。
func TestPluginDownloadRejectsBadNames(t *testing.T) {
	dir := t.TempDir()
	s := &Server{pluginsDir: dir, pluginCache: newPluginCatalogCache()}
	for _, tc := range []struct {
		file string
		want int
	}{
		{"../../etc/passwd.vtlx", http.StatusBadRequest},
		{"..\\secret.vtlx", http.StatusBadRequest},
		{"a/b.vtlx", http.StatusBadRequest},
		{"plugin.json", http.StatusBadRequest},
		{".vtlx", http.StatusBadRequest},
		{"", http.StatusBadRequest},
		{"missing.vtlx", http.StatusNotFound},
	} {
		r := httptest.NewRequest(http.MethodGet, "/api/plugins/x", nil)
		r.SetPathValue("file", tc.file)
		w := httptest.NewRecorder()
		s.handleGetPlugin(w, r)
		if w.Code != tc.want {
			t.Fatalf("file=%q: 状态码 = %d，期望 %d", tc.file, w.Code, tc.want)
		}
	}
}

// 缓存判据是 (体积, mtime)：包换过之后索引必须跟着变，不能继续回旧哈希。
func TestPluginCatalogCacheInvalidatesOnChange(t *testing.T) {
	dir := t.TempDir()
	path := writeTestVtlx(t, dir, "dev.vantaloom.sample.vtlx", `{"id":"dev.vantaloom.sample","version":"1.0.0","name":"旧","runtime":"js","entry":"index.js"}`)
	s := &Server{pluginsDir: dir, pluginCache: newPluginCatalogCache()}

	first := s.buildPluginCatalog("https://hub.example")
	if first[0].Name != "旧" {
		t.Fatalf("Name = %q", first[0].Name)
	}

	writeTestVtlx(t, dir, "dev.vantaloom.sample.vtlx", `{"id":"dev.vantaloom.sample","version":"2.0.0","name":"新","runtime":"js","entry":"index.js"}`)
	// 两次写入可能落在同一个 mtime 刻度里，而「旧」「新」等长、体积也相同——把 mtime 显式推后，
	// 测的是「换包后失效」，不是文件系统的时间精度（全量并行下曾偶发失败）。
	later := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(path, later, later); err != nil {
		t.Fatal(err)
	}
	second := s.buildPluginCatalog("https://hub.example")
	if second[0].Name != "新" || second[0].Version != "2.0.0" {
		t.Fatalf("包换过之后索引没跟着变: %+v", second[0])
	}
	if second[0].SHA256 == first[0].SHA256 {
		t.Fatal("包换过之后 sha256 应当变")
	}
	if want := sha256OfFile(t, path); second[0].SHA256 != want {
		t.Fatalf("sha256 = %s，磁盘上是 %s", second[0].SHA256, want)
	}
}

// writeTestVtlxFiles 造一个带任意文件的 .vtlx。
func writeTestVtlxFiles(t *testing.T, dir, file string, files map[string]string) {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip create %s: %v", name, err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatalf("zip write %s: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, file), buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

// 市场字段：market.json 给分类 / 平台 / 更新说明，权限原样透传，工具风险缺省 normal。
func TestPluginCatalogMarketFields(t *testing.T) {
	dir := t.TempDir()
	writeTestVtlxFiles(t, dir, "dev.vantaloom.desk.vtlx", map[string]string{
		"plugin.json": `{"id":"dev.vantaloom.desk","version":"1.0.0","name":"桌面","runtime":"mcp",
		  "mcp":{"command":"bin/x.exe"},"permissions":{"process":true},
		  "tools":[{"name":"a_snapshot","risk":"safe"},{"name":"a_click","risk":"risky"},{"name":"a_misc"}],
		  "sharing":{"shareable":true,"exports":["tools"]}}`,
		"market.json": `{"category":"自动化","tags":["桌面"],"platforms":["Windows","beos","windows"],
		  "summary":"一句话","changelog":[{"version":"1.0.0","notes":"首发"}]}`,
	})
	writeTestVtlxFiles(t, dir, "dev.vantaloom.chan.vtlx", map[string]string{
		"plugin.json": `{"id":"dev.vantaloom.chan","version":"2.0.0","name":"渠道","runtime":"js","entry":"index.js",
		  "modelProviders":[{"id":"p"}]}`,
	})
	writeTestVtlxFiles(t, dir, "dev.vantaloom.bad.vtlx", map[string]string{
		"plugin.json": `{"id":"dev.vantaloom.bad","version":"1.0.0","name":"坏元数据","runtime":"js","entry":"index.js","tools":[{"name":"t"}]}`,
		"market.json": `{not json`,
	})
	s := &Server{pluginsDir: dir, pluginCache: newPluginCatalogCache()}
	byID := map[string]pluginCatalogItem{}
	for _, item := range s.buildPluginCatalog("https://hub.example") {
		byID[item.ID] = item
	}

	desk := byID["dev.vantaloom.desk"]
	if desk.Category != "自动化" || desk.Summary != "一句话" || len(desk.Changelog) != 1 {
		t.Fatalf("market.json 没读进来：%+v", desk)
	}
	if strings.Join(desk.Platforms, ",") != "windows" {
		t.Fatalf("平台应只留认得的并去重，得到 %v", desk.Platforms)
	}
	if !desk.Shareable {
		t.Fatal("sharing.shareable 应当透出")
	}
	if string(desk.PermissionDetails) != `{"process":true}` {
		t.Fatalf("权限应原样透传，得到 %s", desk.PermissionDetails)
	}
	risks := map[string]string{}
	for _, r := range desk.ToolRisks {
		risks[r.Name] = r.Risk
	}
	if risks["a_snapshot"] != "safe" || risks["a_click"] != "risky" || risks["a_misc"] != "normal" {
		t.Fatalf("工具风险不对：%v", risks)
	}
	if desk.UpdatedAt == "" {
		t.Fatal("应当带 updatedAt")
	}

	if got := byID["dev.vantaloom.chan"].Category; got != "模型渠道" {
		t.Fatalf("没有 market.json 时应按清单推分类，得到 %q", got)
	}
	bad := byID["dev.vantaloom.bad"]
	if bad.Error != "" || bad.Warning == "" || bad.Category != "工具" {
		t.Fatalf("market.json 坏了：包照样能装（Error 空）、Warning 说明问题、分类退回推出来的，得到 %+v", bad)
	}
}

// 按 id 查：有就回那一条，没有 404。
func TestPluginByID(t *testing.T) {
	dir := t.TempDir()
	writeTestVtlx(t, dir, "dev.vantaloom.sample.vtlx", `{"id":"dev.vantaloom.sample","version":"1.4.0","name":"S","runtime":"js","entry":"index.js"}`)
	s := &Server{pluginsDir: dir, pluginCache: newPluginCatalogCache()}
	for _, tc := range []struct {
		id   string
		want int
	}{{"dev.vantaloom.sample", http.StatusOK}, {"nope", http.StatusNotFound}} {
		r := httptest.NewRequest(http.MethodGet, "/api/plugins/by-id/x", nil)
		r.SetPathValue("id", tc.id)
		w := httptest.NewRecorder()
		s.handleGetPluginByID(w, r)
		if w.Code != tc.want {
			t.Fatalf("id=%q: 状态码 %d，期望 %d", tc.id, w.Code, tc.want)
		}
		if tc.want == http.StatusOK {
			var item pluginCatalogItem
			if err := json.Unmarshal(w.Body.Bytes(), &item); err != nil || item.Version != "1.4.0" {
				t.Fatalf("回包不对：%s", w.Body.String())
			}
		}
	}
}

// 示例插件住 <pluginsDir>/examples：不进 /api/plugins（插件市场与官网插件页读它），
// 由 /api/plugin-examples 单独列出与下载。
func TestPluginExamplesAreSeparate(t *testing.T) {
	dir := t.TempDir()
	writeTestVtlx(t, dir, "dev.vantaloom.useful.vtlx", `{"id":"dev.vantaloom.useful","version":"1.0.0","name":"有用","runtime":"js","entry":"index.js"}`)
	examples := filepath.Join(dir, "examples")
	if err := os.MkdirAll(examples, 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestVtlx(t, examples, "dev.vantaloom.demo.vtlx", `{"id":"dev.vantaloom.demo","version":"1.0.0","name":"示例","runtime":"js","entry":"index.js"}`)

	mux := http.NewServeMux()
	s := &Server{mux: mux, pluginsDir: dir, pluginCache: newPluginCatalogCache()}
	mux.HandleFunc("GET /api/plugins", s.handleListPlugins)
	mux.HandleFunc("GET /api/plugin-examples", s.handleListPluginExamples)
	mux.HandleFunc("GET /api/plugin-examples/{file}", s.handleGetPluginExample)

	ids := func(path string) []string {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		var payload struct {
			Plugins []pluginCatalogItem `json:"plugins"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &payload)
		out := []string{}
		for _, p := range payload.Plugins {
			out = append(out, p.ID+"|"+p.InstallURL)
		}
		return out
	}
	if got := ids("/api/plugins"); len(got) != 1 || !strings.HasPrefix(got[0], "dev.vantaloom.useful|") {
		t.Fatalf("官方索引里不该有示例：%v", got)
	}
	got := ids("/api/plugin-examples")
	if len(got) != 1 || !strings.HasPrefix(got[0], "dev.vantaloom.demo|") || !strings.HasSuffix(got[0], "/api/plugin-examples/dev.vantaloom.demo.vtlx") {
		t.Fatalf("示例索引不对：%v", got)
	}
	rec := httptest.NewRecorder()
	rec.Header().Set("Content-Type", "application/json")
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/plugin-examples/dev.vantaloom.demo.vtlx", nil))
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/zip") {
		t.Fatalf("示例包下载：%d %s", rec.Code, rec.Header().Get("Content-Type"))
	}
}
