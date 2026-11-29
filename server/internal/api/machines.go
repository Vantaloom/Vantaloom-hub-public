package api

import (
	"encoding/json"
	"log"
	"net"
	"net/http"
	"strings"

	"github.com/vantaloom/hub/internal/auth"
	"github.com/vantaloom/hub/internal/models"
	"github.com/vantaloom/hub/internal/store"
)

func (s *Server) handleListMachines(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserIDFromContext(r.Context())

	machines, err := s.store.ListMachinesByUser(userID)
	if err != nil {
		log.Printf("list machines error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}

	if machines == nil {
		machines = make([]models.Machine, 0)
	}
	// 隔离机器只看得见它自己。
	if self := isolatedMachineFromContext(r.Context()); self != "" {
		own := make([]models.Machine, 0, 1)
		for _, m := range machines {
			if m.ID == self {
				own = append(own, m)
			}
		}
		machines = own
	}

	// Enrich with real-time online status. WS liveness is the ONLY online
	// definition (2026-07 network-layer rebuild): no heartbeat staleness
	// window, no DB status column.
	online := s.onlineSet()
	for i := range machines {
		machines[i].Status = liveStatus(online, machines[i].ID)
		machines[i].NetStatus = s.netStatusFor(machines[i].ID, machines[i].Status)
	}

	writeJSON(w, http.StatusOK, machines)
}

func (s *Server) handleCreateMachineToken(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserIDFromContext(r.Context())

	token, err := s.store.CreateDeviceToken(userID)
	if err != nil {
		log.Printf("create device token error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}

	writeJSON(w, http.StatusCreated, map[string]string{
		"deviceToken": token,
	})
}

func (s *Server) handleDeleteMachine(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserIDFromContext(r.Context())
	machineID := r.PathValue("id")

	if err := s.store.DeleteMachine(machineID, userID); err != nil {
		log.Printf("delete machine error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}

	// Disconnect from signaling
	s.signaling.DisconnectMachine(machineID)
	s.netStatus.drop(machineID)
	// 删机器连带吊销它的云空间会话 + 断 cloudbridge 隧道（设计 §5.4）。
	s.revokeMachineCloudSpace(machineID)

	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

// handleRenameMachine sets a user-customized display name for a machine the
// caller owns. The custom name survives re-registration (name_custom flag) and
// propagates to other machines via the machines/peers lists.
func (s *Server) handleRenameMachine(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserIDFromContext(r.Context())
	machineID := r.PathValue("id")

	var req struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "name is required"})
		return
	}
	if len(name) > 64 {
		name = name[:64]
	}
	if err := s.store.RenameMachine(machineID, userID, name); err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}
	// 主动广播：同账号在线机器立即刷新 peer 目录（秒级同步新名，不必等 60s 心跳轮询）。
	s.signaling.BroadcastMachineRenamed(userID, machineID, name)
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "name": name})
}

// handleAuthorizeMachine answers the scheme-A direct-connection check: is the
// authenticated user allowed to reach the given target machine (i.e. owns it)?
// A peer runtime calls this to authorize an incoming direct (public/LAN)
// connection before serving it.
func (s *Server) handleAuthorizeMachine(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserIDFromContext(r.Context())
	target := r.URL.Query().Get("target")
	if target == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "target is required"})
		return
	}
	ok, err := s.store.UserCanReachMachine(userID, target)
	if err != nil {
		log.Printf("authorize machine error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	// 隔离机器连不上账号里的任何别的机器（单向：别人连它不受影响）。
	if self := isolatedMachineFromContext(r.Context()); self != "" && target != self {
		ok = false
	}
	writeJSON(w, http.StatusOK, map[string]bool{"authorized": ok})
}

// handleListPeerMachines returns all OTHER machines owned by the current
// account (user), excluding the requesting machine. Used by local apps to
// discover peer machines.
//
// includeControllers=1 additionally returns controller-only nodes (phones)
// with their role — required by ≥0.14.6 runtimes so the phone's overlay
// fingerprint enters the inbound-mTLS trust set. Omitting it keeps the legacy
// runtime-only shape (pre-0.14.6 clients must never see a dial-less peer).
func (s *Server) handleListPeerMachines(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserIDFromContext(r.Context())
	excludeMachineID := r.URL.Query().Get("machineId")
	includeControllers := r.URL.Query().Get("includeControllers") == "1"
	// 隔离机器（机器令牌认出来的，或账号令牌自报的 machineId 是一台隔离机器）
	// 拉到的同伴只剩「入站专用」的骨架：id + 指纹，让别人能连进来，自己不能连出去。
	callerIsolated := false
	if self := isolatedMachineFromContext(r.Context()); self != "" {
		excludeMachineID = self
		callerIsolated = true
	} else if excludeMachineID != "" {
		_, iso, err := s.store.MachineIsolation(userID, excludeMachineID)
		if err != nil {
			log.Printf("peer isolation lookup error: %v", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
			return
		}
		callerIsolated = iso
	}

	peers, err := s.store.ListPeerMachines(userID, excludeMachineID, includeControllers)
	if err != nil {
		log.Printf("list peer machines error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}

	if peers == nil {
		peers = make([]models.PeerMachineInfo, 0)
	}

	// Enrich with online status. Status and Reachable share ONE source — WS
	// liveness (the only definition since the 2026-07 network-layer rebuild;
	// both fields are kept for wire compat with older clients).
	online := s.onlineSet()
	for i := range peers {
		peers[i].Status = liveStatus(online, peers[i].ID)
		peers[i].Reachable = online[peers[i].ID]
	}
	if callerIsolated {
		peers = inboundOnlyPeers(peers)
	}

	writeJSON(w, http.StatusOK, peers)
}

// handleMachineHeartbeat processes the METADATA heartbeat from Vantaloom
// clients. It no longer participates in online state (WS liveness is the only
// online definition) — it refreshes last_heartbeat (显示用 最后活跃), the
// public IP (display only), the loomnet overlay identity fingerprint + LAN
// endpoints blob (stored and relayed to same-account peers verbatim), and the
// LAN IP.
func (s *Server) handleMachineHeartbeat(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserIDFromContext(r.Context())
	var req struct {
		MachineID          string          `json:"machineId"`
		PublicIP           *string         `json:"publicIp"`
		LocalIP            string          `json:"localIp"`
		OverlayFingerprint *string         `json:"overlayFingerprint"`
		OverlayEndpoints   json.RawMessage `json:"overlayEndpoints"`
		// NetStatus 是连接概况（主仓 loomnet.NetSummary），只存内存（netstatus.go）。
		NetStatus json.RawMessage `json:"netStatus"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	req.MachineID = strings.TrimSpace(req.MachineID)
	if req.MachineID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "machineId is required"})
		return
	}
	if self := isolatedMachineFromContext(r.Context()); self != "" && req.MachineID != self {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "machine not found"})
		return
	}

	// Detect public IP from request if not provided by client
	detectedIP := extractClientIP(r)
	if req.PublicIP == nil || *req.PublicIP == "" {
		req.PublicIP = &detectedIP
	}

	// Record heartbeat, LAN address, and overlay identity atomically. The store
	// scopes the UPDATE by both machine ID and authenticated user ID; returning
	// 404 for a foreign ID avoids leaking whether another account owns it.
	fingerprint := ""
	if req.OverlayFingerprint != nil {
		fingerprint = strings.TrimSpace(*req.OverlayFingerprint)
	}
	endpointsJSON := ""
	if len(req.OverlayEndpoints) > 0 && string(req.OverlayEndpoints) != "null" {
		endpointsJSON = string(req.OverlayEndpoints)
	}
	updated, err := s.store.UpdateMachineHeartbeat(userID, req.MachineID, store.MachineHeartbeatUpdate{
		PublicIP:             req.PublicIP,
		LocalIP:              req.LocalIP,
		OverlayFingerprint:   fingerprint,
		OverlayEndpointsJSON: endpointsJSON,
		UpdateOverlay:        req.OverlayFingerprint != nil || len(req.OverlayEndpoints) > 0,
	})
	if err != nil {
		log.Printf("heartbeat error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	if !updated {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "machine not found"})
		return
	}
	// 只有更新成功（机器确实属于这个账号）才收概况：别人的机器 id 写不进来。
	if len(req.NetStatus) > 0 && string(req.NetStatus) != "null" {
		s.netStatus.put(req.MachineID, req.NetStatus)
	}

	writeJSON(w, http.StatusOK, map[string]string{
		"status":   "ok",
		"publicIp": detectedIP,
	})
}

// onlineSet returns the set of machine IDs with an active signaling WebSocket.
func (s *Server) onlineSet() map[string]bool {
	ids := s.signaling.GetOnlineMachineIDs()
	set := make(map[string]bool, len(ids))
	for _, id := range ids {
		set[id] = true
	}
	return set
}

// liveStatus computes a machine's real status: "online" iff it has an active
// signaling WebSocket. This is the SINGLE definition of online (2026-07
// network-layer rebuild): no heartbeat staleness window — a machine whose WS
// drops is offline immediately, and status can never disagree with reachable.
func liveStatus(onlineSet map[string]bool, machineID string) string {
	if onlineSet[machineID] {
		return "online"
	}
	return "offline"
}

// extractClientIP gets the real client IP from the request, considering
// proxies. The deploy sits entirely behind Cloudflare, so CF-Connecting-IP is
// authoritative when present; X-Forwarded-For may contain proxy hops.
func extractClientIP(r *http.Request) string {
	if cf := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); cf != "" {
		return cf
	}
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.SplitN(xff, ",", 2)
		ip := strings.TrimSpace(parts[0])
		if ip != "" {
			return ip
		}
	}
	if xri := r.Header.Get("X-Real-IP"); xri != "" {
		return xri
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
