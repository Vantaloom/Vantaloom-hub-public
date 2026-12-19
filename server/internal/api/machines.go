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

	// Enrich with real-time online status. WS liveness is the ONLY direct online
	// definition: no heartbeat staleness window, no DB status column.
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

	s.store.DeleteTopologyEdgesForMachine(machineID)
	s.signaling.DisconnectMachine(machineID)
	s.netStatus.drop(machineID)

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
	s.signaling.BroadcastMachineRenamed(userID, machineID, name)
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "name": name})
}

// handleAuthorizeMachine verifies whether the authenticated user owns the target machine.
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
	writeJSON(w, http.StatusOK, map[string]bool{"authorized": ok})
}

// handleListPeerMachines returns all OTHER machines owned by the current account.
func (s *Server) handleListPeerMachines(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserIDFromContext(r.Context())
	excludeMachineID := r.URL.Query().Get("machineId")
	includeControllers := r.URL.Query().Get("includeControllers") == "1"

	peers, err := s.store.ListPeerMachines(userID, excludeMachineID, includeControllers)
	if err != nil {
		log.Printf("list peer machines error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}

	if peers == nil {
		peers = make([]models.PeerMachineInfo, 0)
	}

	online := s.onlineSet()
	for i := range peers {
		peers[i].Status = liveStatus(online, peers[i].ID)
		peers[i].Reachable = online[peers[i].ID]
	}

	writeJSON(w, http.StatusOK, peers)
}

// handleMachineHeartbeat processes metadata heartbeats from Vantaloom clients,
// refreshing last_heartbeat, public/local IPs, Ed25519 SPKI fingerprint + endpoints,
// NetStatus, and optional transitNeighbors for jump-host topology visibility.
func (s *Server) handleMachineHeartbeat(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserIDFromContext(r.Context())
	var req struct {
		MachineID          string                  `json:"machineId"`
		PublicIP           *string                 `json:"publicIp"`
		LocalIP            string                  `json:"localIp"`
		OverlayFingerprint *string                 `json:"overlayFingerprint"`
		OverlayEndpoints   json.RawMessage         `json:"overlayEndpoints"`
		NetStatus          json.RawMessage         `json:"netStatus"`
		TransitNeighbors   []transitNeighborReport `json:"transitNeighbors"`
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

	detectedIP := extractClientIP(r)
	if req.PublicIP == nil || *req.PublicIP == "" {
		req.PublicIP = &detectedIP
	}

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
	if len(req.NetStatus) > 0 && string(req.NetStatus) != "null" {
		s.netStatus.put(req.MachineID, req.NetStatus)
	}
	if s.transitPresence != nil && req.TransitNeighbors != nil {
		s.transitPresence.recordFromBridge(req.MachineID, req.TransitNeighbors)
	}

	writeJSON(w, http.StatusOK, map[string]string{
		"status":   "ok",
		"publicIp": detectedIP,
	})
}

func (s *Server) onlineSet() map[string]bool {
	if s.signaling == nil {
		return map[string]bool{}
	}
	ids := s.signaling.GetOnlineMachineIDs()
	set := make(map[string]bool, len(ids))
	for _, id := range ids {
		set[id] = true
	}
	return set
}

func liveStatus(onlineSet map[string]bool, machineID string) string {
	if onlineSet[machineID] {
		return "online"
	}
	return "offline"
}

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
