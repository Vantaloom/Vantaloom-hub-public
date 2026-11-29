package npmmirror

import (
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	DefaultNpmRegistry    = "https://registry.npmjs.org"
	DefaultChinaRegistry  = "https://registry.npmmirror.com"
	DefaultIntervalMin    = 30
	DefaultRetainVersions = 1
	maxTarballBytes       = 320 << 20 // 单包上限 320 MiB
)

var DefaultPlatforms = []string{"win32-x64", "darwin-arm64", "linux-x64"}

type Config struct {
	Enabled         bool     `json:"enabled"`
	IntervalMinutes int      `json:"intervalMinutes"`
	UpstreamSource  string   `json:"upstreamSource"` // "auto" | "npmjs" | "npmmirror"
	Platforms       []string `json:"platforms"`
	RetainVersions  int      `json:"retainVersions"`
}

func DefaultConfig() Config {
	return Config{
		Enabled:         false, // 默认关闭
		IntervalMinutes: DefaultIntervalMin,
		UpstreamSource:  "auto",
		Platforms:       append([]string(nil), DefaultPlatforms...),
		RetainVersions:  DefaultRetainVersions,
	}
}

func (c *Config) Normalize() {
	if c.IntervalMinutes < 5 {
		c.IntervalMinutes = DefaultIntervalMin
	}
	if c.IntervalMinutes > 1440 {
		c.IntervalMinutes = 1440
	}
	switch strings.ToLower(strings.TrimSpace(c.UpstreamSource)) {
	case "npmjs", "npmmirror", "auto":
		c.UpstreamSource = strings.ToLower(strings.TrimSpace(c.UpstreamSource))
	default:
		c.UpstreamSource = "auto"
	}
	if c.RetainVersions < 1 {
		c.RetainVersions = 1
	}
	if c.RetainVersions > 3 {
		c.RetainVersions = 3
	}
	allowed := map[string]bool{
		"win32-x64":    true,
		"darwin-arm64": true,
		"linux-x64":    true,
		"linux-arm64":  true,
		"darwin-x64":   true,
	}
	seen := map[string]bool{}
	cleaned := make([]string, 0, len(c.Platforms))
	for _, p := range c.Platforms {
		p = strings.ToLower(strings.TrimSpace(p))
		if allowed[p] && !seen[p] {
			seen[p] = true
			cleaned = append(cleaned, p)
		}
	}
	if len(cleaned) == 0 {
		cleaned = append(cleaned, DefaultPlatforms...)
	}
	c.Platforms = cleaned
}

type CachedVersion struct {
	Slot           string    `json:"slot"`           // "cli" 或平台名如 "win32-x64"
	CanonicalName  string    `json:"canonicalName"`  // "@vantaloom/runtime-win32-x64" 或 "@vantaloom/cli"
	MirrorName     string    `json:"mirrorName"`     // "@vantaloom/rt-win32-x64"（cli 为空）
	FetchedPackage string    `json:"fetchedPackage"` // 实际拉取的包名
	Version        string    `json:"version"`
	FileName       string    `json:"fileName"`
	RelPath        string    `json:"relPath"`
	SizeBytes      int64     `json:"sizeBytes"`
	Shasum         string    `json:"shasum"`
	Integrity      string    `json:"integrity"`
	SHA256         string    `json:"sha256"`
	SyncedAt       time.Time `json:"syncedAt"`
}

type persistedIndex struct {
	LatestVersion string                     `json:"latestVersion,omitempty"`
	LastCheckAt   time.Time                  `json:"lastCheckAt,omitzero"`
	LastSyncAt    time.Time                  `json:"lastSyncAt,omitzero"`
	LastError     string                     `json:"lastError,omitempty"`
	Slots         map[string][]CachedVersion `json:"slots"` // slot -> 按新到旧排序的已缓存版本
}

type StatusSnapshot struct {
	Enabled         bool            `json:"enabled"`
	Syncing         bool            `json:"syncing"`
	IntervalMinutes int             `json:"intervalMinutes"`
	UpstreamSource  string          `json:"upstreamSource"`
	Platforms       []string        `json:"platforms"`
	RetainVersions  int             `json:"retainVersions"`
	LatestVersion   string          `json:"latestVersion"`
	TotalDiskBytes  int64           `json:"totalDiskBytes"`
	LastCheckAt     string          `json:"lastCheckAt,omitempty"`
	LastSyncAt      string          `json:"lastSyncAt,omitempty"`
	LastError       string          `json:"lastError,omitempty"`
	Packages        []CachedVersion `json:"packages"`
}

type Options struct {
	RootDir          string
	InitialConfig    Config
	PublicURLGetter  func() string
	NpmRegistryURL   string // 单测覆盖用；留空默认 https://registry.npmjs.org
	MirrorRegURL     string // 单测覆盖用；留空默认 https://registry.npmmirror.com
	MetaHTTPClient   *http.Client
	StreamHTTPClient *http.Client
}

type Service struct {
	rootDir   string
	npmURL    string
	mirrorURL string
	pubURLFn  func() string
	metaCli   *http.Client
	dlCli     *http.Client

	mu       sync.RWMutex
	cfg      Config
	idx      persistedIndex
	syncing  bool
	wakeupCh chan bool // true = 强制立即检查，false = 配置更新重算定时器

	syncMu     sync.Mutex
	syncCancel context.CancelFunc
}

func NewService(opts Options) (*Service, error) {
	if opts.RootDir == "" {
		return nil, errors.New("npmmirror: RootDir is required")
	}
	if err := os.MkdirAll(filepath.Join(opts.RootDir, "tarballs"), 0o755); err != nil {
		return nil, err
	}
	opts.InitialConfig.Normalize()
	npmURL := strings.TrimRight(opts.NpmRegistryURL, "/")
	if npmURL == "" {
		npmURL = DefaultNpmRegistry
	}
	mirURL := strings.TrimRight(opts.MirrorRegURL, "/")
	if mirURL == "" {
		mirURL = DefaultChinaRegistry
	}
	metaCli := opts.MetaHTTPClient
	if metaCli == nil {
		metaCli = &http.Client{Timeout: 20 * time.Second}
	}
	dlCli := opts.StreamHTTPClient
	if dlCli == nil {
		dlCli = &http.Client{
			Transport: &http.Transport{
				Proxy:                 http.ProxyFromEnvironment,
				ResponseHeaderTimeout: 30 * time.Second,
				IdleConnTimeout:       60 * time.Second,
			},
		}
	}

	s := &Service{
		rootDir:   opts.RootDir,
		npmURL:    npmURL,
		mirrorURL: mirURL,
		pubURLFn:  opts.PublicURLGetter,
		metaCli:   metaCli,
		dlCli:     dlCli,
		cfg:       opts.InitialConfig,
		idx:       persistedIndex{Slots: make(map[string][]CachedVersion)},
		wakeupCh:  make(chan bool, 4),
	}
	s.loadIndex()
	return s, nil
}

func (s *Service) indexPath() string {
	return filepath.Join(s.rootDir, "index.json")
}

func (s *Service) loadIndex() {
	raw, err := os.ReadFile(s.indexPath())
	if err != nil {
		return
	}
	var loaded persistedIndex
	if json.Unmarshal(raw, &loaded) != nil {
		return
	}
	if loaded.Slots == nil {
		loaded.Slots = make(map[string][]CachedVersion)
	}
	// 启动时核验磁盘上的缓存文件是否真实存在
	for slot, vers := range loaded.Slots {
		valid := make([]CachedVersion, 0, len(vers))
		for _, v := range vers {
			full := filepath.Join(s.rootDir, filepath.FromSlash(v.RelPath))
			if st, serr := os.Stat(full); serr == nil && !st.IsDir() && st.Size() == v.SizeBytes {
				valid = append(valid, v)
			}
		}
		if len(valid) > 0 {
			loaded.Slots[slot] = valid
		} else {
			delete(loaded.Slots, slot)
		}
	}
	s.idx = loaded
}

func (s *Service) saveIndexLocked() {
	raw, err := json.MarshalIndent(s.idx, "", "  ")
	if err != nil {
		return
	}
	tmp := s.indexPath() + ".tmp"
	if os.WriteFile(tmp, append(raw, '\n'), 0o600) == nil {
		_ = os.Rename(tmp, s.indexPath())
	}
}

// Start 运行后台定时检查协程（仅当 Enabled 为 true 时按设定间隔检查拉取）。
func (s *Service) Start(ctx context.Context) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	// 若启动时已开启且距离上次检查已超间隔，先唤醒一轮
	s.mu.RLock()
	initEnabled := s.cfg.Enabled
	s.mu.RUnlock()
	if initEnabled {
		select {
		case s.wakeupCh <- false:
		default:
		}
	}

	for {
		select {
		case <-ctx.Done():
			s.cancelActiveSync()
			return
		case force := <-s.wakeupCh:
			s.mu.RLock()
			enabled := s.cfg.Enabled
			interval := time.Duration(s.cfg.IntervalMinutes) * time.Minute
			lastCheck := s.idx.LastCheckAt
			s.mu.RUnlock()
			if !enabled && !force {
				continue
			}
			if force || lastCheck.IsZero() || time.Since(lastCheck) >= interval {
				go func() { _ = s.SyncNow(ctx) }()
			}
		case <-ticker.C:
			s.mu.RLock()
			enabled := s.cfg.Enabled
			interval := time.Duration(s.cfg.IntervalMinutes) * time.Minute
			lastCheck := s.idx.LastCheckAt
			s.mu.RUnlock()
			if enabled && (lastCheck.IsZero() || time.Since(lastCheck) >= interval) {
				go func() { _ = s.SyncNow(ctx) }()
			}
		}
	}
}

func (s *Service) cancelActiveSync() {
	s.mu.Lock()
	cancel := s.syncCancel
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (s *Service) ApplyConfig(next Config) {
	next.Normalize()
	s.mu.Lock()
	wasEnabled := s.cfg.Enabled
	s.cfg = next
	s.mu.Unlock()

	if !next.Enabled && wasEnabled {
		s.cancelActiveSync()
		return
	}
	if next.Enabled {
		select {
		case s.wakeupCh <- !wasEnabled:
		default:
		}
	}
}

func (s *Service) TriggerSyncAsync() {
	select {
	case s.wakeupCh <- true:
	default:
	}
}

func (s *Service) ClearCache() error {
	s.cancelActiveSync()
	s.syncMu.Lock()
	defer s.syncMu.Unlock()

	tarDir := filepath.Join(s.rootDir, "tarballs")
	_ = os.RemoveAll(tarDir)
	_ = os.MkdirAll(tarDir, 0o755)

	s.mu.Lock()
	s.idx.Slots = make(map[string][]CachedVersion)
	s.idx.LatestVersion = ""
	s.idx.LastError = ""
	s.saveIndexLocked()
	s.mu.Unlock()
	return nil
}

func (s *Service) Snapshot() StatusSnapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()

	pkgs := make([]CachedVersion, 0, len(s.idx.Slots))
	var totalBytes int64
	slots := make([]string, 0, len(s.idx.Slots))
	for k := range s.idx.Slots {
		slots = append(slots, k)
	}
	sort.Strings(slots)
	for _, slot := range slots {
		vers := s.idx.Slots[slot]
		for i, v := range vers {
			totalBytes += v.SizeBytes
			if i == 0 {
				pkgs = append(pkgs, v)
			}
		}
	}

	out := StatusSnapshot{
		Enabled:         s.cfg.Enabled,
		Syncing:         s.syncing,
		IntervalMinutes: s.cfg.IntervalMinutes,
		UpstreamSource:  s.cfg.UpstreamSource,
		Platforms:       append([]string(nil), s.cfg.Platforms...),
		RetainVersions:  s.cfg.RetainVersions,
		LatestVersion:   s.idx.LatestVersion,
		TotalDiskBytes:  totalBytes,
		LastError:       s.idx.LastError,
		Packages:        pkgs,
	}
	if !s.idx.LastCheckAt.IsZero() {
		out.LastCheckAt = s.idx.LastCheckAt.UTC().Format(time.RFC3339)
	}
	if !s.idx.LastSyncAt.IsZero() {
		out.LastSyncAt = s.idx.LastSyncAt.UTC().Format(time.RFC3339)
	}
	return out
}

type syncSpec struct {
	slot          string
	canonicalName string
	mirrorName    string
}

// SyncNow 执行一轮完整的 Vantaloom npm 包检测与增量拉取（已是最新版则跳过不重下）。
func (s *Service) SyncNow(parentCtx context.Context) error {
	if !s.syncMu.TryLock() {
		return nil
	}
	defer s.syncMu.Unlock()

	s.mu.Lock()
	cfg := s.cfg
	ctx, cancel := context.WithCancel(parentCtx)
	s.syncCancel = cancel
	s.syncing = true
	s.mu.Unlock()

	defer func() {
		cancel()
		s.mu.Lock()
		s.syncing = false
		s.syncCancel = nil
		s.mu.Unlock()
	}()

	specs := make([]syncSpec, 0, len(cfg.Platforms)+1)
	specs = append(specs, syncSpec{
		slot:          "cli",
		canonicalName: "@vantaloom/cli",
	})
	for _, plat := range cfg.Platforms {
		specs = append(specs, syncSpec{
			slot:          plat,
			canonicalName: "@vantaloom/runtime-" + plat,
			mirrorName:    "@vantaloom/rt-" + plat,
		})
	}

	now := time.Now().UTC()
	var errs []string
	downloadedAny := false
	highestVer := ""

	for _, sp := range specs {
		if ctx.Err() != nil {
			errs = append(errs, "同步已取消")
			break
		}
		ver, downloaded, err := s.syncSlot(ctx, cfg, sp)
		if err != nil {
			log.Printf("[npm-mirror] 同步 %s 失败: %v", sp.canonicalName, err)
			errs = append(errs, fmt.Sprintf("%s: %v", sp.slot, err))
			continue
		}
		if downloaded {
			downloadedAny = true
		}
		if ver != "" && compareSemver(ver, highestVer) > 0 {
			highestVer = ver
		}
	}

	s.mu.Lock()
	s.idx.LastCheckAt = now
	if downloadedAny || s.idx.LastSyncAt.IsZero() && len(errs) == 0 {
		s.idx.LastSyncAt = time.Now().UTC()
	}
	if highestVer != "" {
		s.idx.LatestVersion = highestVer
	}
	if len(errs) > 0 {
		s.idx.LastError = strings.Join(errs, "; ")
	} else {
		s.idx.LastError = ""
	}
	s.saveIndexLocked()
	s.mu.Unlock()

	if len(errs) > 0 {
		return errors.New(strings.Join(errs, "; "))
	}
	return nil
}

type upstreamMeta struct {
	pkgName   string
	version   string
	tarball   string
	shasum    string
	integrity string
}

func (s *Service) syncSlot(ctx context.Context, cfg Config, sp syncSpec) (string, bool, error) {
	meta, dlCandidates, err := s.resolveUpstreamCandidates(ctx, cfg, sp)
	if err != nil {
		return "", false, err
	}

	// 检查本地是否已缓存同一版本且文件完好 -> 直接跳过，零流量开销
	s.mu.RLock()
	existing := s.idx.Slots[sp.slot]
	s.mu.RUnlock()
	for _, cur := range existing {
		if cur.Version == meta.version && cur.FetchedPackage == meta.pkgName {
			full := filepath.Join(s.rootDir, filepath.FromSlash(cur.RelPath))
			if st, serr := os.Stat(full); serr == nil && st.Size() == cur.SizeBytes && st.Size() > 0 {
				return meta.version, false, nil
			}
		}
	}

	basePkg := pathBaseAfterSlash(meta.pkgName)
	fileName := fmt.Sprintf("%s-%s.tgz", basePkg, meta.version)
	relPath := filepath.ToSlash(filepath.Join("tarballs", sp.slot, fileName))
	destPath := filepath.Join(s.rootDir, "tarballs", sp.slot, fileName)
	if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
		return "", false, err
	}

	var dlErr error
	var cached CachedVersion
	for _, tarballURL := range dlCandidates {
		cached, dlErr = s.downloadAndVerifyTarball(ctx, tarballURL, destPath, sp, meta, fileName, relPath)
		if dlErr == nil {
			break
		}
	}
	if dlErr != nil {
		return "", false, dlErr
	}

	// 写入索引并按 RetainVersions 自动淘汰旧版，保护服务器磁盘空间
	s.mu.Lock()
	prev := s.idx.Slots[sp.slot]
	nextList := make([]CachedVersion, 0, cfg.RetainVersions+1)
	nextList = append(nextList, cached)
	for _, old := range prev {
		if old.Version == cached.Version && old.FileName == cached.FileName {
			continue
		}
		nextList = append(nextList, old)
	}
	if len(nextList) > cfg.RetainVersions {
		for _, stale := range nextList[cfg.RetainVersions:] {
			if stale.RelPath != cached.RelPath {
				_ = os.Remove(filepath.Join(s.rootDir, filepath.FromSlash(stale.RelPath)))
			}
		}
		nextList = nextList[:cfg.RetainVersions]
	}
	s.idx.Slots[sp.slot] = nextList
	s.saveIndexLocked()
	s.mu.Unlock()

	log.Printf("[npm-mirror] 已拉取并校验 %s@%s (%d KB)", cached.FetchedPackage, cached.Version, cached.SizeBytes/1024)
	return cached.Version, true, nil
}

func (s *Service) resolveUpstreamCandidates(ctx context.Context, cfg Config, sp syncSpec) (upstreamMeta, []string, error) {
	// 对于平台运行时包，优先尝试镜像线 @vantaloom/rt-<plat>（与主线同版同内容，且国内 npmmirror 可极速拉取并逐字节核对 npmjs.org 签名）
	pkgOrder := []string{sp.canonicalName}
	if sp.mirrorName != "" {
		pkgOrder = []string{sp.mirrorName, sp.canonicalName}
	}

	var regOrder []string
	switch cfg.UpstreamSource {
	case "npmjs":
		regOrder = []string{s.npmURL}
	case "npmmirror":
		regOrder = []string{s.mirrorURL}
	default:
		regOrder = []string{s.npmURL, s.mirrorURL}
	}

	var chosen upstreamMeta
	var lastErr error
	for _, reg := range regOrder {
		var candidates []upstreamMeta
		for _, pkg := range pkgOrder {
			m, err := s.fetchPackumentLatest(ctx, reg, pkg)
			if err != nil {
				lastErr = err
				continue
			}
			candidates = append(candidates, m)
		}
		if len(candidates) > 0 {
			chosen = candidates[0]
			for _, c := range candidates[1:] {
				if compareSemver(c.version, chosen.version) > 0 {
					chosen = c
				}
			}
			break
		}
	}
	if chosen.version == "" {
		if lastErr == nil {
			lastErr = errors.New("未找到可用版本")
		}
		return upstreamMeta{}, nil, lastErr
	}

	var urls []string
	addURL := func(u string) {
		u = strings.TrimSpace(u)
		if u == "" {
			return
		}
		for _, ex := range urls {
			if ex == u {
				return
			}
		}
		urls = append(urls, u)
	}

	switch cfg.UpstreamSource {
	case "npmjs":
		addURL(chosen.tarball)
	case "npmmirror":
		addURL(mirrorTarballURL(s.mirrorURL, chosen.pkgName, chosen.version))
		addURL(chosen.tarball)
	default:
		// auto: 先走国内高速镜像搬运字节（严格校验 npmjs 元数据里的哈希），失败无缝回退源站直链
		addURL(mirrorTarballURL(s.mirrorURL, chosen.pkgName, chosen.version))
		addURL(chosen.tarball)
	}
	return chosen, urls, nil
}

type npmPackumentResp struct {
	DistTags map[string]string `json:"dist-tags"`
	Versions map[string]struct {
		Dist struct {
			Tarball   string `json:"tarball"`
			Shasum    string `json:"shasum"`
			Integrity string `json:"integrity"`
		} `json:"dist"`
	} `json:"versions"`
}

func (s *Service) fetchPackumentLatest(ctx context.Context, registryBase, pkgName string) (upstreamMeta, error) {
	escaped := strings.Replace(pkgName, "/", "%2f", 1)
	metaURL := strings.TrimRight(registryBase, "/") + "/" + escaped
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, metaURL, nil)
	if err != nil {
		return upstreamMeta{}, err
	}
	req.Header.Set("Accept", "application/vnd.npm.install-v1+json")
	req.Header.Set("User-Agent", "vantaloom-hub-npm-mirror")

	resp, err := s.metaCli.Do(req)
	if err != nil {
		return upstreamMeta{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return upstreamMeta{}, fmt.Errorf("%s @ %s HTTP %d", pkgName, registryBase, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return upstreamMeta{}, err
	}
	var doc npmPackumentResp
	if err := json.Unmarshal(body, &doc); err != nil {
		return upstreamMeta{}, err
	}
	latest := strings.TrimSpace(doc.DistTags["latest"])
	if latest == "" {
		return upstreamMeta{}, fmt.Errorf("%s 缺少 latest 标签", pkgName)
	}
	vInfo, ok := doc.Versions[latest]
	if !ok || strings.TrimSpace(vInfo.Dist.Tarball) == "" {
		return upstreamMeta{}, fmt.Errorf("%s@%s 缺少 tarball 地址", pkgName, latest)
	}
	return upstreamMeta{
		pkgName:   pkgName,
		version:   latest,
		tarball:   strings.TrimSpace(vInfo.Dist.Tarball),
		shasum:    strings.ToLower(strings.TrimSpace(vInfo.Dist.Shasum)),
		integrity: strings.TrimSpace(vInfo.Dist.Integrity),
	}, nil
}

func (s *Service) downloadAndVerifyTarball(
	ctx context.Context,
	tarballURL, destPath string,
	sp syncSpec,
	meta upstreamMeta,
	fileName, relPath string,
) (CachedVersion, error) {
	partPath := destPath + ".part"
	_ = os.Remove(partPath)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, tarballURL, nil)
	if err != nil {
		return CachedVersion{}, err
	}
	req.Header.Set("User-Agent", "vantaloom-hub-npm-mirror")

	resp, err := s.dlCli.Do(req)
	if err != nil {
		return CachedVersion{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return CachedVersion{}, fmt.Errorf("下载 %s HTTP %d", tarballURL, resp.StatusCode)
	}

	outFile, err := os.OpenFile(partPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return CachedVersion{}, err
	}

	h512 := sha512.New()
	h256 := sha256.New()
	h1 := sha1.New()
	mw := io.MultiWriter(outFile, h512, h256, h1)

	written, copyErr := io.Copy(mw, io.LimitReader(resp.Body, maxTarballBytes+1))
	closeErr := outFile.Close()
	if copyErr != nil {
		_ = os.Remove(partPath)
		return CachedVersion{}, copyErr
	}
	if closeErr != nil {
		_ = os.Remove(partPath)
		return CachedVersion{}, closeErr
	}
	if written <= 0 || written > maxTarballBytes {
		_ = os.Remove(partPath)
		return CachedVersion{}, fmt.Errorf("tarball 体积异常 (%d bytes)", written)
	}

	got512B64 := base64.StdEncoding.EncodeToString(h512.Sum(nil))
	got256B64 := base64.StdEncoding.EncodeToString(h256.Sum(nil))
	got256Hex := hex.EncodeToString(h256.Sum(nil))
	got1Hex := hex.EncodeToString(h1.Sum(nil))

	if err := verifyDigests(meta.integrity, meta.shasum, got512B64, got256B64, got1Hex); err != nil {
		_ = os.Remove(partPath)
		return CachedVersion{}, err
	}

	if err := os.Rename(partPath, destPath); err != nil {
		_ = os.Remove(partPath)
		return CachedVersion{}, err
	}

	integrity := meta.integrity
	if integrity == "" {
		integrity = "sha512-" + got512B64
	}
	shasum := meta.shasum
	if shasum == "" {
		shasum = got1Hex
	}

	return CachedVersion{
		Slot:           sp.slot,
		CanonicalName:  sp.canonicalName,
		MirrorName:     sp.mirrorName,
		FetchedPackage: meta.pkgName,
		Version:        meta.version,
		FileName:       fileName,
		RelPath:        relPath,
		SizeBytes:      written,
		Shasum:         shasum,
		Integrity:      integrity,
		SHA256:         got256Hex,
		SyncedAt:       time.Now().UTC(),
	}, nil
}

func verifyDigests(expectedIntegrity, expectedShasum, got512B64, got256B64, got1Hex string) error {
	checked := false
	for _, token := range strings.Fields(expectedIntegrity) {
		algo, val, ok := strings.Cut(token, "-")
		if !ok {
			continue
		}
		switch strings.ToLower(algo) {
		case "sha512":
			checked = true
			if val != got512B64 {
				return fmt.Errorf("SHA-512 校验不匹配（可能镜像尚未同步完成或损坏）")
			}
		case "sha256":
			checked = true
			if val != got256B64 {
				return fmt.Errorf("SHA-256 校验不匹配")
			}
		}
	}
	if !checked && expectedShasum != "" {
		if !strings.EqualFold(expectedShasum, got1Hex) {
			return fmt.Errorf("SHA-1 shasum 校验不匹配")
		}
	}
	return nil
}

// ── 对外标准 npm Registry 兼容只读服务端点 (/api/npm-mirror/*) ──

func (s *Service) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeMirrorJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	// 同时兼容 /api/npm-mirror/@vantaloom%2fruntime-win32-x64 与 /api/npm-mirror/@vantaloom/runtime-win32-x64
	rawTail := strings.TrimPrefix(r.URL.EscapedPath(), "/api/npm-mirror")
	if rawTail == r.URL.EscapedPath() {
		rawTail = strings.TrimPrefix(r.URL.Path, "/api/npm-mirror")
	}
	decodedTail, err := url.PathUnescape(rawTail)
	if err != nil {
		decodedTail = strings.TrimPrefix(r.URL.Path, "/api/npm-mirror")
	}
	sub := strings.Trim(decodedTail, "/")

	snap := s.Snapshot()
	if sub == "" || sub == "status" {
		if !snap.Enabled {
			writeMirrorJSON(w, http.StatusOK, map[string]any{"enabled": false})
			return
		}
		base := s.externalBaseURL(r)
		writeMirrorJSON(w, http.StatusOK, map[string]any{
			"enabled":       true,
			"registryUrl":   base + "/api/npm-mirror",
			"latestVersion": snap.LatestVersion,
			"lastSyncAt":    snap.LastSyncAt,
			"packages":      snap.Packages,
		})
		return
	}

	if !snap.Enabled {
		writeMirrorJSON(w, http.StatusServiceUnavailable, map[string]string{
			"error": "Hub npm 更新镜像当前未启用",
			"code":  "npm_mirror_disabled",
		})
		return
	}

	// 情况 A: 下载 tarball -> @vantaloom/<pkg>/-/<file.tgz>
	if idx := strings.Index(sub, "/-/"); idx > 0 {
		pkgName := sub[:idx]
		fileName := sub[idx+3:]
		s.serveTarball(w, r, pkgName, fileName)
		return
	}

	// 情况 B: 查询 npm packument 元数据 -> @vantaloom/<pkg>
	s.servePackument(w, r, sub)
}

func (s *Service) findSlotVersions(pkgName string) ([]CachedVersion, bool) {
	pkgName = strings.ToLower(strings.TrimSpace(pkgName))
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, vers := range s.idx.Slots {
		if len(vers) == 0 {
			continue
		}
		head := vers[0]
		if strings.EqualFold(head.CanonicalName, pkgName) ||
			(head.MirrorName != "" && strings.EqualFold(head.MirrorName, pkgName)) ||
			strings.EqualFold(head.FetchedPackage, pkgName) {
			cp := make([]CachedVersion, len(vers))
			copy(cp, vers)
			return cp, true
		}
	}
	return nil, false
}

func (s *Service) servePackument(w http.ResponseWriter, r *http.Request, pkgName string) {
	vers, ok := s.findSlotVersions(pkgName)
	if !ok || len(vers) == 0 {
		writeMirrorJSON(w, http.StatusNotFound, map[string]string{
			"error": "package not cached on hub",
		})
		return
	}

	base := s.externalBaseURL(r)
	versionsMap := make(map[string]any, len(vers))
	for _, v := range vers {
		tarURL := fmt.Sprintf("%s/api/npm-mirror/%s/-/%s", base, pkgName, v.FileName)
		versionsMap[v.Version] = map[string]any{
			"name":    pkgName,
			"version": v.Version,
			"dist": map[string]any{
				"tarball":   tarURL,
				"shasum":    v.Shasum,
				"integrity": v.Integrity,
			},
		}
	}

	w.Header().Set("Cache-Control", "no-cache")
	writeMirrorJSON(w, http.StatusOK, map[string]any{
		"name": pkgName,
		"dist-tags": map[string]string{
			"latest": vers[0].Version,
		},
		"versions": versionsMap,
	})
}

func (s *Service) serveTarball(w http.ResponseWriter, r *http.Request, pkgName, fileName string) {
	if strings.Contains(fileName, "/") || strings.Contains(fileName, "\\") || strings.Contains(fileName, "..") {
		http.NotFound(w, r)
		return
	}
	vers, ok := s.findSlotVersions(pkgName)
	if !ok {
		http.NotFound(w, r)
		return
	}
	var matched *CachedVersion
	for i := range vers {
		if vers[i].FileName == fileName {
			matched = &vers[i]
			break
		}
	}
	if matched == nil {
		http.NotFound(w, r)
		return
	}

	fullPath := filepath.Join(s.rootDir, filepath.FromSlash(matched.RelPath))
	f, err := os.Open(fullPath)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.IsDir() {
		http.NotFound(w, r)
		return
	}

	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Cache-Control", "public, max-age=86400, immutable")
	// http.ServeContent 原生支持 Range: bytes=... (206 Partial Content) 断点续传
	http.ServeContent(w, r, matched.FileName, matched.SyncedAt, f)
}

func (s *Service) externalBaseURL(r *http.Request) string {
	if s.pubURLFn != nil {
		if u := strings.TrimRight(strings.TrimSpace(s.pubURLFn()), "/"); u != "" {
			return u
		}
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	if xf := strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")); xf == "https" || xf == "http" {
		scheme = xf
	}
	host := strings.TrimSpace(r.Host)
	if host == "" {
		host = "127.0.0.1"
	}
	return scheme + "://" + host
}

func mirrorTarballURL(registry, pkgName, version string) string {
	base := pathBaseAfterSlash(pkgName)
	return strings.TrimRight(registry, "/") + "/" + pkgName + "/-/" + base + "-" + version + ".tgz"
}

func pathBaseAfterSlash(s string) string {
	if i := strings.LastIndex(s, "/"); i >= 0 {
		return s[i+1:]
	}
	return s
}

func compareSemver(a, b string) int {
	pa := strings.Split(strings.SplitN(strings.TrimPrefix(strings.TrimSpace(a), "v"), "-", 2)[0], ".")
	pb := strings.Split(strings.SplitN(strings.TrimPrefix(strings.TrimSpace(b), "v"), "-", 2)[0], ".")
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

func writeMirrorJSON(w http.ResponseWriter, status int, v any) {
	body, err := json.Marshal(v)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(append(body, '\n'))
}
