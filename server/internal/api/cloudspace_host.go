package api

import (
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/vantaloom/hub/internal/auth"
	"github.com/vantaloom/hub/internal/netstats"
)

// ── 云空间的独立源（HUB_SPACE_HOST，主仓 #170）──────────────────────────────
//
// 机器的整套前端经 cloudbridge 反代出来，**必须住在一个独立的源上**，不能挂在 Hub
// 控制台域名的 /space 前缀下：
//   - 同源 = 机器页面与 Hub 控制台共享源（localStorage 里的 Hub 登录态、同源请求），
//     机器端的任何一段脚本都能以用户身份调 Hub 的 API；
//   - 机器前端的静态资源与接口一律按**根路径**引用（/_next/…、/api/local/…、/v1/…），
//     挂在前缀下根本加载不起来。
//
// 所以：配置了 HUB_SPACE_HOST（如 space.example.com）时，Host 等于它的请求整条
// 走云空间这一面——Hub 自己只占一个落地路径（spaceEnterPath，令牌换 cookie），其余
// **每一条路径**（含 /api/、/v1/）都原样反代给会话绑定的那台机器；控制台那个域名上
// 不再反代任何机器页面。没配置时云空间的数据面不对外（launch 明确报错，不铸会话）。
//
// 云空间这一面刻意绕开控制台的 CORS 包装与 Server.ServeHTTP 预置的 JSON 头：它是另一个
// 源，不该带上控制台 API 的 `Access-Control-Allow-Origin: *`。

// spaceEnterPath 是独立源上 Hub 唯一占用的路径：?t=<令牌> → 种 cookie → 302 到 "/"。
// 选一个机器前端不会用到的前缀（机器的路由在 /、/_next/、/api/、/v1/ 下）。
const spaceEnterPath = "/_cloudspace/enter"

// ConfigureCloudSpaceHost 设置云空间的独立源（host 或 host:port；空 = 不对外）。
// 返回一行给启动日志看的说明。支持运行期热修改。
func (s *Server) ConfigureCloudSpaceHost(host string) string {
	normalized := strings.ToLower(shareSanitizeHost(host))
	s.policyMu.Lock()
	s.spaceHost = normalized
	s.policyMu.Unlock()
	switch {
	case normalized != "":
		return "independent origin " + normalized
	case strings.TrimSpace(host) != "":
		return "DISABLED: invalid HUB_SPACE_HOST"
	default:
		return "disabled (HUB_SPACE_HOST empty)"
	}
}

func (s *Server) currentSpaceHost() string {
	s.policyMu.RLock()
	h := s.spaceHost
	s.policyMu.RUnlock()
	return h
}

// isCloudSpaceHost 报告这个请求是不是打在云空间的独立源上。只看 r.Host——
// X-Forwarded-Host 是客户端可伪造的，路由决定不能交给它。
func (s *Server) isCloudSpaceHost(r *http.Request) bool {
	h := s.currentSpaceHost()
	if h == "" {
		return false
	}
	return sameHost(h, r.Host)
}

// sameHost 比较配置的主机与请求的 Host：配置没写端口时，请求上的端口忽略（:443、
// 隧道转进来的内部端口都算同一个主机）；配置写了端口时必须一致（本机自测用）。
func sameHost(configured, requested string) bool {
	requested = strings.ToLower(strings.TrimSpace(requested))
	if strings.Contains(configured, ":") && !strings.HasPrefix(configured, "[") {
		return requested == configured
	}
	if i := strings.LastIndexByte(requested, ':'); i >= 0 && !strings.Contains(requested[i+1:], "]") {
		requested = requested[:i]
	}
	return requested == configured
}

// WithCloudSpaceHost 包在顶层处理器外面：独立源上的请求交给云空间这一面，其余照旧。
// 没配置独立源时原样返回 next。
func (s *Server) WithCloudSpaceHost(next http.Handler) http.Handler {
	if s.currentSpaceHost() == "" {
		return next
	}
	return s.WithDynamicCloudSpaceHost(next)
}

// WithDynamicCloudSpaceHost 始终挂载独立源路由判断（供生产进程支持内网后台热开启/修改云空间独立域名）。
func (s *Server) WithDynamicCloudSpaceHost(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.isCloudSpaceHost(r) {
			s.serveCloudSpace(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// serveCloudSpace 是独立源上的全部行为：落地路径换 cookie，其余验 cookie 后原样反代。
func (s *Server) serveCloudSpace(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Robots-Tag", "noindex")
	// 插件工程面板的通道（cloudspace_panel.go）：面板 iframe 是无同源沙箱，它的请求是
	// 「跨站 + Origin: null + 不带 cookie」，过不了下面的来源闸门与 cookie。它有自己的
	// 凭据（钥匙 + 机器侧的面板令牌），所以在闸门之前分走。
	if strings.HasPrefix(r.URL.Path, spacePanelPrefix) {
		s.serveSpacePanel(w, r)
		return
	}
	if !s.spaceRequestAllowed(r) {
		if tr := s.statsTracker(); tr != nil {
			tr.RecordAnomaly(netstats.ChanCFHTTP, "net_cloudspace_csrf_blocked", r.RemoteAddr, "云空间拦截跨站非顶层或异常 Origin 请求 method="+r.Method)
		}
		writeSpaceMessage(w, http.StatusForbidden, "请求来源不对",
			"云空间只受理它自己页面发出的请求。请在 Hub 控制台的「云空间」里点一台机器来打开它。")
		return
	}
	if r.URL.Path == spaceEnterPath {
		s.handleSpaceEnter(w, r)
		return
	}
	sess := s.sessionFromCookie(r)
	if sess == nil {
		writeSpaceMessage(w, http.StatusUnauthorized, "请从云空间列表打开",
			"这个云空间会话不存在、已过期或被撤销了。请在 Hub 控制台的「云空间」里点一台机器来打开它。")
		return
	}
	if r.URL.Path == spacePanelBasePath {
		s.handleSpacePanelBase(w, r, sess)
		return
	}
	s.proxyToMachine(w, r, sess, r.URL.Path)
}

// spaceRequestAllowed 是独立源上的来源闸门。独立源与同一注册域下的其它子站「同站」，
// SameSite=Strict 的 cookie 挡不住它们：兄弟子站上的一段脚本能带着用户的云空间 cookie
// 往机器上发写请求（CSRF），或把机器页面框进自己的 iframe。所以：
//   - Sec-Fetch-Site 是 same-site / cross-site 时，只放行顶层导航（GET/HEAD 打开文档）。
//     从控制台点开云空间就是一次同站顶层导航；fetch、iframe、img、表单提交一律拒。
//   - 改状态的方法另外要求 Origin 就是独立源本身（覆盖不发 Sec-Fetch-* 的旧浏览器）。
//     浏览器对同源的 POST / PUT / PATCH / DELETE 都会带 Origin。
func (s *Server) spaceRequestAllowed(r *http.Request) bool {
	switch r.Header.Get("Sec-Fetch-Site") {
	case "same-site", "cross-site":
		if r.Header.Get("Sec-Fetch-Mode") != "navigate" || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
			return false
		}
		if dest := r.Header.Get("Sec-Fetch-Dest"); dest != "" && dest != "document" {
			return false
		}
	}
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return true
	}
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" || origin == "null" {
		return false
	}
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return false
	}
	if isSecureRequest(r) && u.Scheme != "https" {
		return false
	}
	return sameHost(s.currentSpaceHost(), u.Host)
}

// spaceCookieName 是独立源上会话 cookie 的名字。https 上用 __Host- 前缀：浏览器只接受
// 带 Secure、Path=/、不写 Domain 的 __Host- cookie，兄弟子站就没法往父域上种一个同名
// cookie 把用户塞进别人的会话。明文（本机自测）用不了这个前缀，退回原名。
func spaceCookieName(r *http.Request) string {
	if isSecureRequest(r) {
		return "__Host-" + cloudSpaceCookieName
	}
	return cloudSpaceCookieName
}

// handleSpaceEnter 处理独立源上的落地：校验令牌 → 换一枚新令牌种进只属于这个源的
// HttpOnly cookie（不写 Domain，浏览器就只在这个主机上带它；链接里那枚随即作废）→
// 302 到 "/"，把令牌从地址栏抹掉（免得泄进历史 / Referer）。范式照主仓
// controllernode/boot.go 的 ?vtlboot= cookie 门。
func (s *Server) handleSpaceEnter(w http.ResponseWriter, r *http.Request) {
	tok := strings.TrimSpace(r.URL.Query().Get("t"))
	if tok == "" {
		writeSpaceMessage(w, http.StatusBadRequest, "链接不完整", "请回到 Hub 控制台的「云空间」重新打开。")
		return
	}
	sess, err := s.store.GetValidCloudSpaceSessionByTokenHash(auth.HashAPIKey(tok))
	if err != nil {
		writeSpaceMessage(w, http.StatusInternalServerError, "暂时无法打开", "服务出了点问题，请稍后重试。")
		return
	}
	if sess == nil {
		writeSpaceMessage(w, http.StatusUnauthorized, "链接已失效", "这个云空间链接无效、已经用过、已过期或被撤销了。请回到 Hub 控制台的「云空间」重新打开。")
		return
	}
	// 链接只能落地一次：换一枚新令牌进 cookie，链接里那枚作废——链接即便泄进了日志 /
	// 历史 / 截图，也换不出第二个会话。
	cookieTok, err := genCloudSpaceToken()
	if err != nil {
		writeSpaceMessage(w, http.StatusInternalServerError, "暂时无法打开", "服务出了点问题，请稍后重试。")
		return
	}
	rotated, err := s.store.RotateCloudSpaceSessionToken(sess.ID, auth.HashAPIKey(tok), auth.HashAPIKey(cookieTok))
	if err != nil {
		writeSpaceMessage(w, http.StatusInternalServerError, "暂时无法打开", "服务出了点问题，请稍后重试。")
		return
	}
	if !rotated {
		writeSpaceMessage(w, http.StatusUnauthorized, "链接已失效", "这个云空间链接无效、已经用过、已过期或被撤销了。请回到 Hub 控制台的「云空间」重新打开。")
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     spaceCookieName(r),
		Value:    cookieTok,
		Path:     "/",
		HttpOnly: true,
		Secure:   isSecureRequest(r),
		SameSite: http.SameSiteStrictMode,
		Expires:  sess.ExpiresAt,
		MaxAge:   int(time.Until(sess.ExpiresAt).Seconds()),
	})
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, "/", http.StatusFound)
}

// handleConsoleSpace 是控制台域名上的 /space 与 /space/*：云空间已经不在这里了，只给一句
// 指路的话（不反代任何机器页面）。
func (s *Server) handleConsoleSpace(w http.ResponseWriter, r *http.Request) {
	if s.currentSpaceHost() == "" {
		writeSpaceMessage(w, http.StatusNotFound, "云空间未开放", "这个 Hub 还没有配置云空间的独立地址。")
		return
	}
	writeSpaceMessage(w, http.StatusNotFound, "云空间在独立地址上", "请回到 Hub 控制台的「云空间」，从机器列表里重新打开。")
}

// spaceLaunchURL 拼出独立源上的落地链接（令牌只出现这一次，落地后被 302 抹掉）。
// 独立源是本机回环地址（自测）且控制台请求本身是明文时用 http，其余一律 https。
func (s *Server) spaceLaunchURL(r *http.Request, token string) string {
	sh := s.currentSpaceHost()
	scheme := "https"
	if shareIsLocalHost(sh) && !isSecureRequest(r) {
		scheme = "http"
	}
	return scheme + "://" + sh + spaceEnterPath + "?t=" + token
}
