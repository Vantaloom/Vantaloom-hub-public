package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// relay_reactivate.go —— Hub 叫机器重建中继连接（配合主仓 0.23.30）。
//
// 2026-11-25 的生产事故：Hub 重启会断掉全部中继控制连接，机器各自重连。0.23.28 及
// 更早的运行时有一条竞态——临时连接的会合循环把**不带令牌**的公开坐标写进节点，而坐标
// 轮询只跟自己上次写的值比、不再改回来——撞上的机器此后每次重连都不带令牌，中继回
// 401，信令却一切正常：界面上它在线，谁也连不上它，而且永远不会自己好。
//
// 任何版本的运行时都会重建中继客户端的只有一种情况：它拉到的中继坐标变了（客户端按
// 坐标指纹判断，指纹里有两个 WSS 地址，并用当前令牌重新组装配置）。所以 Hub 的手段是
// 给这两个地址带上代际参数 epoch——中继按路径路由、不读这个参数，Cloudflare 原样透传——
// 要叫醒谁就把谁的代际加一，再推一条现成的 "connection-prefs-changed" 让它立刻重拉
// 坐标，不等 30 秒轮询。
//
//   - 新运行时（≥0.23.30）拉坐标时带 machineId：代际按机器计，只重建那一台。
//   - 老运行时不带：只能按账号计，该账号下的老运行时各重建一次中继控制连接（一秒左右；
//     WSS 电路各自是独立连接，不受影响）。
//
// 触发方有两个：看门狗（信令在线、中继控制连接缺席超过宽限期的机器，按退避自动叫）与
// 管理员（机器总览里的「重连中继」）。

type relayEpochs struct {
	mu        sync.Mutex
	byMachine map[string]int
	byUser    map[string]int
}

func newRelayEpochs() *relayEpochs {
	return &relayEpochs{byMachine: map[string]int{}, byUser: map[string]int{}}
}

func (e *relayEpochs) bump(userID, machineID string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.byMachine[machineID]++
	e.byUser[userID]++
}

// epochFor 是某次坐标请求应带的代际：带了 machineId 的按机器，否则按账号。
func (e *relayEpochs) epochFor(userID, machineID string) int {
	e.mu.Lock()
	defer e.mu.Unlock()
	if machineID != "" {
		return e.byMachine[machineID]
	}
	return e.byUser[userID]
}

// withRelayEpoch 给一个 WSS 中继地址带上代际参数；代际为 0 时原样返回（没被叫过的
// 机器拿到的坐标与从前逐字节相同，不会因为升级 Hub 而全体重建一次）。
func withRelayEpoch(raw string, epoch int) string {
	if raw == "" || epoch <= 0 {
		return raw
	}
	sep := "?"
	if strings.Contains(raw, "?") {
		sep = "&"
	}
	return raw + sep + "epoch=" + strconv.Itoa(epoch)
}

// ── 看门狗 ────────────────────────────────────────────────────────────────

const (
	relayWatchEvery = 30 * time.Second
	// relayMissingGrace：机器刚上线、或 Hub 刚重启时，各自重连本来就要几秒到几十秒
	// （坐标轮询 30 秒一轮）。缺席超过这么久才算「卡住」。
	relayMissingGrace = 90 * time.Second
	relayKickFirstGap = 2 * time.Minute
	relayKickMaxGap   = 30 * time.Minute
	// relayKickMaxTries：叫了这么多次（约一小时）还不来，多半不是卡住而是真连不上中继
	// ——再叫只会让同账号的老运行时一遍遍重建。停手，等它重新上线（信令断开会清掉记录）。
	relayKickMaxTries = 6
)

type relayWatchState struct {
	missingSince time.Time
	nextKick     time.Time
	kicks        int
}

type relayWatchMachine struct {
	userID string
	role   string
}

// relayWatchDeps 是看门狗读的全部外部状态，拆出来只为能测。
type relayWatchDeps struct {
	online       func() map[string]bool
	hasControl   func(machineID string) bool
	machines     func() map[string]relayWatchMachine
	relayAllowed func(userID string) bool
	kick         func(userID, machineID, why string)
}

type relayWatchdog struct {
	mu     sync.Mutex
	states map[string]*relayWatchState
}

func newRelayWatchdog() *relayWatchdog {
	return &relayWatchdog{states: map[string]*relayWatchState{}}
}

func relayKickGap(kicks int) time.Duration {
	gap := relayKickFirstGap
	for i := 1; i < kicks && gap < relayKickMaxGap; i++ {
		gap *= 2
	}
	if gap > relayKickMaxGap {
		gap = relayKickMaxGap
	}
	return gap
}

// tick 走一轮：返回本轮叫醒了哪些机器（给测试看）。
func (w *relayWatchdog) tick(now time.Time, d relayWatchDeps) []string {
	online := d.online()
	w.mu.Lock()
	defer w.mu.Unlock()
	for id := range w.states {
		if !online[id] {
			delete(w.states, id) // 掉线了：下次上线从头算
		}
	}
	var missing []string
	for id := range online {
		if d.hasControl(id) {
			delete(w.states, id)
			continue
		}
		missing = append(missing, id)
	}
	if len(missing) == 0 {
		return nil
	}
	machines := d.machines()
	var kicked []string
	for _, id := range missing {
		m, ok := machines[id]
		if !ok || m.role == "controller" {
			continue // 控制端（手机 / iOS）只发起连接，从不登记中继
		}
		st := w.states[id]
		if st == nil {
			w.states[id] = &relayWatchState{missingSince: now}
			continue
		}
		absent := now.Sub(st.missingSince)
		if absent < relayMissingGrace || now.Before(st.nextKick) || st.kicks >= relayKickMaxTries {
			continue
		}
		if !d.relayAllowed(m.userID) {
			continue // 账号关了「服务器中继」：本来就不该连
		}
		st.kicks++
		st.nextKick = now.Add(relayKickGap(st.kicks))
		d.kick(m.userID, id, fmt.Sprintf("信令在线但中继控制连接缺席 %s（第 %d 次）", absent.Round(time.Second), st.kicks))
		kicked = append(kicked, id)
	}
	return kicked
}

// forget 清掉一台机器的看门狗记录（管理员手动叫过之后从头算）。
func (w *relayWatchdog) forget(machineID string) {
	w.mu.Lock()
	delete(w.states, machineID)
	w.mu.Unlock()
}

// RunRelayWatchdog 在后台跑看门狗，直到 ctx 取消。中继没启用时什么都不做。
func (s *Server) RunRelayWatchdog(ctx context.Context) {
	if s.relay == nil || s.signaling == nil {
		return
	}
	t := time.NewTicker(relayWatchEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			if !s.relay.Running() {
				continue
			}
			s.relayWatch.tick(now, s.relayWatchDeps())
		}
	}
}

func (s *Server) relayWatchDeps() relayWatchDeps {
	return relayWatchDeps{
		online:     s.onlineSet,
		hasControl: s.relay.HasControl,
		machines: func() map[string]relayWatchMachine {
			all, err := s.store.ListAllMachines()
			if err != nil {
				log.Printf("[relay-watchdog] 读机器表失败: %v", err)
				return nil
			}
			out := make(map[string]relayWatchMachine, len(all))
			for _, m := range all {
				out[m.ID] = relayWatchMachine{userID: m.UserID, role: m.Role}
			}
			return out
		},
		relayAllowed: s.relayAllowedFor,
		kick:         s.reactivateRelay,
	}
}

// relayAllowedFor 读账号的连接偏好：只有显式关掉「服务器中继」才算不允许（未设置 = 开）。
func (s *Server) relayAllowedFor(userID string) bool {
	data, _, err := s.store.GetUserPrefs(userID)
	if err != nil || data == "" {
		return true
	}
	var blob struct {
		Connection *connectionConfig `json:"connection"`
	}
	if json.Unmarshal([]byte(data), &blob) != nil || blob.Connection == nil || blob.Connection.Relay == nil {
		return true
	}
	return *blob.Connection.Relay
}

// reactivateRelay 叫一台机器重建中继连接：加代际，再推一条让它立刻重拉坐标的通知。
func (s *Server) reactivateRelay(userID, machineID, why string) {
	s.relayEpochs.bump(userID, machineID)
	s.signaling.BroadcastToUser("connection-prefs-changed", userID)
	log.Printf("[relay-watchdog] 叫机器重建中继连接 machineId=%s user=%s：%s", machineID, userID, why)
}

// handleAdminRelayReactivate：POST /api/admin/machines/{id}/relay-reactivate。
// 管理员手动叫一台机器重建中继连接（不等看门狗的宽限与退避）。
func (s *Server) handleAdminRelayReactivate(w http.ResponseWriter, r *http.Request) {
	machineID := r.PathValue("id")
	if s.relay == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "中继未启用"})
		return
	}
	userID, online := s.signaling.MachineOnline(machineID, 0)
	if !online {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "这台机器的信令不在线，收不到重连通知"})
		return
	}
	s.relayWatch.forget(machineID)
	s.reactivateRelay(userID, machineID, "管理员手动")
	writeJSON(w, http.StatusOK, map[string]any{"status": "requested", "relayConnected": s.relay.HasControl(machineID)})
}
