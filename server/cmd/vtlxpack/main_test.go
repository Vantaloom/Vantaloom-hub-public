package main

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeSrc 造一个插件源目录。
func writeSrc(t *testing.T, manifest string, extra map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, body := range extra {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

const okManifest = `{
  "id": "dev.vantaloom.sample",
  "version": "1.0.0",
  "name": "示例",
  "runtime": "js",
  "entry": "index.js"
}`

// plugin.json 必须落在 zip 的**根部**：安装器 installVtlx 解包后直接
// open <stage>/plugin.json，套了一层目录的包会被它拒掉。
func TestPackPutsManifestAtZipRoot(t *testing.T) {
	src := writeSrc(t, okManifest, map[string]string{
		"index.js":       "// x\n",
		"lib/helper.js":  "// y\n",
		".DS_Store":      "junk",
		"node_modules/a": "junk",
	})
	out := t.TempDir()
	res, err := PackDir(src, out)
	if err != nil {
		t.Fatalf("打包失败: %v", err)
	}
	// 输出文件名取自清单 id，不是源目录名。
	if filepath.Base(res.Path) != "dev.vantaloom.sample.vtlx" {
		t.Fatalf("输出文件名 = %s", filepath.Base(res.Path))
	}

	zr, err := zip.OpenReader(res.Path)
	if err != nil {
		t.Fatalf("打出来的包不是合法 zip: %v", err)
	}
	defer zr.Close()
	names := map[string]bool{}
	for _, f := range zr.File {
		names[f.Name] = true
	}
	for _, want := range []string{"plugin.json", "index.js", "lib/helper.js"} {
		if !names[want] {
			t.Fatalf("包里缺少 %s（实际条目: %v）", want, names)
		}
	}
	for _, junk := range []string{".DS_Store", "node_modules/a"} {
		if names[junk] {
			t.Fatalf("垃圾文件 %s 不该进包", junk)
		}
	}
}

// 可复现：内容没变，打两次的字节必须完全一样。
//
// 不这么做的话每次重打包都产生一个内容相同但哈希不同的文件——git 上是一堆无意义
// 的二进制变更，而「这个包到底改了没有」就再也看不出来了。
func TestPackIsReproducible(t *testing.T) {
	src := writeSrc(t, okManifest, map[string]string{"index.js": "// x\n"})
	a, err := PackDir(src, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// 动一下源文件的 mtime：可复现的判据是内容，不是时间戳。
	touch := filepath.Join(src, "index.js")
	if err := os.Chtimes(touch, zipEpoch, zipEpoch); err != nil {
		t.Fatal(err)
	}
	b, err := PackDir(src, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if a.SHA256 != b.SHA256 {
		t.Fatalf("两次打包的 sha256 不一致: %s vs %s", a.SHA256, b.SHA256)
	}
	if a.Bytes != b.Bytes {
		t.Fatalf("两次打包的体积不一致: %d vs %d", a.Bytes, b.Bytes)
	}
}

// 打包时就能看出来的错必须在打包时死掉，而不是等用户点安装那一刻。
func TestPackRejectsBadManifests(t *testing.T) {
	cases := []struct {
		name     string
		manifest string
		extra    map[string]string
		wantSub  string
	}{
		{
			// 最要紧的一条：runtime=remote 在 Manifest.Validate 层合法，却在
			// ParseManifestForHost（下载安装这条路）被硬拒。托管它等于发一个
			// 装不上的包。
			name:     "remote 运行时",
			manifest: `{"id":"a.b","version":"1.0.0","name":"x","runtime":"remote"}`,
			wantSub:  "remote",
		},
		{
			name:     "未知运行时",
			manifest: `{"id":"a.b","version":"1.0.0","name":"x","runtime":"wasm","entry":"i.js"}`,
			extra:    map[string]string{"i.js": ""},
			wantSub:  "runtime 非法",
		},
		{
			name:     "id 非法",
			manifest: `{"id":"Not_An_ID","version":"1.0.0","name":"x","runtime":"js","entry":"i.js"}`,
			extra:    map[string]string{"i.js": ""},
			wantSub:  "id 非法",
		},
		{
			name:     "版本号非法",
			manifest: `{"id":"a.b","version":"一点零","name":"x","runtime":"js","entry":"i.js"}`,
			extra:    map[string]string{"i.js": ""},
			wantSub:  "version 非法",
		},
		{
			name:     "缺 entry",
			manifest: `{"id":"a.b","version":"1.0.0","name":"x","runtime":"js"}`,
			wantSub:  "必须提供 entry",
		},
		{
			// 入口文件不在包里 → 安装时 commit() 会报「插件包缺少入口文件」。
			// 提前 stat 一次，把那个错挪到打包时。
			name:     "入口文件不存在",
			manifest: `{"id":"a.b","version":"1.0.0","name":"x","runtime":"js","entry":"missing.js"}`,
			wantSub:  "入口文件不存在",
		},
		{
			name:     "entry 穿越",
			manifest: `{"id":"a.b","version":"1.0.0","name":"x","runtime":"js","entry":"../evil.js"}`,
			wantSub:  "entry 路径非法",
		},
		{
			name:     "清单不是 JSON",
			manifest: `{这不是 JSON`,
			wantSub:  "不是合法 JSON",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			src := writeSrc(t, tc.manifest, tc.extra)
			out := t.TempDir()
			_, err := PackDir(src, out)
			if err == nil {
				t.Fatalf("应当拒绝，却打包成功了")
			}
			if !strings.Contains(err.Error(), tc.wantSub) {
				t.Fatalf("错误信息 = %q，期望包含 %q", err.Error(), tc.wantSub)
			}
			// 拒绝之后输出目录里不该留下任何东西（半个包会被索引当成坏包列出来）。
			entries, _ := os.ReadDir(out)
			if len(entries) != 0 {
				t.Fatalf("拒绝之后输出目录不该有残留: %v", entries)
			}
		})
	}
}

// runtime=mcp 可以没有 entry（它连出去，不带载荷）。
func TestPackAllowsMCPWithoutEntry(t *testing.T) {
	src := writeSrc(t, `{"id":"a.b","version":"1.0.0","name":"x","runtime":"mcp"}`, nil)
	if _, err := PackDir(src, t.TempDir()); err != nil {
		t.Fatalf("mcp 清单不该被拒: %v", err)
	}
}

// -check 模式：文件名与清单 id 对不上要报错（安装地址里那一段就是 id）。
func TestCheckDetectsFilenameIDMismatch(t *testing.T) {
	src := writeSrc(t, okManifest, map[string]string{"index.js": "// x\n"})
	dir := t.TempDir()
	res, err := PackDir(src, dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := checkDirs([]string{dir}); err != nil {
		t.Fatalf("刚打出来的包应当通过核对: %v", err)
	}
	if err := os.Rename(res.Path, filepath.Join(dir, "renamed.vtlx")); err != nil {
		t.Fatal(err)
	}
	err = checkDirs([]string{dir})
	if err == nil || !strings.Contains(err.Error(), "与清单 id 不一致") {
		t.Fatalf("改名之后应当报不一致，得到: %v", err)
	}
}
