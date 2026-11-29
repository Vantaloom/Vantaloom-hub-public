package relay

import (
	"context"
	"net"
	"net/http"
	"strings"
	"sync"

	"github.com/vantaloom/hub/internal/netstats"
)

type directWSSCtxKey struct{}

func withDirectWSSRequest(r *http.Request) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), directWSSCtxKey{}, true))
}

func isDirectWSSRequest(r *http.Request) bool {
	if r == nil {
		return false
	}
	v, _ := r.Context().Value(directWSSCtxKey{}).(bool)
	return v
}

func wssReqChannelID(r *http.Request) string {
	if isDirectWSSRequest(r) {
		return netstats.ChanRelayDirectWS
	}
	return netstats.ChanRelayCFWS
}

func streamChannelID(rs relayStream) string {
	if ws, ok := rs.(*wsStream); ok {
		if ws.direct {
			return netstats.ChanRelayDirectWS
		}
		return netstats.ChanRelayCFWS
	}
	return netstats.ChanRelayQUIC
}

func connHost(addr string) string {
	addr = strings.TrimSpace(addr)
	if h, _, err := net.SplitHostPort(addr); err == nil && h != "" {
		return h
	}
	return addr
}

var (
	dynOriginMu      sync.RWMutex
	dynAllowedOrigin = map[string]bool{}
)

// SetDynamicAllowedOrigins 热更新额外的 WSS 允许浏览器 Origin（内网运维台配置）。
func SetDynamicAllowedOrigins(origins []string) {
	next := make(map[string]bool, len(origins))
	for _, raw := range origins {
		if trimmed := strings.TrimSpace(raw); trimmed != "" {
			next[trimmed] = true
		}
	}
	dynOriginMu.Lock()
	dynAllowedOrigin = next
	dynOriginMu.Unlock()
}

func isDynamicOriginAllowed(origin string) bool {
	dynOriginMu.RLock()
	ok := dynAllowedOrigin[origin]
	dynOriginMu.RUnlock()
	return ok
}

// SetStatsTracker 绑定统一的多渠道流量与异常审计追踪器。
func (s *Server) SetStatsTracker(tr *netstats.Tracker) {
	s.mu.Lock()
	s.stats = tr
	s.mu.Unlock()
}

func (s *Server) statsTracker() *netstats.Tracker {
	s.mu.RLock()
	tr := s.stats
	s.mu.RUnlock()
	return tr
}

func (s *Server) recordAnomaly(channelID, event, source, detail string) {
	if tr := s.statsTracker(); tr != nil {
		tr.RecordAnomaly(channelID, event, source, detail)
	}
}

// ControlBreakdown 按传输渠道（直连 WSS / CF 反代 WSS / UDP QUIC）统计当前在线控制流机器数。
func (s *Server) ControlBreakdown() map[string]int64 {
	out := map[string]int64{
		netstats.ChanRelayDirectWS: 0,
		netstats.ChanRelayCFWS:     0,
		netstats.ChanRelayQUIC:     0,
	}
	s.mu.RLock()
	for _, cc := range s.controls {
		out[streamChannelID(cc.stream)]++
	}
	for _, cc := range s.rendezvous {
		out[streamChannelID(cc.stream)]++
	}
	s.mu.RUnlock()
	return out
}

// EnsureCertificate 幂等加载或生成中继私钥与自签证书（即使 UDP QUIC 未开启，也能为 443 直连入口与 SPKI 指纹展示提供证书）。
func (s *Server) EnsureCertificate() (string, error) {
	s.mu.RLock()
	if len(s.cert.Certificate) > 0 && s.spki != "" {
		spki := s.spki
		s.mu.RUnlock()
		return spki, nil
	}
	keyFile := s.keyFile
	s.mu.RUnlock()

	tlsConf, spki, err := selfSignTLSConfig(keyFile)
	if err != nil {
		return "", err
	}

	s.mu.Lock()
	if len(s.cert.Certificate) == 0 {
		s.cert = tlsConf.Certificates[0]
		s.spki = spki
	} else {
		spki = s.spki
	}
	s.mu.Unlock()
	return spki, nil
}

// KeyFilePath 返回当前配置的中继私钥落盘路径（未落盘时为空串）。
func (s *Server) KeyFilePath() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.keyFile
}

// DirectBoundAddr 返回直连 WSS/API 当前实际绑定的本地 TCP 地址（未启用时为空串）。
func (s *Server) DirectBoundAddr() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.directBoundAddr
}

// ReconfigureWSSDirect 在运行期热启停或热切换公网直连 TLS 监听（无需依赖 UDP QUIC 是否开启）。
func (s *Server) ReconfigureWSSDirect(ctx context.Context, listenAddr, publicAddr string) (string, error) {
	listenAddr = strings.TrimSpace(listenAddr)
	publicAddr = strings.TrimSpace(publicAddr)

	if listenAddr == "" || publicAddr == "" {
		s.StopWSSDirect()
		return "", nil
	}

	s.mu.Lock()
	if s.directHTTP != nil && s.directListenSpec == listenAddr {
		s.wssDirectAddr = publicAddr
		bound := s.directBoundAddr
		s.mu.Unlock()
		return bound, nil
	}
	oldSrv := s.directHTTP
	s.directHTTP = nil
	s.wssDirectAddr = ""
	s.directBoundAddr = ""
	s.directListenSpec = ""
	s.mu.Unlock()

	if oldSrv != nil {
		_ = oldSrv.Close()
	}

	if _, err := s.EnsureCertificate(); err != nil {
		return "", err
	}
	addr, err := s.ServeWSSDirect(ctx, listenAddr, publicAddr)
	if err != nil {
		return "", err
	}
	return addr.String(), nil
}

// StopWSSDirect 关闭当前运行中的直连 WSS/API 监听。
func (s *Server) StopWSSDirect() {
	s.mu.Lock()
	oldSrv := s.directHTTP
	s.directHTTP = nil
	s.wssDirectAddr = ""
	s.directBoundAddr = ""
	s.directListenSpec = ""
	s.mu.Unlock()
	if oldSrv != nil {
		_ = oldSrv.Close()
	}
}
