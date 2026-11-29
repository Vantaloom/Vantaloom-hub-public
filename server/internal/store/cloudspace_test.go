package store

import (
	"testing"
	"time"
)

func newCloudTestStore(t *testing.T) *Store {
	t.Helper()
	st, err := New(t.TempDir() + "/test.db")
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

// TestCloudSpaceGrantLifecycle 钉住开通记录的 upsert / enabled / 过期语义。
func TestCloudSpaceGrantLifecycle(t *testing.T) {
	st := newCloudTestStore(t)
	u, _ := st.CreateUser("Al", "al@example.com", "hash")

	// 未开通：GetCloudSpaceGrant 返回 (nil, nil)，CloudSpaceEnabled 为 false。
	g, err := st.GetCloudSpaceGrant(u.ID)
	if err != nil || g != nil {
		t.Fatalf("未开通应当是 (nil,nil)，得到 (%v,%v)", g, err)
	}
	if enabled, _, _ := st.CloudSpaceEnabled(u.ID); enabled {
		t.Fatal("未开通的用户 CloudSpaceEnabled 应为 false")
	}

	// 开通，maxSessions=2，不过期。
	if err := st.SetCloudSpaceGrant(u.ID, true, 2, nil, "admin-1"); err != nil {
		t.Fatalf("SetCloudSpaceGrant: %v", err)
	}
	enabled, g, _ := st.CloudSpaceEnabled(u.ID)
	if !enabled || g == nil || g.MaxSessions != 2 || g.GrantedBy != "admin-1" {
		t.Fatalf("开通后状态不对: enabled=%v grant=%+v", enabled, g)
	}

	// 停用（enabled=false），行保留。
	if err := st.SetCloudSpaceGrant(u.ID, false, 2, nil, "admin-1"); err != nil {
		t.Fatalf("disable grant: %v", err)
	}
	if enabled, _, _ := st.CloudSpaceEnabled(u.ID); enabled {
		t.Fatal("停用后 CloudSpaceEnabled 应为 false")
	}

	// 已过期的开通：enabled=1 但 expiresAt 在过去 → 不可用。
	past := time.Now().UTC().Add(-time.Hour)
	if err := st.SetCloudSpaceGrant(u.ID, true, 1, &past, "admin-1"); err != nil {
		t.Fatalf("re-grant expired: %v", err)
	}
	if enabled, _, _ := st.CloudSpaceEnabled(u.ID); enabled {
		t.Fatal("过期的开通 CloudSpaceEnabled 应为 false")
	}
}

// TestCloudSpaceOptIn 钉住机器级开放标志 OWNER 作用域 + 列表透出。
func TestCloudSpaceOptIn(t *testing.T) {
	st := newCloudTestStore(t)
	u, _ := st.CreateUser("Al", "al@example.com", "hash")
	other, _ := st.CreateUser("Bo", "bo@example.com", "hash")
	m, _ := st.UpsertMachine(u.ID, "hw-1", "box", "linux", "amd64", "10.0.0.1", "")

	// 默认未开放。
	optIn, owner, found, err := st.GetMachineCloudSpaceOptIn(m.ID)
	if err != nil || !found || owner != u.ID || optIn {
		t.Fatalf("默认应 found=true owner=%s optIn=false，得到 found=%v owner=%s optIn=%v err=%v", u.ID, found, owner, optIn, err)
	}

	// 别人改不动（OWNER 作用域）。
	ok, _ := st.SetMachineCloudSpaceOptIn(other.ID, m.ID, true)
	if ok {
		t.Fatal("非属主不该能改 opt-in")
	}

	// 属主开放。
	ok, _ = st.SetMachineCloudSpaceOptIn(u.ID, m.ID, true)
	if !ok {
		t.Fatal("属主开放应成功")
	}
	optIn, _, _, _ = st.GetMachineCloudSpaceOptIn(m.ID)
	if !optIn {
		t.Fatal("开放后 optIn 应为 true")
	}

	// ListMachinesByUser 透出 opt-in。
	machines, _ := st.ListMachinesByUser(u.ID)
	if len(machines) != 1 || !machines[0].CloudSpaceOptIn {
		t.Fatalf("ListMachinesByUser 应透出 CloudSpaceOptIn=true，得到 %+v", machines)
	}

	// 不存在的机器。
	_, _, found, _ = st.GetMachineCloudSpaceOptIn("nope")
	if found {
		t.Fatal("不存在的机器 found 应为 false")
	}
}

// TestCloudSpaceSessions 钉住会话创建 / 按哈希查有效会话 / 吊销 / 过期 / 配额计数 / GC。
func TestCloudSpaceSessions(t *testing.T) {
	st := newCloudTestStore(t)
	u, _ := st.CreateUser("Al", "al@example.com", "hash")
	m, _ := st.UpsertMachine(u.ID, "hw-1", "box", "linux", "amd64", "10.0.0.1", "")

	sess, err := st.CreateCloudSpaceSession(u.ID, m.ID, "hash-abc", time.Hour, "1.2.3.4", "ua")
	if err != nil {
		t.Fatalf("CreateCloudSpaceSession: %v", err)
	}
	if sess.ID == "" {
		t.Fatal("会话应有高熵 id")
	}

	// 按令牌哈希查到有效会话。
	got, _ := st.GetValidCloudSpaceSessionByTokenHash("hash-abc")
	if got == nil || got.ID != sess.ID || got.MachineID != m.ID {
		t.Fatalf("按哈希应查到会话，得到 %+v", got)
	}
	// 错误哈希查不到。
	if got, _ := st.GetValidCloudSpaceSessionByTokenHash("wrong"); got != nil {
		t.Fatal("错误哈希不该查到会话")
	}

	// 活跃会话计数。
	if n, _ := st.CountActiveCloudSpaceSessions(u.ID); n != 1 {
		t.Fatalf("活跃会话应为 1，得到 %d", n)
	}

	// 吊销后查不到、计数归零。
	if err := st.RevokeCloudSpaceSession(sess.ID); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	if got, _ := st.GetValidCloudSpaceSessionByTokenHash("hash-abc"); got != nil {
		t.Fatal("已吊销的会话不该再被查到")
	}
	if n, _ := st.CountActiveCloudSpaceSessions(u.ID); n != 0 {
		t.Fatalf("吊销后活跃会话应为 0，得到 %d", n)
	}

	// 按机器吊销。
	s2, _ := st.CreateCloudSpaceSession(u.ID, m.ID, "hash-def", time.Hour, "", "")
	ids, _ := st.RevokeCloudSpaceSessionsForMachine(m.ID)
	if len(ids) != 1 || ids[0] != s2.ID {
		t.Fatalf("按机器吊销应返回 [%s]，得到 %v", s2.ID, ids)
	}
	if got, _ := st.GetValidCloudSpaceSessionByTokenHash("hash-def"); got != nil {
		t.Fatal("按机器吊销后不该再查到")
	}

	// 过期会话查不到，且被 GC 删除。
	exp, _ := st.CreateCloudSpaceSession(u.ID, m.ID, "hash-exp", -time.Minute, "", "")
	_ = exp
	if got, _ := st.GetValidCloudSpaceSessionByTokenHash("hash-exp"); got != nil {
		t.Fatal("过期会话不该被当作有效会话")
	}
	n, err := st.DeleteExpiredCloudSessions()
	if err != nil || n < 1 {
		t.Fatalf("DeleteExpiredCloudSessions 应至少删 1 条，得到 n=%d err=%v", n, err)
	}
}

// TestCloudSpaceAudit 钉住审计追加 + 列出。
func TestCloudSpaceAudit(t *testing.T) {
	st := newCloudTestStore(t)
	if err := st.AppendCloudSpaceAudit("admin-1", "grant", "user-1", "", "{}"); err != nil {
		t.Fatalf("append audit: %v", err)
	}
	if err := st.AppendCloudSpaceAudit("user-1", "opt-in", "user-1", "machine-1", ""); err != nil {
		t.Fatalf("append audit 2: %v", err)
	}
	entries, err := st.ListCloudSpaceAudit(10)
	if err != nil || len(entries) != 2 {
		t.Fatalf("应有 2 条审计，得到 %d (err=%v)", len(entries), err)
	}
}

// TestAdminDeleteUserPurgesCloudSpace 钉住删用户连带清掉 grant + sessions。
func TestAdminDeleteUserPurgesCloudSpace(t *testing.T) {
	st := newCloudTestStore(t)
	u, _ := st.CreateUser("Al", "al@example.com", "hash")
	m, _ := st.UpsertMachine(u.ID, "hw-1", "box", "linux", "amd64", "10.0.0.1", "")
	_ = st.SetCloudSpaceGrant(u.ID, true, 1, nil, "admin")
	_, _ = st.CreateCloudSpaceSession(u.ID, m.ID, "h", time.Hour, "", "")

	if err := st.AdminDeleteUser(u.ID); err != nil {
		t.Fatalf("AdminDeleteUser: %v", err)
	}
	if g, _ := st.GetCloudSpaceGrant(u.ID); g != nil {
		t.Fatal("删用户后 grant 应被清掉")
	}
	if n, _ := st.CountActiveCloudSpaceSessions(u.ID); n != 0 {
		t.Fatalf("删用户后不该还有活跃会话，得到 %d", n)
	}
}
