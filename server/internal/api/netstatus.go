package api

import (
	"bytes"
	"encoding/json"
	"sync"
	"time"
)

// netstatus.go —— 机器的连接概况（主仓 loomnet.NetSummary，随心跳上报）。
//
// 机器页的「直连 / P2P / 中继」与管理员拓扑图过去读一个早已删除的 connectivity 字段
// （客户端曾把它写死成 relay，数据库列也已 DROP），于是芯片永远灰、拓扑永远「未知」。
// 真实的连接方式是每一对机器之间按对端算出来的，只有运行时知道，所以由运行时汇总后
// 随心跳报上来：三类方式在这台机器上可不可用（附原因），以及此刻每条活连接走哪种路径。
//
// **只存内存，不进数据库**：它是「此刻」的状态，重启丢了等下一次心跳（约一分钟）就
// 回来；落库只会多一份会过期的数据。离线机器不回显（见 netStatusFor）。

// netStatusMaxBytes：单台机器上报的概况上限。正常几百字节；超了就不收，
// 免得一台机器把内存撑大。
const netStatusMaxBytes = 32 << 10

// netStatusMaxAge：超过这么久没刷新的概况不再展示（心跳约一分钟一次，留足余量）。
const netStatusMaxAge = 5 * time.Minute

type netStatusEntry struct {
	raw json.RawMessage
	at  time.Time
}

type netStatusStore struct {
	mu      sync.Mutex
	entries map[string]netStatusEntry
}

func newNetStatusStore() *netStatusStore {
	return &netStatusStore{entries: map[string]netStatusEntry{}}
}

// put 记一台机器的最新概况。不是 JSON 对象、或超过上限的一律丢弃（返回 false）。
func (n *netStatusStore) put(machineID string, raw json.RawMessage) bool {
	if n == nil || machineID == "" {
		return false
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || len(trimmed) > netStatusMaxBytes || trimmed[0] != '{' || !json.Valid(trimmed) {
		return false
	}
	n.mu.Lock()
	n.entries[machineID] = netStatusEntry{raw: append(json.RawMessage(nil), trimmed...), at: time.Now()}
	n.mu.Unlock()
	return true
}

// get 取一台机器的概况；没有或过期返回 nil。
func (n *netStatusStore) get(machineID string) json.RawMessage {
	if n == nil {
		return nil
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	entry, ok := n.entries[machineID]
	if !ok {
		return nil
	}
	if time.Since(entry.at) > netStatusMaxAge {
		delete(n.entries, machineID)
		return nil
	}
	return entry.raw
}

func (n *netStatusStore) drop(machineID string) {
	if n == nil {
		return
	}
	n.mu.Lock()
	delete(n.entries, machineID)
	n.mu.Unlock()
}

// netStatusFor 回一台机器可展示的概况：只有在线的机器才有（离线机器上一次的
// 连接早就断了，再展示就是撒谎）。
func (s *Server) netStatusFor(machineID, status string) json.RawMessage {
	if status != "online" {
		return nil
	}
	return s.netStatus.get(machineID)
}
