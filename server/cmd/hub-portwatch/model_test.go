package main

import (
	"encoding/binary"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// payload 拼一条 Kernel-Network 载荷：PID size daddr saddr dport sport（端口网络字节序）。
func payload(pid, size uint32, remote, local net.IP, rport, lport uint16) []byte {
	b := make([]byte, 0, 48)
	b = binary.LittleEndian.AppendUint32(b, pid)
	b = binary.LittleEndian.AppendUint32(b, size)
	if v4 := remote.To4(); v4 != nil {
		b = append(b, v4...)
		b = append(b, local.To4()...)
	} else {
		b = append(b, remote.To16()...)
		b = append(b, local.To16()...)
	}
	b = binary.BigEndian.AppendUint16(b, rport)
	b = binary.BigEndian.AppendUint16(b, lport)
	return append(b, 0, 0, 0, 0, 0, 0, 0, 0) // seqnum / connid 之类的尾巴
}

func TestParseKernelNetwork(t *testing.T) {
	ev, ok := parseKernelNetwork(evTCPRecv4, payload(1234, 512, net.ParseIP("203.0.113.9"), net.ParseIP("172.16.0.10"), 51000, 22))
	if !ok || ev.Proto != "tcp" || ev.Kind != "data" || !ev.Recv || ev.Size != 512 || ev.PID != 1234 ||
		ev.RemoteIP.String() != "203.0.113.9" || ev.LocalIP.String() != "172.16.0.10" || ev.RemotePort != 51000 || ev.LocalPort != 22 {
		t.Fatalf("tcp4 recv = %+v %v", ev, ok)
	}
	ev, ok = parseKernelNetwork(evUDPSend6, payload(7, 1200, net.ParseIP("2001:db8::1"), net.ParseIP("2001:db8::2"), 443, 7343))
	if !ok || ev.Proto != "udp" || ev.Recv || ev.Size != 1200 || ev.RemoteIP.String() != "2001:db8::1" || ev.LocalPort != 7343 {
		t.Fatalf("udp6 send = %+v %v", ev, ok)
	}
	// UDP 收到：载荷里 daddr 是本机、saddr 是对端（与 TCP 相反，生产机上 DNS 回包实测）。
	ev, ok = parseKernelNetwork(evUDPRecv4, payload(7, 90, net.ParseIP("172.16.0.10"), net.ParseIP("169.254.169.240"), 57159, 53))
	if !ok || !ev.Recv || ev.LocalIP.String() != "172.16.0.10" || ev.LocalPort != 57159 || ev.RemoteIP.String() != "169.254.169.240" || ev.RemotePort != 53 {
		t.Fatalf("udp4 recv = %+v %v", ev, ok)
	}
	if ev, ok := parseKernelNetwork(evTCPAccept4, payload(1, 0, net.ParseIP("1.2.3.4"), net.ParseIP("5.6.7.8"), 1, 2)); !ok || ev.Kind != "open" {
		t.Fatalf("accept = %+v", ev)
	}
	if ev, ok := parseKernelNetwork(evTCPDisconnect6, payload(1, 0, net.ParseIP("::1"), net.ParseIP("::1"), 1, 2)); !ok || ev.Kind != "close" {
		t.Fatalf("disconnect6 = %+v", ev)
	}
	if _, ok := parseKernelNetwork(evTCPRecv6, make([]byte, 20)); ok {
		t.Fatal("载荷太短应当丢掉")
	}
	if _, ok := parseKernelNetwork(14, payload(1, 1, net.IPv4zero, net.IPv4zero, 1, 1)); ok {
		t.Fatal("不关心的事件（重传）应当丢掉")
	}
}

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

// 入站：记到监听端口上（总量、今日、分钟曲线、对端、会话）；关闭后进最近记录并交给落盘。
// 出站：本机临时端口连出去的，按进程 + 对端记。
func TestTrafficAccounting(t *testing.T) {
	c := &clock{t: time.Date(2026, 11, 14, 10, 0, 30, 0, time.Local)}
	tr := newTraffic()
	tr.now = c.now
	tr.isListening = func(proto string, port uint16) bool { return proto == "tcp" && port == 22 || proto == "udp" && port == 7343 }
	tr.processOf = func(pid uint32) string { return map[uint32]string{10: "sshd.exe", 20: "hub.exe", 30: "cloudflared.exe"}[pid] }
	var sunk []FlowRecord
	tr.sink = func(r FlowRecord) { sunk = append(sunk, r) }

	remote := net.ParseIP("203.0.113.9")
	local := net.ParseIP("172.16.0.10")
	ev := func(kind string, recv bool, size uint32) NetEvent {
		return NetEvent{Proto: "tcp", Kind: kind, Recv: recv, Size: size, PID: 10, LocalIP: local, LocalPort: 22, RemoteIP: remote, RemotePort: 51000}
	}
	tr.Record(ev("open", false, 0))
	tr.Record(ev("data", true, 1000))
	tr.Record(ev("data", false, 4000))
	s := tr.Summary("tcp", 22)
	if s.TotalIn != 1000 || s.TotalOut != 4000 || s.TodayIn != 1000 || s.Open != 1 {
		t.Fatalf("summary = %+v", s)
	}
	d := tr.Detail("tcp", 22, 5)
	if len(d.Series) != 5 || d.Series[4].In != 1000 || len(d.Peers) != 1 || d.Peers[0].Sessions != 1 || len(d.Recent) != 1 || !d.Recent[0].Open {
		t.Fatalf("detail = %+v", d)
	}

	c.t = c.t.Add(3 * time.Second)
	tr.Record(ev("close", false, 0))
	if len(sunk) != 1 || sunk[0].In != 1000 || sunk[0].Out != 4000 || sunk[0].Port != 22 || sunk[0].Process != "sshd.exe" || sunk[0].Outbound {
		t.Fatalf("落盘的记录 = %+v", sunk)
	}
	if s := tr.Summary("tcp", 22); s.Open != 0 {
		t.Fatalf("关闭后还算在进行: %+v", s)
	}
	if d := tr.Detail("tcp", 22, 5); len(d.Recent) != 1 || d.Recent[0].Open || d.Recent[0].End.IsZero() {
		t.Fatalf("最近记录 = %+v", d.Recent)
	}

	// UDP 会话：没有 close，闲 2 分钟后由 Sweep 结束。
	tr.Record(NetEvent{Proto: "udp", Kind: "data", Recv: true, Size: 1200, PID: 20, LocalIP: local, LocalPort: 7343, RemoteIP: remote, RemotePort: 60000})
	c.t = c.t.Add(udpIdle + time.Second)
	tr.Sweep()
	if len(sunk) != 2 || sunk[1].Proto != "udp" || sunk[1].In != 1200 {
		t.Fatalf("UDP 会话没被结束: %+v", sunk)
	}

	// 出站：cloudflared 从临时端口连 Cloudflare 7844。
	tr.Record(NetEvent{Proto: "tcp", Kind: "data", Recv: false, Size: 300, PID: 30, LocalIP: local, LocalPort: 50356, RemoteIP: net.ParseIP("198.41.192.77"), RemotePort: 7844})
	out := tr.Outbound()
	if len(out) != 1 || out[0].Process != "cloudflared.exe" || out[0].Remote != "198.41.192.77:7844" || out[0].Out != 300 {
		t.Fatalf("outbound = %+v", out)
	}
	if s := tr.Summary("tcp", 50356); s.TotalOut != 0 {
		t.Fatal("临时端口不该被当成服务端口记账")
	}
}

func TestRateUsesLastMinutes(t *testing.T) {
	now := time.Unix(60*100+29, 0) // 第 100 分钟过了 30 秒（含这一秒）
	in, _ := rate([]minuteBucket{{Minute: 98, In: 999999}, {Minute: 99, In: 600}, {Minute: 100, In: 300}}, now)
	if want := 900.0 / 90.0; in < want-0.001 || in > want+0.001 {
		t.Fatalf("rate = %v, want %v", in, want)
	}
	if in, _ := rate([]minuteBucket{{Minute: 50, In: 100}}, now); in != 0 {
		t.Fatalf("很久以前的流量不该算进速率: %v", in)
	}
}

func TestExposureAndKnownPorts(t *testing.T) {
	if ext, label := exposure([]net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("::1")}); ext || label != "仅本机" {
		t.Fatalf("loopback = %v %q", ext, label)
	}
	if ext, label := exposure([]net.IP{net.ParseIP("::")}); !ext || label != "所有网卡" {
		t.Fatalf("unspecified = %v %q", ext, label)
	}
	if ext, label := exposure([]net.IP{net.ParseIP("172.16.0.10")}); !ext || label != "172.16.0.10" {
		t.Fatalf("specific = %v %q", ext, label)
	}

	path := filepath.Join(t.TempDir(), "ports.json")
	_ = os.WriteFile(path, []byte(`{"ports":[
		{"proto":"TCP","port":443,"name":"Hub 直连入口","expected":true},
		{"proto":"tcp","port":22,"name":"SSH（生产机）","lifeline":true},
		{"proto":"tcp","port":17851,"portEnd":17853,"name":"中转"},
		{"process":"vantaloom-api.exe","proto":"udp","name":"机器互联"}]}`), 0o644)
	known, err := loadKnownPorts(path)
	if err != nil {
		t.Fatal(err)
	}
	if k, _ := known.lookup("tcp", 443, ""); k.Name != "Hub 直连入口" || !k.Expected {
		t.Fatalf("443 = %+v", k)
	}
	if k, _ := known.lookup("tcp", 22, ""); k.Name != "SSH（生产机）" {
		t.Fatalf("机器自己的条目要覆盖默认的: %+v", k)
	}
	if k, _ := known.lookup("tcp", 445, ""); k.Name != "SMB" {
		t.Fatalf("默认条目丢了: %+v", k)
	}
	if k, ok := known.lookup("tcp", 17852, ""); !ok || k.Name != "中转" || k.Port != 17852 {
		t.Fatalf("端口段没展开: %+v", k)
	}
	if _, ok := known.lookup("tcp", 17854, ""); ok {
		t.Fatal("端口段多展开了")
	}
	if k, ok := known.lookup("udp", 49223, "Vantaloom-API.exe"); !ok || k.Name != "机器互联" || k.Port != 49223 {
		t.Fatalf("按进程没认出来: %+v", k)
	}
	if _, ok := known.lookup("tcp", 8780, "vantaloom-api.exe"); ok {
		t.Fatal("按进程的条目限定了 udp，不该认 tcp")
	}
	_ = os.WriteFile(path, []byte(`{"ports":[{"proto":"icmp","port":1}]}`), 0o644)
	if _, err := loadKnownPorts(path); err == nil {
		t.Fatal("坏条目应当报错")
	}
	if known, err := loadKnownPorts(filepath.Join(t.TempDir(), "missing.json")); err != nil || len(known.ports) != len(defaultKnownPorts) {
		t.Fatal("没有 ports.json 时只用默认的")
	}
}
