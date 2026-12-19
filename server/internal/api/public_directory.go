package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"github.com/vantaloom/hub/internal/auth"
	"github.com/vantaloom/hub/internal/store"
	"slices"
	"sync"
	"time"
)

type publicEnvelope struct {
	Key                string
	Payload, Signature []byte
}
type physicalLink struct {
	Peer                 string
	Outbound             bool
	RTT, Handshake, Rate int64
}
type publicCommand struct {
	Machine, Action, Host     string
	Stamp                     int64
	Port, Limit, Active, Mbps int
	Relay                     bool
	Allowed                   []string
	Links                     []physicalLink
}
type device struct{ ID, Name, FP, Address string }
type pathGrant struct {
	From, To, Via, Ticket string
	Cost                  int64
}
type directory struct {
	Self, Account, Endpoint     string
	Verified, Deadline, Latency int64
	Published                   bool
	Peers                       map[string]device
	Accept                      []string
	Routes                      []pathGrant
	Pins                        map[string]string
}

type publicLease struct {
	publicCommand
	FP, Address, Generation  string
	Published                bool
	Checked, LastProbe, Seen time.Time
	Latency                  int64
}
type publicDirectory struct {
	sync.Mutex
	leases map[string]publicLease
}

func (l publicLease) live() bool { return time.Since(l.Seen) < 15*time.Second }
func (l publicLease) valid() bool {
	return l.Published && l.live() && time.Since(l.Checked) < 2*time.Minute
}
func (l publicLease) allows(id string) bool { return l.valid() && slices.Contains(l.Allowed, id) }

func (s *Server) handlePublicTransport(w http.ResponseWriter, r *http.Request) {
	uid := auth.UserIDFromContext(r.Context())
	mid := auth.TokenMachineID(r.Context())
	var env publicEnvelope
	var cmd publicCommand
	r.Body = http.MaxBytesReader(w, r.Body, 65536)
	fail := func(status int, msg string) { writeJSON(w, status, map[string]string{"error": msg}) }
	if decodeJSON(r, &env) != nil || json.Unmarshal(env.Payload, &cmd) != nil || cmd.Machine == "" || (mid != "" && mid != cmd.Machine) || time.Since(time.UnixMilli(cmd.Stamp)).Abs() > 30*time.Second {
		fail(403, "设备请求无效或时间偏差过大")
		return
	}
	machines, err := s.store.ListMachinesByUser(uid)
	if err != nil {
		fail(500, "无法读取设备")
		return
	}
	peers := map[string]device{}
	for _, m := range machines {
		peers[m.ID] = device{ID: m.ID, Name: m.Name, FP: m.OverlayFingerprint}
	}
	fp := peers[cmd.Machine].FP
	if !verifyPublicCommand(env, fp) {
		fail(403, "设备身份未同步或签名无效")
		return
	}
	switch cmd.Action {
	case "sync", "test", "publish", "withdraw", "status":
	default:
		fail(400, "未知公网操作")
		return
	}
	if cmd.Action == "publish" && len(cmd.Allowed) == 0 {
		fail(400, "请至少允许一台设备")
		return
	}
	for _, id := range cmd.Allowed {
		if id == cmd.Machine || peers[id].ID == "" {
			fail(403, "只允许同账号的其他设备")
			return
		}
	}
	for _, l := range cmd.Links {
		if peers[l.Peer].ID == "" || l.RTT < 0 || l.RTT > 60000 || l.Rate < 0 {
			fail(400, "链路数据错误")
			return
		}
	}
	if cmd.Limit < 1 || cmd.Limit > 256 || cmd.Mbps < 1 || cmd.Mbps > 10000 || cmd.Active < 0 || cmd.Active > 256 {
		fail(400, "转发配额无效")
		return
	}
	edges, err := s.store.ListTopologyEdgesByUser(uid)
	if err != nil {
		fail(500, "无法读取授权")
		return
	}
	d := &s.publicNet
	key := uid + "/" + cmd.Machine
	d.Lock()
	if d.leases == nil {
		d.leases = make(map[string]publicLease)
	}
	for k, v := range d.leases {
		if time.Since(v.Seen) > 10*time.Minute && time.Since(time.UnixMilli(v.Stamp)) > time.Minute {
			delete(d.leases, k)
		}
	}
	if cmd.Action == "status" {
		result := d.snapshot(uid, cmd.Machine, peers, edges)
		d.Unlock()
		writeJSON(w, 200, result)
		return
	}
	l := d.leases[key]
	if !l.live() {
		l.Published = false
	}
	if cmd.Stamp <= l.Stamp {
		d.Unlock()
		fail(409, "重复或过期的请求")
		return
	}
	if l.FP != fp {
		l = publicLease{FP: fp}
	}
	// Tunnel peers are proxy addresses. A published lease must always renew
	// over the direct listener so only the observed owner can trigger a probe.
	if (cmd.Action == "test" || cmd.Action == "publish" || (cmd.Action == "sync" && l.Published)) && s.official.directBase != nil && r.Context().Value(directIngressKey{}) != true {
		d.Unlock()
		fail(400, "公网入口验证需要连接 Hub 直连端口")
		return
	}
	check := cmd.Action == "test" || (cmd.Action == "sync" && l.Published && time.Since(l.Checked) > 90*time.Second)
	if check && time.Since(l.LastProbe) < 10*time.Second {
		d.Unlock()
		fail(429, "请在十秒后重试")
		return
	}
	if check {
		l.LastProbe = time.Now()
	}
	l.Stamp = cmd.Stamp
	d.leases[key] = l
	d.Unlock()

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	var issue error
	if cmd.Action == "withdraw" {
		l.Published = false
		l.Address = ""
		l.Checked = time.Time{}
	}
	if check || cmd.Action == "publish" || l.Published {
		addr, e := publicAddress(ctx, r.RemoteAddr, cmd.Host, cmd.Port)
		switch {
		case e != nil:
			issue = e
		case check:
			start := time.Now()
			issue = probePublic(ctx, addr, fp)
			if issue == nil {
				if l.Address != addr {
					l.Published = false
				}
				l.Address = addr
				l.Checked = time.Now()
				l.Latency = max(1, time.Since(start).Milliseconds())
			}
		case l.Address != addr || time.Since(l.Checked) >= 2*time.Minute:
			issue = errors.New("入口已改变或验证过期，请重新测试")
		case cmd.Action == "publish":
			l.Published = true
			l.Generation = rand.Text()
		}
		if issue != nil {
			l.Published = false
			l.Checked = time.Time{}
			l.Address = ""
		}
	}
	d.Lock()
	if d.leases[key].Stamp != cmd.Stamp {
		d.Unlock()
		fail(409, "已被后续请求替代")
		return
	}
	l.Seen = time.Now()
	l.publicCommand = cmd
	d.leases[key] = l
	if issue != nil {
		d.Unlock()
		fail(400, issue.Error())
		return
	}
	result := d.snapshot(uid, cmd.Machine, peers, edges)
	d.Unlock()
	writeJSON(w, 200, result)
}

// Tickets are opaque capabilities. Each hop also matches both pinned TLS identities
// against its own short-lived Hub snapshot. No hop takes a host from the wire.
func (d *publicDirectory) snapshot(uid, self string, peers map[string]device, edges []store.TopologyEdge) directory {
	get := func(id string) publicLease {
		l := d.leases[uid+"/"+id]
		if peers[id].FP == "" || peers[id].FP != l.FP {
			return publicLease{}
		}
		return l
	}
	own := get(self)
	out := directory{Self: self, Account: uid, Peers: peers, Pins: map[string]string{}, Deadline: time.Now().Add(15 * time.Second).UnixMilli(), Endpoint: own.Address, Published: own.valid(), Latency: own.Latency}
	if time.Since(own.Checked) < 2*time.Minute {
		out.Verified = own.Checked.UnixMilli()
	}
	for id, p := range peers {
		if own.allows(id) {
			out.Accept = append(out.Accept, id)
		}
		if l := get(id); l.allows(self) {
			p.Address = l.Address
			peers[id] = p
		}
	}
	for _, e := range edges {
		a, c := e.FromMachineID, e.ToMachineID
		if e.AuthState != "granted" || !get(a).live() || !get(c).live() {
			continue
		}
		if e.PinnedVia != "" && a == self {
			out.Pins[c] = e.PinnedVia
		}
		for id := range peers {
			if self != id && self != a && self != c {
				continue
			}
			l := get(id)
			via := id
			if id == c && l.allows(a) || id == a && l.allows(c) {
				via = ""
			} else if !l.Relay || !l.allows(a) || !l.allows(c) {
				continue
			}
			if e.PinnedVia != "" && via != e.PinnedVia {
				continue
			}
			if via == "" && id == a && get(c).allows(a) {
				continue
			}
			cost := int64(100*l.Active/l.Limit + 1000/l.Mbps)
			if via != "" {
				foundA, foundC := false, false
				for _, link := range l.Links {
					if link.Peer == a || link.Peer == c {
						cost += link.RTT
						foundA = foundA || link.Peer == a
						foundC = foundC || link.Peer == c
					}
				}
				if !foundA || !foundC {
					continue
				}
				cost += 1000000
				if l.Active >= l.Limit {
					cost += 1000000
				}
			}
			ticket := fmt.Sprintf("%x", sha256.Sum256([]byte(l.Generation+"/"+uid+"/"+e.ID+"/"+a+"/"+via+"/"+c)))
			out.Routes = append(out.Routes, pathGrant{From: a, To: c, Via: via, Ticket: ticket, Cost: cost})
		}
	}
	return out
}

type publicStatus struct {
	Published, Relay, Expired bool
	Active, Limit, Mbps       int
	Verified                  int64
	Links                     []physicalLink
	Allowed                   []string
}

func (d *publicDirectory) status(uid, id string) *publicStatus {
	d.Lock()
	defer d.Unlock()
	l, ok := d.leases[uid+"/"+id]
	if !ok {
		return nil
	}
	p := &publicStatus{Published: l.valid(), Relay: l.valid() && l.Relay, Expired: l.Published && !l.valid() || !l.Checked.IsZero() && time.Since(l.Checked) >= 2*time.Minute, Active: l.Active, Limit: l.Limit, Mbps: l.Mbps, Allowed: l.Allowed}
	if !l.Checked.IsZero() {
		p.Verified = l.Checked.UnixMilli()
	}
	if l.live() {
		p.Links = l.Links
	}
	return p
}
