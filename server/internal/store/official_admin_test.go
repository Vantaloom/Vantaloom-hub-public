package store

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/vantaloom/hub/internal/models"
)

// Vantaloom-hub#13：管理员直接开通，规则与兑换套餐码相同——新开从现在起算、同套餐顺延、
// 换套餐立即生效且窗口清零；周期数有上下限；记审计。
func TestAdminGrantPlan(t *testing.T) {
	s := newTestStore(t)
	now := time.Now().UTC().Truncate(time.Second)
	day := 24 * time.Hour
	pro := mustPlan(t, s, "Pro", 10_000_000, 50_000_000, 30)
	lite := mustPlan(t, s, "Lite", 1_000_000, 5_000_000, 7)
	u, _ := s.CreateUser("u", "u@example.com", "h")

	st, err := s.AdminGrantPlan("admin", u.ID, pro.ID, 2, "补偿", now)
	if err != nil || !st.Active || st.Plan.ID != pro.ID || !st.ExpiresAt.Equal(now.Add(60*day)) {
		t.Fatalf("新开两个周期应到 now+60 天：%+v %v", st, err)
	}
	_ = s.ChargeOfficialUsage(u.ID, 3_000_000, now)

	st, err = s.AdminGrantPlan("admin", u.ID, pro.ID, 1, "", now.Add(day))
	if err != nil || !st.ExpiresAt.Equal(now.Add(90*day)) || st.Window7d.UsedMicro != 3_000_000 {
		t.Fatalf("同套餐还在有效期：顺延一个周期、窗口不动：%+v %v", st, err)
	}

	st, err = s.AdminGrantPlan("admin", u.ID, lite.ID, 1, "", now.Add(2*day))
	if err != nil || st.Plan.ID != lite.ID || !st.ExpiresAt.Equal(now.Add(9*day)) || st.Window7d.UsedMicro != 0 {
		t.Fatalf("换套餐：立即生效、从现在起算、窗口清零：%+v %v", st, err)
	}

	if _, err := s.AdminGrantPlan("admin", u.ID, lite.ID, 0, "", now); err == nil {
		t.Fatal("0 个周期应拒绝")
	}
	if _, err := s.AdminGrantPlan("admin", u.ID, lite.ID, MaxGrantCycles+1, "", now); err == nil {
		t.Fatal("超过上限应拒绝")
	}
	if _, err := s.AdminGrantPlan("admin", u.ID, "no-such-plan", 1, "", now); !errors.Is(err, ErrOfficialNotFound) {
		t.Fatalf("套餐不存在：%v", err)
	}

	entries, _ := s.ListBillingAudit(50)
	grants := 0
	for _, e := range entries {
		if e.Action == "plan-grant" {
			grants++
			if e.TargetUser != u.ID {
				t.Fatalf("审计要记被开通的人：%+v", e)
			}
			if strings.Contains(e.Detail, "补偿") && !strings.Contains(e.Detail, "Pro × 2") {
				t.Fatalf("审计要写清套餐与周期数：%q", e.Detail)
			}
		}
	}
	if grants != 3 {
		t.Fatalf("三次成功开通应有三条审计，实际 %d", grants)
	}
}

// 额度明细里的「本窗口用量」：只算官方渠道（含 jev）、只算 since 之后的，按模型汇总、贵的在前。
func TestOfficialUsageByModel(t *testing.T) {
	s := newTestStore(t)
	now := time.Now().UTC().Truncate(time.Second)
	u, _ := s.CreateUser("u", "u@example.com", "h")
	other, _ := s.CreateUser("o", "o@example.com", "h")
	records := []models.UsageRecord{
		{UserID: u.ID, ModelID: "vm-gpt", Channel: "official:Up", InputTokens: 100, OutputTokens: 10, CostMicro: 2_000, Success: true, CreatedAt: now.Add(-time.Hour)},
		{UserID: u.ID, ModelID: "vm-gpt", Channel: "official:Up", InputTokens: 50, CostMicro: 1_000, Success: false, CreatedAt: now.Add(-30 * time.Minute)},
		{UserID: u.ID, ModelID: "jev", Channel: "official:jev", InputTokens: 7, CostMicro: 500, Success: true, CreatedAt: now.Add(-10 * time.Minute)},
		{UserID: u.ID, ModelID: "vm-gpt", Channel: "official:Up", CostMicro: 9_999, Success: true, CreatedAt: now.Add(-10 * 24 * time.Hour)},
		{UserID: u.ID, ModelID: "search", Channel: "search", CostMicro: 9_999, Success: true, CreatedAt: now.Add(-time.Minute)},
		{UserID: other.ID, ModelID: "vm-gpt", Channel: "official:Up", CostMicro: 9_999, Success: true, CreatedAt: now.Add(-time.Minute)},
	}
	if err := s.InsertUsageRecords(records); err != nil {
		t.Fatal(err)
	}
	rows, err := s.OfficialUsageByModel(u.ID, now.Add(-7*24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].ModelID != "vm-gpt" || rows[1].ModelID != "jev" {
		t.Fatalf("应只有两个模型、贵的在前：%+v", rows)
	}
	gpt := rows[0]
	if gpt.Requests != 2 || gpt.Failed != 1 || gpt.CostMicro != 3_000 || gpt.InputTokens != 150 || gpt.OutputTokens != 10 {
		t.Fatalf("vm-gpt 汇总不对：%+v", gpt)
	}
}
