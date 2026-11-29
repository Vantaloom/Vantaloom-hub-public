package api

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/vantaloom/hub/internal/auth"
	"github.com/vantaloom/hub/internal/models"
	"github.com/vantaloom/hub/internal/store"
)

// ── 机器隔离（2026-10，Vantaloom#190）──
//
// 隔离是**单向**的：
//
//   - 账号里的其它机器 → 隔离机器：看得见、连得上、能操控它的对话（照旧）；
//   - 隔离机器 → 其它机器：机器列表只剩它自己，连不上任何一台，看不到它们的
//     对话与工程，账号级同步（界面偏好、模型路由）既不下发给它也不从它上收。
//
// Hub 认「是哪台机器在说话」靠**机器令牌**（auth.Claims.MachineID）：用一次性
// 接入码接入的机器只拿到这种令牌，于是 Hub 能逐请求按那台机器的隔离状态执法。
// 执法是**默认拒绝**的白名单（isolatedRouteAllowed）：新加的接口不会因为忘了
// 写判断就对隔离机器敞开。
//
// ⚠️ 诚实的边界：把一台**用账号令牌登录的老机器**切成隔离，Hub 认不出它手里那张
// 账号令牌属于谁——带 machineId 的那几条（同伴列表 / 心跳 / 信令）照样按隔离处理，
// 其余靠那台机器的运行时配合（它从机器列表里读到自己被隔离，就不再发同步请求）；
// 旧令牌到期（≤7 天）换新时也不会变成机器令牌。要强隔离，就用接入码接入。

type isolatedMachineKey struct{}

// isolatedMachineFromContext 返回发起请求的隔离机器 id（不是隔离机器发的请求返回 ""）。
func isolatedMachineFromContext(ctx context.Context) string {
	v, _ := ctx.Value(isolatedMachineKey{}).(string)
	return v
}

// errIsolated 是隔离机器碰到不允许的接口时收到的说明。isolated:true 让客户端
// 能认出「这不是故障」并照实显示。
var errIsolatedBody = map[string]any{
	"error":    "本机处于隔离状态：只能被账号里的其他机器连接和操控，不能访问账号级数据或连接其他机器",
	"isolated": true,
}

// isolationGate 在 RequireAuth 之后、路由之前执法。只看机器令牌：普通账号令牌
// 原样放行（行为与从前一致）。
func (s *Server) isolationGate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		claims := auth.ClaimsFromContext(r.Context())
		if claims == nil || claims.MachineID == "" {
			next.ServeHTTP(w, r)
			return
		}
		exists, isolated, err := s.store.MachineIsolation(claims.UserID, claims.MachineID)
		if err != nil {
			// 机器令牌查不到状态就不放行：放过一台隔离机器一次 = 账号数据给出去一次。
			log.Printf("[isolation] lookup %s failed: %v", claims.MachineID, err)
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "暂时无法确认本机状态，请稍后重试"})
			return
		}
		if !exists {
			// 机器被从账号里移除 = 撤销这次接入。
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "本机已被移出账号，需要重新接入"})
			return
		}
		if !isolated {
			next.ServeHTTP(w, r)
			return
		}
		if !isolatedRouteAllowed(r.Method, r.URL.Path, claims.MachineID) {
			writeJSON(w, http.StatusForbidden, errIsolatedBody)
			return
		}
		ctx := context.WithValue(r.Context(), isolatedMachineKey{}, claims.MachineID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// isolatedRouteAllowed 是隔离机器能用的全部接口。不在这里的一律 403。
//
// 放行的理由逐条写在旁边；每一条在 handler 里还会再收窄到「只涉及它自己」。
func isolatedRouteAllowed(method, path, self string) bool {
	seg := strings.Split(strings.Trim(path, "/"), "/")
	if len(seg) < 2 || seg[0] != "api" {
		return false
	}
	seg = seg[1:]
	is := func(m string, parts ...string) bool {
		if method != m || len(seg) != len(parts) {
			return false
		}
		for i, p := range parts {
			if p != "*" && seg[i] != p {
				return false
			}
		}
		return true
	}
	switch {
	case is("GET", "auth", "me"), is("POST", "auth", "renew"):
		return true // 自己的登录态与续期（续期保留机器绑定）
	case is("GET", "machines"), is("GET", "machines", "peers"),
		is("GET", "machines", "authorize"), is("POST", "machines", "heartbeat"):
		return true // handler 里收窄到只有它自己 / 入站专用骨架
	case is("PUT", "machines", "*"):
		return seg[1] == self // 只能给自己改名
	case is("PUT", "machines", "*", "cloud-space"):
		// 只能开放 / 关掉它自己进云空间：云空间是属主从浏览器连入这一台，与「别人能连它」
		// 同向（隧道接入口另有一道：绑定到机器的令牌只能给它自己接，cloudspace.go）。
		return seg[1] == self
	case is("GET", "overlay", "config"), is("GET", "overlay", "observed-ip"), is("POST", "overlay", "probe"):
		return true // 让别人能连进来所需的网络探测
	case is("POST", "search"):
		return true // 联网搜索（按次计费，与隔离无关）
	case is("POST", "issues"), is("GET", "issues"),
		is("POST", "issues", "*", "images"), is("GET", "issues", "*", "images", "*"),
		is("POST", "issues", "*", "attachments"), is("GET", "issues", "*", "attachments", "*"):
		return true // 问题上报：只看得见、补得了它自己提交的那些
	}
	return false
}

// inboundOnlyPeers 把同伴列表收成隔离机器能拿到的样子：只留 id 与指纹（让对方
// 连进来时 mTLS 认得它），名字、地址、在线状态、属主一概不给。
func inboundOnlyPeers(peers []models.PeerMachineInfo) []models.PeerMachineInfo {
	out := make([]models.PeerMachineInfo, 0, len(peers))
	for _, p := range peers {
		if p.OverlayFingerprint == "" {
			continue // 没有指纹的同伴连不进来，留着它没有任何用处
		}
		out = append(out, models.PeerMachineInfo{
			ID:                 p.ID,
			Status:             "offline",
			OverlayFingerprint: p.OverlayFingerprint,
			OverlayEndpoints:   json.RawMessage("{}"),
			Role:               models.RoleInboundOnly,
			// 另一台隔离机器也照实标上：两台隔离机器之间谁也不受理谁。
			Isolated: p.Isolated,
		})
	}
	return out
}

// POST /api/machines/enrollment-code  body {"ttlMinutes":15}
//
// 签一张一次性接入码：新机器凭它加入同一账号，默认隔离，拿到的是绑定到那台
// 机器的令牌——本机的长期凭据永远不必拷到别的机器上。隔离机器不能签（白名单
// 里没有这条）。
func (s *Server) handleCreateEnrollmentCode(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserIDFromContext(r.Context())
	var req struct {
		TTLMinutes int `json:"ttlMinutes"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	code, expires, err := s.store.CreateEnrollmentCode(userID, time.Duration(req.TTLMinutes)*time.Minute)
	if err != nil {
		log.Printf("create enrollment code error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"code":      code,
		"expiresAt": expires,
		"isolated":  true,
	})
}

// PUT /api/machines/{id}/isolation  body {"isolated":true|false}
//
// 设置里的「隔离 / 取消隔离」。只有不隔离的机器能改（隔离机器的令牌到不了这里），
// 改完立即通知同账号所有在线机器刷新目录（信任集、可连目标、隔离提示）。
func (s *Server) handleSetMachineIsolation(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserIDFromContext(r.Context())
	machineID := r.PathValue("id")
	var req struct {
		Isolated *bool `json:"isolated"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Isolated == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "isolated (bool) is required"})
		return
	}
	if err := s.store.SetMachineIsolated(userID, machineID, *req.Isolated); err != nil {
		if errors.Is(err, store.ErrMachineNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "machine not found"})
			return
		}
		log.Printf("set machine isolation error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	s.signaling.SetMachineIsolated(machineID, *req.Isolated)
	s.signaling.BroadcastMachineIsolation(userID, machineID, *req.Isolated)
	log.Printf("[isolation] machine %s isolated=%v (account %s)", machineID, *req.Isolated, userID)
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "isolated": *req.Isolated})
}
