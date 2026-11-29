package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/vantaloom/hub/internal/auth"
	"github.com/vantaloom/hub/internal/models"
	"github.com/vantaloom/hub/internal/store"
)

func storeOverlay(fp string) store.MachineHeartbeatUpdate {
	return store.MachineHeartbeatUpdate{OverlayFingerprint: fp, OverlayEndpointsJSON: `{"lan":["10.0.0.2"],"udpPort":7000}`, UpdateOverlay: true}
}

// apiCall runs one request against the server and returns status + body.
func apiCall(t *testing.T, s *Server, method, path, authz, body string) (int, string) {
	t.Helper()
	var rd *strings.Reader
	if body != "" {
		rd = strings.NewReader(body)
	} else {
		rd = strings.NewReader("")
	}
	req := httptest.NewRequest(method, path, rd)
	if authz != "" {
		req.Header.Set("Authorization", authz)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rr := httptest.NewRecorder()
	s.ServeHTTP(rr, req)
	return rr.Code, rr.Body.String()
}

// enrollTestMachine 走完整的接入码流程：普通机器签码 → 新机器凭码接入。
// 返回新机器的 id 与它拿到的令牌。
func enrollTestMachine(t *testing.T, s *Server, ownerAuth, hardwareID string) (string, string) {
	t.Helper()
	code, body := apiCall(t, s, "POST", "/api/machines/enrollment-code", ownerAuth, `{"ttlMinutes":5}`)
	if code != http.StatusCreated {
		t.Fatalf("enrollment code: %d %s", code, body)
	}
	var issued struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal([]byte(body), &issued)
	if !strings.HasPrefix(issued.Code, "vtl_enr_") {
		t.Fatalf("unexpected code shape: %s", body)
	}
	code, body = apiCall(t, s, "POST", "/api/connect", "",
		`{"deviceToken":"`+issued.Code+`","hardwareId":"`+hardwareID+`","name":"customer","platform":"linux","arch":"amd64"}`)
	if code != http.StatusCreated {
		t.Fatalf("connect with code: %d %s", code, body)
	}
	var connected struct {
		Token   string         `json:"token"`
		Machine models.Machine `json:"machine"`
	}
	_ = json.Unmarshal([]byte(body), &connected)
	if !connected.Machine.Isolated {
		t.Fatalf("a machine enrolled by code must start isolated: %s", body)
	}
	claims, err := auth.ValidateToken(connected.Token)
	if err != nil || claims.MachineID != connected.Machine.ID || !claims.Enrolled {
		t.Fatalf("enrolled machine must get a machine-bound token, got %+v (%v)", claims, err)
	}
	return connected.Machine.ID, connected.Token
}

func TestEnrollmentCodeIsOneTime(t *testing.T) {
	s, st := newAPITestServer(t)
	u, _ := st.CreateUser("Owner", "owner@example.com", "hash")
	owner := bearer(t, u.ID)

	_, body := apiCall(t, s, "POST", "/api/machines/enrollment-code", owner, "")
	var issued struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal([]byte(body), &issued)

	// 并发兑换同一张码：只能有一个成功。
	var wg sync.WaitGroup
	results := make([]int, 8)
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results[i], _ = apiCall(t, s, "POST", "/api/connect", "",
				`{"deviceToken":"`+issued.Code+`","hardwareId":"hw-race","name":"x","platform":"linux","arch":"amd64"}`)
		}(i)
	}
	wg.Wait()
	ok := 0
	for _, c := range results {
		if c == http.StatusCreated {
			ok++
		}
	}
	if ok != 1 {
		t.Fatalf("a one-time code must be redeemed exactly once, got %d successes (%v)", ok, results)
	}
}

// 接入码只接入新设备：撞上账号里一台不隔离的机器（同一硬件 id）要拒绝，且那台机器
// 不能被顺手改成隔离；本来就隔离的机器凭新码重新接入照常。
func TestEnrollmentRefusesTrustedMachineHardware(t *testing.T) {
	s, st := newAPITestServer(t)
	u, _ := st.CreateUser("Owner", "owner@example.com", "hash")
	owner := bearer(t, u.ID)
	trusted, _ := st.UpsertMachine(u.ID, "hw-trusted", "office-pc", "windows", "amd64", "10.0.0.2", "")

	_, body := apiCall(t, s, "POST", "/api/machines/enrollment-code", owner, "")
	var issued struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal([]byte(body), &issued)
	code, resp := apiCall(t, s, "POST", "/api/connect", "",
		`{"deviceToken":"`+issued.Code+`","hardwareId":"hw-trusted","name":"x","platform":"linux","arch":"amd64"}`)
	if code != http.StatusConflict {
		t.Fatalf("enrolling over a trusted machine's hardware id: want 409, got %d %s", code, resp)
	}
	if strings.Contains(resp, `"token"`) {
		t.Fatalf("a refused enrollment must not hand out a token: %s", resp)
	}
	if _, isolated, _ := st.MachineIsolation(u.ID, trusted.ID); isolated {
		t.Fatal("a refused enrollment must not isolate the existing trusted machine")
	}

	// 本来就隔离的机器：凭新码重新接入照常（重装后找回身份）。
	isoID, _ := enrollTestMachine(t, s, owner, "hw-customer")
	_, body = apiCall(t, s, "POST", "/api/machines/enrollment-code", owner, "")
	_ = json.Unmarshal([]byte(body), &issued)
	code, resp = apiCall(t, s, "POST", "/api/connect", "",
		`{"deviceToken":"`+issued.Code+`","hardwareId":"hw-customer","name":"customer","platform":"linux","arch":"amd64"}`)
	if code != http.StatusCreated || !strings.Contains(resp, isoID) {
		t.Fatalf("re-enrolling an isolated machine: want 201 for %s, got %d %s", isoID, code, resp)
	}
}

func TestIsolatedMachineSeesOnlyItself(t *testing.T) {
	s, st := newAPITestServer(t)
	u, _ := st.CreateUser("Owner", "owner@example.com", "hash")
	owner := bearer(t, u.ID)
	normal, _ := st.UpsertMachine(u.ID, "hw-normal", "office-pc", "windows", "amd64", "10.0.0.2", "")
	if _, err := st.UpdateMachineHeartbeat(u.ID, normal.ID, storeOverlay("fp-normal")); err != nil {
		t.Fatal(err)
	}
	isoID, isoToken := enrollTestMachine(t, s, owner, "hw-customer")
	iso := "Bearer " + isoToken

	// 机器列表：只有它自己。
	code, body := apiCall(t, s, "GET", "/api/machines", iso, "")
	var machines []models.Machine
	_ = json.Unmarshal([]byte(body), &machines)
	if code != 200 || len(machines) != 1 || machines[0].ID != isoID {
		t.Fatalf("isolated machine list must contain only itself: %d %s", code, body)
	}

	// 同伴列表：只剩入站专用骨架（id + 指纹），没有名字与地址。
	code, body = apiCall(t, s, "GET", "/api/machines/peers?machineId="+isoID+"&includeControllers=1", iso, "")
	var peers []models.PeerMachineInfo
	_ = json.Unmarshal([]byte(body), &peers)
	if code != 200 || len(peers) != 1 {
		t.Fatalf("peers: %d %s", code, body)
	}
	if p := peers[0]; p.Role != models.RoleInboundOnly || p.Name != "" || p.LocalIP != "" ||
		p.OverlayFingerprint != "fp-normal" || string(p.OverlayEndpoints) != "{}" {
		t.Fatalf("isolated caller must get an inbound-only skeleton, got %+v", p)
	}
	if strings.Contains(body, "office-pc") || strings.Contains(body, "10.0.0.2") {
		t.Fatalf("peer names / addresses leaked to the isolated machine: %s", body)
	}

	// 普通机器看得见它，并且知道它是隔离的。
	code, body = apiCall(t, s, "GET", "/api/machines/peers?machineId="+normal.ID+"&includeControllers=1", owner, "")
	peers = nil
	_ = json.Unmarshal([]byte(body), &peers)
	if code != 200 || len(peers) != 1 || peers[0].ID != isoID || !peers[0].Isolated || peers[0].Name != "customer" {
		t.Fatalf("normal machine must see the isolated peer flagged: %d %s", code, body)
	}

	// 连接授权：连别人一律 false，连自己 true。
	_, body = apiCall(t, s, "GET", "/api/machines/authorize?target="+normal.ID, iso, "")
	if !strings.Contains(body, `"authorized":false`) {
		t.Fatalf("isolated machine must not be authorized to reach others: %s", body)
	}
	_, body = apiCall(t, s, "GET", "/api/machines/authorize?target="+isoID, owner, "")
	if !strings.Contains(body, `"authorized":true`) {
		t.Fatalf("others must still be authorized to reach the isolated machine: %s", body)
	}

	// 心跳只能报自己的。
	if code, _ := apiCall(t, s, "POST", "/api/machines/heartbeat", iso, `{"machineId":"`+normal.ID+`"}`); code != http.StatusNotFound {
		t.Fatalf("isolated machine heartbeating another machine: %d", code)
	}
	if code, body := apiCall(t, s, "POST", "/api/machines/heartbeat", iso, `{"machineId":"`+isoID+`","overlayFingerprint":"fp-iso"}`); code != 200 {
		t.Fatalf("own heartbeat: %d %s", code, body)
	}
}

func TestIsolatedMachineDeniedAccountData(t *testing.T) {
	s, st := newAPITestServer(t)
	u, _ := st.CreateUser("Owner", "owner@example.com", "hash")
	owner := bearer(t, u.ID)
	normal, _ := st.UpsertMachine(u.ID, "hw-normal", "office-pc", "windows", "amd64", "10.0.0.2", "")
	isoID, isoToken := enrollTestMachine(t, s, owner, "hw-customer")
	iso := "Bearer " + isoToken

	denied := []struct{ method, path, body string }{
		{"GET", "/api/user/preferences", ""},
		{"PUT", "/api/user/preferences", `{"prefs":{},"updatedAt":1}`},
		{"POST", "/api/model-routes/sync", `{"entries":[]}`},
		{"DELETE", "/api/model-routes/sync", ""},
		{"GET", "/api/model-routes/sync/stats", ""},
		{"POST", "/api/machines/token", ""},
		{"POST", "/api/machines/enrollment-code", ""},
		{"PUT", "/api/machines/" + isoID + "/isolation", `{"isolated":false}`},
		{"PUT", "/api/machines/" + normal.ID, `{"name":"pwned"}`},
		{"PUT", "/api/machines/" + normal.ID + "/cloud-space", `{"optIn":true}`},
		{"DELETE", "/api/machines/" + normal.ID, ""},
		{"GET", "/api/keys", ""},
		{"GET", "/api/share", ""},
		{"GET", "/api/billing/balance", ""},
		{"POST", "/api/auth/password", `{}`},
	}
	for _, d := range denied {
		code, body := apiCall(t, s, d.method, d.path, iso, d.body)
		if code != http.StatusForbidden || !strings.Contains(body, `"isolated":true`) {
			t.Errorf("%s %s from an isolated machine: want 403 isolated, got %d %s", d.method, d.path, code, body)
		}
	}
	if code, _ := apiCall(t, s, "GET", "/api/admin/stats", iso, ""); code != http.StatusForbidden {
		t.Errorf("machine tokens must never reach admin routes, got %d", code)
	}

	// 改自己的名字可以。
	if code, body := apiCall(t, s, "PUT", "/api/machines/"+isoID, iso, `{"name":"客户机"}`); code != 200 {
		t.Errorf("isolated machine renaming itself: %d %s", code, body)
	}
	// 开放 / 关掉它自己进云空间也可以（云空间是属主连入这一台）。
	for _, body := range []string{`{"optIn":true}`, `{"optIn":false}`} {
		if code, resp := apiCall(t, s, "PUT", "/api/machines/"+isoID+"/cloud-space", iso, body); code != 200 {
			t.Errorf("isolated machine toggling its own cloud space %s: %d %s", body, code, resp)
		}
	}
}

func TestRenewKeepsMachineBinding(t *testing.T) {
	s, st := newAPITestServer(t)
	u, _ := st.CreateUser("Owner", "owner@example.com", "hash")
	isoID, isoToken := enrollTestMachine(t, s, bearer(t, u.ID), "hw-customer")

	code, body := apiCall(t, s, "POST", "/api/auth/renew", "Bearer "+isoToken, "")
	if code != 200 {
		t.Fatalf("renew: %d %s", code, body)
	}
	var out struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal([]byte(body), &out)
	claims, err := auth.ValidateToken(out.Token)
	if err != nil || claims.MachineID != isoID || !claims.Enrolled {
		t.Fatalf("renewal must keep the machine binding, got %+v (%v)", claims, err)
	}
}

func TestToggleIsolationTakesEffectAndRevokesOnDelete(t *testing.T) {
	s, st := newAPITestServer(t)
	u, _ := st.CreateUser("Owner", "owner@example.com", "hash")
	owner := bearer(t, u.ID)
	isoID, isoToken := enrollTestMachine(t, s, owner, "hw-customer")
	iso := "Bearer " + isoToken

	// 普通机器取消隔离 → 同一张机器令牌立刻能读账号数据。
	if code, body := apiCall(t, s, "PUT", "/api/machines/"+isoID+"/isolation", owner, `{"isolated":false}`); code != 200 {
		t.Fatalf("un-isolate: %d %s", code, body)
	}
	if code, body := apiCall(t, s, "GET", "/api/user/preferences", iso, ""); code != 200 {
		t.Fatalf("an un-isolated machine must regain account access: %d %s", code, body)
	}
	// 再隔离回去 → 立刻又被拦。
	apiCall(t, s, "PUT", "/api/machines/"+isoID+"/isolation", owner, `{"isolated":true}`)
	if code, _ := apiCall(t, s, "GET", "/api/user/preferences", iso, ""); code != http.StatusForbidden {
		t.Fatalf("re-isolated machine must be blocked again, got %d", code)
	}
	// 普通配对令牌再注册同一台硬件，也拿不到账号级令牌。
	_, body := apiCall(t, s, "POST", "/api/machines/token", owner, "")
	var dev struct {
		DeviceToken string `json:"deviceToken"`
	}
	_ = json.Unmarshal([]byte(body), &dev)
	_, body = apiCall(t, s, "POST", "/api/connect", "",
		`{"deviceToken":"`+dev.DeviceToken+`","hardwareId":"hw-customer","name":"customer","platform":"linux","arch":"amd64"}`)
	var re struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal([]byte(body), &re)
	if claims, err := auth.ValidateToken(re.Token); err != nil || claims.MachineID != isoID {
		t.Fatalf("re-registering an isolated machine must still yield a machine-bound token: %+v %v", claims, err)
	}
	// 从账号里删掉它 = 撤销这次接入。
	if code, _ := apiCall(t, s, "DELETE", "/api/machines/"+isoID, owner, ""); code != 200 {
		t.Fatalf("delete machine: %d", code)
	}
	if code, _ := apiCall(t, s, "GET", "/api/machines", iso, ""); code != http.StatusUnauthorized {
		t.Fatalf("a removed enrolled machine's token must stop working, got %d", code)
	}
}

func TestIsolatedIssuesAreScopedAndAttachmentsWork(t *testing.T) {
	s, st := newAPITestServer(t)
	u, _ := st.CreateUser("Owner", "owner@example.com", "hash")
	owner := bearer(t, u.ID)
	if _, err := st.CreateIssue(u.ID, "账号里别的问题", "bug", "secret content"); err != nil {
		t.Fatal(err)
	}
	isoID, isoToken := enrollTestMachine(t, s, owner, "hw-customer")
	iso := "Bearer " + isoToken

	code, body := apiCall(t, s, "POST", "/api/issues", iso, `{"title":"客户机报错","type":"bug","content":"打不开对话"}`)
	if code != http.StatusCreated {
		t.Fatalf("create issue: %d %s", code, body)
	}
	var created struct {
		Issue models.Issue `json:"issue"`
	}
	_ = json.Unmarshal([]byte(body), &created)
	if created.Issue.MachineID != isoID {
		t.Fatalf("issue must record the submitting machine: %s", body)
	}

	_, body = apiCall(t, s, "GET", "/api/issues", iso, "")
	if strings.Contains(body, "secret content") || !strings.Contains(body, "客户机报错") {
		t.Fatalf("isolated machine must only list its own issues: %s", body)
	}

	// 文本附件：上传、限额、下载、管理员可见。
	attach := func(authz, name, content string) (int, string) {
		raw, _ := json.Marshal(map[string]string{"filename": name, "content": content})
		return apiCall(t, s, "POST", "/api/issues/"+created.Issue.ID+"/attachments", authz, string(raw))
	}
	code, body = attach(iso, "../../conversation.md", "# 近期对话\n用户：打不开")
	if code != http.StatusCreated {
		t.Fatalf("upload attachment: %d %s", code, body)
	}
	var up struct {
		Attachment models.IssueAttachmentMeta `json:"attachment"`
	}
	_ = json.Unmarshal([]byte(body), &up)
	if up.Attachment.Filename != "conversation.md" || up.Attachment.Mime != "text/markdown" {
		t.Fatalf("attachment name/mime not sanitized: %+v", up.Attachment)
	}
	if code, _ := attach(iso, "page.html", "<script>alert(1)</script>"); code != http.StatusCreated {
		// .html 回落成 text/plain 存（下载时也按 text/plain 回），不会被渲染
		t.Fatalf("html-named text should be stored as plain text, got %d", code)
	}
	if code, _ := attach(iso, "big.txt", strings.Repeat("x", maxIssueAttachmentBytes+1)); code != http.StatusBadRequest {
		t.Fatalf("oversized attachment must be rejected, got %d", code)
	}
	raw, _ := json.Marshal(map[string]string{"filename": "x.bin", "mime": "text/html", "content": "<b>"})
	if code, _ := apiCall(t, s, "POST", "/api/issues/"+created.Issue.ID+"/attachments", iso, string(raw)); code != http.StatusBadRequest {
		t.Fatalf("text/html must be refused, got %d", code)
	}

	req := httptest.NewRequest("GET", "/api/issues/"+created.Issue.ID+"/attachments/"+up.Attachment.ID, nil)
	req.Header.Set("Authorization", iso)
	rr := httptest.NewRecorder()
	s.ServeHTTP(rr, req)
	if rr.Code != 200 || !strings.Contains(rr.Body.String(), "近期对话") ||
		rr.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("download attachment: %d %v %s", rr.Code, rr.Header(), rr.Body.String())
	}

	// 管理员看板能看到附件与来源机器。
	if err := st.SetUserAdmin(u.ID, true); err != nil {
		t.Fatal(err)
	}
	_, body = apiCall(t, s, "GET", "/api/admin/issues", owner, "")
	if !strings.Contains(body, up.Attachment.ID) || !strings.Contains(body, `"machineName":"customer"`) {
		t.Fatalf("admin board must show attachments and the submitting machine: %s", body)
	}

	// 隔离机器碰不到账号里别的问题的附件。
	others, _ := st.ListIssuesByUser(u.ID)
	for _, iss := range others {
		if iss.ID == created.Issue.ID {
			continue
		}
		if code, _ := attach(iso, "x.txt", "y"); code != http.StatusCreated {
			t.Fatalf("own issue attach failed: %d", code)
		}
		raw, _ := json.Marshal(map[string]string{"filename": "x.txt", "content": "y"})
		if code, _ := apiCall(t, s, "POST", "/api/issues/"+iss.ID+"/attachments", iso, string(raw)); code != http.StatusNotFound {
			t.Fatalf("isolated machine must not reach other issues, got %d", code)
		}
	}
}
