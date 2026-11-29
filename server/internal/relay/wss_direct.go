package relay

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"time"

	"github.com/vantaloom/hub/internal/netstats"
)

// 直连 WSS 中继（2026-10-15，主仓 #129）。
//
// 背景：中国大量网络（校园网、企业网、部分移动网络）**除 DNS 外一律丢弃出站 UDP**。
// 在这些网络里 QUIC 中继（UDP 7343）与 P2P 打洞都不可能成功，客户端只剩 WSS 回退；
// 而 WSS 回退经 Cloudflare Tunnel——Cloudflare 免费套餐把国内用户调度到海外边缘，
// 实测一条电路 RTT 400–800ms（本机校园网 → 生产 Hub：TCP 直连 14ms，经 Cloudflare 的
// 中继 500ms）。
//
// 这里在公网 TCP 端口上**直接**提供同一个 WSS 中继端点，不经 Cloudflare：
//   - 证书就是 QUIC 中继那把自签证书（同一个 SPKI 指纹），客户端照 QUIC 的办法钉扎，
//     不依赖任何 CA；
//   - 只挂 /api/loom-relay 与 SetDirectHandler 显式加上的几条（官方渠道网关、云空间
//     隧道）——Hub 的其余 HTTP API 仍然只在 127.0.0.1:6050，经 Cloudflare 对外（中继
//     这条路上能做的事与 QUIC 中继完全相同：要么带账号 JWT，要么带会合键，容量另有上限；
//     加挂的处理器各自鉴权）；
//   - 端口用 443：最严格的网络也放行 TCP 443，云安全组通常也已开放。
//
// 坐标由 LOOM_RELAY_TCP_ADDR 声明（公网 host:port），监听起来之后才经
// /api/overlay/config 下发 wssDirectUrl——没监听成功绝不下发死地址。

// ServeWSSDirect 在 listenAddr（如 ":443"）上起 TLS 监听，只服务 WSS 中继端点。
// publicAddr 是对外坐标（如 "203.0.113.5:443"），监听成功后由 WSSDirectAddr 报告。
// 必须在 Start 成功之后调用（要用它生成的证书）。ctx 取消即关闭。返回实际监听地址。
func (s *Server) ServeWSSDirect(ctx context.Context, listenAddr, publicAddr string) (net.Addr, error) {
	s.mu.RLock()
	cert := s.cert
	s.mu.RUnlock()
	if len(cert.Certificate) == 0 {
		return nil, errors.New("中继未启动（没有证书），不能提供直连 WSS")
	}
	ln, err := net.Listen("tcp", listenAddr)
	if err != nil {
		return nil, fmt.Errorf("监听 TCP %s: %w", listenAddr, err)
	}
	boundRawAddr := ln.Addr()
	if tr := s.statsTracker(); tr != nil {
		ln = tr.WrapListener(netstats.ChanDirectTLS, ln)
	}
	tlsConf := &tls.Config{
		Certificates: []tls.Certificate{cert},
		NextProtos:   []string{"http/1.1"},
		MinVersion:   tls.VersionTLS13,
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/loom-relay", func(w http.ResponseWriter, r *http.Request) {
		s.HandleWebSocket(w, withDirectWSSRequest(r))
	})
	s.mu.RLock()
	for pattern, h := range s.directExtra {
		mux.Handle(pattern, h)
	}
	s.mu.RUnlock()
	srv := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
		// 公网 443 上永远有扫描器：它们的握手失败每秒几条，不能刷满 Hub 日志，但计入直连异常计数。
		ErrorLog: log.New(quietHandshakeErrors{srv: s}, "", 0),
	}

	s.mu.Lock()
	s.wssDirectAddr = publicAddr
	s.directBoundAddr = boundRawAddr.String()
	s.directListenSpec = listenAddr
	s.directHTTP = srv
	s.mu.Unlock()
	go func() {
		<-ctx.Done()
		_ = srv.Close()
	}()
	go func() {
		err := srv.Serve(tls.NewListener(ln, tlsConf))
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("[relay] 直连 WSS 监听退出: %v", err)
		}
		s.mu.Lock()
		if s.directHTTP == srv {
			s.wssDirectAddr = ""
			s.directBoundAddr = ""
			s.directListenSpec = ""
			s.directHTTP = nil
		}
		s.mu.Unlock()
	}()
	return boundRawAddr, nil
}

// SetDirectHandler 在直连监听上多挂一条路由（必须在 ServeWSSDirect 之前调用）。
//
// 官方渠道的网关（Vantaloom-hub#6）与云空间隧道入口（Vantaloom#223）用它：国内用户直连
// 这台机器比绕 Cloudflare 快一个数量级。挂上来的处理器**自己鉴权**——这个监听在公网上，
// 前面没有任何中间件。pattern 可以带方法（"GET /x"）。
//
// 2026-11-14（主仓 0.23.17）起 main.go 还把整棵 "/api/" 与 "/v1/" 挂上来：有的网络到
// Cloudflare 只能建 TCP、一发数据就卡死，运行时在那里只能经这个入口登录、注册、收信令。
// 上面几条更具体的路由照旧优先（ServeMux 按最具体匹配）。
func (s *Server) SetDirectHandler(pattern string, h http.Handler) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.directExtra == nil {
		s.directExtra = map[string]http.Handler{}
	}
	s.directExtra[pattern] = h
}

// DirectServesAPI 报告直连入口是否也提供 Hub API（挂了 "/api/"）且已经在监听。
// /api/overlay/config 据此下发 apiDirect，运行时只认带这个声明的入口——旧 Hub 的直连
// 入口上 /api/auth/me 是 404，拿它当退路会把「连不上」变成「令牌无效」。
func (s *Server) DirectServesAPI() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, ok := s.directExtra["/api/"]
	return ok && s.wssDirectAddr != ""
}

// WSSDirectAddr 返回直连 WSS 中继的公网坐标；没起来（未配置 / 监听失败 / 已退出）
// 时为 ""，/api/overlay/config 据此不下发 wssDirectUrl。
func (s *Server) WSSDirectAddr() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.wssDirectAddr
}

// quietHandshakeErrors 丢掉 net/http 的「TLS handshake error」（公网扫描器），其余
// 照常写进 Hub 日志。
type quietHandshakeErrors struct {
	srv *Server
}

func (q quietHandshakeErrors) Write(p []byte) (int, error) {
	if bytes.Contains(p, []byte("TLS handshake error")) {
		if q.srv != nil {
			if tr := q.srv.statsTracker(); tr != nil {
				tr.AddError(netstats.ChanDirectTLS)
			}
		}
		return len(p), nil
	}
	log.Printf("[relay] 直连 WSS: %s", bytes.TrimSpace(p))
	return len(p), nil
}
