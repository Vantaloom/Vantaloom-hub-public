package api

// 自建站点可直接使用公开下载仓。配置本地发行目录后，stable 决定上架版本。
import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	downloadsFreshFor = 10 * time.Minute
	downloadsTimeout  = 10 * time.Second
	downloadsMaxBody  = 4 << 20

	desktopRepo       = "Vantaloom/Vantaloom-releases"
	appRepo           = "Vantaloom/Vantaloom-app"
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
	Seeds      map[string]*downloadAsset `json:"seeds"`
	Version    string                    `json:"version,omitempty"`
	InstallPS1 string                    `json:"installPs1,omitempty"`
	InstallSH  string                    `json:"installSh,omitempty"`
	Windows    *downloadAsset            `json:"windows"`
	MacOS      *downloadAsset            `json:"macos"`
	Android    *downloadAsset            `json:"android"`
	IOS        *downloadAsset            `json:"ios"`
	FetchedAt  time.Time                 `json:"fetchedAt,omitzero"`
}

// downloadsCache 只缓存上一份成功拿到的各项；每一项各自更新，一项失败不拖累别的。
type downloadsCache struct {
	githubAPI string

	client *http.Client

	fetchMu sync.Mutex // 同一时刻只有一个请求去问上游
	mu      sync.Mutex
	info    downloadsInfo
	checked time.Time
}

func newDownloadsCache() *downloadsCache {
	return &downloadsCache{
		githubAPI: "https://api.github.com",

		client: &http.Client{Timeout: downloadsTimeout},
	}
}

func (s *Server) handleLatestDownloads(w http.ResponseWriter, r *http.Request) {
	info, err := s.desktopDownloads(r)
	w.Header().Set("Cache-Control", "no-store")
	if err != nil {
		http.Error(w, "desktop release configuration unavailable", http.StatusServiceUnavailable)
		return
	}
	writeJSON(w, http.StatusOK, info)
}

func (s *Server) desktopDownloads(r *http.Request) (downloadsInfo, error) {
	if strings.TrimSpace(os.Getenv("HUB_RELEASES_DIR")) == "" {
		return s.downloads.get(r.Context()), nil
	}
	version, err := stableVersion()
	if err != nil {
		return downloadsInfo{}, err
	}
	info := withLocalSeeds(downloadsInfo{}, version)
	if len(info.Seeds) > 0 {
		info.InstallPS1, info.InstallSH = "/install.ps1", "/install.sh"
	}
	return info, nil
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
	if seeds, err := c.fetchDesktop(fetchCtx); err == nil || errors.Is(err, errReleaseNotFound) {
		next.Version, next.InstallPS1, next.InstallSH = "", "", ""
		for _, seed := range seeds {
			next.Version = strings.TrimPrefix(seed.Tag, "v")
			break
		}
		next.Seeds = seeds
		next.Windows, next.MacOS = seeds["windows-amd64"], seeds["darwin-arm64"]
		refreshed = true
	}
	if android, ios, err := c.fetchApp(fetchCtx); err == nil {
		next.Android, next.IOS = android, ios
		refreshed = true
	}
	if len(next.Seeds) > 0 {
		next.InstallPS1, next.InstallSH = "/install.ps1", "/install.sh"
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

func (c *downloadsCache) fetchDesktop(ctx context.Context) (map[string]*downloadAsset, error) {
	var rel ghRelease
	if err := c.getJSON(ctx, c.githubAPI+"/repos/"+desktopRepo+"/releases/latest", true, &rel); err != nil {
		return nil, err
	}
	if !releaseVersion.MatchString(rel.TagName) || rel.Draft || rel.Prerelease {
		return nil, fmt.Errorf("invalid desktop release %q", rel.TagName)
	}
	seeds := make(map[string]*downloadAsset)
	for platform, expected := range seedNames {
		if asset := rel.pick(func(name string) bool { return name == expected }); asset != nil && asset.Size > 0 && asset.URL == "https://github.com/"+desktopRepo+"/releases/download/"+rel.TagName+"/"+expected {
			seeds[platform] = asset
		}
	}
	if len(seeds) == 0 {
		return nil, fmt.Errorf("release %s has no desktop seeds", rel.TagName)
	}
	return seeds, nil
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

var errReleaseNotFound = errors.New("release not found")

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
	if resp.StatusCode == http.StatusNotFound {
		return errReleaseNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: HTTP %d", url, resp.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, downloadsMaxBody)).Decode(out)
}
