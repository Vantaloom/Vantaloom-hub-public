package api

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	quic "github.com/quic-go/quic-go"

	"github.com/vantaloom/hub/internal/auth"
)

// ── 公网直连一键开启的 Hub 侧辅助（0.14.1）──
//
// Hub 是账号里唯一有公网视角的固定节点，为机器的「一键开启公网直连」提供
// 两个只读探测：
//   GET  /api/overlay/observed-ip          → 调用方的公网出口 IP（Hub 所见）
//   POST /api/overlay/probe {"addr":…}     → 从公网 QUIC 拨一次目标地址并
//                                            报告是否有响应（不建立会话）
// 两者都不改任何状态；probe 只对公网地址放行（私网/回环/CGNAT 拒绝，防止
// 把 Hub 当内网扫描跳板）。

// loomALPN 与 loomnet 的 QUIC ALPN 保持一致（apps/api/internal/loomnet）。
const loomALPN = "loom/1"

const overlayProbeTimeout = 3500 * time.Millisecond

// GET /api/overlay/observed-ip → {"ip":"…"}。Hub 部署在 Cloudflare Tunnel
// 后面：真实客户端 IP 在 CF-Connecting-IP；退而求其次 X-Forwarded-For 首项、
// RemoteAddr。
func (s *Server) handleOverlayObservedIP(w http.ResponseWriter, r *http.Request) {
	if auth.UserIDFromContext(r.Context()) == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	ip := clientPublicIP(r)
	if ip == "" {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "无法判定调用方公网 IP"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"ip": ip})
}

func clientPublicIP(r *http.Request) string {
	if v := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); v != "" {
		return v
	}
	if v := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); v != "" {
		if first := strings.TrimSpace(strings.Split(v, ",")[0]); first != "" {
			return first
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return strings.TrimSpace(r.RemoteAddr)
	}
	return host
}

// POST /api/overlay/probe {"addr":"1.2.3.4:51820"} → {"reachable":bool,"detail":"…"}。
// 从 Hub 的公网出口向目标发起一次 QUIC 握手：收到任何响应（包括「需要客户端
// 证书」这类握手失败——那正说明 loomnet 在听）即 reachable=true；超时无响应
// 即 false。detail 带回原样错误供 UI 直给。
func (s *Server) handleOverlayProbe(w http.ResponseWriter, r *http.Request) {
	if auth.UserIDFromContext(r.Context()) == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	var req struct {
		Addr string `json:"addr"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	addr := strings.TrimSpace(req.Addr)
	host, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "addr 必须是 host:port"})
		return
	}
	if port, err := strconv.Atoi(portStr); err != nil || port < 1 || port > 65535 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "端口无效（1–65535）"})
		return
	}
	// 只探公网地址：解析后逐 IP 校验，私网/回环/链路本地/CGNAT 一律拒绝
	// （Hub 不能被当成内网扫描跳板）。
	resolveCtx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	ips, err := net.DefaultResolver.LookupIP(resolveCtx, "ip", host)
	if err != nil || len(ips) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "无法解析目标主机名：" + host})
		return
	}
	for _, ip := range ips {
		if !isPublicIP(ip) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "只允许探测公网地址（" + ip.String() + " 属于私网/保留网段）"})
			return
		}
	}

	reachable, detail := probeQUIC(r.Context(), addr)
	writeJSON(w, http.StatusOK, map[string]any{"reachable": reachable, "detail": detail})
}

// probeQUIC 发起一次 QUIC 握手并分类结果。判定原则：凡是能证明「对方发回了
// 任何包」的结果（握手成功 / TransportError（含 TLS 证书要求）/ 版本协商 /
// stateless reset）都算可达；只有彻底无响应（握手超时）算不可达。
func probeQUIC(ctx context.Context, addr string) (bool, string) {
	dctx, cancel := context.WithTimeout(ctx, overlayProbeTimeout)
	defer cancel()
	conn, err := quic.DialAddr(dctx, addr, &tls.Config{
		InsecureSkipVerify: true,
		NextProtos:         []string{loomALPN},
		MinVersion:         tls.VersionTLS13,
	}, &quic.Config{HandshakeIdleTimeout: overlayProbeTimeout})
	if err == nil {
		_ = conn.CloseWithError(0, "vantaloom probe")
		return true, "QUIC 握手成功"
	}
	var transportErr *quic.TransportError
	var versionErr *quic.VersionNegotiationError
	var resetErr *quic.StatelessResetError
	if errors.As(err, &transportErr) || errors.As(err, &versionErr) || errors.As(err, &resetErr) {
		// 典型形态：CRYPTO_ERROR "tls: certificate required" —— loomnet 要求
		// mTLS 客户端证书，探针没带，但这正证明端口通、服务在听。
		return true, "端口有 QUIC 响应（" + err.Error() + "）"
	}
	return false, err.Error()
}

// isPublicIP 判定一个 IP 是否是可路由公网地址。
func isPublicIP(ip net.IP) bool {
	if ip == nil || ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() {
		return false
	}
	// CGNAT 100.64.0.0/10（运营商级 NAT——机器自己都到不了，更别说别人）。
	if v4 := ip.To4(); v4 != nil {
		if v4[0] == 100 && v4[1] >= 64 && v4[1] <= 127 {
			return false
		}
	}
	return true
}
