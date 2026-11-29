package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"
)

func TestWithRelayEpoch(t *testing.T) {
	cases := []struct {
		raw   string
		epoch int
		want  string
	}{
		{"wss://hub.example/api/loom-relay", 0, "wss://hub.example/api/loom-relay"},
		{"wss://hub.example/api/loom-relay", 3, "wss://hub.example/api/loom-relay?epoch=3"},
		{"wss://hub.example/api/loom-relay?x=1", 2, "wss://hub.example/api/loom-relay?x=1&epoch=2"},
		{"", 5, ""},
	}
	for _, c := range cases {
		if got := withRelayEpoch(c.raw, c.epoch); got != c.want {
			t.Errorf("withRelayEpoch(%q, %d) = %q, want %q", c.raw, c.epoch, got, c.want)
		}
	}
}

// 叫醒一台机器：带 machineId 的新运行时只有那一台的坐标变；不带的老运行时按账号计，
// 同账号的都变，别的账号不变。
func TestOverlayConfigCarriesRelayEpoch(t *testing.T) {
	t.Setenv("LOOM_RELAY_WSS_URL", "wss://relay.example.com/api/loom-relay")
	s, st := newAPITestServer(t)
	u, _ := st.CreateUser("Al", "al@example.com", "hash")
	other, _ := st.CreateUser("Bo", "bo@example.com", "hash")

	get := func(userID, machineID string) string {
		t.Helper()
		target := "/api/overlay/config"
		if machineID != "" {
			target += "?machineId=" + machineID
		}
		req := httptest.NewRequest(http.MethodGet, target, nil)
		req.Header.Set("Authorization", bearer(t, userID))
		rr := httptest.NewRecorder()
		s.ServeHTTP(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("overlay config status = %d body=%s", rr.Code, rr.Body.String())
		}
		var body struct {
			Relay *struct {
				WSSURL string `json:"wssUrl"`
			} `json:"relay"`
		}
		if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil || body.Relay == nil {
			t.Fatalf("decode overlay config: %v body=%s", err, rr.Body.String())
		}
		return body.Relay.WSSURL
	}

	plain := "wss://relay.example.com/api/loom-relay"
	if got := get(u.ID, "m-a"); got != plain {
		t.Fatalf("没被叫过的机器坐标应逐字节不变，got %q", got)
	}

	s.relayEpochs.bump(u.ID, "m-a")
	if got := get(u.ID, "m-a"); got != plain+"?epoch=1" {
		t.Errorf("被叫的新运行时应拿到代际 1，got %q", got)
	}
	if got := get(u.ID, "m-b"); got != plain {
		t.Errorf("同账号别的新运行时不该被牵连，got %q", got)
	}
	if got := get(u.ID, ""); got != plain+"?epoch=1" {
		t.Errorf("同账号的老运行时（不带 machineId）只能按账号叫醒，got %q", got)
	}
	if got := get(other.ID, ""); got != plain {
		t.Errorf("别的账号不受影响，got %q", got)
	}
}

type fakeRelayWatch struct {
	online   map[string]bool
	controls map[string]bool
	machines map[string]relayWatchMachine
	denied   map[string]bool
	kicks    []string
}

func (f *fakeRelayWatch) deps() relayWatchDeps {
	return relayWatchDeps{
		online:       func() map[string]bool { return f.online },
		hasControl:   func(id string) bool { return f.controls[id] },
		machines:     func() map[string]relayWatchMachine { return f.machines },
		relayAllowed: func(userID string) bool { return !f.denied[userID] },
		kick:         func(_, id, _ string) { f.kicks = append(f.kicks, id) },
	}
}

func TestRelayWatchdogKicksStuckMachineWithBackoff(t *testing.T) {
	f := &fakeRelayWatch{
		online:   map[string]bool{"stuck": true, "fine": true, "phone": true, "off": true},
		controls: map[string]bool{"fine": true},
		machines: map[string]relayWatchMachine{
			"stuck": {userID: "u1"},
			"fine":  {userID: "u1"},
			"phone": {userID: "u1", role: "controller"},
			"off":   {userID: "u2"},
		},
		denied: map[string]bool{"u2": true},
	}
	w := newRelayWatchdog()
	t0 := time.Date(2026, 11, 25, 1, 0, 0, 0, time.UTC)

	if got := w.tick(t0, f.deps()); got != nil {
		t.Fatalf("第一次看到缺席只记下时刻，不该叫：%v", got)
	}
	if got := w.tick(t0.Add(60*time.Second), f.deps()); got != nil {
		t.Fatalf("宽限期内（正常重连窗口）不该叫：%v", got)
	}
	if got := w.tick(t0.Add(relayMissingGrace), f.deps()); !slices.Equal(got, []string{"stuck"}) {
		t.Fatalf("缺席超过宽限只该叫卡住的那台（控制端、关了中继的账号、在线的都不叫），got %v", got)
	}
	if got := w.tick(t0.Add(relayMissingGrace+time.Minute), f.deps()); got != nil {
		t.Fatalf("退避期内不该再叫：%v", got)
	}
	if got := w.tick(t0.Add(relayMissingGrace+relayKickFirstGap), f.deps()); !slices.Equal(got, []string{"stuck"}) {
		t.Fatalf("退避到期该叫第二次，got %v", got)
	}

	// 连上了：记录清掉；之后再掉，从头算宽限。
	f.controls["stuck"] = true
	w.tick(t0.Add(10*time.Minute), f.deps())
	f.controls["stuck"] = false
	if got := w.tick(t0.Add(11*time.Minute), f.deps()); got != nil {
		t.Fatalf("重新缺席要重新走宽限：%v", got)
	}
}

func TestRelayWatchdogGivesUpAfterMaxTriesUntilReconnect(t *testing.T) {
	f := &fakeRelayWatch{
		online:   map[string]bool{"dead": true},
		controls: map[string]bool{},
		machines: map[string]relayWatchMachine{"dead": {userID: "u1"}},
	}
	w := newRelayWatchdog()
	now := time.Date(2026, 11, 25, 1, 0, 0, 0, time.UTC)
	w.tick(now, f.deps())
	for i := 0; i < 50; i++ {
		now = now.Add(relayKickMaxGap)
		w.tick(now, f.deps())
	}
	if len(f.kicks) != relayKickMaxTries {
		t.Fatalf("叫了 %d 次，上限应是 %d", len(f.kicks), relayKickMaxTries)
	}
	// 信令掉线再上线：记录清零，重新开始。
	f.online = map[string]bool{}
	w.tick(now, f.deps())
	f.online = map[string]bool{"dead": true}
	w.tick(now, f.deps())
	w.tick(now.Add(relayMissingGrace), f.deps())
	if len(f.kicks) != relayKickMaxTries+1 {
		t.Fatalf("重新上线后应能再叫，kicks=%d", len(f.kicks))
	}
}

func TestRelayKickGap(t *testing.T) {
	want := []time.Duration{2 * time.Minute, 4 * time.Minute, 8 * time.Minute, 16 * time.Minute, 30 * time.Minute, 30 * time.Minute}
	for i, w := range want {
		if got := relayKickGap(i + 1); got != w {
			t.Errorf("relayKickGap(%d) = %v, want %v", i+1, got, w)
		}
	}
}
