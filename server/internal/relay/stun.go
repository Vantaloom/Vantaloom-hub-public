package relay

// STUN binding 协议（RFC 5389 子集）+ UDP 端口复用拦截器。
//
// 中继 UDP 50051 与 STUN 复用同一端口：QUIC 包首字节 >= 0x40（long header
// 0xC0-0xFF / short header 0x40-0x7F），STUN 包首字节 = 0x00（Binding Request
// type=0x0001 高字节）。stunAwareConn 包装 net.PacketConn，ReadFrom 时拦截
// STUN 包直接回写响应、不返回给 QUIC listener；QUIC 包原样透传。
//
// 第二个 STUN 端口（50052）跑纯 STUN 监听（无 QUIC），用于 NAT 类型检测的
// 第二观测点。两个端口返回的 reflexive port 相同 = cone NAT（可打洞），
// 不同 = symmetric NAT（打洞必败，降级中继）。

import (
	"encoding/binary"
	"fmt"
	"net"
	"sync"
	"time"
)

// STUN 协议常量（RFC 5389）。
const (
	stunMagicCookie   = 0x2112A442
	stunBindingReq    = 0x0001 // Binding Request
	stunBindingResp   = 0x0101 // Binding Success Response
	stunAttrXorMapped = 0x0020 // XOR-MAPPED-ADDRESS
	stunHeaderLen     = 20     // 2 type + 2 length + 4 magic + 12 txn id
	stunFamilyIPv4    = 0x01
)

// isSTUNPacket 判断 UDP 包是否为 STUN（首字节 < 0x40 且有 magic cookie）。
// QUIC 首字节高 2 位为 11（long）或 01（short），即 >= 0x40；STUN type 高字节
// 为 0x00，首字节 < 0x40。双保险：再校验 offset 4-7 的 magic cookie。
func isSTUNPacket(b []byte) bool {
	if len(b) < stunHeaderLen {
		return false
	}
	if b[0] >= 0x40 {
		return false // QUIC
	}
	cookie := binary.BigEndian.Uint32(b[4:8])
	return cookie == stunMagicCookie
}

// buildStunBindingResponse 构造 XOR-MAPPED-ADDRESS Binding Success Response，
// 回显客户端的反射地址（公网 IP:port）。txn id 从请求复制，客户端用它匹配
// 请求-响应对。XOR 编码防 NAT 设备重写 payload 里的 IP:port。
func buildStunBindingResponse(txnID []byte, reflexive *net.UDPAddr) []byte {
	// XOR-MAPPED-ADDRESS 属性值：1 reserved + 1 family + 2 port^cookieHi + 4 ip^cookie
	port := uint16(reflexive.Port)
	ip := reflexive.IP.To4()
	xorPort := port ^ uint16(stunMagicCookie>>16)
	cookieBytes := make([]byte, 4)
	binary.BigEndian.PutUint32(cookieBytes, stunMagicCookie)
	var xorIP [4]byte
	for i := 0; i < 4; i++ {
		xorIP[i] = ip[i] ^ cookieBytes[i]
	}

	// 属性：2 type + 2 length + 8 value = 12 字节
	attrLen := 8 // 1 reserved + 1 family + 2 port + 4 ip
	resp := make([]byte, stunHeaderLen+4+attrLen)
	// Header
	binary.BigEndian.PutUint16(resp[0:2], stunBindingResp)
	binary.BigEndian.PutUint16(resp[2:4], uint16(4+attrLen)) // payload length (attr header + value)
	binary.BigEndian.PutUint32(resp[4:8], stunMagicCookie)
	copy(resp[8:20], txnID) // 12 字节 txn id
	// XOR-MAPPED-ADDRESS 属性
	off := stunHeaderLen
	binary.BigEndian.PutUint16(resp[off:off+2], stunAttrXorMapped)
	binary.BigEndian.PutUint16(resp[off+2:off+4], uint16(attrLen))
	resp[off+4] = 0 // reserved
	resp[off+5] = stunFamilyIPv4
	binary.BigEndian.PutUint16(resp[off+6:off+8], xorPort)
	copy(resp[off+8:off+12], xorIP[:])
	return resp
}

// handleStunPacket 解析 STUN Binding Request 并回写 XOR-MAPPED-ADDRESS 响应。
// 无状态、无鉴权（STUN 仅用于反射地址探测，不泄露任何账户信息）。写回用
// 同一个 UDP conn，保证反射地址正确。
func handleStunPacket(conn net.PacketConn, raddr net.Addr, b []byte) {
	if len(b) < stunHeaderLen {
		return
	}
	// 只处理 Binding Request（type=0x0001）；其他类型静默丢弃
	if binary.BigEndian.Uint16(b[0:2]) != stunBindingReq {
		return
	}
	txnID := b[8:20]
	udpAddr, ok := raddr.(*net.UDPAddr)
	if !ok {
		return
	}
	// IPv6 反射地址暂不支持（XOR-MAPPED-ADDRESS 只编 IPv4 族）：直接不回响应，
	// 客户端按超时判定该观测点不可用，而不是收到一个 0.0.0.0 的假地址。
	if udpAddr.IP.To4() == nil {
		return
	}
	resp := buildStunBindingResponse(txnID, udpAddr)
	// 不能把 WriteDeadline 留在共享 conn 上：中继 UDP 端口是 QUIC+STUN 复用，
	// quic.Transport 用同一个 UDP socket 发 QUIC 包。设了 2s deadline 又不清理，
	// 2 秒后该 socket 的所有 QUIC 写都会立即 timeout → 中继连接全断且无法重连
	//（2026-08-11 生产实锤：STUN 探测触发后 2s 中继整体死亡）。
	_ = conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
	_, _ = conn.WriteTo(resp, raddr)
	_ = conn.SetWriteDeadline(time.Time{}) // 立即清除，不污染共享 socket 的后续 QUIC 写
}

// stunAwareConn 包装 net.PacketConn，拦截 STUN 包直接处理，QUIC 包透传给
// quic.Listen。用于 UDP 50051 端口复用（中继 QUIC + STUN）。
type stunAwareConn struct {
	net.PacketConn
}

// ReadFrom 拦截 STUN 包：回写响应后继续读下一个包，不返回给 QUIC listener。
// QUIC 包原样返回。这样 quic.Listen 只看到 QUIC 包，STUN 透明处理。
func (c *stunAwareConn) ReadFrom(b []byte) (int, net.Addr, error) {
	for {
		n, addr, err := c.PacketConn.ReadFrom(b)
		if err != nil {
			return n, addr, err
		}
		if isSTUNPacket(b[:n]) {
			handleStunPacket(c.PacketConn, addr, b[:n])
			continue // 处理完继续读，不返回给 QUIC
		}
		return n, addr, err // QUIC 包
	}
}

// stunOnlyServer 是纯 STUN 监听器（无 QUIC），用于第二个观测点（50052）。
// 收到任何 UDP 包都当 STUN 处理（非 STUN 包静默丢弃）。
type stunOnlyServer struct {
	conn *net.UDPConn
	done chan struct{}
	once sync.Once
}

// NewStunOnlyServer 在 addr 上绑 UDP，跑后台读循环处理 STUN 请求。
// 用于第二个 STUN 观测点（纯 STUN，无 QUIC）。
func NewStunOnlyServer(addr string) (*stunOnlyServer, error) {
	return newStunOnlyServer(addr)
}

// newStunOnlyServer 在 addr 上绑 UDP，跑后台读循环处理 STUN 请求。
func newStunOnlyServer(addr string) (*stunOnlyServer, error) {
	udpAddr, err := net.ResolveUDPAddr("udp", addr)
	if err != nil {
		return nil, fmt.Errorf("解析 STUN 地址 %q: %w", addr, err)
	}
	conn, err := net.ListenUDP("udp", udpAddr)
	if err != nil {
		return nil, fmt.Errorf("绑定 STUN UDP %s: %w", addr, err)
	}
	s := &stunOnlyServer{conn: conn, done: make(chan struct{})}
	go s.loop()
	return s, nil
}

func (s *stunOnlyServer) loop() {
	buf := make([]byte, 1500)
	for {
		n, raddr, err := s.conn.ReadFrom(buf)
		if err != nil {
			select {
			case <-s.done:
				return
			default:
			}
			continue
		}
		if isSTUNPacket(buf[:n]) {
			handleStunPacket(s.conn, raddr, buf[:n])
		}
		// 非 STUN 包静默丢弃（纯 STUN 端口不跑 QUIC）
	}
}

func (s *stunOnlyServer) Close() error {
	s.once.Do(func() {
		close(s.done)
		_ = s.conn.Close()
	})
	return nil
}

// Addr 返回实际监听地址（测试取随机端口的真实地址用）。
func (s *stunOnlyServer) Addr() string {
	if s.conn != nil {
		return s.conn.LocalAddr().String()
	}
	return ""
}
