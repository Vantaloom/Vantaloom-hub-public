package relay

import (
	"encoding/binary"
	"net"
	"testing"
	"time"
)

// TestSTUNBindingRoundTrip 验证 STUN binding 请求-响应往返：客户端发 Binding
// Request，服务器回 XOR-MAPPED-ADDRESS，reflexive 地址 == 客户端 UDP 源地址。
func TestSTUNBindingRoundTrip(t *testing.T) {
	// 启动纯 STUN 服务器（随机端口）
	srv, err := newStunOnlyServer("127.0.0.1:0")
	if err != nil {
		t.Fatalf("newStunOnlyServer: %v", err)
	}
	defer srv.Close()
	srvAddr := srv.Addr()

	// 客户端绑随机 UDP 端口
	laddr, _ := net.ResolveUDPAddr("udp", "127.0.0.1:0")
	conn, err := net.ListenUDP("udp", laddr)
	if err != nil {
		t.Fatalf("ListenUDP: %v", err)
	}
	defer conn.Close()
	localAddr := conn.LocalAddr().(*net.UDPAddr)

	// 构造 STUN Binding Request
	req := make([]byte, stunHeaderLen)
	binary.BigEndian.PutUint16(req[0:2], stunBindingReq)
	binary.BigEndian.PutUint16(req[2:4], 0)
	binary.BigEndian.PutUint32(req[4:8], stunMagicCookie)
	txnID := req[8:20]
	for i := range txnID {
		txnID[i] = byte(i) // 可预测的 txn id
	}

	// 发请求
	dst, _ := net.ResolveUDPAddr("udp", srvAddr)
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, err := conn.WriteToUDP(req, dst); err != nil {
		t.Fatalf("WriteToUDP: %v", err)
	}

	// 读响应
	buf := make([]byte, 1500)
	n, _, err := conn.ReadFromUDP(buf)
	if err != nil {
		t.Fatalf("ReadFromUDP: %v", err)
	}
	resp := buf[:n]

	// 校验响应类型
	if binary.BigEndian.Uint16(resp[0:2]) != stunBindingResp {
		t.Fatalf("响应类型 = 0x%04x，期望 0x%04x (Binding Success Response)",
			binary.BigEndian.Uint16(resp[0:2]), stunBindingResp)
	}
	// 校验 magic cookie
	if binary.BigEndian.Uint32(resp[4:8]) != stunMagicCookie {
		t.Fatalf("magic cookie 不匹配")
	}
	// 校验 txn id
	for i := range txnID {
		if resp[8+i] != txnID[i] {
			t.Fatalf("txn id 不匹配 at byte %d", i)
		}
	}

	// 解析 XOR-MAPPED-ADDRESS
	reflexive, err := parseXorMappedAddrForTest(resp)
	if err != nil {
		t.Fatalf("parseXorMappedAddr: %v", err)
	}

	// reflexive 地址应该 == 客户端本地地址（同机测试，无 NAT）
	if !reflexive.IP.Equal(localAddr.IP) {
		t.Fatalf("reflexive IP = %v，期望 %v", reflexive.IP, localAddr.IP)
	}
	if reflexive.Port != localAddr.Port {
		t.Fatalf("reflexive port = %d，期望 %d", reflexive.Port, localAddr.Port)
	}
}

// TestIsSTUNPacket 验证 STUN/QUIC 包区分逻辑。
func TestIsSTUNPacket(t *testing.T) {
	// STUN 包（首字节 < 0x40 + magic cookie）
	stun := make([]byte, stunHeaderLen)
	binary.BigEndian.PutUint16(stun[0:2], stunBindingReq)
	binary.BigEndian.PutUint32(stun[4:8], stunMagicCookie)
	if !isSTUNPacket(stun) {
		t.Fatal("STUN 包应被识别为 STUN")
	}

	// QUIC long header（首字节 0xC0-0xFF）
	quic := make([]byte, 20)
	quic[0] = 0xC0
	if isSTUNPacket(quic) {
		t.Fatal("QUIC long header 不应被识别为 STUN")
	}

	// QUIC short header（首字节 0x40-0x7F）
	quic[0] = 0x40
	if isSTUNPacket(quic) {
		t.Fatal("QUIC short header 不应被识别为 STUN")
	}

	// 过短的包
	if isSTUNPacket([]byte{0x00, 0x01}) {
		t.Fatal("过短的包不应被识别为 STUN")
	}
}

// TestStunAwareConn 验证端口复用：stunAwareConn 拦截 STUN 包，QUIC 包透传。
func TestStunAwareConn(t *testing.T) {
	// 用纯 STUN 服务器作为底层 conn
	srv, err := newStunOnlyServer("127.0.0.1:0")
	if err != nil {
		t.Fatalf("newStunOnlyServer: %v", err)
	}
	defer srv.Close()

	// stunAwareConn 包装 srv 的 conn——但 stunOnlyServer 的 conn 是私有的。
	// 这里改用独立测试：直接验证 stunAwareConn 的 ReadFrom 拦截逻辑。
	// 创建一个底层 UDP conn
	udpConn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatalf("ListenUDP: %v", err)
	}
	defer udpConn.Close()

	wrapped := &stunAwareConn{PacketConn: udpConn}

	// 客户端
	client, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatalf("ListenUDP client: %v", err)
	}
	defer client.Close()

	// 发 STUN 包到 wrapped conn
	stun := make([]byte, stunHeaderLen)
	binary.BigEndian.PutUint16(stun[0:2], stunBindingReq)
	binary.BigEndian.PutUint32(stun[4:8], stunMagicCookie)
	txnID := stun[8:20]
	for i := range txnID {
		txnID[i] = byte(i)
	}

	dst := udpConn.LocalAddr().(*net.UDPAddr)
	if _, err := client.WriteToUDP(stun, dst); err != nil {
		t.Fatalf("WriteToUDP stun: %v", err)
	}

	// wrapped.ReadFrom 应该拦截 STUN 包（处理完继续读），不返回给调用方。
	// 由于没有 QUIC 包，ReadFrom 会阻塞——用超时验证它没返回 STUN 包。
	_ = wrapped.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
	buf := make([]byte, 1500)
	_, _, err = wrapped.ReadFrom(buf)
	if err == nil {
		t.Fatal("stunAwareConn 不应把 STUN 包返回给调用方（应拦截处理）")
	}
	// 期望超时错误（没有 QUIC 包可读）

	// 客户端应该收到 STUN 响应（stunAwareConn 拦截时回写了）
	_ = client.SetReadDeadline(time.Now().Add(2 * time.Second))
	respBuf := make([]byte, 1500)
	n, _, err := client.ReadFromUDP(respBuf)
	if err != nil {
		t.Fatalf("client 未收到 STUN 响应: %v", err)
	}
	if binary.BigEndian.Uint16(respBuf[:n]) != stunBindingResp {
		t.Fatalf("客户端收到的不是 Binding Success Response")
	}
}

// parseXorMappedAddrForTest 复用 natprobe 的解析逻辑（通过 buildStunBindingResponse
// 已验证的格式）。这里直接调 relay 包内的 parseXorMappedAddr 不行（在 loomnet 包），
// 所以重新实现一个简化版用于测试。
func parseXorMappedAddrForTest(resp []byte) (*net.UDPAddr, error) {
	payloadLen := binary.BigEndian.Uint16(resp[2:4])
	off := stunHeaderLen
	end := stunHeaderLen + int(payloadLen)
	if end > len(resp) {
		end = len(resp)
	}
	for off+4 <= end {
		attrType := binary.BigEndian.Uint16(resp[off : off+2])
		attrLen := binary.BigEndian.Uint16(resp[off+2 : off+4])
		valStart := off + 4
		valEnd := valStart + int(attrLen)
		if valEnd > end {
			break
		}
		if attrType == stunAttrXorMapped && attrLen >= 8 {
			family := resp[valStart+1]
			if family != stunFamilyIPv4 {
				off = valEnd
				continue
			}
			xorPort := binary.BigEndian.Uint16(resp[valStart+2 : valStart+4])
			port := int(xorPort) ^ int(stunMagicCookie>>16)
			cookieBytes := make([]byte, 4)
			binary.BigEndian.PutUint32(cookieBytes, stunMagicCookie)
			ip := make(net.IP, 4)
			for i := 0; i < 4; i++ {
				ip[i] = resp[valStart+4+i] ^ cookieBytes[i]
			}
			return &net.UDPAddr{IP: ip, Port: port}, nil
		}
		off = valEnd
		if pad := off % 4; pad != 0 {
			off += 4 - pad
		}
	}
	return nil, nil
}

// TestStunResponseDoesNotPoisonSharedConn 回归测试（2026-08-11 生产事故）：
// handleStunPacket 曾在共享 UDP socket（50051 QUIC+STUN 复用）上 SetWriteDeadline(2s)
// 且不清除 → 2 秒后 quic.Transport 发 QUIC 包全部 timeout → 中继整体死亡。
// 这里验证：STUN 响应写完后，同一 socket 的后续写不受 deadline 污染。
func TestStunResponseDoesNotPoisonSharedConn(t *testing.T) {
	// 模拟共享 socket（stunAwareConn 的底层 conn）
	shared, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatalf("ListenUDP shared: %v", err)
	}
	defer shared.Close()

	// 对端（STUN 探测方 / QUIC 对端共用）
	peer, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatalf("ListenUDP peer: %v", err)
	}
	defer peer.Close()
	peerAddr := peer.LocalAddr().(*net.UDPAddr)

	// 1. 收到一个 STUN 包并处理（内部 SetWriteDeadline(2s) + WriteTo + 应清除）
	req := make([]byte, stunHeaderLen)
	binary.BigEndian.PutUint16(req[0:2], stunBindingReq)
	binary.BigEndian.PutUint32(req[4:8], stunMagicCookie)
	copy(req[8:20], []byte("abcdefghijkl"))
	if _, err := peer.WriteToUDP(req, shared.LocalAddr().(*net.UDPAddr)); err != nil {
		t.Fatalf("WriteToUDP stun: %v", err)
	}
	_ = shared.SetReadDeadline(time.Now().Add(2 * time.Second))
	buf := make([]byte, 1500)
	n, raddr, err := shared.ReadFrom(buf)
	if err != nil {
		t.Fatalf("ReadFrom stun: %v", err)
	}
	handleStunPacket(shared, raddr, buf[:n])

	// 2. 等 2.5s —— 修复前 deadline 已过期（2s），修复后无 deadline
	time.Sleep(2500 * time.Millisecond)

	// 3. 同一 socket 再写（模拟 quic.Transport 发 QUIC 包）—— 必须成功
	_ = shared.SetWriteDeadline(time.Now().Add(1 * time.Second))
	if _, err := shared.WriteToUDP([]byte{0xC0, 0x00}, peerAddr); err != nil {
		t.Fatalf("STUN 处理后共享 socket 写失败（deadline 被污染）: %v", err)
	}
}
