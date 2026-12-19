package api

import (
	"log"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/vantaloom/hub/internal/auth"
	"github.com/vantaloom/hub/internal/signaling"
	"github.com/vantaloom/hub/internal/store"
)

const transitPresenceMaxAge = 3 * time.Minute

type transitNeighborReport struct {
	MachineID string `json:"machineId"`
	Transport string `json:"transport,omitempty"`
	RTTMs     int    `json:"rttMs,omitempty"`
}

type transitBridgeRecord struct {
	viaMachineID string
	transport    string
	rttMs        int
	reportedAt   time.Time
}

// transitPresenceStore tracks Hub-offline LAN/Mesh machines (`C`) reported reachable through
// a Hub-online jump-host neighbor (`B`) via `POST /api/machines/heartbeat`.
type transitPresenceStore struct {
	mu      sync.Mutex
	byChild map[string]transitBridgeRecord // childMachineID -> bridge
}

func newTransitPresenceStore() *transitPresenceStore {
	return &transitPresenceStore{byChild: make(map[string]transitBridgeRecord)}
}

func (t *transitPresenceStore) recordFromBridge(bridgeID string, reports []transitNeighborReport) {
	if t == nil || bridgeID == "" {
		return
	}
	now := time.Now()
	t.mu.Lock()
	defer t.mu.Unlock()
	for child, rec := range t.byChild {
		if rec.viaMachineID == bridgeID || now.Sub(rec.reportedAt) > transitPresenceMaxAge {
			delete(t.byChild, child)
		}
	}
	for _, rep := range reports {
		cid := strings.TrimSpace(rep.MachineID)
		if cid == "" || cid == bridgeID {
			continue
		}
		t.byChild[cid] = transitBridgeRecord{
			viaMachineID: bridgeID,
			transport:    rep.Transport,
			rttMs:        rep.RTTMs,
			reportedAt:   now,
		}
	}
}

func (t *transitPresenceStore) bridgeFor(childID string, onlineSet map[string]bool) (string, int, bool) {
	if t == nil || onlineSet[childID] {
		return "", 0, false
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	rec, ok := t.byChild[childID]
	if !ok || time.Since(rec.reportedAt) > transitPresenceMaxAge || !onlineSet[rec.viaMachineID] {
		return "", 0, false
	}
	return rec.viaMachineID, rec.rttMs, true
}

type topologyMachineDTO struct {
	ID                string        `json:"id"`
	Name              string        `json:"name"`
	Platform          string        `json:"platform"`
	Arch              string        `json:"arch"`
	Public            *publicStatus `json:"public,omitempty"`
	LocalIP           string        `json:"localIp,omitempty"`
	HubConnected      bool          `json:"hubConnected"`
	HubViaMachineID   string        `json:"hubViaMachineId,omitempty"`
	HubViaMachineName string        `json:"hubViaMachineName,omitempty"`
	HubBridgeRTTMs    int           `json:"hubBridgeRttMs,omitempty"`
	LastHeartbeat     string        `json:"lastHeartbeat"`
	SPKIFingerprint   string        `json:"spkiFingerprint,omitempty"`
}

type topologyEdgeDTO struct {
	store.TopologyEdge
	FromMachineName string   `json:"fromMachineName"`
	ToMachineName   string   `json:"toMachineName"`
	ViaMachineNames []string `json:"viaMachineNames"`
	Diagnostics     string   `json:"diagnostics,omitempty"`
}

func topologyEdgeDiagnostics(e store.TopologyEdge, fromName, toName string, reachable map[string]bool) string {
	if e.AuthState == "pending" {
		return "等待被访问端接受授权；授权前内核会严格拒绝跨机访问"
	}
	if e.AuthState == "denied" {
		return "被访问端已拒绝授权；需重新发起连线并等待对方接受"
	}
	if e.Connected && e.Transport == "public" && e.LastHandshakeUnixMs == 0 {
		return "公网物理链路已连接，等待首次业务握手"
	}
	if e.Connected {
		if e.LastError != "" {
			return e.LastError
		}
		if len(e.ViaMachineIDs) > 0 {
			return "端到端 mTLS 已连通，当前经跳板路径转发"
		}
		return "端到端 mTLS 已连通，当前为直连路径"
	}
	if !reachable[e.FromMachineID] {
		return "发起端 " + fromName + " 当前未接入 Hub 或跳板网格"
	}
	if !reachable[e.ToMachineID] {
		return "被访问端 " + toName + " 当前离线；等待其直连 Hub 或经邻居跳板上线"
	}
	if e.PinnedVia != "" && e.LastError != "" {
		return e.LastError
	}
	if len(e.ViaMachineIDs) > 0 {
		return "两端在线但跳板链路尚未完成端到端握手"
	}
	if e.LastError != "" {
		return e.LastError
	}
	return "两端在线但直连/P2P 探测尚未完成端到端握手"
}

func (s *Server) buildTopologyPayload(userID string) (map[string]any, error) {
	machines, err := s.store.ListMachinesByUser(userID)
	if err != nil {
		return nil, err
	}
	edges, err := s.store.ListTopologyEdgesByUser(userID)
	if err != nil {
		return nil, err
	}
	online := s.onlineSet()
	nameByID := make(map[string]string, len(machines))
	for _, m := range machines {
		nameByID[m.ID] = m.Name
	}

	machineDTOs := make([]topologyMachineDTO, 0, len(machines))
	directOnline := 0
	bridgedOnline := 0
	reachableInMesh := make(map[string]bool, len(machines))

	for _, m := range machines {
		direct := online[m.ID]
		var viaID, viaName string
		var bridgeRTT int
		if direct {
			directOnline++
			reachableInMesh[m.ID] = true
		} else if bID, rtt, ok := s.transitPresence.bridgeFor(m.ID, online); ok {
			viaID = bID
			viaName = nameByID[bID]
			bridgeRTT = rtt
			bridgedOnline++
			reachableInMesh[m.ID] = true
		}

		machineDTOs = append(machineDTOs, topologyMachineDTO{
			ID:                m.ID,
			Name:              m.Name,
			Platform:          m.Platform,
			Arch:              m.Arch,
			Public:            s.publicNet.status(userID, m.ID),
			LocalIP:           m.LocalIP,
			HubConnected:      direct,
			HubViaMachineID:   viaID,
			HubViaMachineName: viaName,
			HubBridgeRTTMs:    bridgeRTT,
			LastHeartbeat:     m.LastHeartbeat.UTC().Format(time.RFC3339),
			SPKIFingerprint:   m.OverlayFingerprint,
		})
	}

	edgeDTOs := make([]topologyEdgeDTO, 0, len(edges))
	for _, e := range edges {
		if _, okFrom := nameByID[e.FromMachineID]; !okFrom {
			continue
		}
		if _, okTo := nameByID[e.ToMachineID]; !okTo {
			continue
		}
		// If either endpoint went completely unreachable, an approved edge degrades dynamically to red-dashed ("做不到").
		if e.AuthState == "granted" && (!reachableInMesh[e.FromMachineID] || !reachableInMesh[e.ToMachineID]) {
			e.Connected = false
			if e.LastError == "" {
				e.LastError = "节点当前离线或跳板链路中断"
			}
		}
		// Auto-infer jump-host path when target or source is bridged via a jump-host and no explicit via hop was stored.
		viaIDs := e.ViaMachineIDs
		if e.PinnedVia != "" {
			viaIDs = []string{e.PinnedVia}
			relay := s.publicNet.status(userID, e.PinnedVia)
			if relay == nil || !relay.Relay || !slices.Contains(relay.Allowed, e.FromMachineID) || !slices.Contains(relay.Allowed, e.ToMachineID) {
				e.Connected = false
				e.LastError = "固定公网跳板不可用或未允许两端设备"
			}
		}
		if len(viaIDs) == 0 && e.Transport != "public" {
			if bID, _, ok := s.transitPresence.bridgeFor(e.ToMachineID, online); ok && bID != e.FromMachineID {
				viaIDs = []string{bID}
			} else if bID, _, ok := s.transitPresence.bridgeFor(e.FromMachineID, online); ok && bID != e.ToMachineID {
				viaIDs = []string{bID}
			}
		}
		e.ViaMachineIDs = viaIDs
		viaNames := make([]string, 0, len(viaIDs))
		for _, vid := range viaIDs {
			if n := nameByID[vid]; n != "" {
				viaNames = append(viaNames, n)
			} else {
				viaNames = append(viaNames, vid)
			}
		}
		edgeDTOs = append(edgeDTOs, topologyEdgeDTO{
			TopologyEdge:    e,
			FromMachineName: nameByID[e.FromMachineID],
			ToMachineName:   nameByID[e.ToMachineID],
			ViaMachineNames: viaNames,
			Diagnostics:     topologyEdgeDiagnostics(e, nameByID[e.FromMachineID], nameByID[e.ToMachineID], reachableInMesh),
		})
	}

	return map[string]any{
		"hub": map[string]any{
			"name":          "Vantaloom Hub",
			"onlineCount":   directOnline,
			"bridgedCount":  bridgedOnline,
			"totalMachines": len(machineDTOs),
		},
		"accountId": userID,
		"machines":  machineDTOs,
		"edges":     edgeDTOs,
	}, nil
}

// GET /api/machines/topology
func (s *Server) handleGetUserTopology(w http.ResponseWriter, r *http.Request) {
	payload, err := s.buildTopologyPayload(auth.UserIDFromContext(r.Context()))
	if err != nil {
		log.Printf("[topology] get user topology error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	writeJSON(w, http.StatusOK, payload)
}

func (s *Server) createTopologyEdgeForUser(w http.ResponseWriter, r *http.Request, userID string) {
	var req struct {
		FromMachineID string   `json:"fromMachineId"`
		ToMachineID   string   `json:"toMachineId"`
		ViaMachineIDs []string `json:"viaMachineIds"`
		PinnedVia     *string  `json:"pinnedVia"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	fromID := strings.TrimSpace(req.FromMachineID)
	toID := strings.TrimSpace(req.ToMachineID)
	if fromID == "" || toID == "" || fromID == toID {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请选择两台不同的设备建立单向访问连线"})
		return
	}
	okFrom, err1 := s.store.UserCanReachMachine(userID, fromID)
	okTo, err2 := s.store.UserCanReachMachine(userID, toID)
	if err1 != nil || err2 != nil || !okFrom || !okTo {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "设备不属于该账户"})
		return
	}
	var pin []string
	if mid := auth.TokenMachineID(r.Context()); mid != "" && mid != fromID {
		writeJSON(w, 403, map[string]string{"error": "只能从本机发起申请"})
		return
	}
	if req.PinnedVia != nil {
		id := *req.PinnedVia
		if id != "" {
			p := s.publicNet.status(userID, id)
			owned, err := s.store.UserCanReachMachine(userID, id)
			if err != nil {
				writeJSON(w, 500, map[string]string{"error": "无法确认跳板归属"})
				return
			}
			if !owned || id == fromID || id == toID || p == nil || !p.Relay || !slices.Contains(p.Allowed, fromID) || !slices.Contains(p.Allowed, toID) {
				writeJSON(w, 400, map[string]string{"error": "指定跳板不可用或未允许两端设备"})
				return
			}
		}
		pin = append(pin, id)
	}
	edge, err := s.store.CreateOrTouchDirectionalEdge(userID, fromID, toID, req.ViaMachineIDs, pin...)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if s.signaling != nil {
		s.signaling.SendSignalToMachine(userID, toID, signaling.SignalMessage{
			Type: "directional-access-request",
			From: fromID,
			To:   toID,
		})
		s.signaling.SendSignalToMachine(userID, fromID, signaling.SignalMessage{
			Type: "directional-edge-updated",
			From: fromID,
			To:   toID,
		})
	}
	payload, _ := s.buildTopologyPayload(userID)
	writeJSON(w, http.StatusCreated, map[string]any{
		"edge":     edge,
		"topology": payload,
	})
}

// POST /api/machines/topology/edges
func (s *Server) handleCreateUserTopologyEdge(w http.ResponseWriter, r *http.Request) {
	s.createTopologyEdgeForUser(w, r, auth.UserIDFromContext(r.Context()))
}

// PUT /api/machines/topology/edges — target machine or user updates directional authorization & live link health.
func (s *Server) handleUpdateUserTopologyEdge(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserIDFromContext(r.Context())
	var req struct {
		FromMachineID       string   `json:"fromMachineId"`
		ToMachineID         string   `json:"toMachineId"`
		AuthState           string   `json:"authState"`
		Connected           bool     `json:"connected"`
		Transport           string   `json:"transport"`
		ViaMachineIDs       []string `json:"viaMachineIds"`
		RTTMs               int      `json:"rttMs"`
		TxBytes             int64    `json:"txBytes"`
		RxBytes             int64    `json:"rxBytes"`
		TxBytesPerSec       int64    `json:"txBytesPerSec"`
		RxBytesPerSec       int64    `json:"rxBytesPerSec"`
		LastHandshakeUnixMs int64    `json:"lastHandshakeUnixMs"`
		LastError           string   `json:"lastError"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	fromID := strings.TrimSpace(req.FromMachineID)
	toID := strings.TrimSpace(req.ToMachineID)
	okFrom, _ := s.store.UserCanReachMachine(userID, fromID)
	okTo, _ := s.store.UserCanReachMachine(userID, toID)
	if !okFrom || !okTo || fromID == "" || toID == "" || fromID == toID {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "设备不属于当前账户"})
		return
	}
	// H-07(1): Machine-scoped tokens must never self-approve or deny outbound access!
	// Only the accessed target machine (`mid == toID`) or a full user-session token (`mid == ""`) may change `authState` to granted/denied.
	if mid := strings.TrimSpace(auth.TokenMachineID(r.Context())); mid != "" {
		if mid != fromID && mid != toID {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "机器令牌无权修改无关设备的拓扑连线"})
			return
		}
		if req.AuthState != "" && mid != toID {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "仅被访问端设备或用户控制台可批准/拒绝单向访问授权"})
			return
		}
	}
	edge, err := s.store.UpsertTopologyEdgeState(userID, fromID, toID, store.TopologyEdgeUpdate{
		AuthState:           req.AuthState,
		Connected:           req.Connected,
		Transport:           req.Transport,
		ViaMachineIDs:       req.ViaMachineIDs,
		RTTMs:               req.RTTMs,
		TxBytes:             req.TxBytes,
		RxBytes:             req.RxBytes,
		TxBytesPerSec:       req.TxBytesPerSec,
		RxBytesPerSec:       req.RxBytesPerSec,
		LastHandshakeUnixMs: req.LastHandshakeUnixMs,
		LastError:           req.LastError,
	})
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if s.signaling != nil && strings.TrimSpace(req.AuthState) != "" {
		s.signaling.SendSignalToMachine(userID, fromID, signaling.SignalMessage{
			Type: "directional-edge-updated",
			From: fromID,
			To:   toID,
		})
	}
	payload, _ := s.buildTopologyPayload(userID)
	writeJSON(w, http.StatusOK, map[string]any{"edge": edge, "topology": payload})
}

func (s *Server) deleteTopologyEdgeForUser(w http.ResponseWriter, r *http.Request, userID string) {
	fromID := strings.TrimSpace(r.URL.Query().Get("from"))
	if fromID == "" {
		fromID = strings.TrimSpace(r.URL.Query().Get("fromMachineId"))
	}
	toID := strings.TrimSpace(r.URL.Query().Get("to"))
	if toID == "" {
		toID = strings.TrimSpace(r.URL.Query().Get("toMachineId"))
	}
	if fromID == "" || toID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "from and to query params are required"})
		return
	}
	if mid := auth.TokenMachineID(r.Context()); mid != "" && mid != fromID && mid != toID {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "机器令牌无权删除无关设备的拓扑连线"})
		return
	}
	if err := s.store.DeleteTopologyEdge(userID, fromID, toID); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	if s.signaling != nil {
		for _, mid := range []string{fromID, toID} {
			s.signaling.SendSignalToMachine(userID, mid, signaling.SignalMessage{
				Type: "directional-access-revoked",
				From: fromID,
				To:   toID,
			})
		}
	}
	payload, _ := s.buildTopologyPayload(userID)
	writeJSON(w, http.StatusOK, map[string]any{"status": "deleted", "topology": payload})
}

// DELETE /api/machines/topology/edges?from=...&to=...
func (s *Server) handleDeleteUserTopologyEdge(w http.ResponseWriter, r *http.Request) {
	s.deleteTopologyEdgeForUser(w, r, auth.UserIDFromContext(r.Context()))
}

// ── Admin Synchronized Topology Endpoints ──

func (s *Server) handleAdminGetUserTopology(w http.ResponseWriter, r *http.Request) {
	payload, err := s.buildTopologyPayload(r.PathValue("id"))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	writeJSON(w, http.StatusOK, payload)
}

func (s *Server) handleAdminCreateUserTopologyEdge(w http.ResponseWriter, r *http.Request) {
	s.createTopologyEdgeForUser(w, r, r.PathValue("id"))
}

func (s *Server) handleAdminDeleteUserTopologyEdge(w http.ResponseWriter, r *http.Request) {
	s.deleteTopologyEdgeForUser(w, r, r.PathValue("id"))
}
