package models

import "encoding/json"

// PeerMachineInfo represents another machine owned by the same account
// (user) as the requesting machine.
type PeerMachineInfo struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Platform string `json:"platform"`
	Arch     string `json:"arch"`
	// Status ("online"/"offline") and Reachable share ONE source: live WS
	// presence (2026-07 network-layer rebuild — the heartbeat staleness window
	// is gone, so the two can never disagree; both are kept for wire compat).
	Status    string `json:"status"`
	Reachable bool   `json:"reachable"`
	// OverlayFingerprint is the peer's loomnet overlay identity fingerprint —
	// base64(sha256(cert RawSubjectPublicKeyInfo)) as computed by the loomnet core
	// (Identity.Fingerprint()). The Hub stores and relays the reported value
	// verbatim; it never derives it. Used by the dialer to pin the peer's QUIC
	// mTLS certificate (loomnet §2.3).
	OverlayFingerprint string `json:"overlayFingerprint"`
	// OverlayEndpoints is the peer's reported candidate-address blob, an opaque
	// passthrough object matching loomnet's Endpoints struct:
	// {"lan":["<ip>",...],"udpPort":<int>}. Always a valid JSON object ("{}"
	// when the peer has not reported overlay endpoints yet).
	OverlayEndpoints json.RawMessage `json:"overlayEndpoints"`
	// PublicIP is display-only (公网出口); LocalIP is the reported LAN IP.
	PublicIP      string `json:"publicIp"`
	LocalIP       string `json:"localIp"`
	LastHeartbeat string `json:"lastHeartbeat"`
	OwnerID       string `json:"ownerId"`
	OwnerName     string `json:"ownerName"`
	// Role mirrors machines.role: "" = normal runtime machine, "controller" =
	// control-only node (a phone). Controllers appear in the peer list ONLY when
	// the caller asks (includeControllers=1) — they must be trusted for inbound
	// mTLS (their fingerprint joins the account trust set) and shown in device
	// views, but are never dialed or offered as run/proxy targets.
	//
	// RoleInboundOnly（机器隔离）只出现在**隔离机器自己**拉到的同伴列表里：
	// 那一条只带 id 与指纹——让账号里的其它机器能连进来（入站 mTLS 要认得它们），
	// 但不带名字、地址与在线状态，隔离机器不该、也没法拿它去连谁。
	Role string `json:"role,omitempty"`
	// Isolated 告诉**普通**机器：这台同伴处于隔离状态——可以连过去操控它，
	// 但绝不接受它连进来的请求，也不跟它同步任何账号级设置。
	Isolated bool `json:"isolated,omitempty"`
}

// RoleInboundOnly marks a peer entry that a (isolated) caller may accept
// inbound connections from but must never dial or list.
const RoleInboundOnly = "inbound-only"
