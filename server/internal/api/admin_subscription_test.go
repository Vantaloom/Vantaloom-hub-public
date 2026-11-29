package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/vantaloom/hub/internal/models"
)

// Vantaloom-hub#13：管理员不经兑换码直接给用户开订阅，并能看这个用户的额度明细；
// 普通用户两条路都碰不到。
func TestAdminGrantPlanAndViewQuota(t *testing.T) {
	os := setupOfficial(t)
	code, body := adminJSON(t, os, "POST", "/api/admin/plans", map[string]any{
		"name": "Pulse", "quota5h": 2.0, "quota7d": 10.0, "cycleDays": 7,
	})
	if code != http.StatusOK {
		t.Fatalf("create plan: %d %s", code, body)
	}
	var plan models.SubscriptionPlan
	_ = json.Unmarshal(body, &plan)

	path := "/api/admin/users/" + os.userID + "/subscription"
	if code, _ := jsonCall(t, os.srv.URL, "POST", path, os.jwt, map[string]any{"planId": plan.ID}); code != http.StatusForbidden && code != http.StatusUnauthorized {
		t.Fatalf("普通用户不能给人开订阅，得到 %d", code)
	}
	if code, _ := jsonCall(t, os.srv.URL, "GET", path, os.jwt, nil); code != http.StatusForbidden && code != http.StatusUnauthorized {
		t.Fatalf("普通用户不能看别人的额度，得到 %d", code)
	}

	sig := dialSignal(t, os)
	defer sig.Close()
	code, body = adminJSON(t, os, "POST", path, map[string]any{"planId": plan.ID, "cycles": 2, "note": "内测"})
	if code != http.StatusOK {
		t.Fatalf("grant: %d %s", code, body)
	}
	// 与兑换同一条推送：这个账号的机器立刻刷新官方渠道。
	waitSignal(t, sig, "official-subscription-changed")
	var granted struct {
		Subscription models.SubscriptionStatus `json:"subscription"`
	}
	_ = json.Unmarshal(body, &granted)
	if !granted.Subscription.Active || granted.Subscription.Plan == nil || granted.Subscription.Plan.ID != plan.ID {
		t.Fatalf("开通后应有效：%s", body)
	}
	if code, _ := adminJSON(t, os, "POST", path, map[string]any{"planId": "nope"}); code != http.StatusNotFound {
		t.Fatalf("套餐不存在应 404，得到 %d", code)
	}
	if code, _ := adminJSON(t, os, "POST", "/api/admin/users/no-such-user/subscription", map[string]any{"planId": plan.ID}); code != http.StatusNotFound {
		t.Fatalf("用户不存在应 404，得到 %d", code)
	}

	code, body = adminJSON(t, os, "GET", path, nil)
	if code != http.StatusOK {
		t.Fatalf("detail: %d %s", code, body)
	}
	var detail struct {
		Subscription models.SubscriptionStatus `json:"subscription"`
		Usage        struct {
			CurrentWindow bool              `json:"currentWindow"`
			Models        []json.RawMessage `json:"models"`
		} `json:"usage"`
	}
	_ = json.Unmarshal(body, &detail)
	if !detail.Subscription.Active || detail.Subscription.Window5h.LimitMicro != 2_000_000 || detail.Subscription.Window7d.RemainingMicro != 10_000_000 {
		t.Fatalf("额度明细不对：%s", body)
	}
	if !detail.Usage.CurrentWindow || detail.Usage.Models == nil {
		t.Fatalf("有订阅时用量按当前 7 天窗口统计，models 恒为数组：%s", body)
	}
}
