// hub-portwatch：Hub 机器上的端口管家。
//
// 一个常驻的小程序（SYSTEM 计划任务，开机自启），网页界面只听 127.0.0.1:9890：
//   - 哪些端口在监听、绑在哪、归哪个进程 / 服务 / 计划任务、是干什么的（ports.json 里写的用途）；
//   - 每个端口的流量（Windows 内核网络 ETW 事件：TCP 与 UDP 的收发字节都有），连接 / 会话日志按天落盘；
//   - 每个对外端口一个开关：Windows 防火墙的入站拦截规则（防火墙默认放行，只拦被关掉的端口）。
//
// 这个文件是与平台无关的部分（数据结构、流量记账、事件解析），有单测；系统调用都在 *_windows.go 里。
package main

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

// ── 已知端口（ports.json）────────────────────────────────────────────────────

// KnownPort 是一个端口的说明：界面上的名字、用途，以及它是不是管理通道（关之前要二次确认）。
type KnownPort struct {
	Proto string `json:"proto"` // tcp | udp
	Port  uint16 `json:"port"`
	// PortEnd：非 0 时这一条管 Port..PortEnd 一段端口（比如一组 ssh 转发）。
	PortEnd uint16 `json:"portEnd,omitempty"`
	// Process：按进程认（Port 为 0）——端口每次启动都可能不同的服务（比如运行时的 UDP 端口）。
	Process string `json:"process,omitempty"`
	Name    string `json:"name"`
	Purpose string `json:"purpose"`
	// Lifeline：远程管理靠它（SSH、远程桌面）。关闭要确认，且不许所有管理通道同时关掉。
	Lifeline bool `json:"lifeline,omitempty"`
	// Expected：它应该一直在监听；没在监听时界面上提示「没在跑」。
	Expected bool `json:"expected,omitempty"`
}

type knownKey struct {
	proto string
	port  uint16
}

// defaultKnownPorts 是 Windows 自带的那些端口，任何机器上都一样。机器自己的服务写在 ports.json。
var defaultKnownPorts = []KnownPort{
	{Proto: "tcp", Port: 22, Name: "SSH", Purpose: "远程管理（OpenSSH）", Lifeline: true},
	{Proto: "tcp", Port: 3389, Name: "远程桌面", Purpose: "RDP 远程桌面", Lifeline: true},
	{Proto: "udp", Port: 3389, Name: "远程桌面（UDP）", Purpose: "RDP 的 UDP 加速通道"},
	{Proto: "tcp", Port: 135, Name: "RPC", Purpose: "Windows RPC 端点映射（一般不该对公网开）"},
	{Proto: "tcp", Port: 139, Name: "NetBIOS", Purpose: "Windows 文件共享（旧协议，一般不该对公网开）"},
	{Proto: "tcp", Port: 445, Name: "SMB", Purpose: "Windows 文件共享（不该对公网开）"},
	{Proto: "tcp", Port: 5357, Name: "WSD", Purpose: "Windows 网络发现"},
	{Proto: "tcp", Port: 5985, Name: "WinRM", Purpose: "Windows 远程管理（HTTP）"},
	{Proto: "tcp", Port: 47001, Name: "WinRM", Purpose: "Windows 远程管理（监听器）"},
	{Proto: "udp", Port: 123, Name: "NTP", Purpose: "Windows 时间同步"},
	{Proto: "udp", Port: 137, Name: "NetBIOS", Purpose: "NetBIOS 名称服务"},
	{Proto: "udp", Port: 138, Name: "NetBIOS", Purpose: "NetBIOS 数据报"},
	{Proto: "udp", Port: 500, Name: "IKE", Purpose: "IPsec 密钥交换"},
	{Proto: "udp", Port: 4500, Name: "IKE NAT-T", Purpose: "IPsec NAT 穿越"},
	{Proto: "udp", Port: 3702, Name: "WS-Discovery", Purpose: "Windows 网络发现"},
	{Proto: "udp", Port: 5353, Name: "mDNS", Purpose: "多播 DNS"},
	{Proto: "udp", Port: 5355, Name: "LLMNR", Purpose: "局域网名称解析"},
}

// knownSet 是全部端口说明：按端口的，和按进程的。
type knownSet struct {
	ports     map[knownKey]KnownPort
	processes []KnownPort
}

// lookup 找一个端口的说明：先按端口，再按占用它的进程。
func (s knownSet) lookup(proto string, port uint16, process string) (KnownPort, bool) {
	if k, ok := s.ports[knownKey{proto, port}]; ok {
		return k, true
	}
	for _, k := range s.processes {
		if strings.EqualFold(k.Process, process) && (k.Proto == "" || k.Proto == proto) {
			k.Proto, k.Port = proto, port
			return k, true
		}
	}
	return KnownPort{}, false
}

// loadKnownPorts 读 ports.json（不存在就只用默认的），机器自己的条目覆盖默认的。
func loadKnownPorts(path string) (knownSet, error) {
	set := knownSet{ports: map[knownKey]KnownPort{}}
	out := set.ports
	for _, k := range defaultKnownPorts {
		out[knownKey{k.Proto, k.Port}] = k
	}
	if path == "" {
		return set, nil
	}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return set, nil
	}
	if err != nil {
		return set, err
	}
	var file struct {
		Ports []KnownPort `json:"ports"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		return set, fmt.Errorf("ports.json: %w", err)
	}
	for _, k := range file.Ports {
		k.Proto = strings.ToLower(strings.TrimSpace(k.Proto))
		if k.Process != "" && k.Port == 0 {
			if k.Proto != "" && k.Proto != "tcp" && k.Proto != "udp" {
				return set, fmt.Errorf("ports.json: 条目 %q 的 proto 不对", k.Name)
			}
			set.processes = append(set.processes, k)
			continue
		}
		if (k.Proto != "tcp" && k.Proto != "udp") || k.Port == 0 || (k.PortEnd != 0 && k.PortEnd < k.Port) {
			return set, fmt.Errorf("ports.json: 条目 %q 的 proto / port 不对", k.Name)
		}
		end := k.Port
		if k.PortEnd != 0 {
			end = k.PortEnd
		}
		for p := uint32(k.Port); p <= uint32(end); p++ {
			one := k
			one.Port, one.PortEnd = uint16(p), 0
			out[knownKey{k.Proto, uint16(p)}] = one
		}
	}
	return set, nil
}

// ── 监听的端口 ───────────────────────────────────────────────────────────────

// Socket 是系统表里的一行（TCP 监听 / UDP 绑定）。
type Socket struct {
	Proto string
	Addr  net.IP
	Port  uint16
	PID   uint32
}

// Owner 是进程的归属：进程名、路径、服务、计划任务。
type Owner struct {
	PID      uint32   `json:"pid"`
	Process  string   `json:"process"`
	Exe      string   `json:"exe,omitempty"`
	Services []string `json:"services,omitempty"`
	Task     string   `json:"task,omitempty"`
}

// exposure 说一组绑定地址对外不对外：都是回环 = 仅本机；有 0.0.0.0 / :: = 所有网卡；否则列出网卡地址。
func exposure(addrs []net.IP) (external bool, label string) {
	var specific []string
	for _, ip := range addrs {
		switch {
		case ip.IsLoopback():
		case ip.IsUnspecified():
			return true, "所有网卡"
		default:
			specific = append(specific, ip.String())
		}
	}
	if len(specific) == 0 {
		return false, "仅本机"
	}
	sort.Strings(specific)
	return true, strings.Join(specific, ", ")
}

// ── 流量记账 ─────────────────────────────────────────────────────────────────

// NetEvent 是一条内核网络事件（ETW Microsoft-Windows-Kernel-Network），已经换成本机 / 对端两侧。
type NetEvent struct {
	Proto      string // tcp | udp
	Kind       string // data | open | close
	Recv       bool   // data：true = 收到（入），false = 发出（出）
	Size       uint32
	PID        uint32
	LocalIP    net.IP
	LocalPort  uint16
	RemoteIP   net.IP
	RemotePort uint16
}

// Kernel-Network 的事件 id（清单里的定义；IPv4 / IPv6 各一套）。
const (
	evTCPSend4, evTCPRecv4, evTCPConnect4, evTCPDisconnect4, evTCPAccept4 = 10, 11, 12, 13, 15
	evTCPSend6, evTCPRecv6, evTCPConnect6, evTCPDisconnect6, evTCPAccept6 = 26, 27, 28, 29, 31
	evUDPSend4, evUDPRecv4                                               = 42, 43
	evUDPSend6, evUDPRecv6                                               = 58, 59
)

// parseKernelNetwork 把一条事件的 id 与载荷换成 NetEvent。载荷开头都是
// PID(4) size(4) daddr saddr dport(2) sport(2)，地址 4 或 16 字节，端口是网络字节序。
// TCP 的事件不管收发，daddr / dport 都是对端、saddr / sport 是本机；UDP 的「收到」按包的方向记：
// daddr 是本机、saddr 才是对端（生产机上实测：DNS 回包的 daddr 是本机网卡地址 + 临时端口）。
func parseKernelNetwork(id uint16, data []byte) (NetEvent, bool) {
	var ev NetEvent
	addrLen := 4
	switch id {
	case evTCPSend4, evTCPRecv4, evTCPConnect4, evTCPDisconnect4, evTCPAccept4:
		ev.Proto = "tcp"
	case evTCPSend6, evTCPRecv6, evTCPConnect6, evTCPDisconnect6, evTCPAccept6:
		ev.Proto, addrLen = "tcp", 16
	case evUDPSend4, evUDPRecv4:
		ev.Proto = "udp"
	case evUDPSend6, evUDPRecv6:
		ev.Proto, addrLen = "udp", 16
	default:
		return ev, false
	}
	switch id {
	case evTCPSend4, evTCPSend6, evUDPSend4, evUDPSend6:
		ev.Kind = "data"
	case evTCPRecv4, evTCPRecv6, evUDPRecv4, evUDPRecv6:
		ev.Kind, ev.Recv = "data", true
	case evTCPConnect4, evTCPConnect6, evTCPAccept4, evTCPAccept6:
		ev.Kind = "open"
	case evTCPDisconnect4, evTCPDisconnect6:
		ev.Kind = "close"
	}
	need := 8 + 2*addrLen + 4
	if len(data) < need {
		return ev, false
	}
	ev.PID = binary.LittleEndian.Uint32(data[0:4])
	ev.Size = binary.LittleEndian.Uint32(data[4:8])
	ev.RemoteIP = net.IP(append([]byte(nil), data[8:8+addrLen]...))
	ev.LocalIP = net.IP(append([]byte(nil), data[8+addrLen:8+2*addrLen]...))
	ev.RemotePort = binary.BigEndian.Uint16(data[8+2*addrLen:])
	ev.LocalPort = binary.BigEndian.Uint16(data[8+2*addrLen+2:])
	if id == evUDPRecv4 || id == evUDPRecv6 {
		ev.LocalIP, ev.RemoteIP = ev.RemoteIP, ev.LocalIP
		ev.LocalPort, ev.RemotePort = ev.RemotePort, ev.LocalPort
	}
	return ev, true
}

const (
	minuteSlots   = 24 * 60 // 每个端口留 24 小时的分钟级曲线
	peerCap       = 200     // 每个端口最多记这么多个对端
	recentCap     = 300     // 每个端口在内存里留这么多条最近的连接记录
	udpIdle       = 2 * time.Minute
	tcpIdle       = 15 * time.Minute // TCP 正常有 close 事件；没收到的（漏事件）闲这么久算结束
	outboundCap   = 400              // 出站对端最多记这么多
)

type minuteBucket struct {
	Minute int64 // unix 分钟
	In     uint64
	Out    uint64
}

// PeerStat 是一个对端在某个端口上的累计。
type PeerStat struct {
	IP       string    `json:"ip"`
	In       uint64    `json:"in"`
	Out      uint64    `json:"out"`
	Sessions int       `json:"sessions"`
	LastSeen time.Time `json:"lastSeen"`
}

// FlowRecord 是一条连接（TCP）/ 会话（UDP，按对端 IP:端口、闲 2 分钟算结束）的记录，也是落盘日志的一行。
type FlowRecord struct {
	Start    time.Time `json:"start"`
	End      time.Time `json:"end,omitzero"`
	Proto    string    `json:"proto"`
	Port     uint16    `json:"port"`
	Remote   string    `json:"remote"`
	In       uint64    `json:"in"`
	Out      uint64    `json:"out"`
	Process  string    `json:"process,omitempty"`
	Outbound bool      `json:"outbound,omitempty"` // 本机连出去的（Port 是对端端口）
	Open     bool      `json:"open,omitempty"`     // 还没结束（只在界面上出现，不落盘）
}

type portKey struct {
	proto string
	port  uint16
}

// portTraffic 是一个监听端口的流量。
type portTraffic struct {
	totalIn, totalOut uint64
	todayIn, todayOut uint64
	today             string // 2006-01-02
	minutes           []minuteBucket
	peers             map[string]*PeerStat
	recent            []FlowRecord
}

type flowKey struct {
	proto      string
	localPort  uint16
	remote     string // ip:port
	listenPort bool   // 本机端口是监听端口（入站服务）还是临时端口（出站）
}

type flow struct {
	rec  FlowRecord
	last time.Time
}

// OutboundStat 是一个进程连出去的一个对端。
type OutboundStat struct {
	Process  string    `json:"process"`
	Remote   string    `json:"remote"`
	Proto    string    `json:"proto"`
	In       uint64    `json:"in"`
	Out      uint64    `json:"out"`
	LastSeen time.Time `json:"lastSeen"`
}

// Traffic 是全部记账。线程安全：ETW 回调线程写，HTTP 读。
type Traffic struct {
	mu        sync.Mutex
	now       func() time.Time
	ports     map[portKey]*portTraffic
	flows     map[flowKey]*flow
	outbound  map[string]*OutboundStat // process|proto|remote
	events    uint64
	// isListening：这个本机端口是不是一个监听端口（由清点结果提供）。
	isListening func(proto string, port uint16) bool
	// processOf：pid → 进程名（出站记账用）。
	processOf func(pid uint32) string
	// sink：结束的连接记录交给它落盘。
	sink func(FlowRecord)
}

func newTraffic() *Traffic {
	return &Traffic{
		now:         time.Now,
		ports:       map[portKey]*portTraffic{},
		flows:       map[flowKey]*flow{},
		outbound:    map[string]*OutboundStat{},
		isListening: func(string, uint16) bool { return false },
		processOf:   func(uint32) string { return "" },
		sink:        func(FlowRecord) {},
	}
}

func (t *Traffic) port(k portKey) *portTraffic {
	p := t.ports[k]
	if p == nil {
		p = &portTraffic{peers: map[string]*PeerStat{}, minutes: make([]minuteBucket, 0, 64)}
		t.ports[k] = p
	}
	return p
}

func (p *portTraffic) add(now time.Time, in, out uint64) {
	day := now.Format("2006-01-02")
	if p.today != day {
		p.today, p.todayIn, p.todayOut = day, 0, 0
	}
	p.totalIn += in
	p.totalOut += out
	p.todayIn += in
	p.todayOut += out
	m := now.Unix() / 60
	if n := len(p.minutes); n > 0 && p.minutes[n-1].Minute == m {
		p.minutes[n-1].In += in
		p.minutes[n-1].Out += out
		return
	}
	p.minutes = append(p.minutes, minuteBucket{Minute: m, In: in, Out: out})
	if len(p.minutes) > minuteSlots {
		p.minutes = append(p.minutes[:0], p.minutes[len(p.minutes)-minuteSlots:]...)
	}
}

func (p *portTraffic) peer(ip string, now time.Time) *PeerStat {
	ps := p.peers[ip]
	if ps == nil {
		if len(p.peers) >= peerCap {
			// 满了：挤掉最久没见的那个。
			var oldest string
			var oldestAt time.Time
			for k, v := range p.peers {
				if oldest == "" || v.LastSeen.Before(oldestAt) {
					oldest, oldestAt = k, v.LastSeen
				}
			}
			delete(p.peers, oldest)
		}
		ps = &PeerStat{IP: ip}
		p.peers[ip] = ps
	}
	ps.LastSeen = now
	return ps
}

func (p *portTraffic) remember(rec FlowRecord) {
	p.recent = append(p.recent, rec)
	if len(p.recent) > recentCap {
		p.recent = append(p.recent[:0], p.recent[len(p.recent)-recentCap:]...)
	}
}

func hostPort(ip net.IP, port uint16) string {
	return net.JoinHostPort(ip.String(), fmt.Sprint(port))
}

// Record 记一条事件。
func (t *Traffic) Record(ev NetEvent) {
	now := t.now()
	t.mu.Lock()
	defer t.mu.Unlock()
	t.events++
	listening := t.isListening(ev.Proto, ev.LocalPort)
	key := flowKey{proto: ev.Proto, localPort: ev.LocalPort, remote: hostPort(ev.RemoteIP, ev.RemotePort), listenPort: listening}
	var in, out uint64
	if ev.Kind == "data" {
		if ev.Recv {
			in = uint64(ev.Size)
		} else {
			out = uint64(ev.Size)
		}
	}

	f := t.flows[key]
	if f == nil && ev.Kind != "close" {
		rec := FlowRecord{Start: now, Proto: ev.Proto, Remote: key.remote, Port: ev.LocalPort, Process: t.processOf(ev.PID)}
		if !listening {
			rec.Outbound = true
			rec.Port = ev.RemotePort
		}
		f = &flow{rec: rec}
		t.flows[key] = f
		if listening {
			t.port(portKey{ev.Proto, ev.LocalPort}).peer(ev.RemoteIP.String(), now).Sessions++
		}
	}
	if f != nil {
		f.last = now
		f.rec.In += in
		f.rec.Out += out
		if f.rec.Process == "" {
			f.rec.Process = t.processOf(ev.PID)
		}
	}

	if listening {
		p := t.port(portKey{ev.Proto, ev.LocalPort})
		if in+out > 0 {
			p.add(now, in, out)
			ps := p.peer(ev.RemoteIP.String(), now)
			ps.In += in
			ps.Out += out
		}
	} else if in+out > 0 {
		name := ""
		if f != nil {
			name = f.rec.Process
		}
		if name == "" {
			name = t.processOf(ev.PID)
		}
		if name == "" {
			name = "?"
		}
		okey := name + "|" + ev.Proto + "|" + key.remote
		o := t.outbound[okey]
		if o == nil {
			if len(t.outbound) >= outboundCap {
				t.evictOutbound()
			}
			o = &OutboundStat{Process: name, Remote: key.remote, Proto: ev.Proto}
			t.outbound[okey] = o
		}
		o.In += in
		o.Out += out
		o.LastSeen = now
	}

	if ev.Kind == "close" && f != nil {
		t.finish(key, f, now)
	}
}

func (t *Traffic) evictOutbound() {
	var oldest string
	var at time.Time
	for k, v := range t.outbound {
		if oldest == "" || v.LastSeen.Before(at) {
			oldest, at = k, v.LastSeen
		}
	}
	delete(t.outbound, oldest)
}

// finish 结束一条连接：进最近记录、交给落盘。调用方持锁。
func (t *Traffic) finish(key flowKey, f *flow, now time.Time) {
	delete(t.flows, key)
	f.rec.End = now
	if !f.rec.Outbound {
		t.port(portKey{f.rec.Proto, f.rec.Port}).remember(f.rec)
	}
	t.sink(f.rec)
}

// Sweep 把闲太久的连接 / 会话结束掉（UDP 没有 close 事件）。定时调用。
func (t *Traffic) Sweep() {
	now := t.now()
	t.mu.Lock()
	defer t.mu.Unlock()
	for key, f := range t.flows {
		idle := udpIdle
		if key.proto == "tcp" {
			idle = tcpIdle
		}
		if now.Sub(f.last) > idle {
			f.rec.End = f.last
			delete(t.flows, key)
			if !f.rec.Outbound {
				t.port(portKey{f.rec.Proto, f.rec.Port}).remember(f.rec)
			}
			t.sink(f.rec)
		}
	}
}

// PortSummary 是一个端口在列表里显示的流量数字。
type PortSummary struct {
	TotalIn, TotalOut uint64
	TodayIn, TodayOut uint64
	RateIn, RateOut   float64 // 最近一分钟（含当前不满的一分钟）每秒字节
	Open              int     // 正在进行的连接 / 会话
}

func (t *Traffic) Summary(proto string, port uint16) PortSummary {
	now := t.now()
	t.mu.Lock()
	defer t.mu.Unlock()
	var s PortSummary
	if p := t.ports[portKey{proto, port}]; p != nil {
		s.TotalIn, s.TotalOut = p.totalIn, p.totalOut
		if p.today == now.Format("2006-01-02") {
			s.TodayIn, s.TodayOut = p.todayIn, p.todayOut
		}
		s.RateIn, s.RateOut = rate(p.minutes, now)
	}
	for k := range t.flows {
		if k.listenPort && k.proto == proto && k.localPort == port {
			s.Open++
		}
	}
	return s
}

// rate 用最近两个分钟桶估每秒字节：上一整分钟 + 当前这一分钟已过的秒数。
func rate(minutes []minuteBucket, now time.Time) (in, out float64) {
	cur := now.Unix() / 60
	elapsed := float64(now.Unix()%60) + 1
	var sumIn, sumOut uint64
	span := elapsed
	for i := len(minutes) - 1; i >= 0 && i >= len(minutes)-2; i-- {
		b := minutes[i]
		switch b.Minute {
		case cur:
			sumIn += b.In
			sumOut += b.Out
		case cur - 1:
			sumIn += b.In
			sumOut += b.Out
			span = 60 + elapsed
		}
	}
	return float64(sumIn) / span, float64(sumOut) / span
}

// PortDetail 是点开一个端口看到的东西。
type PortDetail struct {
	Series []minuteBucket `json:"series"` // 最近若干分钟，缺的分钟补 0
	Peers  []PeerStat     `json:"peers"`
	Recent []FlowRecord   `json:"recent"` // 新的在前；含正在进行的
}

func (t *Traffic) Detail(proto string, port uint16, minutes int) PortDetail {
	now := t.now()
	t.mu.Lock()
	defer t.mu.Unlock()
	d := PortDetail{Series: []minuteBucket{}, Peers: []PeerStat{}, Recent: []FlowRecord{}}
	cur := now.Unix() / 60
	byMinute := map[int64]minuteBucket{}
	p := t.ports[portKey{proto, port}]
	if p != nil {
		for _, b := range p.minutes {
			byMinute[b.Minute] = b
		}
		for _, ps := range p.peers {
			d.Peers = append(d.Peers, *ps)
		}
		for i := len(p.recent) - 1; i >= 0; i-- {
			d.Recent = append(d.Recent, p.recent[i])
		}
	}
	for m := cur - int64(minutes) + 1; m <= cur; m++ {
		b, ok := byMinute[m]
		if !ok {
			b = minuteBucket{Minute: m}
		}
		d.Series = append(d.Series, b)
	}
	sort.Slice(d.Peers, func(i, j int) bool {
		return d.Peers[i].In+d.Peers[i].Out > d.Peers[j].In+d.Peers[j].Out
	})
	if len(d.Peers) > 50 {
		d.Peers = d.Peers[:50]
	}
	var open []FlowRecord
	for k, f := range t.flows {
		if k.listenPort && k.proto == proto && k.localPort == port {
			rec := f.rec
			rec.Open = true
			open = append(open, rec)
		}
	}
	sort.Slice(open, func(i, j int) bool { return open[i].Start.After(open[j].Start) })
	d.Recent = append(open, d.Recent...)
	if len(d.Recent) > 200 {
		d.Recent = d.Recent[:200]
	}
	return d
}

// Outbound 列出连出去的对端（按流量从大到小）。
func (t *Traffic) Outbound() []OutboundStat {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := make([]OutboundStat, 0, len(t.outbound))
	for _, o := range t.outbound {
		out = append(out, *o)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].In+out[i].Out > out[j].In+out[j].Out })
	return out
}

// Events 报一共记了多少条事件。
func (t *Traffic) Events() uint64 {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.events
}
