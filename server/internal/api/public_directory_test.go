package api

import (
	"context"
	"github.com/vantaloom/hub/internal/auth"
	"github.com/vantaloom/hub/internal/store"
	"maps"
	"net/netip"
	"testing"
	"time"
)

func TestPublicEndpointRequiresObservedInternetIP(t *testing.T) {
	for _, ip := range []string{"127.0.0.1", "0.0.0.0", "169.254.169.254", "100.64.0.1", "192.168.1.2", "198.18.0.1", "10.0.0.1", "::ffff:127.0.0.1", "::1", "fd00::1", "2001:db8::1", "fe80::1"} {
		if internetAddress(netip.MustParseAddr(ip)) {
			t.Errorf("accepted %s", ip)
		}
	}
	if _, err := publicAddress(context.Background(), "8.8.8.8:3000", "1.1.1.1", 443); err == nil {
		t.Fatal("different source IP accepted")
	}
	for _, addr := range []string{"8.8.8.8:443", "[2606:4700:4700::1111]:443"} {
		if got, err := publicAddress(t.Context(), addr, "", 443); err != nil || got != addr {
			t.Fatalf("address %s: %v", got, err)
		}
	}
}

func TestPublicDirectoryAuthorizationAndExpiry(t *testing.T) {
	d := publicDirectory{leases: map[string]publicLease{}}
	peers := map[string]device{}
	for _, id := range []string{"a", "b", "c"} {
		peers[id] = device{ID: id, FP: id}
		d.leases["user/"+id] = publicLease{FP: id, Seen: time.Now()}
	}
	b := d.leases["user/b"]
	b.Published = true
	b.Checked = time.Now()
	b.Generation = "lease-b"
	b.Address = "8.8.8.8:443"
	b.publicCommand = publicCommand{Limit: 4, Mbps: 32, Allowed: []string{"a", "c"}, Links: []physicalLink{{Peer: "a"}, {Peer: "c"}}}
	d.leases["user/b"] = b
	edge := store.TopologyEdge{ID: "ac", AuthState: "granted", FromMachineID: "a", ToMachineID: "c"}
	snapshot := func(id string) directory {
		return d.snapshot("user", id, maps.Clone(peers), []store.TopologyEdge{edge})
	}
	if len(snapshot("a").Routes) != 0 {
		t.Fatal("relay was not opted in")
	}
	b.Relay = true
	d.leases["user/b"] = b
	a := snapshot("a")
	if len(a.Routes) != 1 || a.Routes[0].Via != "b" || a.Peers["b"].Address == "" {
		t.Fatal("missing relay")
	}
	for _, id := range []string{"b", "c"} {
		g := snapshot(id).Routes
		if len(g) != 1 || g[0] != a.Routes[0] || g[0].From != "a" {
			t.Fatal("inconsistent grant")
		}
	}
	foreign := d.snapshot("other", "a", maps.Clone(peers), []store.TopologyEdge{edge})
	if len(foreign.Routes) > 0 || foreign.Peers["b"].Address != "" {
		t.Fatal("cross-account leak")
	}
	edge.AuthState = "denied"
	if len(snapshot("a").Routes) != 0 {
		t.Fatal("grant survived denial")
	}
	edge.AuthState = "granted"
	b.Seen = time.Now().Add(-16 * time.Second)
	d.leases["user/b"] = b
	if len(snapshot("a").Routes) != 0 || snapshot("a").Peers["b"].Address != "" {
		t.Fatal("stale endpoint")
	}
	c := d.leases["user/c"]
	c.publicCommand = publicCommand{Limit: 1, Mbps: 10, Allowed: []string{"a"}}
	c.Address = "8.8.8.8:444"
	c.Checked = time.Now()
	c.Published = true
	d.leases["user/c"] = c
	if g := snapshot("a").Routes; len(g) != 1 || g[0].Via != "" {
		t.Fatal("direct path missing")
	}
	edge.PinnedVia = "b"
	if len(snapshot("a").Routes) > 0 {
		t.Fatal("fixed relay bypassed")
	}
}

func TestPublicPinAndLateTelemetry(t *testing.T) {
	_, st := newRegisterTestServer(t, &recordingMailer{})
	user, err := st.CreateUser("test", "test@qq.com", authTestHash(t))
	if err != nil {
		t.Fatal(err)
	}
	edge, err := st.CreateOrTouchDirectionalEdge(user.ID, "a", "c", nil, "b")
	if err != nil || edge.PinnedVia != "b" {
		t.Fatal(edge, err)
	}
	_, err = st.UpsertTopologyEdgeState(user.ID, "a", "c", store.TopologyEdgeUpdate{AuthState: "granted"})
	if err != nil {
		t.Fatal(err)
	}
	old := store.TopologyEdgeUpdate{Transport: "public", Connected: true, ViaMachineIDs: []string{"b"}}
	if _, err = st.UpsertTopologyEdgeState(user.ID, "a", "c", old); err != nil {
		t.Fatal(err)
	}
	edge, err = st.CreateOrTouchDirectionalEdge(user.ID, "a", "c", nil, "new")
	if err != nil || edge.Connected || edge.PinnedVia != "new" || edge.AuthState != "granted" {
		t.Fatal(edge, err)
	}
	if _, err = st.UpsertTopologyEdgeState(user.ID, "a", "c", old); err == nil {
		t.Fatal("telemetry for previous relay accepted")
	}
	_, err = st.UpsertTopologyEdgeState(user.ID, "a", "c", store.TopologyEdgeUpdate{AuthState: "denied"})
	if err != nil {
		t.Fatal(err)
	}
	report := store.TopologyEdgeUpdate{Transport: "public", Connected: true}
	e, err := st.UpsertTopologyEdgeState(user.ID, "a", "c", report)
	if err != nil || e.Connected || e.AuthState != "denied" || e.PinnedVia != "new" {
		t.Fatal(e, err)
	}
	if err = st.DeleteTopologyEdge(user.ID, "a", "c"); err != nil {
		t.Fatal(err)
	}
	if _, err = st.UpsertTopologyEdgeState(user.ID, "a", "c", report); err == nil {
		t.Fatal("late heartbeat recreated grant")
	}
}

func authTestHash(t *testing.T) string {
	hash, err := auth.HashPassword(t.Name())
	if err != nil {
		t.Fatal(err)
	}
	return hash
}
