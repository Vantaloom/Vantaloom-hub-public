package updater

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Version 是当前编译出的 vantaloom-hub 版本号（发布构建通过 -ldflags 覆盖）。
var Version = "0.25.0"

// DefaultRepo 是 Hub 公开二进制与安装脚本分发的 GitHub 仓库。
const DefaultRepo = "Vantaloom/Vantaloom-hub-public"

// ExitCodeUpdateRestart 是子进程通知常驻守护进程“立即拉起新二进制”的约定退出码。
const ExitCodeUpdateRestart = 42

const maxArchiveBytes = 128 << 20 // 128 MiB 上限

// BuiltinMirrors 提供国内服务器无代理环境下的 GitHub Release 镜像前缀回退链。
var BuiltinMirrors = []string{
	"https://ghfast.top/",
	"https://gh-proxy.com/",
}

type ReleaseInfo struct {
	CurrentVersion string `json:"currentVersion"`
	LatestVersion  string `json:"latestVersion"`
	TagName        string `json:"tagName"`
	HasUpdate      bool   `json:"hasUpdate"`
	AssetName      string `json:"assetName"`
	AssetURL       string `json:"assetUrl"`
	ChecksumsURL   string `json:"checksumsUrl"`
	PublishedAt    string `json:"publishedAt,omitempty"`
	ReleaseNotes   string `json:"releaseNotes,omitempty"`
	MirrorUsed     string `json:"mirrorUsed,omitempty"`
}

type Options struct {
	Repo       string
	APIBaseURL string // 单测覆盖用；生产留空走 https://api.github.com
	WebBaseURL string // 单测覆盖用；生产留空走 https://github.com
	MirrorURL  string // 可选优先镜像前缀，例如 https://ghfast.top/
	OS         string
	Arch       string
	HTTPClient *http.Client
}

func (o Options) withDefaults() Options {
	if o.Repo == "" {
		o.Repo = DefaultRepo
	}
	if o.APIBaseURL == "" {
		o.APIBaseURL = "https://api.github.com"
	}
	if o.WebBaseURL == "" {
		o.WebBaseURL = "https://github.com"
	}
	if o.OS == "" {
		o.OS = runtime.GOOS
	}
	if o.Arch == "" {
		o.Arch = runtime.GOARCH
	}
	if o.HTTPClient == nil {
		o.HTTPClient = &http.Client{Timeout: 25 * time.Second}
	}
	return o
}

// ExpectedAssetName 返回当前平台标准发布压缩包文件名。
func ExpectedAssetName(goos, goarch string) string {
	ext := "tar.gz"
	if goos == "windows" {
		ext = "zip"
	}
	return fmt.Sprintf("vantaloom-hub_%s_%s.%s", goos, goarch, ext)
}

func NormalizeVersion(v string) string {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(v, "v")
	v = strings.TrimPrefix(v, "V")
	return v
}

// CompareSemver 比较两个 x.y.z 版本号：a > b 返回 1，a < b 返回 -1，相等返回 0。
func CompareSemver(a, b string) int {
	pa := strings.Split(strings.SplitN(NormalizeVersion(a), "-", 2)[0], ".")
	pb := strings.Split(strings.SplitN(NormalizeVersion(b), "-", 2)[0], ".")
	for i := 0; i < 3; i++ {
		var va, vb int
		if i < len(pa) {
			_, _ = fmt.Sscanf(pa[i], "%d", &va)
		}
		if i < len(pb) {
			_, _ = fmt.Sscanf(pb[i], "%d", &vb)
		}
		if va > vb {
			return 1
		}
		if va < vb {
			return -1
		}
	}
	return 0
}

func applyMirror(mirrorPrefix, targetURL string) string {
	m := strings.TrimSpace(mirrorPrefix)
	if m == "" {
		return targetURL
	}
	if !strings.HasSuffix(m, "/") {
		m += "/"
	}
	if strings.HasPrefix(targetURL, m) {
		return targetURL
	}
	return m + targetURL
}

func candidateMirrors(preferred string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, 4)
	add := func(m string) {
		m = strings.TrimSpace(m)
		if !seen[m] {
			seen[m] = true
			out = append(out, m)
		}
	}
	if strings.TrimSpace(preferred) != "" {
		add(preferred)
	}
	add("") // 官方源
	for _, m := range BuiltinMirrors {
		add(m)
	}
	return out
}

type ghReleaseResp struct {
	TagName     string `json:"tag_name"`
	Body        string `json:"body"`
	PublishedAt string `json:"published_at"`
	Assets      []struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
	} `json:"assets"`
}

// CheckLatest 查询 GitHub Releases 最新版本；若直连受阻自动尝试国内镜像回退。
func CheckLatest(ctx context.Context, opts Options) (*ReleaseInfo, error) {
	opts = opts.withDefaults()
	assetName := ExpectedAssetName(opts.OS, opts.Arch)

	// 单测自定义源时不拼公网镜像前缀
	mirrors := candidateMirrors(opts.MirrorURL)
	if !strings.HasPrefix(opts.APIBaseURL, "https://api.github.com") {
		mirrors = []string{strings.TrimSpace(opts.MirrorURL)}
	}

	var lastErr error
	for _, mirror := range mirrors {
		info, err := checkViaAPI(ctx, opts, assetName, mirror)
		if err == nil {
			return info, nil
		}
		lastErr = err
		// API 限流或被阻断时，尝试通过 /releases/latest 302 跳转解析 tag
		if info2, err2 := checkViaRedirect(ctx, opts, assetName, mirror); err2 == nil {
			return info2, nil
		}
	}
	if lastErr == nil {
		lastErr = errors.New("unable to query latest release")
	}
	return nil, lastErr
}

func checkViaAPI(ctx context.Context, opts Options, assetName, mirror string) (*ReleaseInfo, error) {
	apiURL := fmt.Sprintf("%s/repos/%s/releases/latest", strings.TrimRight(opts.APIBaseURL, "/"), opts.Repo)
	reqURL := applyMirror(mirror, apiURL)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "vantaloom-hub/"+Version)

	resp, err := opts.HTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return &ReleaseInfo{
			CurrentVersion: Version,
			LatestVersion:  Version,
			TagName:        "v" + NormalizeVersion(Version),
			HasUpdate:      false,
			AssetName:      assetName,
			MirrorUsed:     mirror,
		}, nil
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("release api HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, err
	}
	var gh ghReleaseResp
	if err := json.Unmarshal(body, &gh); err != nil {
		return nil, err
	}
	if gh.TagName == "" {
		return nil, errors.New("empty release tag_name")
	}

	var assetURL, checksumsURL string
	for _, a := range gh.Assets {
		switch a.Name {
		case assetName:
			assetURL = a.BrowserDownloadURL
		case "checksums.txt", "SHA256SUMS":
			checksumsURL = a.BrowserDownloadURL
		}
	}
	baseDownload := fmt.Sprintf("%s/%s/releases/download/%s", strings.TrimRight(opts.WebBaseURL, "/"), opts.Repo, gh.TagName)
	if assetURL == "" {
		assetURL = baseDownload + "/" + assetName
	}
	if checksumsURL == "" {
		checksumsURL = baseDownload + "/checksums.txt"
	}

	latestVer := NormalizeVersion(gh.TagName)
	return &ReleaseInfo{
		CurrentVersion: NormalizeVersion(Version),
		LatestVersion:  latestVer,
		TagName:        gh.TagName,
		HasUpdate:      CompareSemver(latestVer, Version) > 0,
		AssetName:      assetName,
		AssetURL:       assetURL,
		ChecksumsURL:   checksumsURL,
		PublishedAt:    gh.PublishedAt,
		ReleaseNotes:   gh.Body,
		MirrorUsed:     mirror,
	}, nil
}

func checkViaRedirect(ctx context.Context, opts Options, assetName, mirror string) (*ReleaseInfo, error) {
	latestPage := fmt.Sprintf("%s/%s/releases/latest", strings.TrimRight(opts.WebBaseURL, "/"), opts.Repo)
	noRedirect := *opts.HTTPClient
	noRedirect.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		return http.ErrUseLastResponse
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, applyMirror(mirror, latestPage), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "vantaloom-hub/"+Version)
	resp, err := noRedirect.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	loc := resp.Header.Get("Location")
	idx := strings.Index(loc, "/releases/tag/")
	if idx < 0 {
		return nil, errors.New("no release tag redirect")
	}
	tag := strings.Trim(loc[idx+len("/releases/tag/"):], "/")
	if tag == "" {
		return nil, errors.New("empty redirected tag")
	}
	baseDownload := fmt.Sprintf("%s/%s/releases/download/%s", strings.TrimRight(opts.WebBaseURL, "/"), opts.Repo, tag)
	latestVer := NormalizeVersion(tag)
	return &ReleaseInfo{
		CurrentVersion: NormalizeVersion(Version),
		LatestVersion:  latestVer,
		TagName:        tag,
		HasUpdate:      CompareSemver(latestVer, Version) > 0,
		AssetName:      assetName,
		AssetURL:       baseDownload + "/" + assetName,
		ChecksumsURL:   baseDownload + "/checksums.txt",
		MirrorUsed:     mirror,
	}, nil
}

// DownloadAndVerify 下载发布压缩包与 checksums.txt，严格校验 SHA-256（失败即阻断），解压出可执行文件字节。
func DownloadAndVerify(ctx context.Context, info *ReleaseInfo, opts Options) ([]byte, string, error) {
	opts = opts.withDefaults()
	if info == nil || info.AssetURL == "" || info.ChecksumsURL == "" {
		return nil, "", errors.New("invalid release metadata")
	}

	mirrors := candidateMirrors(opts.MirrorURL)
	if info.MirrorUsed != "" {
		mirrors = candidateMirrors(info.MirrorUsed)
	}
	if !strings.HasPrefix(info.AssetURL, "https://github.com") {
		mirrors = []string{strings.TrimSpace(opts.MirrorURL)}
	}

	var checksumBytes []byte
	var activeMirror string
	var dlErr error
	for _, m := range mirrors {
		checksumBytes, dlErr = fetchBounded(ctx, opts.HTTPClient, applyMirror(m, info.ChecksumsURL), 1<<20)
		if dlErr == nil {
			activeMirror = m
			break
		}
	}
	if dlErr != nil {
		return nil, "", fmt.Errorf("下载校验文件 checksums.txt 失败: %w", dlErr)
	}

	expectedHex, err := parseChecksumForAsset(string(checksumBytes), info.AssetName)
	if err != nil {
		return nil, "", err
	}

	var archiveBytes []byte
	for _, m := range candidateMirrors(activeMirror) {
		if !strings.HasPrefix(info.AssetURL, "https://github.com") && m != strings.TrimSpace(opts.MirrorURL) {
			continue
		}
		archiveBytes, dlErr = fetchBounded(ctx, opts.HTTPClient, applyMirror(m, info.AssetURL), maxArchiveBytes)
		if dlErr == nil {
			activeMirror = m
			break
		}
	}
	if dlErr != nil {
		return nil, "", fmt.Errorf("下载更新包 %s 失败: %w", info.AssetName, dlErr)
	}

	actualSum := sha256.Sum256(archiveBytes)
	actualHex := hex.EncodeToString(actualSum[:])
	if !strings.EqualFold(actualHex, expectedHex) {
		return nil, "", fmt.Errorf("SHA-256 校验不匹配（期望 %s，实际 %s），已拒绝安装", expectedHex, actualHex)
	}

	binBytes, err := extractBinaryFromArchive(archiveBytes, info.AssetName, opts.OS)
	if err != nil {
		return nil, "", err
	}
	if err := verifyExecutableHeader(binBytes, opts.OS); err != nil {
		return nil, "", err
	}
	return binBytes, activeMirror, nil
}

func fetchBounded(ctx context.Context, client *http.Client, rawURL string, maxBytes int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "vantaloom-hub/"+Version)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("payload exceeds %d bytes", maxBytes)
	}
	return data, nil
}

func parseChecksumForAsset(content, assetName string) (string, error) {
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		hash := strings.TrimSpace(fields[0])
		name := strings.TrimPrefix(strings.TrimSpace(fields[len(fields)-1]), "*")
		name = filepath.Base(name)
		if name == assetName && len(hash) == 64 {
			return strings.ToLower(hash), nil
		}
	}
	return "", fmt.Errorf("checksums.txt 中未找到 %s 的 SHA-256 条目", assetName)
}

func extractBinaryFromArchive(archive []byte, assetName, goos string) ([]byte, error) {
	wantNames := map[string]bool{
		"vantaloom-hub":     true,
		"vantaloom-hub.exe": true,
		"hub":               true,
		"hub.exe":           true,
	}
	if strings.HasSuffix(strings.ToLower(assetName), ".zip") || goos == "windows" && bytes.HasPrefix(archive, []byte("PK\x03\x04")) {
		zr, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
		if err != nil {
			return nil, fmt.Errorf("解析 zip 失败: %w", err)
		}
		for _, f := range zr.File {
			if f.FileInfo().IsDir() {
				continue
			}
			base := filepath.Base(f.Name)
			if !wantNames[base] {
				continue
			}
			rc, err := f.Open()
			if err != nil {
				return nil, err
			}
			data, err := io.ReadAll(io.LimitReader(rc, maxArchiveBytes))
			rc.Close()
			if err != nil {
				return nil, err
			}
			return data, nil
		}
		return nil, errors.New("更新压缩包内未找到 vantaloom-hub 可执行文件")
	}

	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, fmt.Errorf("解析 tar.gz 失败: %w", err)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		if hdr.Typeflag != tar.TypeReg {
			continue
		}
		base := filepath.Base(hdr.Name)
		if !wantNames[base] {
			continue
		}
		data, err := io.ReadAll(io.LimitReader(tr, maxArchiveBytes))
		if err != nil {
			return nil, err
		}
		return data, nil
	}
	return nil, errors.New("更新压缩包内未找到 vantaloom-hub 可执行文件")
}

func verifyExecutableHeader(bin []byte, goos string) error {
	if len(bin) < 4 {
		return errors.New("可执行文件体积异常")
	}
	switch goos {
	case "windows":
		if bin[0] != 'M' || bin[1] != 'Z' {
			return errors.New("非有效 Windows PE 可执行文件")
		}
	case "linux":
		if !bytes.HasPrefix(bin, []byte{0x7f, 'E', 'L', 'F'}) {
			return errors.New("非有效 Linux ELF 可执行文件")
		}
	case "darwin":
		magic := uint32(bin[0])<<24 | uint32(bin[1])<<16 | uint32(bin[2])<<8 | uint32(bin[3])
		switch magic {
		case 0xfeedfacf, 0xcffaedfe, 0xcafebabe, 0xbebafeca:
		default:
			return errors.New("非有效 macOS Mach-O 可执行文件")
		}
	}
	return nil
}

// ReplaceExecutable 原子替换磁盘上的当前可执行文件（Windows 下走 .old 改名腾位 + 失败自动回滚）。
func ReplaceExecutable(targetExe string, newBinary []byte) error {
	if targetExe == "" {
		var err error
		targetExe, err = os.Executable()
		if err != nil {
			return err
		}
	}
	targetExe, err := filepath.Abs(targetExe)
	if err != nil {
		return err
	}
	stagePath := targetExe + ".new"
	oldPath := targetExe + ".old"

	_ = os.Remove(stagePath)
	if err := os.WriteFile(stagePath, newBinary, 0o755); err != nil {
		return fmt.Errorf("写入新二进制失败: %w", err)
	}

	if runtime.GOOS == "windows" {
		_ = os.Remove(oldPath)
		if _, statErr := os.Stat(targetExe); statErr == nil {
			if err := os.Rename(targetExe, oldPath); err != nil {
				_ = os.Remove(stagePath)
				return fmt.Errorf("移动旧版本可执行文件失败: %w", err)
			}
		}
		if err := os.Rename(stagePath, targetExe); err != nil {
			_ = os.Rename(oldPath, targetExe)
			_ = os.Remove(stagePath)
			return fmt.Errorf("启用新版本可执行文件失败: %w", err)
		}
		// .old 若仍被当前进程句柄占用可留到下次启动清理
		_ = os.Remove(oldPath)
		return nil
	}

	if err := os.Rename(stagePath, targetExe); err != nil {
		_ = os.Remove(stagePath)
		return fmt.Errorf("原子替换可执行文件失败: %w", err)
	}
	return nil
}

// CleanupStaleOldBinary 启动时顺手清理上次 Windows 自更新遗留的 .old 文件。
func CleanupStaleOldBinary() {
	if exe, err := os.Executable(); err == nil && exe != "" {
		_ = os.Remove(exe + ".old")
		_ = os.Remove(exe + ".new")
	}
}
