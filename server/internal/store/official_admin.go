package store

import (
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/vantaloom/hub/internal/models"
)

// 管理员直接管订阅（Vantaloom-hub#13）：不经兑换码开通 / 续期，以及看一个用户的额度明细。

// MaxGrantCycles 是一次直接开通最多给几个周期。
const MaxGrantCycles = 24

// AdminGrantPlan 管理员直接给用户开通 / 续期套餐，不经兑换码。规则与兑换套餐码完全相同
// （applyPlanCode）：同一套餐还在有效期就顺延，否则立即生效、两个额度窗口从零开始；
// cycles 个周期一次给足。记一条计费审计。套餐不上架也能给（内部套餐）。
func (s *Store) AdminGrantPlan(adminID, userID, planID string, cycles int, note string, now time.Time) (models.SubscriptionStatus, error) {
	if cycles < 1 || cycles > MaxGrantCycles {
		return models.SubscriptionStatus{}, fmt.Errorf("周期数要在 1 到 %d 之间", MaxGrantCycles)
	}
	tx, err := s.beginWrite()
	if err != nil {
		return models.SubscriptionStatus{}, err
	}
	defer tx.Rollback()
	plan, err := scanPlan(tx.QueryRow(`SELECT `+planCols+` FROM subscription_plans WHERE id = ?`, planID))
	if err == sql.ErrNoRows {
		return models.SubscriptionStatus{}, ErrOfficialNotFound
	}
	if err != nil {
		return models.SubscriptionStatus{}, err
	}
	var sub models.UserSubscription
	for i := 0; i < cycles; i++ {
		if sub, err = applyPlanCode(tx, userID, plan, now); err != nil {
			return models.SubscriptionStatus{}, err
		}
	}
	detail := fmt.Sprintf("%s × %d 个周期（共 %d 天），到期 %s", plan.Name, cycles, cycles*plan.CycleDays,
		sub.ExpiresAt.Format("2006-01-02 15:04 UTC"))
	if note = strings.TrimSpace(note); note != "" {
		detail += "；备注：" + note
	}
	if err := appendBillingAudit(tx, adminID, "plan-grant", userID, detail); err != nil {
		return models.SubscriptionStatus{}, err
	}
	if err := tx.Commit(); err != nil {
		return models.SubscriptionStatus{}, err
	}
	return subscriptionStatusOf(sub, plan, now), nil
}

// OfficialUsageRow 是一个模型在一段时间里的官方渠道用量（管理员看额度明细用）。
type OfficialUsageRow struct {
	ModelID           string `json:"modelId"`
	Requests          int64  `json:"requests"`
	Failed            int64  `json:"failed"`
	CostMicro         int64  `json:"costMicro"`
	InputTokens       int64  `json:"inputTokens"`
	OutputTokens      int64  `json:"outputTokens"`
	CacheCreateTokens int64  `json:"cacheCreateTokens"`
	CacheReadTokens   int64  `json:"cacheReadTokens"`
}

// OfficialUsageByModel 按模型汇总一个用户 since 以来的官方渠道用量（含 jev），费用高的在前。
func (s *Store) OfficialUsageByModel(userID string, since time.Time) ([]OfficialUsageRow, error) {
	rows, err := s.db.Query(
		`SELECT model_id, COUNT(*), SUM(CASE WHEN success = 1 THEN 0 ELSE 1 END), COALESCE(SUM(cost_micro), 0),
		        COALESCE(SUM(input_tokens), 0), COALESCE(SUM(output_tokens), 0),
		        COALESCE(SUM(cache_create_tokens), 0), COALESCE(SUM(cache_read_tokens), 0)
		   FROM usage_records
		  WHERE user_id = ? AND created_at >= ? AND channel LIKE 'official:%'
		  GROUP BY model_id
		  ORDER BY 4 DESC, 2 DESC`,
		userID, timeStr(since.UTC()),
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []OfficialUsageRow{}
	for rows.Next() {
		var r OfficialUsageRow
		if err := rows.Scan(&r.ModelID, &r.Requests, &r.Failed, &r.CostMicro, &r.InputTokens, &r.OutputTokens,
			&r.CacheCreateTokens, &r.CacheReadTokens); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// SubscriptionWindowStart 返回用户当前 7 天额度窗口的起点（推进到 now 之后的）；没有订阅时
// ok=false。额度明细里的「本窗口用量」从这里算起，与扣额度的口径一致。
func (s *Store) SubscriptionWindowStart(userID string, now time.Time) (time.Time, bool, error) {
	u, err := scanSubscription(s.db.QueryRow(`SELECT `+subCols+` FROM user_subscriptions WHERE user_id = ?`, userID))
	if err == sql.ErrNoRows {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, err
	}
	rolled := RollQuotaWindows(u, now, false)
	if rolled.Win7Start.IsZero() {
		return time.Time{}, false, nil
	}
	return rolled.Win7Start, true, nil
}
