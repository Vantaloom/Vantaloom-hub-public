package api

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// 官方插件托管（只读目录）。
//
// 插件包住在盒子上一个普通目录里（默认 "plugins"，`-plugins` flag /
// HUB_PLUGINS_DIR 环境变量，见 main.go），每个包是一个 `.vtlx`——就是一个 zip，
// **根部**放 plugin.json。这正是本机运行时 `InstallFromURL` 下载后要打开的形状，
// 所以托管的字节与安装的字节是同一份，中间没有转换。
//
// 形状照抄 skills（skills.go）：列表 + 取内容，无写、无删、无鉴权。**公开**的理由
// 也一样——要评估「值不值得装这个插件」的人，不该先注册一个账号。
//
//	GET /api/plugins          → JSON 索引
//	GET /api/plugins/{file}   → 那个包的原始字节（{file} = <id>.vtlx）
//
// ## 索引为什么是**派生**的
//
// 索引的每一条都从包**自己内部**的 plugin.json 读出来，体积与 sha256 从文件本身
// 算出来。没有第二份清单文件。这么做有两个不可替代的好处：
//
//  1. **加一个插件 = 往目录里放一个 .vtlx**，没有第二处要同步，因此也没有第二处
//     可以漂移（extdocs 的 frontmatter 派生索引是同一个理由）。
//  2. **索引没法对它描述的字节撒谎。** 手写的 sha256 是一句承诺；算出来的
//     sha256 是一次测量。托管方最不该能做到的事，就是把 A 的校验和挂在 B 的包上。
//
// ## 关于 sha256
//
// ⚠️ **本机运行时今天并不校验它**（`InstallFromURL` 只下载 + 解压，没有签名、没有
// 校验和、没有来源白名单——对外文档 extdocs/capabilities.md 逐字写着这一点）。
// 这里发布 sha256 是为了：① 人可以在装之前手工核一遍（`Get-FileHash` /
// `sha256sum`）；② 等主程序接上校验，索引侧一行都不用改。
// **不要把「索引里有 sha256」读成「宿主验了签」——那是两件事。**
type pluginCatalogItem struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Version        string `json:"version"`
	Description    string `json:"description,omitempty"`
	Author         string `json:"author,omitempty"`
	Runtime        string `json:"runtime,omitempty"`
	MinHostVersion string `json:"minHostVersion,omitempty"`

	// File 是这个包在目录里的文件名，InstallURL 是可以**直接粘贴**进
	// Vantaloom「插件导入 → URL」的完整地址（绝对，含协议与主机）。
	File       string `json:"file"`
	InstallURL string `json:"installUrl"`
	Bytes      int64  `json:"bytes"`
	SHA256     string `json:"sha256"`

	// 下面几项是「装之前先看看它要什么、能干什么」的摘要，全部从清单派生。
	// Permissions 只给**键名**（network / process / api / model / canvas /
	// sessions / serve / emitEvents …），不展开内容：Hub 不该假装自己懂清单
	// 权限节的完整语义，真正的授权卡在本机装的时候弹。
	Permissions   []string `json:"permissions,omitempty"`
	Tools         []string `json:"tools,omitempty"`
	Views         []string `json:"views,omitempty"`
	CanvasNodes   []string `json:"canvasNodes,omitempty"`
	SlashCommands []string `json:"slashCommands,omitempty"`
	AgentPresets  []string `json:"agentPresets,omitempty"`
	Contributes   []string `json:"contributes,omitempty"`

	// ── 插件市场（本体「插件市场」弹窗）要的字段 ──────────────────────────
	//
	// Category / Tags / Platforms / Summary / Homepage / Changelog 来自包根部的
	// **market.json**（可选）。它不进 plugin.json 是因为宿主对清单严格解码——多一个键，
	// 旧版本运行时就拒装；market.json 对宿主只是包里的一个普通文件。没有 market.json
	// 的包，Category 按清单内容推一个（derivedCategory），其余留空。
	Category  string   `json:"category"`
	Tags      []string `json:"tags,omitempty"`
	Platforms []string `json:"platforms,omitempty"`
	Summary   string   `json:"summary,omitempty"`
	Homepage  string   `json:"homepage,omitempty"`
	// Changelog 最新的在前。
	Changelog []pluginChangelogEntry `json:"changelog,omitempty"`
	// UpdatedAt 是包文件的修改时间（RFC3339）：「这一版是什么时候放上来的」。
	UpdatedAt string `json:"updatedAt,omitempty"`
	// PermissionDetails 是清单 permissions 节的**原样**透传：本体的市场详情页用它
	// 自己的权限渲染（与安装后的授权卡同一套）画「需要的权限」。Hub 不解释它。
	PermissionDetails json.RawMessage `json:"permissionDetails,omitempty"`
	// ToolRisks 是逐工具的风险档（清单 tools[].risk，缺省 normal）。
	ToolRisks []pluginToolRisk `json:"toolRisks,omitempty"`
	// Shareable = 清单声明了可跨机共享。
	Shareable bool `json:"shareable,omitempty"`

	// v3 全栈包扩展元数据（SIGNATURE.json、开源主仓链接与 frontend 入口，缺席时不输出，保持向后兼容）。
	Official          bool              `json:"official,omitempty"`
	License           string            `json:"license,omitempty"`
	RepositoryURL     string            `json:"repositoryUrl,omitempty"`
	ReleaseTag        string            `json:"releaseTag,omitempty"`
	PlatformAssets    map[string]string `json:"platformAssets,omitempty"`
	PlatformSHA256    map[string]string `json:"platformSha256,omitempty"`
	Ed25519Signature  string            `json:"ed25519Signature,omitempty"`
	SignerPublicKey   string            `json:"signerPublicKey,omitempty"`
	FrontendEntry     string            `json:"frontendEntry,omitempty"`
	StyleEntry        string            `json:"styleEntry,omitempty"`

	// Warning 不为空 = 包能装，但市场元数据（market.json）有问题。
	Warning string `json:"warning,omitempty"`

	// Error 不为空 = 这个文件在目录里，但它的 plugin.json 读不出来。
	//
	// **它必须出现在索引里而不是被 continue 掉。** 「解析失败就跳过」会让一个坏包
	// 从目录里安静地消失，运维看到的是「我明明放上去了」而接口一声不吭。
	// 带着错误列出来，坏包是可见的；bytes/sha256 照常给（它们只跟文件字节有关）。
	Error string `json:"error,omitempty"`
}

type pluginChangelogEntry struct {
	Version string `json:"version"`
	Notes   string `json:"notes"`
}

type pluginToolRisk struct {
	Name string `json:"name"`
	Risk string `json:"risk"`
}

// marketMeta 是包根部 market.json 的宽松读法（字段见 pluginCatalogItem）。
type marketMeta struct {
	Category  string                 `json:"category"`
	Tags      []string               `json:"tags"`
	Platforms []string               `json:"platforms"`
	Summary   string                 `json:"summary"`
	Homepage  string                 `json:"homepage"`
	Changelog []pluginChangelogEntry `json:"changelog"`
}

// vtlxManifest 是 plugin.json 的**宽松**读法：只认本页要展示的字段，其余一律忽略。
//
// 刻意不做严格解码（也不 DisallowUnknownFields）：清单的权威校验在本机安装那一刻
// 由 apps/api 的 Manifest.Validate 做，Hub 只是个会读标签的文件服务器。把严格解码
// 放在这里，只会让「主程序加了个新清单字段」变成「Hub 的目录页突然空了」。
type vtlxManifest struct {
	ID             string                     `json:"id"`
	Version        string                     `json:"version"`
	Name           string                     `json:"name"`
	Description    string                     `json:"description"`
	Author         string                     `json:"author"`
	Runtime        string                     `json:"runtime"`
	MinHostVersion string                     `json:"minHostVersion"`
	Permissions    json.RawMessage `json:"permissions"`
	Contributes    json.RawMessage `json:"contributes"`
	Tools          []struct {
		Name string `json:"name"`
		Risk string `json:"risk"`
	} `json:"tools"`
	ModelProviders []json.RawMessage `json:"modelProviders"`
	Sharing        *struct {
		Shareable bool `json:"shareable"`
	} `json:"sharing"`
	Shareable bool `json:"shareable"`
	Frontend  *struct {
		Entry string `json:"entry"`
		CSS   string `json:"css"`
	} `json:"frontend"`
	Views []struct {
		ID    string `json:"id"`
		Title string `json:"title"`
	} `json:"views"`
	CanvasNodes []struct {
		ID    string `json:"id"`
		Title string `json:"title"`
	} `json:"canvasNodes"`
	SlashCommands []struct {
		Name string `json:"name"`
	} `json:"slashCommands"`
	AgentPresets []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"agentPresets"`
}

// maxManifestBytes 限制从包里读出来的 plugin.json 大小。包是运维放上去的，不是
// 匿名上传的，但一个公开免鉴权端点上的解包动作还是要有界：一个「plugin.json」
// 声明自己有 4GB 的 zip 条目不该能把 Hub 的内存吃干。
const maxManifestBytes = 4 << 20 // 4 MB

// pluginCatalogCache 按 (文件名, 体积, mtime) 记住已经解析并哈希过的条目。
//
// 缓存在这里是**必需**而不是优化：/api/plugins 是**免鉴权**的，而生成一条索引要
// 把整个文件读一遍算 sha256。没有缓存的话，任何人反复打这个端点就等于让 Hub 反复
// 全量哈希整个托管目录。extdocs 每次请求重解析是安全的（它的内容编在二进制里、
// 就那么几 KB），这里不是。
//
// 判据用 (体积, mtime) 而不是内容哈希——否则「判断要不要重算哈希」本身就要先算
// 一次哈希。部署是覆盖写文件，mtime 必变；同体积同 mtime 的替换在这条路上不存在。
type pluginCatalogCache struct {
	mu      sync.Mutex
	entries map[string]pluginCacheEntry
}

type pluginCacheEntry struct {
	size    int64
	modNano int64
	item    pluginCatalogItem
}

func newPluginCatalogCache() *pluginCatalogCache {
	return &pluginCatalogCache{entries: map[string]pluginCacheEntry{}}
}

// get 取一条仍然有效的缓存；文件换过了（体积或 mtime 变了）就当没有。
func (c *pluginCatalogCache) get(name string, size, modNano int64) (pluginCatalogItem, bool) {
	if c == nil {
		return pluginCatalogItem{}, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[name]
	if !ok || e.size != size || e.modNano != modNano {
		return pluginCatalogItem{}, false
	}
	return e.item, true
}

func (c *pluginCatalogCache) put(name string, size, modNano int64, item pluginCatalogItem) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = map[string]pluginCacheEntry{}
	}
	c.entries[name] = pluginCacheEntry{size: size, modNano: modNano, item: item}
}

// isVtlxName 认 `<name>.vtlx`，并拒掉一切能跑出目录的写法。
// 与 safeSkillName 同姿态：{file} 是不可信输入。
func isVtlxName(name string) bool {
	if name == "" || !strings.HasSuffix(name, ".vtlx") {
		return false
	}
	if strings.ContainsAny(name, `/\`) || strings.Contains(name, "..") {
		return false
	}
	// 去掉后缀之后还得剩点东西（".vtlx" 本身不是包名）。
	return strings.TrimSuffix(name, ".vtlx") != ""
}

// buildPluginCatalog 合并 Vantaloom-plugins 开源索引条目与托管目录中的 .vtlx 包。
func (s *Server) buildPluginCatalog(baseURL string) []pluginCatalogItem {
	localItems := dedupValidPlatformSiblings(s.buildCatalogFrom(s.pluginsDir, baseURL+"/api/plugins/"))
	regItems := s.loadOpenSourceRegistryCatalog()
	if len(regItems) == 0 {
		return localItems
	}
	seen := make(map[string]bool, len(regItems))
	out := make([]pluginCatalogItem, 0, len(regItems)+len(localItems))
	for _, it := range regItems {
		seen[it.ID] = true
		out = append(out, it)
	}
	for _, it := range localItems {
		if !seen[it.ID] {
			out = append(out, it)
		}
	}
	return out
}

// examplesDir 是示例插件的托管目录：官方插件目录下的 examples/ 子目录。
//
// 示例插件（待办清单、天气查询、VTL 标签画廊、本地生图……）是给写插件的人看的参考
// 实现，不是给用户装来用的——它们不进 /api/plugins（插件市场与官网插件页都读那个），
// 改由 /api/plugin-examples 单独托管，扩展开发文档最后一节「示例插件」指过来。
// 放成子目录而不是另一个 flag：不用改服务器上的启动脚本（它不随发布包更新）。
func (s *Server) examplesDir() string {
	if strings.TrimSpace(s.pluginsDir) == "" {
		return ""
	}
	return filepath.Join(s.pluginsDir, "examples")
}

// buildCatalogFrom 扫一个目录派生索引；installPrefix 拼出每个包的下载地址。
func (s *Server) buildCatalogFrom(dir, installPrefix string) []pluginCatalogItem {
	out := make([]pluginCatalogItem, 0)
	if strings.TrimSpace(dir) == "" {
		return out
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return out
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !isVtlxName(name) {
			continue // README.md 之类的邻居不是包
		}
		info, ierr := entry.Info()
		if ierr != nil {
			continue
		}
		item := s.pluginItemIn(dir, name, info)
		// InstallURL 依赖请求的 Host，所以它在缓存**之外**填：同一个包经
		// 自建域名和经官方域名访问，拿到的安装地址必须各是各的。
		item.InstallURL = installPrefix + name
		out = append(out, item)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].File < out[j].File
	})
	return out
}

// pluginItem 取一个包的索引条目：缓存命中就用缓存，否则读文件派生并记进缓存。
// 索引与下载走同一条路，所以先下载再看索引（或反过来）都只读一次文件。
func (s *Server) pluginItem(name string, info os.FileInfo) pluginCatalogItem {
	return s.pluginItemIn(s.pluginsDir, name, info)
}

// pluginItemIn 同 pluginItem，但指定目录（示例目录与官方目录可能有同名包，缓存键
// 用完整路径）。
func (s *Server) pluginItemIn(dir, name string, info os.FileInfo) pluginCatalogItem {
	path := filepath.Join(dir, name)
	if item, ok := s.pluginCache.get(path, info.Size(), info.ModTime().UnixNano()); ok {
		return item
	}
	item := derivePluginItem(path, name, info.Size(), info.ModTime())
	s.pluginCache.put(path, info.Size(), info.ModTime().UnixNano(), item)
	return item
}

// derivePluginItem 读一个 .vtlx：算 sha256，并从根部 plugin.json 派生元数据。
// 任何一步失败都**照样返回一条**（带 Error），绝不返回「什么都没有」。
func derivePluginItem(path, name string, size int64, modTime time.Time) pluginCatalogItem {
	item := pluginCatalogItem{
		Category:  categoryOther,
		UpdatedAt: modTime.UTC().Format(time.RFC3339),
		File:  name,
		Bytes: size,
		// 兜底展示名：包名去掉后缀。清单读出来之后会被真名覆盖。
		Name: strings.TrimSuffix(name, ".vtlx"),
		ID:   strings.TrimSuffix(name, ".vtlx"),
	}

	sum, err := fileSHA256(path)
	if err != nil {
		item.Error = "读取失败: " + err.Error()
		return item
	}
	item.SHA256 = sum

	raw, market, err := readVtlxEntries(path)
	if err != nil {
		item.Error = err.Error()
		return item
	}
	var m vtlxManifest
	if err := json.Unmarshal(raw, &m); err != nil {
		item.Error = "plugin.json 不是合法 JSON: " + err.Error()
		return item
	}
	if strings.TrimSpace(m.ID) == "" {
		item.Error = "plugin.json 缺少 id"
		return item
	}

	item.ID = m.ID
	item.Version = m.Version
	if strings.TrimSpace(m.Name) != "" {
		item.Name = m.Name
	}
	item.Description = m.Description
	item.Author = m.Author
	item.Runtime = m.Runtime
	item.MinHostVersion = m.MinHostVersion
	item.Permissions = parseManifestKeyList(m.Permissions)
	item.Contributes = parseManifestKeyList(m.Contributes)
	if len(m.Permissions) > 0 && string(m.Permissions) != "null" {
		item.PermissionDetails = m.Permissions
	}
	item.Shareable = m.Shareable || (m.Sharing != nil && m.Sharing.Shareable)
	if m.Frontend != nil {
		item.FrontendEntry = strings.TrimSpace(m.Frontend.Entry)
		item.StyleEntry = strings.TrimSpace(m.Frontend.CSS)
	}
	if sigRaw, _ := readVtlxRootFile(path, "SIGNATURE.json"); len(sigRaw) > 0 {
		var sigMeta struct {
			Ed25519Signature string `json:"ed25519Signature"`
			SignerPublicKey  string `json:"signerPublicKey"`
		}
		if json.Unmarshal(sigRaw, &sigMeta) == nil {
			item.Ed25519Signature = strings.TrimSpace(sigMeta.Ed25519Signature)
			item.SignerPublicKey = strings.TrimSpace(sigMeta.SignerPublicKey)
		}
	}
	for _, t := range m.Tools {
		if t.Name != "" {
			item.Tools = append(item.Tools, t.Name)
			risk := strings.TrimSpace(t.Risk)
			if risk == "" {
				risk = "normal"
			}
			item.ToolRisks = append(item.ToolRisks, pluginToolRisk{Name: t.Name, Risk: risk})
		}
	}
	for _, v := range m.Views {
		item.Views = append(item.Views, firstNonEmpty(v.Title, v.ID))
	}
	for _, n := range m.CanvasNodes {
		item.CanvasNodes = append(item.CanvasNodes, firstNonEmpty(n.Title, n.ID))
	}
	for _, c := range m.SlashCommands {
		if c.Name != "" {
			item.SlashCommands = append(item.SlashCommands, "/"+c.Name)
		}
	}
	for _, p := range m.AgentPresets {
		item.AgentPresets = append(item.AgentPresets, firstNonEmpty(p.Name, p.ID))
	}
	item.Category = derivedCategory(m)
	if market != nil {
		var meta marketMeta
		if err := json.Unmarshal(market, &meta); err != nil {
			// market.json 坏了不该让整个包从市场里消失（plugin.json 是好的，照样能装）：
			// 退回推出来的分类，问题写进 Warning 让运维看见——不进 Error，Error 的意思是
			// 「这个包装不了」。
			item.Warning = "market.json 不是合法 JSON: " + err.Error()
		} else {
			if c := strings.TrimSpace(meta.Category); c != "" {
				item.Category = normalizeMarketCategory(c)
			}
			item.Tags = meta.Tags
			item.Platforms = normalizePlatforms(meta.Platforms)
			item.Summary = strings.TrimSpace(meta.Summary)
			item.Homepage = strings.TrimSpace(meta.Homepage)
			item.Changelog = meta.Changelog
		}
	}
	return item
}

// 推出来的分类。market.json 写了 category 就用它的；这几个名字与本体市场左侧的
// 分类栏一致（本体按出现过的分类动态列，不写死）。
const (
	categoryModelChannel = "模型渠道"
	categoryExpert       = "专家智能体"
	categoryCanvas       = "设计画布"
	categoryView         = "视图与面板"
	categoryTools        = "工具"
	categoryOther        = "其他"
)

func derivedCategory(m vtlxManifest) string {
	switch {
	case len(m.ModelProviders) > 0:
		return categoryModelChannel
	case len(m.AgentPresets) > 0:
		return categoryExpert
	case len(m.CanvasNodes) > 0:
		return categoryCanvas
	case len(m.Views) > 0:
		return categoryView
	case len(m.Tools) > 0:
		return categoryTools
	}
	return categoryOther
}

// normalizePlatforms 只留认得的平台名（与 Go 的 GOOS 同名），小写去重。
