package store

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/vantaloom/hub/internal/models"
)

func mustPlan(t *testing.T, s *Store, name string, q5, q7 int64, days int) models.SubscriptionPlan {
	t.Helper()
	p, err := s.SavePlan("admin", models.SubscriptionPlan{Name: name, Quota5hMicro: q5, Quota7dMicro: q7, CycleDays: days, Listed: true})
	if err != nil {
		t.Fatalf("save plan: %v", err)
	}
	return p
}

func mustPlanCode(t *testing.T, s *Store, planID string) string {
	t.Helper()
	codes, err := s.CreateRedemptionCodes(models.RedemptionKindPlan, planID, "b", 1, 0, "admin")
	if err != nil || len(codes) != 1 {
		t.Fatalf("create code: %v", err)
	}
	return codes[0]
}

func TestRollQuotaWindows(t *testing.T) {
	start := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	u := models.UserSubscription{Win7Start: start, Win7UsedMicro: 500}

	// 7 天窗口内不动；5 小时窗口没开始时，start5h 才开。
	got := RollQuotaWindows(u, start.Add(3*24*time.Hour), false)
	if got.Win7UsedMicro != 500 || !got.Win5Start.IsZero() {
		t.Fatalf("窗口内不该动: %+v", got)
	}
	at := start.Add(3 * 24 * time.Hour)
	got = RollQuotaWindows(u, at, true)
	if !got.Win5Start.Equal(at) {
		t.Fatalf("窗口外的使用应开一个 5 小时窗口: %+v", got)
	}

	// 跨过两个 7 天：清零，锚点按整 7 天往前推（不漂移到「现在」）。
	got = RollQuotaWindows(u, start.Add(15*24*time.Hour), false)
	if got.Win7UsedMicro != 0 || !got.Win7Start.Equal(start.Add(14*24*time.Hour)) {
		t.Fatalf("7 天滚动: %+v", got)
	}

	// 5 小时窗口过期就关掉。
	u.Win5Start, u.Win5UsedMicro = start, 300
	got = RollQuotaWindows(u, start.Add(5*time.Hour), false)
	if !got.Win5Start.IsZero() || got.Win5UsedMicro != 0 {
		t.Fatalf("5 小时窗口过期: %+v", got)
	}
}

func TestSubscriptionLifecycle(t *testing.T) {
	s := newTestStore(t)
	u, _ := s.CreateUser("u", "u@example.com", "h")
	now := time.Now().UTC().Truncate(time.Second)

	if _, err := s.BeginOfficialUsage(u.ID, now); !errors.Is(err, ErrNoSubscription) {
		t.Fatalf("没有订阅: %v", err)
	}

	plan := mustPlan(t, s, "Pro", 1_000_000, 5_000_000, 30)
	res, err := s.RedeemAnyCode(mustPlanCode(t, s, plan.ID), u.ID, now)
	if err != nil || res.Kind != models.RedemptionKindPlan || res.Subscription == nil || !res.Subscription.Active {
		t.Fatalf("兑换套餐码: %+v %v", res, err)
	}
	if want := now.Add(30 * 24 * time.Hour); !res.Subscription.ExpiresAt.Equal(want) {
		t.Fatalf("到期时间 %v，want %v", res.Subscription.ExpiresAt, want)
	}

	// 第一次使用开 5 小时窗口。
	st, err := s.BeginOfficialUsage(u.ID, now)
	if err != nil || st.Window5h.ResetsAt == nil || !st.Window5h.ResetsAt.Equal(now.Add(5*time.Hour)) {
		t.Fatalf("开窗: %+v %v", st.Window5h, err)
	}
	// 花掉 0.8 USD：两个窗口都记上。
	if err := s.ChargeOfficialUsage(u.ID, 800_000, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	st, _ = s.SubscriptionStatus(u.ID, now.Add(2*time.Minute))
	if st.Window5h.UsedMicro != 800_000 || st.Window7d.UsedMicro != 800_000 || st.Window5h.RemainingMicro != 200_000 {
		t.Fatalf("记账: 5h=%+v 7d=%+v", st.Window5h, st.Window7d)
	}
	// 还有余量就放行；超了（单次可略超）之后拒绝，并给出恢复时间。
	if _, err := s.BeginOfficialUsage(u.ID, now.Add(3*time.Minute)); err != nil {
		t.Fatalf("还有余量: %v", err)
	}
	_ = s.ChargeOfficialUsage(u.ID, 300_000, now.Add(4*time.Minute))
	_, err = s.BeginOfficialUsage(u.ID, now.Add(5*time.Minute))
	var q *QuotaExceededError
	if !errors.As(err, &q) || q.Window != "5h" || !q.ResetsAt.Equal(now.Add(5*time.Hour)) {
		t.Fatalf("5 小时额度用完: %v", err)
	}
	// 5 小时后恢复（7 天还剩 3.9 USD）。
	if _, err := s.BeginOfficialUsage(u.ID, now.Add(5*time.Hour+time.Minute)); err != nil {
		t.Fatalf("5 小时后应恢复: %v", err)
	}

	// 同一套餐续期：顺延一个周期，窗口不动。
	res, err = s.RedeemAnyCode(mustPlanCode(t, s, plan.ID), u.ID, now.Add(6*time.Hour))
	if err != nil || !res.Subscription.ExpiresAt.Equal(now.Add(60*24*time.Hour)) {
		t.Fatalf("续期: %+v %v", res.Subscription, err)
	}
	if res.Subscription.Window7d.UsedMicro != 1_100_000 {
		t.Fatalf("续期不该清 7 天窗口: %+v", res.Subscription.Window7d)
	}

	// 换套餐：立即生效，窗口清零，周期从现在起算。
	lite := mustPlan(t, s, "Lite", 100_000, 500_000, 7)
	later := now.Add(7 * time.Hour)
	res, err = s.RedeemAnyCode(mustPlanCode(t, s, lite.ID), u.ID, later)
	if err != nil || res.Subscription.Plan.ID != lite.ID || res.Subscription.Window7d.UsedMicro != 0 ||
		!res.Subscription.ExpiresAt.Equal(later.Add(7*24*time.Hour)) {
		t.Fatalf("换套餐: %+v %v", res.Subscription, err)
	}

	// 过期。
	if _, err := s.BeginOfficialUsage(u.ID, later.Add(8*24*time.Hour)); !errors.Is(err, ErrSubscriptionExpired) {
		t.Fatalf("过期: %v", err)
	}
}

func TestWeeklyQuotaExhaustedDoesNotOpenFiveHourWindow(t *testing.T) {
	s := newTestStore(t)
	u, _ := s.CreateUser("u", "u@example.com", "h")
	now := time.Now().UTC().Truncate(time.Second)
	plan := mustPlan(t, s, "P", 1_000_000, 1_000_000, 30)
	if _, err := s.RedeemAnyCode(mustPlanCode(t, s, plan.ID), u.ID, now); err != nil {
		t.Fatal(err)
	}
	_ = s.ChargeOfficialUsage(u.ID, 1_000_000, now)
	// 5 小时窗口过期后，7 天还是满的：应报 7 天，而不是白开一个 5 小时窗口。
	_, err := s.BeginOfficialUsage(u.ID, now.Add(6*time.Hour))
	var q *QuotaExceededError
	if !errors.As(err, &q) || q.Window != "7d" {
		t.Fatalf("应报 7 天额度用完: %v", err)
	}
	st, _ := s.SubscriptionStatus(u.ID, now.Add(6*time.Hour))
	if st.Window5h.ResetsAt != nil {
		t.Fatalf("被拒的请求不该开 5 小时窗口: %+v", st.Window5h)
	}
}

func TestResetPlanWeeklyQuota(t *testing.T) {
	s := newTestStore(t)
	now := time.Now().UTC().Truncate(time.Second)
	pro := mustPlan(t, s, "Pro", 10_000_000, 10_000_000, 30)
	lite := mustPlan(t, s, "Lite", 10_000_000, 10_000_000, 30)
	a, _ := s.CreateUser("a", "a@example.com", "h")
	b, _ := s.CreateUser("b", "b@example.com", "h")
	s.RedeemAnyCode(mustPlanCode(t, s, pro.ID), a.ID, now.Add(-3*24*time.Hour))
	s.RedeemAnyCode(mustPlanCode(t, s, lite.ID), b.ID, now.Add(-3*24*time.Hour))
	_ = s.ChargeOfficialUsage(a.ID, 4_000_000, now)
	_ = s.ChargeOfficialUsage(b.ID, 4_000_000, now)

	n, err := s.ResetPlanWeeklyQuota("admin", pro.ID, now)
	if err != nil || n != 1 {
		t.Fatalf("reset: n=%d err=%v", n, err)
	}
	st, _ := s.SubscriptionStatus(a.ID, now)
	if st.Window7d.UsedMicro != 0 || !st.Window7d.ResetsAt.Equal(now.Add(7*24*time.Hour)) {
		t.Fatalf("Pro 用户应清零并重新计满 7 天: %+v", st.Window7d)
	}
	if st.Window5h.UsedMicro != 4_000_000 {
		t.Fatalf("只重置 7 天，5 小时不动: %+v", st.Window5h)
	}
	st, _ = s.SubscriptionStatus(b.ID, now)
	if st.Window7d.UsedMicro != 4_000_000 {
		t.Fatalf("别的套餐不该被重置: %+v", st.Window7d)
	}
	entries, _ := s.ListBillingAudit(50)
	found := false
	for _, e := range entries {
		if e.Action == "plan-reset-7d" {
			found = true
		}
	}
	if !found {
		t.Fatal("重置要记审计")
	}
}

func TestRedeemCodeKindsAndReuse(t *testing.T) {
	s := newTestStore(t)
	u, _ := s.CreateUser("u", "u@example.com", "h")
	codes, err := s.CreateRedemptionCodes("", "", "b", 1, 2_500_000, "admin")
	if err != nil {
		t.Fatal(err)
	}
	res, err := s.RedeemAnyCode(codes[0], u.ID, time.Now().UTC())
	if err != nil || res.Kind != models.RedemptionKindBalance || res.BalanceMicro != 2_500_000 {
		t.Fatalf("余额码: %+v %v", res, err)
	}
	if _, err := s.RedeemAnyCode(codes[0], u.ID, time.Now().UTC()); !errors.Is(err, ErrCodeAlreadyUsed) {
		t.Fatalf("用过的码: %v", err)
	}
	if _, err := s.RedeemAnyCode("vtl_rc_nope", u.ID, time.Now().UTC()); !errors.Is(err, ErrCodeNotFound) {
		t.Fatalf("不存在的码: %v", err)
	}
	listed, _ := s.ListRedemptionCodes("", nil)
	if len(listed) != 1 || listed[0].Kind != models.RedemptionKindBalance {
		t.Fatalf("列表: %+v", listed)
	}
}

func TestDeletePlanInUse(t *testing.T) {
	s := newTestStore(t)
	u, _ := s.CreateUser("u", "u@example.com", "h")
	plan := mustPlan(t, s, "P", 1, 1, 30)
	s.RedeemAnyCode(mustPlanCode(t, s, plan.ID), u.ID, time.Now().UTC())
	if err := s.DeletePlan("admin", plan.ID); !errors.Is(err, ErrPlanInUse) {
		t.Fatalf("有有效订阅时不能删: %v", err)
	}
}

func TestBalanceResetRunsOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hub.db")
	s, err := New(path)
	if err != nil {
		t.Fatal(err)
	}
	u, _ := s.CreateUser("u", "u@example.com", "h")
	// 迁移已经在 New 里跑过（空库）。之后充的钱，下次启动不能再被清掉。
	if _, err := s.CreditBalance(u.ID, 7_000_000); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s2, err := New(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	if bal, _ := s2.GetBalance(u.ID); bal != 7_000_000 {
		t.Fatalf("余额清零只能跑一次，重启后余额应还是 7 USD，得到 %d", bal)
	}
}

func TestBalanceResetClearsLegacyBalances(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hub.db")
	s, err := New(path)
	if err != nil {
		t.Fatal(err)
	}
	u, _ := s.CreateUser("u", "u@example.com", "h")
	s.CreditBalance(u.ID, 9_000_000)
	// 模拟「迁移之前的老库」：删掉标记，下次启动应清零一次。
	if _, err := s.db.Exec(`DELETE FROM settings WHERE key = ?`, balanceResetMigrationKey); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s2, err := New(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	if bal, _ := s2.GetBalance(u.ID); bal != 0 {
		t.Fatalf("老库的余额应清零，得到 %d", bal)
	}
}

func TestAdminAdjustBalanceAudited(t *testing.T) {
	s := newTestStore(t)
	u, _ := s.CreateUser("u", "u@example.com", "h")
	bal, err := s.AdminAdjustBalance("admin", u.ID, 3_000_000, "测试充值")
	if err != nil || bal != 3_000_000 {
		t.Fatalf("充值: %d %v", bal, err)
	}
	bal, _ = s.AdminAdjustBalance("admin", u.ID, -1_000_000, "扣回")
	if bal != 2_000_000 {
		t.Fatalf("扣减: %d", bal)
	}
	entries, _ := s.ListBillingAudit(10)
	n := 0
	for _, e := range entries {
		if e.Action == "balance-adjust" && e.TargetUser == u.ID {
			n++
		}
	}
	if n != 2 {
		t.Fatalf("两次调整都要记审计，得到 %d", n)
	}
}

func TestOfficialModelRenameAndConflict(t *testing.T) {
	s := newTestStore(t)
	p, err := s.SaveOfficialProvider(models.OfficialProvider{Name: "P", BaseURL: "https://x/v1", Protocol: "openai-v1", APIKey: "k", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	if p.APIKeySet != true {
		t.Fatal("APIKeySet")
	}
	// 更新时不填密钥 = 保留原密钥。
	p2, _ := s.SaveOfficialProvider(models.OfficialProvider{ID: p.ID, Name: "P2", BaseURL: "https://x/v1", Protocol: "openai-v1", Enabled: true})
	if p2.APIKey != "k" || p2.Name != "P2" {
		t.Fatalf("保留密钥: %+v", p2)
	}
	if _, err := s.SaveOfficialModel("", models.OfficialModel{ID: "a", ProviderID: p.ID, UpstreamModel: "a", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveOfficialModel("", models.OfficialModel{ID: "b", ProviderID: p.ID, UpstreamModel: "b", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveOfficialModel("a", models.OfficialModel{ID: "b", ProviderID: p.ID, UpstreamModel: "a"}); !errors.Is(err, ErrOfficialModelExists) {
		t.Fatalf("改名撞名: %v", err)
	}
	if m, err := s.SaveOfficialModel("a", models.OfficialModel{ID: "a2", ProviderID: p.ID, UpstreamModel: "a", Enabled: true}); err != nil || m.ID != "a2" {
		t.Fatalf("改名: %+v %v", m, err)
	}
	if err := s.DeleteOfficialProvider(p.ID); err != nil {
		t.Fatal(err)
	}
	if list, _ := s.ListOfficialModels(false); len(list) != 0 {
		t.Fatalf("删供应商要连带删它的模型: %+v", list)
	}
}
