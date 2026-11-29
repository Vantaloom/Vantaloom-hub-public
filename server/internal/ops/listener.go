package ops

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/vantaloom/hub/internal/netstats"
)

// BindInterfaceOption 描述运维面板下拉菜单可选的监听网卡/地址项。
type BindInterfaceOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
	Iface string `json:"iface"`
}

// ListBindableInterfaces 动态枚举宿主机当前可用网卡地址，不硬编码任何私有网段。
func ListBindableInterfaces() []BindInterfaceOption {
	opts := []BindInterfaceOption{
		{Value: "0.0.0.0", Label: "所有 IPv4 网卡 (0.0.0.0 · 默认对外)", Iface: "all-ipv4"},
		{Value: "::", Label: "所有 IPv4 / IPv6 双栈网卡 (::)", Iface: "all-dual"},
		{Value: "127.0.0.1", Label: "仅本机回环 (127.0.0.1 · 仅反代或隧道转发)", Iface: "loopback"},
	}
	seen := map[string]bool{
		"0.0.0.0":   true,
		"::":        true,
		"127.0.0.1": true,
	}

	ifaces, err := net.Interfaces()
	if err != nil {
		return opts
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			var ip net.IP
			switch v := a.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			}
			if ip == nil || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() {
				continue
			}
			ipStr := ip.String()
			if seen[ipStr] {
				continue
			}
			seen[ipStr] = true
			fam := "IPv4"
			if ip.To4() == nil {
				fam = "IPv6"
			}
			opts = append(opts, BindInterfaceOption{
				Value: ipStr,
				Label: fmt.Sprintf("%s (%s · %s)", ipStr, iface.Name, fam),
				Iface: iface.Name,
			})
		}
	}
	return opts
}

// IsLoopbackPortOccupied 主动拨号探测本机端口是否已有任何进程在监听。
// Windows 下若其它进程未设 SO_EXCLUSIVEADDRUSE 监听 0.0.0.0:PORT，直接 Listen("127.0.0.1:PORT")
// 可能误判为可用并抢占连接，因此必须先做短超时 TCP 拨号探测。
func IsLoopbackPortOccupied(port int) bool {
	if port <= 0 || port > 65535 {
		return true
	}
	pStr := strconv.Itoa(port)
	for _, host := range []string{"127.0.0.1", "[::1]", "localhost"} {
		target := host + ":" + pStr
		if !strings.HasPrefix(host, "[") {
			target = net.JoinHostPort(host, pStr)
		}
		conn, err := net.DialTimeout("tcp", target, 150*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			return true
		}
	}
	return false
}

// ListenLoopbackExclusive 在 127.0.0.1:<port> 打开排他监听（先做主动拨号防冲突检查）。
func ListenLoopbackExclusive(port int) (net.Listener, error) {
	if port <= 0 || port > 65535 {
		return nil, fmt.Errorf("invalid port %d", port)
	}
	if IsLoopbackPortOccupied(port) {
		return nil, fmt.Errorf("port %d is already in use", port)
	}
	return net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", port))
}

// FindFreePublicPort 在首次初始化且默认对外端口被占用时，向后顺延寻找可用端口（避开 mgmtPort）。
func FindFreePublicPort(host string, startPort, mgmtPort, maxAttempts int) int {
	if startPort <= 0 {
		startPort = DefaultPublicPort
	}
	if maxAttempts <= 0 {
		maxAttempts = 80
	}
	for i := 0; i < maxAttempts; i++ {
		candidate := startPort + i
		if candidate > 65535 {
			break
		}
		if candidate == mgmtPort {
			continue
		}
		if IsLoopbackPortOccupied(candidate) {
			continue
		}
		addr := formatBindAddr(host, candidate)
		ln, err := net.Listen("tcp", addr)
		if err == nil {
			_ = ln.Close()
			return candidate
		}
	}
	return startPort
}

func formatBindAddr(host string, port int) string {
	h := strings.TrimSpace(host)
	if h == "" {
		h = DefaultPublicHost
	}
	if h == "::" {
		return fmt.Sprintf(":%d", port)
	}
	return net.JoinHostPort(h, strconv.Itoa(port))
}

type ListenerSnapshot struct {
	Host      string    `json:"publicHost"`
	Port      int       `json:"publicPort"`
	BoundAddr string    `json:"publicAddr"`
	Running   bool      `json:"publicRunning"`
	StartedAt time.Time `json:"publicStartedAt,omitempty"`
	LastError string    `json:"publicLastError,omitempty"`
}

// PublicListenerManager 管理对外 HTTP 服务的动态热绑定（改端口、改监听网卡无需重启守护进程）。
type PublicListenerManager struct {
	mu        sync.Mutex
	handler   http.Handler
	stats     *netstats.Tracker
	srv       *http.Server
	ln        net.Listener
	host      string
	port      int
	boundAddr string
	running   bool
	startedAt time.Time
	lastError string
}

func NewPublicListenerManager(handler http.Handler) *PublicListenerManager {
	return &PublicListenerManager{handler: handler}
}

func (m *PublicListenerManager) SetStatsTracker(tr *netstats.Tracker) {
	m.mu.Lock()
	m.stats = tr
	m.mu.Unlock()
}

func newHardenedHTTPServer(addr string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
}

func (m *PublicListenerManager) Snapshot() ListenerSnapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	return ListenerSnapshot{
		Host:      m.host,
		Port:      m.port,
		BoundAddr: m.boundAddr,
		Running:   m.running,
		StartedAt: m.startedAt,
		LastError: m.lastError,
	}
}

func (m *PublicListenerManager) StartInitial(host string, port int, mgmtPort int, allowPortFallback bool) (ListenerSnapshot, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	host = strings.TrimSpace(host)
	if host == "" {
		host = DefaultPublicHost
	}
	if port <= 0 || port > 65535 {
		port = DefaultPublicPort
	}
	if port == mgmtPort && conflictsWithLoopback(host) {
		if allowPortFallback {
			port = FindFreePublicPort(host, port+1, mgmtPort, 80)
		} else {
			err := fmt.Errorf("对外端口 %d 不能与本机内部运维端口相同", port)
			m.host = host
			m.port = port
			m.lastError = err.Error()
			return m.snapshotLocked(), err
		}
	}

	ln, actualPort, err := openPublicListener(host, port, mgmtPort, allowPortFallback)
	if err != nil {
		m.host = host
		m.port = port
		m.running = false
		m.lastError = err.Error()
		return m.snapshotLocked(), err
	}

	m.attachLocked(host, actualPort, ln)
	return m.snapshotLocked(), nil
}

// Rebind 热切换对外端口与监听网卡；若新端口不可用，保持原监听不中断或自动回滚。
func (m *PublicListenerManager) Rebind(host string, port int, mgmtPort int) (ListenerSnapshot, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	host = strings.TrimSpace(host)
	if host == "" {
		host = DefaultPublicHost
	}
	if port <= 0 || port > 65535 {
		return m.snapshotLocked(), fmt.Errorf("端口号必须在 1 到 65535 之间")
	}
	if port == mgmtPort && conflictsWithLoopback(host) {
		return m.snapshotLocked(), fmt.Errorf("对外端口 %d 与当前本机内部运维端口冲突，请换用其他端口", port)
	}
	if err := validateBindHost(host); err != nil {
		return m.snapshotLocked(), err
	}

	if m.running && m.host == host && m.port == port {
		return m.snapshotLocked(), nil
	}

	prevHost, prevPort, wasRunning := m.host, m.port, m.running

	// 场景 A：更换到不同端口 -> 先尝试打开新端口监听，成功后再优雅关闭旧监听（零中断风险）。
	if !m.running || port != prevPort {
		newLn, _, err := openPublicListener(host, port, mgmtPort, false)
		if err != nil {
			return m.snapshotLocked(), fmt.Errorf("绑定 %s:%d 失败: %w", host, port, err)
		}
		m.stopCurrentLocked()
		m.attachLocked(host, port, newLn)
		log.Printf("[ops] 对外 HTTP 监听已热切换至 %s", m.boundAddr)
		return m.snapshotLocked(), nil
	}

	// 场景 B：同一端口切换绑定网卡（如 0.0.0.0:6050 -> 127.0.0.1:6050）-> 先停旧监听再绑新网卡，失败立即回滚。
	m.stopCurrentLocked()
	newLn, _, err := openPublicListener(host, port, mgmtPort, false)
	if err != nil {
		if wasRunning {
			if rbLn, _, rbErr := openPublicListener(prevHost, prevPort, mgmtPort, false); rbErr == nil {
				m.attachLocked(prevHost, prevPort, rbLn)
			} else {
				m.lastError = rbErr.Error()
			}
		}
		return m.snapshotLocked(), fmt.Errorf("绑定网卡 %s:%d 失败（已保持原配置）: %w", host, port, err)
	}
	m.attachLocked(host, port, newLn)
	log.Printf("[ops] 对外 HTTP 监听网卡已热切换至 %s", m.boundAddr)
	return m.snapshotLocked(), nil
}

func (m *PublicListenerManager) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.stopCurrentLocked()
}

func (m *PublicListenerManager) stopCurrentLocked() {
	if m.srv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = m.srv.Shutdown(ctx)
		cancel()
		_ = m.srv.Close()
		m.srv = nil
	}
	if m.ln != nil {
		_ = m.ln.Close()
		m.ln = nil
	}
	m.running = false
}

func (m *PublicListenerManager) attachLocked(host string, port int, ln net.Listener) {
	addr := ln.Addr().String()
	if m.stats != nil {
		ln = m.stats.WrapListener(netstats.ChanCFHTTP, ln)
	}
	srv := newHardenedHTTPServer(addr, m.handler)
	m.srv = srv
	m.ln = ln
	m.host = host
	m.port = port
	m.boundAddr = formatBindAddr(host, port)
	m.running = true
	m.startedAt = time.Now().UTC()
	m.lastError = ""

	go func(s *http.Server, l net.Listener) {
		if err := s.Serve(l); err != nil && !errors.Is(err, http.ErrServerClosed) {
			m.mu.Lock()
			if m.srv == s {
				m.running = false
				m.lastError = err.Error()
			}
			m.mu.Unlock()
			log.Printf("[ops] public listener stopped unexpectedly: %v", err)
		}
	}(srv, ln)
}

func (m *PublicListenerManager) snapshotLocked() ListenerSnapshot {
	return ListenerSnapshot{
		Host:      m.host,
		Port:      m.port,
		BoundAddr: m.boundAddr,
		Running:   m.running,
		StartedAt: m.startedAt,
		LastError: m.lastError,
	}
}

func conflictsWithLoopback(host string) bool {
	switch strings.ToLower(strings.TrimSpace(host)) {
	case "", "0.0.0.0", "::", "127.0.0.1", "::1", "localhost":
		return true
	default:
		return false
	}
}

func validateBindHost(host string) error {
	if host == "0.0.0.0" || host == "::" || host == "127.0.0.1" || host == "::1" || host == "localhost" {
		return nil
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return fmt.Errorf("无效的网卡 IP 地址 %q", host)
	}
	for _, opt := range ListBindableInterfaces() {
		if opt.Value == ip.String() {
			return nil
		}
	}
	return fmt.Errorf("网卡地址 %s 不在当前主机可用接口列表中", host)
}

func openPublicListener(host string, port, mgmtPort int, allowFallback bool) (net.Listener, int, error) {
	tryOnce := func(p int) (net.Listener, error) {
		if conflictsWithLoopback(host) && IsLoopbackPortOccupied(p) {
			return nil, fmt.Errorf("端口 %d 已被本机其他进程占用", p)
		}
		addr := formatBindAddr(host, p)
		network := "tcp"
		if host == "0.0.0.0" || host == "127.0.0.1" {
			network = "tcp4"
		}
		return net.Listen(network, addr)
	}

	ln, err := tryOnce(port)
	if err == nil {
		return ln, port, nil
	}
	if !allowFallback {
		return nil, port, err
	}
	for delta := 1; delta <= 80; delta++ {
		cand := port + delta
		if cand > 65535 {
			break
		}
		if cand == mgmtPort {
			continue
		}
		if ln2, err2 := tryOnce(cand); err2 == nil {
			log.Printf("[ops] 默认对外端口 %d 已被占用，已自动避退至 %d", port, cand)
			return ln2, cand, nil
		}
	}
	return nil, port, err
}
