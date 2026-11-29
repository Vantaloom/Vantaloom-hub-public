package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/vantaloom/hub/internal/auth"
	"github.com/vantaloom/hub/internal/models"
	"github.com/vantaloom/hub/internal/store"
)

// ── 会话分享（0.16.54）───────────────────────────────────────────────────────
//
// 本机把一段紧凑转录 POST 上来，Hub 存原文并回一条公开链接；`GET /share/{id}`
// 由 Go 直接吐一份**自包含 HTML**（内联样式、零外部请求、不需要 JS）。契约见
// docs/conversation-export-and-share.md §4。
//
// 三条纪律，改这个文件之前先读一遍：
//
//  1. **id 就是密码**。分享页公开无鉴权，链接是唯一的准入凭据，所以 id 是高熵
//     随机串（store.newShareID）。不要给这条路加「按用户列全部」之类的公开入口。
//  2. **载荷全是用户内容，且这一页是公网页面**。所以渲染时每一个来自载荷的字符串
//     都过 html.EscapeString，正文按**纯文本 + 保留换行**渲染。
//     **绝不解析 markdown、绝不对载荷派生的值用 template.HTML**——在这一页上
//     渲染 markdown 等于把任意 HTML 注入公网页面（`<img src=x onerror=…>` 一行
//     就够了）。想让分享页"更好看"的人请从 CSS 下手，不要从解析器下手。
//  3. **链接里的域名从请求推导**，不硬编码端口。公网地址是裸域名
//     https://vanta.timefiles.online（Cloudflare Tunnel，443）；带上 `:6050`
//     必 502——那是服务器本机绑定口。

const (
	// shareMaxPayloadBytes 是上传载荷上限（本机侧同一个常量，超了就先裁再传并
	// 如实告知裁掉了多少）。
	shareMaxPayloadBytes = 4 << 20
	// shareFallbackBaseURL 是推导不出请求域名时的回落。**没有端口**：公网入口
	// 是 Cloudflare Tunnel 上的裸域名。
	shareFallbackBaseURL = "https://vanta.timefiles.online"
	// shareTitleMaxRunes 是标题的存储上限（页面标题与列表都用它）。
	shareTitleMaxRunes = 200
)

// ── 载荷（与 apps/api/internal/server 侧的 sharePayload 同形）──
//
// 字段刻意与本机侧逐字对齐；Hub 只解渲染需要的部分，其余原样存 BLOB。

type sharePayload struct {
	Version       int                 `json:"version"`
	Title         string              `json:"title"`
	ExportedAt    string              `json:"exportedAt"`
	Source        shareSource         `json:"source"`
	Conversations []shareConversation `json:"conversations"`
}

type shareSource struct {
	MachineID      string `json:"machineId,omitempty"`
	ConversationID string `json:"conversationId,omitempty"`
}

type shareConversation struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Role     string `json:"role"`
	Name     string `json:"name,omitempty"`
	ParentID string `json:"parentId,omitempty"`
	Depth    int    `json:"depth"`
	// Truncated 是因预算被丢掉的字符数。它必须显示出来——一份**看起来完整**的
	// 截断转录比一份标了截断的糟得多。
	Truncated int          `json:"truncated,omitempty"`
	Rounds    []shareRound `json:"rounds"`
}

type shareRound struct {
	N     int         `json:"n"`
	AtMs  int64       `json:"atMs,omitempty"`
	Items []shareItem `json:"items"`
}

type shareItem struct {
	T       string `json:"t"`
	Text    string `json:"text,omitempty"`
	Label   string `json:"label,omitempty"`
	Title   string `json:"title,omitempty"`
	Status  string `json:"status,omitempty"`
	AtMs    int64  `json:"atMs,omitempty"`
	ChildID string `json:"childId,omitempty"`
}

// shareListItem 是 GET /api/share 的一行：元信息 + 拼好的链接，**不含正文**。
type shareListItem struct {
	models.SharedConversation
	URL string `json:"url"`
}

// ── 受保护的三条路由 ──

// POST /api/share — 创建一条分享，回 {id, url}。
func (s *Server) handleCreateShare(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserIDFromContext(r.Context())

	// 多读一个字节，这样「刚好等于上限」和「超了」能分开——不信任声明的
	// Content-Length。
	body, err := io.ReadAll(io.LimitReader(r.Body, shareMaxPayloadBytes+1))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "读取请求体失败"})
		return
	}
	if len(body) > shareMaxPayloadBytes {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{
			"error": fmt.Sprintf("分享内容超过 %s 上限，请先按轮次裁剪后再上传", shareHumanBytes(shareMaxPayloadBytes)),
		})
		return
	}

	var payload sharePayload
	if err := json.Unmarshal(body, &payload); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "载荷不是合法 JSON"})
		return
	}
	if payload.Version != 1 {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": fmt.Sprintf("不支持的载荷版本 %d（本 Hub 只认 version=1）", payload.Version),
		})
		return
	}
	if len(payload.Conversations) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "载荷里没有任何会话内容"})
		return
	}

	title := shareTruncateRunes(strings.TrimSpace(payload.Title), shareTitleMaxRunes)
	if title == "" {
		title = "未命名会话"
	}
	rounds := 0
	for _, conv := range payload.Conversations {
		rounds += len(conv.Rounds)
	}

	rec, err := s.store.CreateSharedConversation(
		userID, title, payload.Source.MachineID, payload.Source.ConversationID,
		len(payload.Conversations), rounds, body,
	)
	if err != nil {
		log.Printf("create share error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}

	writeJSON(w, http.StatusCreated, map[string]string{
		"id":  rec.ID,
		"url": shareURL(r, rec.ID),
	})
}

// GET /api/share — 列出调用者自己的分享（最新在前，不含正文）。
func (s *Server) handleListShares(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserIDFromContext(r.Context())
	recs, err := s.store.ListSharedConversationsByUser(userID)
	if err != nil {
		log.Printf("list shares error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	items := make([]shareListItem, 0, len(recs))
	for _, rec := range recs {
		items = append(items, shareListItem{SharedConversation: rec, URL: shareURL(r, rec.ID)})
	}
	writeJSON(w, http.StatusOK, map[string]any{"shares": items})
}

// DELETE /api/share/{id} — 只删自己的；别人的（或不存在的）一律 404。
//
// 刻意不区分「不是你的」与「不存在」：区分了就等于给出一个存在性探测口，而
// 分享 id 的全部保护就是「猜不到」。
func (s *Server) handleDeleteShare(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserIDFromContext(r.Context())
	id := r.PathValue("id")

	if err := s.store.DeleteSharedConversation(id, userID); err != nil {
		if errors.Is(err, store.ErrShareNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "分享不存在"})
			return
		}
		log.Printf("delete share error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

// ── 公开分享页 ──

// GET /share/{id} — 服务端渲染的自包含 HTML。**无鉴权**：链接即凭据。
func (s *Server) handleSharePage(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	rec, body, err := s.store.GetSharedConversation(id)
	if err != nil {
		if !errors.Is(err, store.ErrShareNotFound) {
			log.Printf("get share error: %v", err)
		}
		writeSharePage(w, http.StatusNotFound, renderShareMissingPage())
		return
	}

	var payload sharePayload
	if err := json.Unmarshal(body, &payload); err != nil {
		// 存进来的时候是解得开的，所以走到这里说明记录坏了。诚实报错，别渲染
		// 一个空壳让读者以为「作者分享了一段空对话」。
		log.Printf("share payload unmarshal error (id=%s): %v", id, err)
		writeSharePage(w, http.StatusInternalServerError, renderShareBrokenPage())
		return
	}

	// 计数是 best-effort：掉一次浏览数远好过让页面打不开。
	if err := s.store.BumpSharedConversationViews(id); err != nil {
		log.Printf("bump share views error (id=%s): %v", id, err)
	}

	writeSharePage(w, http.StatusOK, renderSharePage(rec, payload))
}

// writeSharePage 统一写 HTML 响应头。
//
// Server.ServeHTTP 给所有响应预置了 `Content-Type: application/json`，这里必须
// 覆盖掉（此刻还没 WriteHeader，所以覆盖是有效的）。noindex 是有意的：未列出的
// 分享不该被搜索引擎收录——链接是私下给人的，不是发布。
func writeSharePage(w http.ResponseWriter, status int, page string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("X-Robots-Tag", "noindex")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, page)
}

// ── 链接推导 ──

// shareURL 拼出一条分享的公开地址。
func shareURL(r *http.Request, id string) string {
	return shareBaseURL(r) + "/share/" + id
}

// shareBaseURL 从请求推导站点根地址。
//
// 生产链路是 Cloudflare Tunnel → 127.0.0.1:6050，隧道会带上 X-Forwarded-Proto
// 并保留原 Host，所以「先看转发头、再看 Host」就能拿到用户真正访问的域名。
// **绝不硬编码端口**：公网地址是裸域名，加 `:6050` 必 502。
// 什么都推导不出来（Host 为空/畸形）时回落到官方域名。
func shareBaseURL(r *http.Request) string {
	host := shareSanitizeHost(firstHeaderValue(r.Header.Get("X-Forwarded-Host")))
	if host == "" {
		host = shareSanitizeHost(r.Host)
	}
	if host == "" {
		return shareFallbackBaseURL
	}

	scheme := strings.ToLower(strings.TrimSpace(firstHeaderValue(r.Header.Get("X-Forwarded-Proto"))))
	if scheme != "http" && scheme != "https" {
		switch {
		case r.TLS != nil:
			scheme = "https"
		case shareIsLocalHost(host):
			// 本机直连（开发/自测）没有 TLS，写 https 只会给出一条打不开的链接。
			scheme = "http"
		default:
			// 反代后面的明文回环：对外一定是 https。
			scheme = "https"
		}
	}
	return scheme + "://" + host
}

// firstHeaderValue 取逗号分隔头的第一个值（多层代理会往后追加）。
func firstHeaderValue(v string) string {
	if i := strings.IndexByte(v, ','); i >= 0 {
		v = v[:i]
	}
	return strings.TrimSpace(v)
}

// shareSanitizeHost 只放行 host[:port] 该有的字符。转发头是客户端可伪造的，
// 放任何东西进 URL 都会变成一条被别人指定内容的链接。
func shareSanitizeHost(host string) string {
	host = strings.TrimSpace(host)
	if host == "" || len(host) > 253 {
		return ""
	}
	for _, c := range host {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		case c == '.' || c == '-' || c == ':' || c == '[' || c == ']':
		default:
			return ""
		}
	}
	return host
}

// shareIsLocalHost 判断 host 是不是本机地址（决定回落 scheme）。
func shareIsLocalHost(host string) bool {
	h := host
	if i := strings.LastIndexByte(h, ':'); i >= 0 && !strings.Contains(h[i+1:], "]") {
		h = h[:i]
	}
	h = strings.Trim(h, "[]")
	return h == "localhost" || h == "::1" || h == "0.0.0.0" || strings.HasPrefix(h, "127.")
}

// ── 渲染 ──

// shareRoleLabels 把会话角色译成人话（未知值原样显示）。
var shareRoleLabels = map[string]string{
	"main":      "主会话",
	"subagent":  "子代理",
	"peer":      "同伴",
	"sidequery": "旁问",
	"fork":      "分叉",
}

// shareStatusLabels 是工具行上的状态标记。`done` 不在表里——每一行都挂个「完成」
// 只是噪声，值得标出来的是**没有正常结束**的那些。
var shareStatusLabels = map[string]string{
	"error":     "失败",
	"failed":    "失败",
	"denied":    "已拒绝",
	"cancelled": "已取消",
	"canceled":  "已取消",
	"running":   "进行中",
	"pending":   "等待中",
}

const shareCSS = `*,*::before,*::after{box-sizing:border-box}
:root{color-scheme:light dark;
--bg:#f6f6f7;--surface:#fff;--border:#e4e4e9;--text:#1b1b1f;--dim:#66666f;--faint:#93939c;
--user-bg:#edeff4;--user-border:#dcdfe8;--note-bg:#f4f3ef;--note-bar:#c9c3b3;
--sub-bg:#f2f5f4;--sub-bar:#b9c9c4;--link:#4b47c9}
@media (prefers-color-scheme:dark){:root{
--bg:#131316;--surface:#1a1a1e;--border:#2b2b32;--text:#e6e6ea;--dim:#9a9aa5;--faint:#6e6e79;
--user-bg:#22242b;--user-border:#31343d;--note-bg:#1e1d1a;--note-bar:#5a533f;
--sub-bg:#191d1c;--sub-bar:#3b4a46;--link:#a6b1f7}}
html{-webkit-text-size-adjust:100%}
body{margin:0;background:var(--bg);color:var(--text);
font:15px/1.68 -apple-system,BlinkMacSystemFont,"Segoe UI","PingFang SC","Hiragino Sans GB","Microsoft YaHei",system-ui,sans-serif;
overflow-wrap:break-word}
a{color:var(--link)}
.page{max-width:840px;margin:0 auto;padding:30px 16px 72px}
.head{padding-bottom:18px;margin-bottom:26px;border-bottom:1px solid var(--border)}
.brand{font-size:11px;letter-spacing:.18em;text-transform:uppercase;color:var(--faint)}
h1{margin:9px 0 7px;font-size:22px;line-height:1.35;font-weight:600}
.meta{margin:0;font-size:12.5px;color:var(--dim)}
.round{margin:0 0 24px}
.round-head{display:flex;align-items:baseline;gap:8px;margin:0 0 9px;font-size:11.5px;color:var(--faint)}
.rn{font-weight:600;color:var(--dim);
font-family:ui-monospace,SFMono-Regular,Menlo,Consolas,"Liberation Mono",monospace}
.item{margin:0 0 11px;max-width:100%}
.who{margin-bottom:3px;font-size:11.5px;color:var(--faint)}
.text{white-space:pre-wrap;overflow-wrap:anywhere;max-width:100%;overflow-x:auto}
.user{width:fit-content;max-width:88%;margin-left:auto;padding:9px 13px;
background:var(--user-bg);border:1px solid var(--user-border);border-radius:13px 13px 4px 13px}
.user .who{text-align:right}
.tool{display:flex;gap:7px;align-items:baseline;font-size:12.5px;color:var(--dim)}
.tool .lab{flex:none;color:var(--faint)}
.tool .ttl{min-width:0;overflow-wrap:anywhere}
.tool .st{flex:none;font-size:11px;color:var(--faint)}
.note{padding:8px 12px;background:var(--note-bg);border-left:2px solid var(--note-bar);border-radius:0 8px 8px 0}
.note-title,.sub-title{margin-bottom:3px;font-size:12.5px;font-weight:600;color:var(--dim)}
.sub{padding:8px 12px;background:var(--sub-bg);border-left:2px solid var(--sub-bar);border-radius:0 8px 8px 0}
.sub-id{font-size:11px;color:var(--faint);
font-family:ui-monospace,SFMono-Regular,Menlo,Consolas,"Liberation Mono",monospace}
.trunc{margin:0 0 16px;font-size:12px;color:var(--faint)}
.conv{margin:26px 0 0;background:var(--surface);border:1px solid var(--border);border-radius:12px}
.conv>summary{padding:12px 14px;font-size:13.5px;color:var(--dim);cursor:pointer}
.conv[open]>summary{border-bottom:1px solid var(--border)}
.conv-body{padding:18px 14px 2px}
.empty{font-size:13.5px;color:var(--faint)}
footer{margin-top:40px;padding-top:16px;border-top:1px solid var(--border);
font-size:12px;line-height:1.7;color:var(--faint)}
.center{max-width:520px;margin:0 auto;padding:18vh 16px;text-align:center}
.center h1{font-size:19px}
.center p{font-size:13.5px;color:var(--dim)}
@media (max-width:520px){.page{padding:22px 12px 56px}.user{max-width:100%}}`

// renderSharePage 渲染整页。
//
// 全程手写字符串拼接 + html.EscapeString：载荷里的每一个字符串都是用户内容，
// 而这一页在公网上。正文按纯文本渲染（CSS 的 white-space:pre-wrap 保留换行），
// **不解析 markdown**——见文件头第 2 条。
func renderSharePage(rec models.SharedConversation, payload sharePayload) string {
	title := strings.TrimSpace(payload.Title)
	if title == "" {
		title = strings.TrimSpace(rec.Title)
	}
	if title == "" {
		title = "未命名会话"
	}

	var b strings.Builder
	writeShareHead(&b, title+" · Vantaloom 分享")
	b.WriteString(`<main class="page">`)

	// 页头
	b.WriteString(`<header class="head"><div class="brand">Vantaloom</div><h1>`)
	b.WriteString(html.EscapeString(title))
	b.WriteString(`</h1><p class="meta">`)
	b.WriteString(html.EscapeString(shareHeaderMeta(rec, payload)))
	b.WriteString(`</p></header>`)

	for i, conv := range payload.Conversations {
		if i == 0 {
			// 主会话：直接铺开。
			writeShareConversationBody(&b, conv)
			continue
		}
		// 其余会话（子代理/同伴/旁问/分叉）默认折叠——它们是下钻内容，不该
		// 把主线埋掉。
		b.WriteString(`<details class="conv"><summary>`)
		b.WriteString(html.EscapeString(shareConversationSummary(conv)))
		b.WriteString(`</summary><div class="conv-body">`)
		writeShareConversationBody(&b, conv)
		b.WriteString(`</div></details>`)
	}

	b.WriteString(`<footer>这段对话由 Vantaloom 分享，拿到链接的人都能打开。<br>`)
	b.WriteString(`作者可以随时在 Hub 的「分享」页删除它。</footer>`)
	b.WriteString(`</main></body></html>`)
	return b.String()
}

// renderShareMissingPage 是 id 不存在（或已被作者删除）时的页面。
func renderShareMissingPage() string {
	var b strings.Builder
	writeShareHead(&b, "分享不存在 · Vantaloom")
	b.WriteString(`<main class="center"><div class="brand">Vantaloom</div>`)
	b.WriteString(`<h1>这个分享已被作者删除或不存在</h1>`)
	b.WriteString(`<p>链接可能已经失效，或者被复制错了。</p></main></body></html>`)
	return b.String()
}

// renderShareBrokenPage 是记录存在但正文解不开时的页面（诚实报错，不装空对话）。
func renderShareBrokenPage() string {
	var b strings.Builder
	writeShareHead(&b, "分享无法显示 · Vantaloom")
	b.WriteString(`<main class="center"><div class="brand">Vantaloom</div>`)
	b.WriteString(`<h1>这个分享的内容无法显示</h1>`)
	b.WriteString(`<p>存档已损坏。请让作者重新分享一次。</p></main></body></html>`)
	return b.String()
}

// writeShareHead 写 <head>（内联样式，零外部请求）。
func writeShareHead(b *strings.Builder, docTitle string) {
	b.WriteString(`<!DOCTYPE html><html lang="zh-CN"><head><meta charset="utf-8">`)
	b.WriteString(`<meta name="viewport" content="width=device-width,initial-scale=1">`)
	// 未列出的分享不该被搜索引擎收录：链接是私下给人的，不是发布。
	b.WriteString(`<meta name="robots" content="noindex,nofollow">`)
	b.WriteString(`<title>`)
	b.WriteString(html.EscapeString(docTitle))
	b.WriteString(`</title><style>`)
	b.WriteString(shareCSS)
	b.WriteString(`</style></head><body>`)
}

// shareHeaderMeta 是页头那一行元信息：导出时间 · 几个会话 · 几轮 · 多大。
func shareHeaderMeta(rec models.SharedConversation, payload sharePayload) string {
	parts := []string{}
	if at := shareFormatRFC3339(payload.ExportedAt); at != "" {
		parts = append(parts, "导出于 "+at)
	} else if !rec.CreatedAt.IsZero() {
		parts = append(parts, "分享于 "+rec.CreatedAt.Format("2006-01-02 15:04")+" UTC")
	}
	rounds := 0
	for _, conv := range payload.Conversations {
		rounds += len(conv.Rounds)
	}
	if len(payload.Conversations) > 1 {
		parts = append(parts, fmt.Sprintf("%d 个会话", len(payload.Conversations)))
	}
	parts = append(parts, fmt.Sprintf("%d 轮", rounds))
	if rec.Size > 0 {
		parts = append(parts, shareHumanBytes(rec.Size))
	}
	return strings.Join(parts, " · ")
}

// shareConversationSummary 是折叠会话的标题行：角色 · 名字 — 标题（N 轮）。
func shareConversationSummary(conv shareConversation) string {
	role := shareRoleLabels[conv.Role]
	if role == "" {
		role = strings.TrimSpace(conv.Role)
	}
	if role == "" {
		role = "会话"
	}
	head := role
	if name := strings.TrimSpace(conv.Name); name != "" {
		head += " · " + name
	}
	if title := strings.TrimSpace(conv.Title); title != "" && title != strings.TrimSpace(conv.Name) {
		head += " — " + shareTruncateRunes(title, 80)
	}
	return fmt.Sprintf("%s（%d 轮）", head, len(conv.Rounds))
}

// writeShareConversationBody 渲染一个会话的全部轮次。
func writeShareConversationBody(b *strings.Builder, conv shareConversation) {
	if conv.Truncated > 0 {
		// 截断必须显示出来。
		b.WriteString(`<p class="trunc">`)
		b.WriteString(html.EscapeString(fmt.Sprintf("本会话有 %d 个字符因体积上限没有包含在分享里。", conv.Truncated)))
		b.WriteString(`</p>`)
	}
	if len(conv.Rounds) == 0 {
		b.WriteString(`<p class="empty">这个会话没有内容。</p>`)
		return
	}
	for _, round := range conv.Rounds {
		writeShareRound(b, round)
	}
}

// writeShareRound 渲染一轮：`[R<n>]` + 时间 + 轮内条目。
func writeShareRound(b *strings.Builder, round shareRound) {
	b.WriteString(`<section class="round"><div class="round-head"><span class="rn">`)
	b.WriteString(html.EscapeString(fmt.Sprintf("[R%d]", round.N)))
	b.WriteString(`</span>`)
	if at := shareFormatMillis(round.AtMs); at != "" {
		b.WriteString(`<span>`)
		b.WriteString(html.EscapeString(at))
		b.WriteString(`</span>`)
	}
	b.WriteString(`</div>`)
	for _, item := range round.Items {
		writeShareItem(b, item)
	}
	b.WriteString(`</section>`)
}

// writeShareItem 渲染轮内的一个条目。
func writeShareItem(b *strings.Builder, item shareItem) {
	switch item.T {
	case "user":
		b.WriteString(`<div class="item user"><div class="who">用户</div><div class="text">`)
		b.WriteString(html.EscapeString(item.Text))
		b.WriteString(`</div></div>`)

	case "assistant":
		b.WriteString(`<div class="item assistant"><div class="who">助手</div><div class="text">`)
		b.WriteString(html.EscapeString(item.Text))
		b.WriteString(`</div></div>`)

	case "tool":
		// 工具调用 = 对话流里**没展开**时的那一行：label · title。
		b.WriteString(`<div class="item tool">`)
		if label := strings.TrimSpace(item.Label); label != "" {
			b.WriteString(`<span class="lab">`)
			b.WriteString(html.EscapeString(label))
			b.WriteString(` ·</span>`)
		}
		b.WriteString(`<span class="ttl">`)
		b.WriteString(html.EscapeString(shareFirstNonEmpty(item.Title, item.Text)))
		b.WriteString(`</span>`)
		if st := shareStatusLabels[strings.ToLower(strings.TrimSpace(item.Status))]; st != "" {
			b.WriteString(`<span class="st">`)
			b.WriteString(html.EscapeString(st))
			b.WriteString(`</span>`)
		}
		b.WriteString(`</div>`)

	case "note":
		b.WriteString(`<div class="item note">`)
		if title := strings.TrimSpace(item.Title); title != "" {
			b.WriteString(`<div class="note-title">`)
			b.WriteString(html.EscapeString(title))
			b.WriteString(`</div>`)
		}
		b.WriteString(`<div class="text">`)
		b.WriteString(html.EscapeString(item.Text))
		b.WriteString(`</div></div>`)

	case "subagent":
		b.WriteString(`<div class="item sub"><div class="sub-title">`)
		b.WriteString(html.EscapeString(shareSubagentHead(item)))
		b.WriteString(`</div>`)
		if text := strings.TrimSpace(item.Text); text != "" {
			b.WriteString(`<div class="text">`)
			b.WriteString(html.EscapeString(item.Text))
			b.WriteString(`</div>`)
		}
		if child := strings.TrimSpace(item.ChildID); child != "" {
			b.WriteString(`<div class="sub-id">`)
			b.WriteString(html.EscapeString(child))
			b.WriteString(`</div>`)
		}
		b.WriteString(`</div>`)

	default:
		// 未知类型：按「有什么显示什么」的一行降级，绝不静默丢——丢掉的条目在
		// 页面上是看不出来的，读者会以为对话本来就长这样。
		text := shareFirstNonEmpty(item.Text, item.Title, item.Label)
		if text == "" {
			return
		}
		b.WriteString(`<div class="item tool"><span class="ttl">`)
		b.WriteString(html.EscapeString(text))
		b.WriteString(`</span></div>`)
	}
}

// shareSubagentHead 是子代理块的标题行。
func shareSubagentHead(item shareItem) string {
	head := strings.TrimSpace(item.Label)
	if head == "" {
		head = "子代理"
	}
	if title := strings.TrimSpace(item.Title); title != "" {
		head += " · " + title
	}
	if st := shareStatusLabels[strings.ToLower(strings.TrimSpace(item.Status))]; st != "" {
		head += "（" + st + "）"
	}
	return head
}

// ── 小工具 ──

// shareFormatMillis 把 Unix 毫秒渲染成 `2026-09-09 08:14 UTC`。
//
// 标 UTC 是有意的：这一页没有 JS，读者的时区不可知，按服务器本地时区渲染却不
// 标注等于给一个**看起来是本地时间**的错误时间。
func shareFormatMillis(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return time.UnixMilli(ms).UTC().Format("2006-01-02 15:04") + " UTC"
}

// shareFormatRFC3339 把 RFC3339 时间串渲染成同一形态；解不开就返回空。
func shareFormatRFC3339(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return ""
	}
	return t.UTC().Format("2006-01-02 15:04") + " UTC"
}

// shareHumanBytes 把字节数渲染成人读的量级。
func shareHumanBytes(n int) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/float64(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(n)/float64(1<<10))
	default:
		return fmt.Sprintf("%d B", n)
	}
}

// shareTruncateRunes 按**字符**（不是字节）截断，避免把一个中文字切成半个。
func shareTruncateRunes(s string, max int) string {
	if max <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return string(runes[:max]) + "…"
}

// shareFirstNonEmpty 返回第一个非空（去空白后）的串。
func shareFirstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
