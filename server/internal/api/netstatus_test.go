package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

// 概况存储：只收 JSON 对象、有上限、过期不回、离线不回。
func TestNetStatusStore(t *testing.T) {
	n := newNetStatusStore()
	if n.put("m1", json.RawMessage(`[1,2]`)) || n.put("m1", json.RawMessage(`{bad`)) || n.put("", json.RawMessage(`{}`)) {
		t.Fatal("非对象 / 坏 JSON / 空 id 不该收")
	}
	if n.put("m1", json.RawMessage(`{"x":"`+strings.Repeat("a", netStatusMaxBytes)+`"}`)) {
		t.Fatal("超过上限不该收")
	}
	if !n.put("m1", json.RawMessage(` {"relay":{"available":true}} `)) {
		t.Fatal("合法对象应当收下")
	}
	if got := string(n.get("m1")); got != `{"relay":{"available":true}}` {
		t.Fatalf("取回的内容不对：%s", got)
	}

	s := &Server{netStatus: n}
	if s.netStatusFor("m1", "offline") != nil {
		t.Fatal("离线机器不该回显概况")
	}
	if s.netStatusFor("m1", "online") == nil {
		t.Fatal("在线机器应回显概况")
	}

	n.mu.Lock()
	entry := n.entries["m1"]
	entry.at = time.Now().Add(-netStatusMaxAge - time.Second)
	n.entries["m1"] = entry
	n.mu.Unlock()
	if n.get("m1") != nil {
		t.Fatal("过期的概况不该回")
	}
}

// 心跳带上 netStatus：属于本账号的机器才记下；别人的机器 id 写不进来。
func TestHeartbeatStoresNetStatus(t *testing.T) {
	s, st := newAPITestServer(t)
	u, _ := st.CreateUser("Owner", "owner@example.com", "hash")
	other, _ := st.CreateUser("Other", "other@example.com", "hash")
	m, _ := st.UpsertMachine(u.ID, "hw-1", "pc", "windows", "amd64", "10.0.0.2", "")
	foreign, _ := st.UpsertMachine(other.ID, "hw-2", "pc2", "linux", "amd64", "10.0.0.3", "")
	owner := bearer(t, u.ID)

	body := `{"machineId":"` + m.ID + `","netStatus":{"direct":{"available":true,"active":1},"links":[{"peer":"x","path":"direct"}]}}`
	if code, resp := apiCall(t, s, "POST", "/api/machines/heartbeat", owner, body); code != http.StatusOK {
		t.Fatalf("heartbeat: %d %s", code, resp)
	}
	if got := s.netStatus.get(m.ID); !strings.Contains(string(got), `"links"`) {
		t.Fatalf("心跳里的概况应当记下：%s", got)
	}

	body = `{"machineId":"` + foreign.ID + `","netStatus":{"relay":{"available":false}}}`
	if code, _ := apiCall(t, s, "POST", "/api/machines/heartbeat", owner, body); code != http.StatusNotFound {
		t.Fatalf("别人的机器应回 404，得到 %d", code)
	}
	if s.netStatus.get(foreign.ID) != nil {
		t.Fatal("别人的机器 id 不该被写进概况")
	}
}

// 连接偏好变没变：只看 connection 那一段，键顺序无关。
func TestConnectionPrefsBlob(t *testing.T) {
	a := connectionPrefsBlob(`{"theme":"dark","connection":{"relay":false,"direct":true}}`)
	b := connectionPrefsBlob(`{"connection":{"direct":true,"relay":false},"theme":"light"}`)
	if a == "" || a != b {
		t.Fatalf("同样的连接偏好应判为相同：%q vs %q", a, b)
	}
	if a == connectionPrefsBlob(`{"connection":{"direct":true,"relay":true}}`) {
		t.Fatal("开关变了应判为不同")
	}
	if connectionPrefsBlob("") != "" || connectionPrefsBlob(`{"theme":"x"}`) != "" {
		t.Fatal("没有 connection 段时为空")
	}
}
