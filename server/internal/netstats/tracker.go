package netstats

import (
	"context"
	"fmt"
	"log"
	"net"
	"sync"
	"sync/atomic"
	"time"
)

const (
	ChanCFHTTP        = "cf_http"
	ChanDirectTLS     = "direct_tls"
	ChanRelayDirectWS = "relay_direct_wss"
	ChanRelayCFWS     = "relay_cf_wss"
	ChanRelayQUIC     = "relay_quic"
)

var allChannels = []string{
	ChanCFHTTP,
	ChanDirectTLS,
	ChanRelayDirectWS,
	ChanRelayCFWS,
	ChanRelayQUIC,
}

type samplePoint struct {
	at time.Time
	rx int64
	tx int64
}

type channelCounters struct {
	id          string
	activeConns atomic.Int64
	totalConns  atomic.Int64
	rxBytes     atomic.Int64
	txBytes     atomic.Int64
	errorCount  atomic.Int64

	rateMu  sync.RWMutex
	samples []samplePoint
	rxBps   int64
	txBps   int64
}

// ChannelSnapshot 是单个接入/传输渠道的实时连接、速率与累计快照。
type ChannelSnapshot struct {
	ID             string `json:"id"`
	Label          string `json:"label"`
	Category       string `json:"category"` // "ingress" | "relay"
	ActiveConns    int64  `json:"activeConns"`
	ActiveControls int64  `json:"activeControls,omitempty"`
	TotalConns     int64  `json:"totalConns"`
	RxBps          int64  `json:"rxBps"`
	TxBps          int64  `json:"txBps"`
	TotalBps       int64  `json:"totalBps"`
	RxBytes        int64  `json:"rxBytes"`
	TxBytes        int64  `json:"txBytes"`
	TotalBytes     int64  `json:"totalBytes"`
	ErrorCount     int64  `json:"errorCount"`
}

// SummarySnapshot 是内网监控面板使用的全渠道总览快照。
type SummarySnapshot struct {
	CapturedAt      time.Time         `json:"capturedAt"`
	TotalActiveConn int64             `json:"totalActiveConns"`
	TotalRxBps      int64             `json:"totalRxBps"`
	TotalTxBps      int64             `json:"totalTxBps"`
	TotalBps        int64             `json:"totalBps"`
	TotalBytes      int64             `json:"totalBytes"`
	TotalErrors     int64             `json:"totalErrors"`
	Channels        []ChannelSnapshot `json:"channels"`
}

// AuditSink 将限流去重后的渠道/网络异常写入持久化安全审计表。
type AuditSink func(event, source, detail string)

type rateBucket struct {
	windowStart time.Time
	count       int
	suppressed  int
}

// Tracker 负责无锁统计各接入/中继渠道的实时连接数、实时吞吐率（B/s）、累计流量及异常审计限流落库。
type Tracker struct {
	channels map[string]*channelCounters

	sinkMu    sync.RWMutex
	auditSink AuditSink

	anomMu  sync.Mutex
	buckets map[string]*rateBucket
}

func NewTracker() *Tracker {
	ch := make(map[string]*channelCounters, len(allChannels))
	now := time.Now()
	for _, id := range allChannels {
		c := &channelCounters{
			id:      id,
			samples: []samplePoint{{at: now, rx: 0, tx: 0}},
		}
		ch[id] = c
	}
	return &Tracker{
		channels: ch,
		buckets:  make(map[string]*rateBucket),
	}
}

func (t *Tracker) SetAuditSink(fn AuditSink) {
	t.sinkMu.Lock()
	t.auditSink = fn
	t.sinkMu.Unlock()
}

// Start 启动每秒滑动窗口速率采样与异常聚合刷盘循环。
func (t *Tracker) Start(ctx context.Context) {
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()
	var tick int
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			t.sampleRates(now)
			tick++
			if tick%15 == 0 {
				t.flushSuppressedAnomalies(now)
			}
		}
	}
}

func (t *Tracker) sampleRates(now time.Time) {
	for _, c := range t.channels {
		rx := c.rxBytes.Load()
		tx := c.txBytes.Load()

		c.rateMu.Lock()
		c.samples = append(c.samples, samplePoint{at: now, rx: rx, tx: tx})
		if len(c.samples) > 4 {
			c.samples = c.samples[len(c.samples)-4:]
		}
		first := c.samples[0]
		dt := now.Sub(first.at).Seconds()
		if dt >= 0.25 && len(c.samples) >= 2 {
			drx := rx - first.rx
			dtx := tx - first.tx
			if drx < 0 {
				drx = 0
			}
			if dtx < 0 {
				dtx = 0
			}
			c.rxBps = int64(float64(drx) / dt)
			c.txBps = int64(float64(dtx) / dt)
		} else {
			c.rxBps = 0
			c.txBps = 0
		}
		c.rateMu.Unlock()
	}
}

// SampleNow 供单测在确定时刻触发一次速率计算。
func (t *Tracker) SampleNow(now time.Time) {
	t.sampleRates(now)
}

func (t *Tracker) counter(channelID string) *channelCounters {
	if t == nil {
		return nil
	}
	return t.channels[channelID]
}

func (t *Tracker) ConnOpened(channelID string) {
	if c := t.counter(channelID); c != nil {
		c.activeConns.Add(1)
		c.totalConns.Add(1)
	}
}

func (t *Tracker) ConnClosed(channelID string) {
	if c := t.counter(channelID); c != nil {
		if c.activeConns.Add(-1) < 0 {
			c.activeConns.Store(0)
		}
	}
}

func (t *Tracker) AddRx(channelID string, n int64) {
	if n > 0 {
		if c := t.counter(channelID); c != nil {
			c.rxBytes.Add(n)
		}
	}
}

func (t *Tracker) AddTx(channelID string, n int64) {
	if n > 0 {
		if c := t.counter(channelID); c != nil {
			c.txBytes.Add(n)
		}
	}
}

func (t *Tracker) AddError(channelID string) {
	if c := t.counter(channelID); c != nil {
		c.errorCount.Add(1)
	}
}

// RecordAnomaly 记录渠道/网络异常并按 (event, source) 每分钟限流写入安全审计表，防止公网扫描打爆 SQLite。
func (t *Tracker) RecordAnomaly(channelID, event, source, detail string) {
	if t == nil {
		return
	}
	if channelID != "" {
		t.AddError(channelID)
	}
	if source == "" {
		source = "unknown"
	}
	now := time.Now()
	key := event + "|" + source

	shouldEmit := false
	var flushedSummary string
	t.anomMu.Lock()
	if len(t.buckets) > 2048 {
		for k, b := range t.buckets {
			if now.Sub(b.windowStart) > 2*time.Minute {
				delete(t.buckets, k)
			}
		}
	}
	b, ok := t.buckets[key]
	if !ok || now.Sub(b.windowStart) >= time.Minute {
		if ok && b.suppressed > 0 {
			flushedSummary = fmt.Sprintf("上一分钟同类异常额外抑制 %d 次", b.suppressed)
		}
		b = &rateBucket{windowStart: now, count: 1}
		t.buckets[key] = b
		shouldEmit = true
	} else {
		b.count++
		if b.count <= 3 {
			shouldEmit = true
		} else {
			b.suppressed++
		}
	}
	t.anomMu.Unlock()

	if flushedSummary != "" {
		t.emitAudit(event, source, flushedSummary)
	}
	if shouldEmit {
		t.emitAudit(event, source, detail)
	}
}

func (t *Tracker) flushSuppressedAnomalies(now time.Time) {
	type pending struct {
		event  string
		source string
		count  int
	}
	var out []pending
	t.anomMu.Lock()
	for k, b := range t.buckets {
		if now.Sub(b.windowStart) >= time.Minute {
			if b.suppressed > 0 {
				var ev, src string
				for i := 0; i < len(k); i++ {
					if k[i] == '|' {
						ev = k[:i]
						src = k[i+1:]
						break
					}
				}
				out = append(out, pending{event: ev, source: src, count: b.suppressed})
			}
			delete(t.buckets, k)
		}
	}
	t.anomMu.Unlock()

	for _, item := range out {
		t.emitAudit(item.event, item.source, fmt.Sprintf("近 1 分钟内同类异常共聚合抑制 %d 次", item.count))
	}
}

func (t *Tracker) emitAudit(event, source, detail string) {
	log.Printf("[net-audit] event=%s src=%s detail=%s", event, source, detail)
	t.sinkMu.RLock()
	fn := t.auditSink
	t.sinkMu.RUnlock()
	if fn != nil {
		fn(event, source, detail)
	}
}

func channelMeta(id string) (label, category string) {
	switch id {
	case ChanCFHTTP:
		return "CF / 域名反代入口", "ingress"
	case ChanDirectTLS:
		return "公网 443 直连入口", "ingress"
	case ChanRelayDirectWS:
		return "直连 WSS 中继电路", "relay"
	case ChanRelayCFWS:
		return "CF 反代 WSS 中继电路", "relay"
	case ChanRelayQUIC:
		return "UDP QUIC 中继电路", "relay"
	default:
		return id, "ingress"
	}
}

// Snapshot 生成全渠道实时快照；relayControls 可选注入各中继传输当前在线控制流机器数。
func (t *Tracker) Snapshot(relayControls map[string]int64) SummarySnapshot {
	now := time.Now().UTC()
	if t == nil {
		return SummarySnapshot{CapturedAt: now}
	}
	out := SummarySnapshot{
		CapturedAt: now,
		Channels:   make([]ChannelSnapshot, 0, len(allChannels)),
	}
	for _, id := range allChannels {
		c := t.channels[id]
		label, cat := channelMeta(id)
		active := c.activeConns.Load()
		total := c.totalConns.Load()
		rx := c.rxBytes.Load()
		tx := c.txBytes.Load()
		errs := c.errorCount.Load()

		c.rateMu.RLock()
		rxBps := c.rxBps
		txBps := c.txBps
		c.rateMu.RUnlock()

		var ctrls int64
		if relayControls != nil {
			ctrls = relayControls[id]
		}

		snap := ChannelSnapshot{
			ID:             id,
			Label:          label,
			Category:       cat,
			ActiveConns:    active,
			ActiveControls: ctrls,
			TotalConns:     total,
			RxBps:          rxBps,
			TxBps:          txBps,
			TotalBps:       rxBps + txBps,
			RxBytes:        rx,
			TxBytes:        tx,
			TotalBytes:     rx + tx,
			ErrorCount:     errs,
		}
		out.Channels = append(out.Channels, snap)

		// 入口层 (ingress) 已经承载全部底层 TCP 连接与字节（含 WSS 中继）；总计按入口层 + 独立 UDP QUIC 汇总防重复计费！
		if cat == "ingress" || id == ChanRelayQUIC {
			out.TotalActiveConn += active
			out.TotalRxBps += rxBps
			out.TotalTxBps += txBps
			out.TotalBytes += rx + tx
		}
		out.TotalErrors += errs
	}
	out.TotalBps = out.TotalRxBps + out.TotalTxBps
	return out
}

// WrapListener 包装 TCP net.Listener，无侵入统计该入口的实时活跃连接、总连接与双向字节流（完全兼容 Hijacker/WebSocket/SSE）。
func (t *Tracker) WrapListener(channelID string, ln net.Listener) net.Listener {
	if t == nil || ln == nil {
		return ln
	}
	return &meteredListener{
		Listener:  ln,
		tracker:   t,
		channelID: channelID,
	}
}

type meteredListener struct {
	net.Listener
	tracker   *Tracker
	channelID string
}

func (l *meteredListener) Accept() (net.Conn, error) {
	conn, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	l.tracker.ConnOpened(l.channelID)
	return &meteredConn{
		Conn:      conn,
		tracker:   l.tracker,
		channelID: l.channelID,
	}, nil
}

type meteredConn struct {
	net.Conn
	tracker   *Tracker
	channelID string
	closeOnce sync.Once
}

func (c *meteredConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	if n > 0 {
		c.tracker.AddRx(c.channelID, int64(n))
	}
	return n, err
}

func (c *meteredConn) Write(p []byte) (int, error) {
	n, err := c.Conn.Write(p)
	if n > 0 {
		c.tracker.AddTx(c.channelID, int64(n))
	}
	return n, err
}

func (c *meteredConn) Close() error {
	err := c.Conn.Close()
	c.closeOnce.Do(func() {
		c.tracker.ConnClosed(c.channelID)
	})
	return err
}
