package api

import (
	"encoding/json"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/vantaloom/hub/internal/auth"
)

// GET /api/overlay/config → 返回中继 + STUN 坐标给客户端。
//
// 客户端据此判断中继/打洞是否可用：
//   - relay.quicAddr  从 LOOM_RELAY_QUIC_ADDR 读（中继 QUIC+STUN 复用端口）
//   - relay.stunAddrs 两个 STUN 观测点（中继端口 + 中继端口+1），用于 NAT 类型检测
//   - wssUrl  从 LOOM_RELAY_WSS_URL 读（WSS 降级，阶段 1 暂不实现）
//   - 全空时返回 {"relay":null}（客户端据此判断中继不可用）
//
// 需要 JWT 鉴权（复用现有 auth 中间件，挂在 protected mux 上）。

// relayConfig 是 /api/overlay/config 返回的中继坐标。
type relayConfig struct {
	QUICAddr  string   `json:"quicAddr,omitempty"`
	WSSURL    string   `json:"wssUrl,omitempty"`
	StunAddrs []string `json:"stunAddrs,omitempty"`
	// RelaySPKI 是中继自签证书公钥的 SPKI 指纹（hex sha256），客户端用它钉扎
	// 中继 QUIC 连接的 TLS（防 on-path 伪装中继窃取 HELLO/OPEN 中的用户 Hub
	// JWT，S2 review 2026-08-14）。中继未启用/启动失败时为空（不下发），
	// 客户端据此不钉扎、向后兼容。
	RelaySPKI string `json:"relaySpki,omitempty"`
	// WSSDirectURL 是不经 Cloudflare 的直连 WSS 中继（公网 TCP，证书同 QUIC 中继、
	// 按 relaySpki 钉扎）。出站 UDP 被封的网络靠它把中继 RTT 从 400ms+ 压回几十毫秒。
	// 没配置 / 没监听起来时不下发。
	WSSDirectURL string `json:"wssDirectUrl,omitempty"`
	// APIDirect：直连入口（WSSDirectURL 那个 host:port，同一把证书）也提供 Hub API
	// （/api/、/v1/）。连不上 Cloudflare 的运行时据此把 REST 与信令改走直连入口。
	APIDirect bool `json:"apiDirect,omitempty"`
}

// overlayConfigResponse 是 /api/overlay/config 的顶层响应。
type overlayConfigResponse struct {
	Relay *relayConfig `json:"relay"`
	// Connection 是该账号下的「连接偏好」（直接连接 / P2P 穿透 / 服务器中继 /
	// 模型渠道自动同步），从 user_prefs 读取（key "connection"）。
	// **未设置的字段一律按 true 生效**——客户端 loomnet ConnectionPrefs 的
	// XxxEnabled() 对 nil 返回 true（含 relay：不拦截，让 relayDialer 自己按
	// 有没有中继坐标判断）。hub 设置页显示的默认值必须与这条一致，否则新账号
	// 会看到「中继关」而客户端实际是开的。客户端据此决定注册哪些拨号方式
	// （loomnet DialerRegistry）。
	Connection *connectionConfig `json:"connection,omitempty"`
}

// connectionConfig 是账号级连接偏好。四个字段都用 *bool 区分「显式设置」与
// 「未设置」：未设置时客户端回退默认全开，不破坏存量行为。
type connectionConfig struct {
	Direct        *bool    `json:"direct,omitempty"`
	P2P           *bool    `json:"p2p,omitempty"`
	Relay         *bool    `json:"relay,omitempty"`
	PriorityOrder []string `json:"priorityOrder,omitempty"`
	// SyncModels 控制「把模型渠道（含密钥）自动同步到本账号所有主机」。
	// 默认 true（保持方案 A 的服务端自动领养行为）：fresh 机器加入后自动从
	// 在线且有配置的 peer 领养模型路由；false 则关闭自动同步，各机器模型渠道
	// 各自维护。nil = 未设置，客户端回退默认 true。
	SyncModels *bool `json:"syncModels,omitempty"`
}

func (s *Server) handleOverlayConfig(w http.ResponseWriter, r *http.Request) {
	// 已由 RequireAuth 中间件鉴权；这里只需读环境变量组装坐标。
	// Connection（连接偏好 + syncModels 开关）从 user_prefs 读取；解析失败按
	// 未设置处理（默认全开），绝不因偏好数据损坏而中断中继坐标下发。
	// machineId 只有新运行时（≥0.23.30）会带：有它代际按机器计，否则按账号计
	// （见 relay_reactivate.go）。它只决定读哪个计数器，不授予任何东西，不必核归属。
	epoch := s.relayEpochs.epochFor(auth.UserIDFromContext(r.Context()), strings.TrimSpace(r.URL.Query().Get("machineId")))
	writeJSON(w, http.StatusOK, overlayConfigResponse{
		Relay:      s.relayCoordinates(epoch),
		Connection: s.loadConnectionPrefs(r),
	})
}

// handleOverlayRendezvous 是**免鉴权**的中继坐标端点，专供临时连接的匿名会合
// （tempconn，0.15.37）：会合的前提就是双方可能都没有 Hub 账号，拿不到令牌也就
// 取不到 /api/overlay/config。
//
// 这里不存在「泄露」问题：中继地址是一个任何人都能扫到的公网 UDP 监听口，SPKI
// 只是公钥哈希（客户端拿它钉扎中继证书，属于防护而非秘密）。刻意与上面那个端点
// 分开而不是把它改成公开——已鉴权的契约不该因为一个新用例就被放宽。
func (s *Server) handleOverlayRendezvous(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, overlayConfigResponse{Relay: s.relayCoordinates(0)})
}

// RuntimeOverlayConfig 允许内网运维台在运行期覆盖中继与 STUN 坐标下发（nil = 回退读取环境变量）。
type RuntimeOverlayConfig struct {
	WSSURL        string
	QUICAddr      string
	StunAddr2     string
	StunAddrs     []string
	AdvertiseQUIC bool
}

// SetRuntimeOverlayConfig 热更新 /api/overlay/config 与 /api/overlay/rendezvous 下发的多源中继与打洞坐标。
func (s *Server) SetRuntimeOverlayConfig(cfg *RuntimeOverlayConfig) {
	s.policyMu.Lock()
	if cfg == nil {
		s.runtimeOverlay = nil
	} else {
		cp := *cfg
		cp.StunAddrs = append([]string(nil), cfg.StunAddrs...)
		s.runtimeOverlay = &cp
	}
	s.policyMu.Unlock()
}

// relayCoordinates 组装中继坐标（两个端点共用）。中继没真正跑起来时返回 nil，
// 客户端据此判断中继不可用——绝不下发死地址（禁静默兜底）。epoch > 0 时两个 WSS
// 地址带上代际参数，让拿到它的运行时重建中继连接（relay_reactivate.go）。
func (s *Server) relayCoordinates(epoch int) *relayConfig {
	s.policyMu.RLock()
	rtCfg := s.runtimeOverlay
	s.policyMu.RUnlock()

	var (
		quicAddr    string
		rawWSSURL   string
		stunAddr2   string
		publicStuns []string
		advOff      bool
	)
	if rtCfg != nil {
		quicAddr = strings.TrimSpace(rtCfg.QUICAddr)
		rawWSSURL = strings.TrimSpace(rtCfg.WSSURL)
		stunAddr2 = strings.TrimSpace(rtCfg.StunAddr2)
		publicStuns = rtCfg.StunAddrs
		advOff = !rtCfg.AdvertiseQUIC
	} else {
		quicAddr = os.Getenv("LOOM_RELAY_QUIC_ADDR")
		rawWSSURL = os.Getenv("LOOM_RELAY_WSS_URL")
		stunAddr2 = os.Getenv("LOOM_RELAY_STUN_ADDR")
		publicStuns = splitAddrList(os.Getenv("LOOM_STUN_ADDRS"))
		advOff = advertiseOff(os.Getenv("LOOM_RELAY_QUIC_ADVERTISE"))
	}

	wssURL := withRelayEpoch(rawWSSURL, epoch)

	// 配置了坐标但中继实际没跑起来（端口被占/绑定失败）时绝不下发——否则
	// 客户端拿着死地址反复拨号，失败原因还查不出来（禁静默兜底）。WSS 走
	// HTTP，只要 Hub 在跑就有效，不受此门影响。
	if quicAddr != "" && (s.relay == nil || !s.relay.Running()) {
		quicAddr = ""
	}

	directAddr := ""
	directSPKI := ""
	if s.relay != nil {
		directSPKI = s.relay.SPKIFingerprint()
		if addr := s.relay.WSSDirectAddr(); addr != "" && directSPKI != "" {
			directAddr = addr
		}
	}

	var rc *relayConfig
	if quicAddr != "" || wssURL != "" || directAddr != "" {
		rc = &relayConfig{QUICAddr: quicAddr, WSSURL: wssURL}
		if s.relay != nil {
			rc.RelaySPKI = directSPKI
			if directAddr != "" {
				rc.WSSDirectURL = withRelayEpoch("wss://"+directAddr+"/api/loom-relay", epoch)
				rc.APIDirect = s.relay.DirectServesAPI()
			}
		}
		if quicAddr != "" {
			stunAddrs := []string{quicAddr}
			s2 := stunAddr2
			if s2 == "" {
				s2 = incrementPublicPort(quicAddr)
			}
			if s2 != "" {
				stunAddrs = append(stunAddrs, s2)
			}
			rc.StunAddrs = stunAddrs
		}
		if len(publicStuns) > 0 {
			rc.StunAddrs = append([]string(nil), publicStuns...)
		}
	}
	if rc != nil && advOff {
		rc.QUICAddr = ""
	}
	return rc
}

// splitAddrList 把逗号分隔的 host:port 列表拆开（去空白、去空项）。
func splitAddrList(raw string) []string {
	var out []string
	for _, part := range strings.Split(raw, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

func advertiseOff(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "off", "0", "false", "no":
		return true
	}
	return false
}

// loadConnectionPrefs 从当前账号的 user_prefs 读取连接偏好。返回 nil 表示
// 未设置（客户端回退默认全开）。解析失败/无账号同样返回 nil。
func (s *Server) loadConnectionPrefs(r *http.Request) *connectionConfig {
	userID := auth.UserIDFromContext(r.Context())
	if userID == "" || s.store == nil {
		return nil
	}
	data, _, err := s.store.GetUserPrefs(userID)
	if err != nil || data == "" || data == "{}" {
		return nil
	}
	var blob struct {
		Connection *connectionConfig `json:"connection"`
	}
	if err := json.Unmarshal([]byte(data), &blob); err != nil || blob.Connection == nil {
		return nil
	}
	return blob.Connection
}

// incrementPublicPort 把 "host:port" 的端口 +1，用于从中继公网坐标推导
// 第二个 STUN 观测点的公网坐标。端口溢出（65535）回 1。无端口的输入返回空。
func incrementPublicPort(addr string) string {
	i := strings.LastIndex(addr, ":")
	if i < 0 {
		return ""
	}
	port, err := strconv.Atoi(addr[i+1:])
	if err != nil {
		return ""
	}
	port++
	if port > 65535 {
		port = 1
	}
	return addr[:i+1] + strconv.Itoa(port)
}
