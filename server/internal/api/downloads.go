package api

// 首页「立即安装」的下载信息（Vantaloom-hub#15）。
//
//	GET /api/downloads/latest → {version, windows, macos, android, ios, fetchedAt}
//
// 安装包都在公开仓的 GitHub Releases 里，文件名带构建号（`…-build5-f64513e.zip`），
// `releases/latest/download/<固定名>` 那条捷径用不上，只能先问 GitHub API 再给直链。
// 放在服务端而不是让浏览器自己去问：国内访客常常连不上 api.github.com，未鉴权的
// API 还按 IP 每小时限 60 次；这里每 10 分钟最多问一轮，所有访客共用。
//
// 问不到时不报错：有上一份就给上一份，什么都没有就给空字段，前端退回各仓的
// Releases 页。直链只认 https://github.com/Vantaloom/ 下的 —— 首页按钮直接指向它，
// 不能让一份异常的 API 回答把访客带到别处去。

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	downloadsFreshFor = 10 * time.Minute
	downloadsTimeout  = 10 * time.Second
	downloadsMaxBody  = 4 << 20

	desktopRepo = "Vantaloom/Vantaloom-desktop"
	appRepo     = "Vantaloom/Vantaloom-app"
	// runtimePackage 是版本号的真源：发版只看 npmjs.org 上运行时包的 latest（主仓 CLAUDE.md）。
	runtimePackage = "@vantaloom/runtime-win32-x64"

	downloadURLPrefix = "https://github.com/Vantaloom/"
)

// downloadAsset 是一个可以直接下载的安装包。
type downloadAsset struct {
	Name string `json:"name"`
	URL  string `json:"url"`
	Size int64  `json:"size"`
	Tag  string `json:"tag"`
	// Page 是这个包所在的 Release 页（直链失效时给人看的）。
	Page string `json:"page"`
}

type downloadsInfo struct {
	Version   string         `json:"version,omitempty"`
	Windows   *downloadAsset `json:"windows"`
	MacOS     *downloadAsset `json:"macos"`
	Android   *downloadAsset `json:"android"`
	IOS       *downloadAsset `json:"ios"`
	FetchedAt time.Time      `json:"fetchedAt,omitzero"`
}

// downloadsCache 只缓存上一份成功拿到的各项；每一项各自更新，一项失败不拖累别的。
type downloadsCache struct {
	githubAPI   string
	npmRegistry string
	client      *http.Client

	fetchMu sync.Mutex // 同一时刻只有一个请求去问上游
	mu      sync.Mutex
	info    downloadsInfo
	checked time.Time
}

func newDownloadsCache() *downloadsCache {
	return &downloadsCache{
		githubAPI:   "https://api.github.com",
		npmRegistry: "https://registry.npmjs.org",
		client:      &http.Client{Timeout: downloadsTimeout},
	}
}

func (s *Server) handleLatestDownloads(w http.ResponseWriter, r *http.Request) {
	info := s.downloads.get(r.Context())
	w.Header().Set("Cache-Control", "public, max-age=300")
	writeJSON(w, http.StatusOK, info)
}

func (c *downloadsCache) snapshot() (downloadsInfo, time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.info, c.checked
}

func (c *downloadsCache) get(ctx context.Context) downloadsInfo {
	if info, checked := c.snapshot(); time.Since(checked) < downloadsFreshFor {
		return info
	}
	c.fetchMu.Lock()
	defer c.fetchMu.Unlock()
	// 排队期间别人可能已经刷新过了。
	if info, checked := c.snapshot(); time.Since(checked) < downloadsFreshFor {
		return info
	}
	// 与访客的请求脱钩：访客关了页面，这一轮照样问完、记下来给下一位。
	fetchCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*downloadsTimeout)
	defer cancel()
	next, _ := c.snapshot()
	refreshed := false
	if win, mac, err := c.fetchDesktop(fetchCtx); err == nil {
		next.Windows, next.MacOS = win, mac
		refreshed = true
	}
	if android, ios, err := c.fetchApp(fetchCtx); err == nil {
		next.Android, next.IOS = android, ios
		refreshed = true
	}
	if version, err := c.fetchVersion(fetchCtx); err == nil && version != "" {
		next.Version = version
		refreshed = true
	}
	if refreshed {
		next.FetchedAt = time.Now().UTC()
	}
	c.mu.Lock()
	c.info = next
	// 一项都没问到也记下时间：上游挂了的时候别让每位访客都等满超时。
	c.checked = time.Now()
	c.mu.Unlock()
	return next
}

type ghRelease struct {
	TagName    string `json:"tag_name"`
	HTMLURL    string `json:"html_url"`
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
	Assets     []struct {
		Name               string `json:"name"`
		Size               int64  `json:"size"`
		BrowserDownloadURL string `json:"browser_download_url"`
	} `json:"assets"`
}

// pick 在一个 Release 里找名字满足 match 的第一个包。
func (rel ghRelease) pick(match func(name string) bool) *downloadAsset {
	for _, a := range rel.Assets {
		name := strings.ToLower(a.Name)
		if !match(name) || !strings.HasPrefix(a.BrowserDownloadURL, downloadURLPrefix) {
			continue
		}
		page := rel.HTMLURL
		if !strings.HasPrefix(page, downloadURLPrefix) {
			page = ""
		}
		return &downloadAsset{Name: a.Name, URL: a.BrowserDownloadURL, Size: a.Size, Tag: rel.TagName, Page: page}
	}
	return nil
}

// fetchDesktop：桌面壳仓的 latest Release 里有 Windows 便携 zip 与 macOS 通用 DMG。
func (c *downloadsCache) fetchDesktop(ctx context.Context) (*downloadAsset, *downloadAsset, error) {
	var rel ghRelease
	if err := c.getJSON(ctx, c.githubAPI+"/repos/"+desktopRepo+"/releases/latest", true, &rel); err != nil {
		return nil, nil, err
	}
	win := rel.pick(func(n string) bool { return strings.Contains(n, "windows") && strings.HasSuffix(n, ".zip") })
	mac := rel.pick(func(n string) bool { return strings.Contains(n, "macos") && strings.HasSuffix(n, ".dmg") })
	if win == nil && mac == nil {
		return nil, nil, fmt.Errorf("desktop release %s has no installer", rel.TagName)
	}
	return win, mac, nil
}

// fetchApp：手机端仓里安卓（apk-build…）与 iOS（ios-build…）的 Release 交替发布，
// 列表按时间倒序，各取最新的一个。
func (c *downloadsCache) fetchApp(ctx context.Context) (*downloadAsset, *downloadAsset, error) {
	var rels []ghRelease
	if err := c.getJSON(ctx, c.githubAPI+"/repos/"+appRepo+"/releases?per_page=30", true, &rels); err != nil {
		return nil, nil, err
	}
	var android, ios *downloadAsset
	for _, rel := range rels {
		if rel.Draft {
			continue
		}
		tag := strings.ToLower(rel.TagName)
		if android == nil && strings.HasPrefix(tag, "apk-") {
			android = rel.pick(func(n string) bool { return strings.HasSuffix(n, ".apk") })
		}
		if ios == nil && strings.HasPrefix(tag, "ios-") {
			// 带节点的包优先；今天只有 nonode 那一种。
			ios = rel.pick(func(n string) bool { return strings.HasSuffix(n, ".ipa") && !strings.Contains(n, "nonode") })
			if ios == nil {
				ios = rel.pick(func(n string) bool { return strings.HasSuffix(n, ".ipa") })
			}
		}
	}
	if android == nil && ios == nil {
		return nil, nil, fmt.Errorf("no mobile release found")
	}
	return android, ios, nil
}

// fetchVersion：npmjs.org 上运行时包的 latest。只问 dist-tags（几十字节），不拉整份元数据。
func (c *downloadsCache) fetchVersion(ctx context.Context) (string, error) {
	var tags map[string]string
	if err := c.getJSON(ctx, c.npmRegistry+"/-/package/"+runtimePackage+"/dist-tags", false, &tags); err != nil {
		return "", err
	}
	return strings.TrimSpace(tags["latest"]), nil
}

func (c *downloadsCache) getJSON(ctx context.Context, url string, github bool, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "vantaloom-hub")
	if github {
		req.Header.Set("Accept", "application/vnd.github+json")
		req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: HTTP %d", url, resp.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, downloadsMaxBody)).Decode(out)
}
