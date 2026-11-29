package store

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/vantaloom/hub/internal/models"
)

// TestSetMachineOverlayAndPeerList proves the heartbeat metadata update + peer-list
// output: the owner-scoped update persists the fingerprint + endpoints blob, and
// ListPeerMachines echoes them back (endpoints verbatim, "{}" when unreported),
// while the retired virtualIp field is gone from the JSON entirely.
func TestSetMachineOverlayAndPeerList(t *testing.T) {
	s := newTestStore(t)
	u, err := s.CreateUser("Al", "al@example.com", "hash")
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	self, err := s.UpsertMachine(u.ID, "hw-self", "self", "linux", "amd64", "10.0.0.1", "")
	if err != nil {
		t.Fatalf("upsert self: %v", err)
	}
	peer, err := s.UpsertMachine(u.ID, "hw-peer", "peer", "windows", "amd64", "10.0.0.2", "")
	if err != nil {
		t.Fatalf("upsert peer: %v", err)
	}

	// Before any overlay report: fingerprint empty, endpoints a valid empty object.
	peers, err := s.ListPeerMachines(u.ID, self.ID, false)
	if err != nil {
		t.Fatalf("list peers: %v", err)
	}
	if len(peers) != 1 {
		t.Fatalf("want 1 peer, got %d", len(peers))
	}
	if peers[0].OverlayFingerprint != "" {
		t.Errorf("unreported fingerprint = %q, want empty", peers[0].OverlayFingerprint)
	}
	if got := string(peers[0].OverlayEndpoints); got != "{}" {
		t.Errorf("unreported endpoints = %q, want {}", got)
	}

	// Report overlay identity + endpoints for the peer.
	endpoints := `{"lan":["10.0.0.2"],"public":"1.2.3.4:41641","udpPort":41641}`
	if updated, err := s.UpdateMachineHeartbeat(u.ID, peer.ID, MachineHeartbeatUpdate{
		OverlayFingerprint:   "fp-abc",
		OverlayEndpointsJSON: endpoints,
		UpdateOverlay:        true,
	}); err != nil || !updated {
		t.Fatalf("set overlay: updated=%v err=%v", updated, err)
	}

	peers, _ = s.ListPeerMachines(u.ID, self.ID, false)
	p := peers[0]
	if p.OverlayFingerprint != "fp-abc" {
		t.Errorf("fingerprint = %q, want fp-abc", p.OverlayFingerprint)
	}
	var got struct {
		LAN     []string `json:"lan"`
		Public  string   `json:"public"`
		UDPPort int      `json:"udpPort"`
	}
	if err := json.Unmarshal(p.OverlayEndpoints, &got); err != nil {
		t.Fatalf("endpoints not valid JSON: %v (%s)", err, p.OverlayEndpoints)
	}
	if got.UDPPort != 41641 || got.Public != "1.2.3.4:41641" || len(got.LAN) != 1 || got.LAN[0] != "10.0.0.2" {
		t.Errorf("endpoints round-trip mismatch: %+v", got)
	}

	// The marshaled peer entry must carry the overlay fields and NOT virtualIp.
	blob, _ := json.Marshal(p)
	js := string(blob)
	if !strings.Contains(js, `"overlayFingerprint"`) || !strings.Contains(js, `"overlayEndpoints"`) {
		t.Errorf("peer JSON missing overlay fields: %s", js)
	}
	if strings.Contains(js, "virtualIp") {
		t.Errorf("peer JSON still contains virtualIp: %s", js)
	}
}

// TestSetMachineOverlayClears proves an empty endpoints string clears the stored
// blob (peer list then reports "{}").
func TestSetMachineOverlayClears(t *testing.T) {
	s := newTestStore(t)
	u, _ := s.CreateUser("Bo", "bo@example.com", "hash")
	self, _ := s.UpsertMachine(u.ID, "hw-a", "a", "linux", "amd64", "10.0.0.1", "")
	peer, _ := s.UpsertMachine(u.ID, "hw-b", "b", "linux", "amd64", "10.0.0.2", "")

	_, _ = s.UpdateMachineHeartbeat(u.ID, peer.ID, MachineHeartbeatUpdate{
		OverlayFingerprint: "fp", OverlayEndpointsJSON: `{"udpPort":1}`, UpdateOverlay: true,
	})
	_, _ = s.UpdateMachineHeartbeat(u.ID, peer.ID, MachineHeartbeatUpdate{UpdateOverlay: true})

	peers, _ := s.ListPeerMachines(u.ID, self.ID, false)
	if got := string(peers[0].OverlayEndpoints); got != "{}" {
		t.Errorf("cleared endpoints = %q, want {}", got)
	}
	if peers[0].OverlayFingerprint != "" {
		t.Errorf("cleared fingerprint = %q, want empty", peers[0].OverlayFingerprint)
	}
}

func TestUpdateMachineHeartbeatRejectsForeignOwner(t *testing.T) {
	s := newTestStore(t)
	owner, _ := s.CreateUser("Owner", "owner-store@example.com", "hash")
	attacker, _ := s.CreateUser("Attacker", "attacker-store@example.com", "hash")
	target, _ := s.UpsertMachine(owner.ID, "hw-owner", "owner-machine", "linux", "amd64", "10.0.0.2", "")

	updated, err := s.UpdateMachineHeartbeat(attacker.ID, target.ID, MachineHeartbeatUpdate{
		LocalIP:              "10.9.9.9",
		OverlayFingerprint:   "fp-stolen",
		OverlayEndpointsJSON: `{"udpPort":9999}`,
		UpdateOverlay:        true,
	})
	if err != nil {
		t.Fatalf("foreign update returned database error: %v", err)
	}
	if updated {
		t.Fatal("foreign owner unexpectedly updated machine")
	}

	machines, _ := s.ListMachinesByUser(owner.ID)
	if len(machines) != 1 || machines[0].LocalIP != "10.0.0.2" {
		t.Fatalf("foreign update changed machine: %+v", machines)
	}
}

// TestListPeerMachinesControllerGate proves the includeControllers gate: the
// default (legacy) shape hides controller-only nodes, while includeControllers
// returns them WITH role + overlay fingerprint — the fingerprint is what feeds
// the desktop's inbound-mTLS trust set, without which a phone could never dial
// any runtime.
func TestListPeerMachinesControllerGate(t *testing.T) {
	s := newTestStore(t)
	u, _ := s.CreateUser("Cy", "cy@example.com", "hash")
	self, _ := s.UpsertMachine(u.ID, "hw-self", "self", "linux", "amd64", "10.0.0.1", "")
	_, _ = s.UpsertMachine(u.ID, "hw-run", "runner", "windows", "amd64", "10.0.0.2", "")
	phone, _ := s.UpsertMachine(u.ID, "hw-phone", "Vantaloom 控制端", "android", "arm64", "127.0.0.1", "controller")
	// A retired worker row (the abandoned PC 被控端 feature) may still exist in
	// an older database. It must never be listed as a peer again, in EITHER
	// shape — the client-side feature is gone, so a row would only become a
	// dial target no peer can serve.
	if _, err := s.UpsertMachine(u.ID, "hw-worker", "retired-worker", "linux", "amd64", "10.0.0.3", "worker"); err != nil {
		t.Fatalf("seed retired worker: %v", err)
	}
	if updated, err := s.UpdateMachineHeartbeat(u.ID, phone.ID, MachineHeartbeatUpdate{
		OverlayFingerprint: "fp-phone", OverlayEndpointsJSON: `{"udpPort":0}`, UpdateOverlay: true,
	}); err != nil || !updated {
		t.Fatalf("set phone overlay: updated=%v err=%v", updated, err)
	}

	legacy, err := s.ListPeerMachines(u.ID, self.ID, false)
	if err != nil {
		t.Fatalf("list legacy: %v", err)
	}
	if len(legacy) != 1 || legacy[0].Name != "runner" {
		t.Fatalf("legacy shape must hide controllers, got %+v", legacy)
	}

	full, err := s.ListPeerMachines(u.ID, self.ID, true)
	if err != nil {
		t.Fatalf("list full: %v", err)
	}
	if len(full) != 2 {
		t.Fatalf("want 2 peers with controllers, got %d", len(full))
	}
	var gotPhone *models.PeerMachineInfo
	for i := range full {
		if full[i].ID == phone.ID {
			gotPhone = &full[i]
		} else if full[i].Role != "" {
			t.Errorf("runtime peer role = %q, want empty", full[i].Role)
		}
	}
	if gotPhone == nil {
		t.Fatal("controller missing from includeControllers list")
	}
	if gotPhone.Role != "controller" {
		t.Errorf("controller role = %q, want controller", gotPhone.Role)
	}
	if gotPhone.OverlayFingerprint != "fp-phone" {
		t.Errorf("controller fingerprint = %q, want fp-phone (trust-set feed)", gotPhone.OverlayFingerprint)
	}
	for _, p := range full {
		if p.Role == "worker" {
			t.Errorf("retired worker must never be listed, got %+v", p)
		}
	}
}
