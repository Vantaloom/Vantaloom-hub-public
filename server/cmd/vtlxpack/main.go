// vtlxpack —— 把一个插件源目录打成 Hub 托管用的 `.vtlx` 包。
//
// `.vtlx` 就是一个 zip，**根部**放 plugin.json（本机安装器 installVtlx 解包后
// 直接 open <stage>/plugin.json，套了一层目录的包会被它拒掉）。所以这个工具做的
// 事很少：把源目录的内容放进 zip 的根、算 sha256、顺手把清单里那些「装的时候才
// 会报」的错提前报出来。
//
// 用法：
//
//	go run ./cmd/vtlxpack -out ./plugins <插件源目录>...
//	go run ./cmd/vtlxpack -out ./plugins -check ./plugins   # 只核对已有包
//
// 输出文件名是 `<清单里的 id>.vtlx`，不是源目录名——目录叫什么是作者的自由，
// 而 id 是安装地址里那一段，它必须与包里的清单一致。
//
// ## 为什么要**可复现**
//
// zip 里每个条目的时间戳钉死在 zip 纪元（1980-01-01 UTC），条目按路径排序。于是
// 「内容没变 → 打出来的字节一模一样 → sha256 一模一样」。不这么做的话，每次重打
// 包都会产生一个内容相同但哈希不同的文件，git 上是一堆无意义的二进制变更，而
// 「这个包到底改了没有」就再也看不出来了。
//
// ## 校验做到哪一步
//
// 这里做的是**结构性**校验：id 形状、版本号、runtime 取值、entry 在不在包里。
// 权威校验在本机安装那一刻由 apps/api 的 Manifest.Validate 做（那是另一个仓、
// 另一个 Go 模块，这里不可能也不应该复制它的全部规则）。这里挡的是「打包时就能
// 看出来的错」——尤其是 runtime=remote：它在 Validate 层合法，却在
// ParseManifestForHost（也就是下载安装这条路）被硬拒，所以一个 remote 包能被打出来、
// 能被托管、能被粘贴，然后在用户点安装的那一刻失败。那种错要在这里就死。
package main

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// zipEpoch 是钉死的条目时间戳（MS-DOS zip 时间的下界）。见上文「为什么要可复现」。
var zipEpoch = time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC)

// idPattern 与主仓 plugins.idPattern 逐字一致：反域名式小写标识。
var idPattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)*$`)

// validRuntimes 是**下载安装这条路**允许的 runtime 取值。
// 刻意不含 "remote"：它在清单校验层合法，但 ParseManifestForHost 硬拒——一个
// runtime=remote 的包就是一个装不上的包，别让它离开这台机器。
var validRuntimes = map[string]bool{
	"js": true, "sidecar-stdio": true, "sidecar-http": true, "mcp": true,
}

// skipNames 是不该进包的邻居。
var skipNames = map[string]bool{
	".git": true, ".DS_Store": true, "Thumbs.db": true, "node_modules": true,
	".gitignore": true, "desktop.ini": true,
}

// packManifest 是打包侧要看的那几个清单字段（宽松读法，其余字段一概不管）。
type packManifest struct {
	ID             string `json:"id"`
	Version        string `json:"version"`
	Name           string `json:"name"`
	Description    string `json:"description"`
	Runtime        string `json:"runtime"`
	Entry          string `json:"entry"`
	MinHostVersion string `json:"minHostVersion"`
}

func main() {
	out := flag.String("out", "plugins", "输出目录（打好的 .vtlx 放这里）")
	check := flag.Bool("check", false, "只核对：把参数当成装着 .vtlx 的目录，逐个打印 id/版本/体积/sha256，不写任何文件")
	flag.Parse()

	args := flag.Args()
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "用法: vtlxpack [-out <目录>] <插件源目录>...")
		fmt.Fprintln(os.Stderr, "      vtlxpack -check <托管目录>")
		os.Exit(2)
	}

	if *check {
		if err := checkDirs(args); err != nil {
			fmt.Fprintln(os.Stderr, "核对失败:", err)
			os.Exit(1)
		}
		return
	}

	if err := os.MkdirAll(*out, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, "创建输出目录失败:", err)
		os.Exit(1)
	}
	failed := 0
	for _, src := range args {
		res, err := PackDir(src, *out)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", src, err)
			failed++
			continue
		}
		fmt.Printf("%-40s %-10s %8d bytes  sha256=%s\n", res.ID, res.Version, res.Bytes, res.SHA256)
	}
	if failed > 0 {
		fmt.Fprintf(os.Stderr, "%d 个插件打包失败\n", failed)
		os.Exit(1)
	}
}

// PackResult 是一次成功打包的结果。
type PackResult struct {
	ID      string
	Version string
	Path    string
	Bytes   int64
	SHA256  string
}

// PackDir 校验并打包一个插件源目录，写出 <outDir>/<id>.vtlx。
func PackDir(srcDir, outDir string) (PackResult, error) {
	info, err := os.Stat(srcDir)
	if err != nil || !info.IsDir() {
		return PackResult{}, fmt.Errorf("不是一个目录")
	}
	raw, err := os.ReadFile(filepath.Join(srcDir, "plugin.json"))
	if err != nil {
		return PackResult{}, fmt.Errorf("缺少根部 plugin.json")
	}
	var m packManifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return PackResult{}, fmt.Errorf("plugin.json 不是合法 JSON: %w", err)
	}
	if err := validateForPacking(m, srcDir); err != nil {
		return PackResult{}, err
	}

	files, err := collectFiles(srcDir)
	if err != nil {
		return PackResult{}, err
	}
	dest := filepath.Join(outDir, m.ID+".vtlx")
	if err := writeVtlx(dest, srcDir, files); err != nil {
		return PackResult{}, err
	}
	st, err := os.Stat(dest)
	if err != nil {
		return PackResult{}, err
	}
	sum, err := fileSHA256(dest)
	if err != nil {
		return PackResult{}, err
	}
	return PackResult{ID: m.ID, Version: m.Version, Path: dest, Bytes: st.Size(), SHA256: sum}, nil
}

// validateForPacking 做结构性校验（见文件头「校验做到哪一步」）。
func validateForPacking(m packManifest, srcDir string) error {
	if !idPattern.MatchString(m.ID) || len(m.ID) > 128 {
		return fmt.Errorf("id 非法（应为反域名式小写标识）: %q", m.ID)
	}
	if err := checkVersion(m.Version); err != nil {
		return fmt.Errorf("version 非法: %w", err)
	}
	if m.MinHostVersion != "" {
		if err := checkVersion(m.MinHostVersion); err != nil {
			return fmt.Errorf("minHostVersion 非法: %w", err)
		}
	}
	if strings.TrimSpace(m.Name) == "" || len(m.Name) > 200 {
		return fmt.Errorf("name 不能为空且不超过 200 字")
	}
	if len(m.Description) > 2000 {
		return fmt.Errorf("description 过长（%d > 2000）", len(m.Description))
	}
	if !validRuntimes[m.Runtime] {
		if m.Runtime == "remote" {
			return fmt.Errorf(`runtime="remote" 的包装不上（ParseManifestForHost 硬拒），不要托管它`)
		}
		return fmt.Errorf("runtime 非法（应为 js|sidecar-stdio|sidecar-http|mcp）: %q", m.Runtime)
	}
	entry := strings.TrimSpace(m.Entry)
	if entry == "" {
		if m.Runtime != "mcp" {
			return fmt.Errorf("runtime=%s 必须提供 entry", m.Runtime)
		}
		return nil
	}
	// entry 必须是包内相对路径，而且文件真的在。安装时 commit() 会 stat 它，
	// 这里提前 stat 一次，把「装到一半才说缺入口文件」变成打包时的一行错误。
	if filepath.IsAbs(entry) || strings.Contains(entry, "..") || strings.ContainsAny(entry, `:`) {
		return fmt.Errorf("entry 路径非法: %q", entry)
	}
	if st, err := os.Stat(filepath.Join(srcDir, filepath.FromSlash(entry))); err != nil || st.IsDir() {
		return fmt.Errorf("入口文件不存在: %s", entry)
	}
	return nil
}

// checkVersion 是主仓 ParseVersion 的等价结构性检查（最多三段数字 + 可选预发布/构建段）。
func checkVersion(s string) error {
	s = strings.TrimSpace(s)
	if s == "" {
		return fmt.Errorf("版本号为空")
	}
	s = strings.TrimPrefix(s, "v")
	core := s
	if i := strings.IndexByte(core, '-'); i >= 0 {
		core = core[:i]
	}
	if j := strings.IndexByte(core, '+'); j >= 0 {
		core = core[:j]
	}
	parts := strings.Split(core, ".")
	if len(parts) > 3 {
		return fmt.Errorf("段数过多: %q", s)
	}
	for _, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return fmt.Errorf("段非法: %q", s)
		}
	}
	return nil
}

// collectFiles 列出要进包的相对路径（斜杠形式），排好序。
// 符号链接一律拒绝——安装器也拒，在这里死掉比在用户那里死掉好。
func collectFiles(srcDir string) ([]string, error) {
	var out []string
	err := filepath.WalkDir(srcDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, rerr := filepath.Rel(srcDir, p)
		if rerr != nil {
			return rerr
		}
		if rel == "." {
			return nil
		}
		if skipNames[d.Name()] {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return fmt.Errorf("包含符号链接（安装器不接受）: %s", rel)
		}
		out = append(out, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("目录是空的")
	}
	sort.Strings(out)
	return out, nil
}

// writeVtlx 写出可复现的 zip：条目顺序固定、时间戳固定、权限位固定。
//
// 刻意**不写目录条目**：安装器解包时自己 MkdirAll，多写的目录条目只是无谓的
// 不确定性来源（遍历顺序会影响它们的位置）。
func writeVtlx(dest, srcDir string, files []string) error {
	tmp := dest + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(f)
	for _, rel := range files {
		hdr := &zip.FileHeader{
			Name:     path.Clean(rel),
			Method:   zip.Deflate,
			Modified: zipEpoch,
		}
		// 固定 0644：安装器的 writeCapped 一律以 0644 落地，zip 里的模式位对
		// 普通文件根本不被读（只有符号链接位会被检查），所以把它钉死换确定性。
		hdr.SetMode(0o644)
		w, werr := zw.CreateHeader(hdr)
		if werr != nil {
			zw.Close()
			f.Close()
			os.Remove(tmp)
			return werr
		}
		src, oerr := os.Open(filepath.Join(srcDir, filepath.FromSlash(rel)))
		if oerr != nil {
			zw.Close()
			f.Close()
			os.Remove(tmp)
			return oerr
		}
		_, cerr := io.Copy(w, src)
		src.Close()
		if cerr != nil {
			zw.Close()
			f.Close()
			os.Remove(tmp)
			return cerr
		}
	}
	if err := zw.Close(); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	// 原子替换：半个包留在托管目录里会被索引当成坏包列出来。
	return os.Rename(tmp, dest)
}

// checkDirs 把参数当成托管目录，逐个 .vtlx 打印它的 id/版本/体积/sha256。
// 这是「网页上显示的校验和对不对」的人工核对入口，也是部署后的自检。
func checkDirs(dirs []string) error {
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return err
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".vtlx") {
				continue
			}
			p := filepath.Join(dir, e.Name())
			st, serr := os.Stat(p)
			if serr != nil {
				return serr
			}
			sum, herr := fileSHA256(p)
			if herr != nil {
				return herr
			}
			id, version := "?", "?"
			if m, merr := readPackedManifest(p); merr == nil {
				id, version = m.ID, m.Version
				if id+".vtlx" != e.Name() {
					return fmt.Errorf("%s: 文件名与清单 id 不一致（清单说 %q）", e.Name(), id)
				}
			} else {
				return fmt.Errorf("%s: %w", e.Name(), merr)
			}
			fmt.Printf("%-40s %-10s %8d bytes  sha256=%s\n", id, version, st.Size(), sum)
		}
	}
	return nil
}

// readPackedManifest 从一个已经打好的 .vtlx 里取根部 plugin.json。
func readPackedManifest(vtlxPath string) (packManifest, error) {
	zr, err := zip.OpenReader(vtlxPath)
	if err != nil {
		return packManifest{}, fmt.Errorf("zip 打不开: %w", err)
	}
	defer zr.Close()
	for _, zf := range zr.File {
		if zf.Name != "plugin.json" {
			continue
		}
		rc, oerr := zf.Open()
		if oerr != nil {
			return packManifest{}, oerr
		}
		raw, rerr := io.ReadAll(rc)
		rc.Close()
		if rerr != nil {
			return packManifest{}, rerr
		}
		var m packManifest
		if jerr := json.Unmarshal(raw, &m); jerr != nil {
			return packManifest{}, jerr
		}
		return m, nil
	}
	return packManifest{}, fmt.Errorf("包里没有根部 plugin.json")
}

func fileSHA256(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
