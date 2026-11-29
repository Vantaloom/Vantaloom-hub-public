//go:build windows

package main

import (
	"bufio"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed ui.html
var uiHTML []byte

// 管理通道之外的系统进程：它们的端口归到「Windows 系统端口」那一组。
var systemProcesses = map[string]bool{
	"System": true, "svchost.exe": true, "lsass.exe": true, "wininit.exe": true, "services.exe": true, "spoolsv.exe": true,
}

// Listener 是界面上的一行：一个协议 + 端口（v4 / v6、多个地址合在一起）。
type Listener struct {
	Key         string      `json:"key"` // tcp/443
	Proto       string      `json:"proto"`
	Port        uint16      `json:"port"`
	Addrs       []string    `json:"addrs"`
	External    bool        `json:"external"`
	Exposure    string      `json:"exposure"`
	Owner       Owner       `json:"owner"`
	System      bool        `json:"system"`
	Known       *KnownPort  `json:"known,omitempty"`
	Missing     bool        `json:"missing,omitempty"` // ports.json 说应该在跑，现在没在监听
	Established int         `json:"established"`
	Blocked     bool        `json:"blocked"`
	Traffic     trafficView `json:"traffic"`
}

type trafficView struct {
	TotalIn  uint64  `json:"totalIn"`
	TotalOut uint64  `json:"totalOut"`
	TodayIn  uint64  `json:"todayIn"`
	TodayOut uint64  `json:"todayOut"`
	RateIn   float64 `json:"rateIn"`
	RateOut  float64 `json:"rateOut"`
	Open     int     `json:"open"`
}

type app struct {
	dataDir  string
	logDir   string
	known    knownSet
	traffic  *Traffic
	fw       *firewall
	etw      *etwSession
	etwErr   string
	started  time.Time
	hostname string

	mu          sync.RWMutex
	listeners   []Listener
	listening   map[knownKey]bool
	established []TCPConn
	procs       map[uint32]procInfo
	services    map[uint32][]string
	tasks       map[uint32]string
	exeCache    map[uint32]string
	invErr      string
	invAt       time.Time

	logCh      chan FlowRecord
	logDropped uint64
}

func main() {
	addr := flag.String("addr", "127.0.0.1:9890", "界面监听地址（只该是回环地址）")
	dataDir := flag.String("data", ".", "数据目录（ports.json 与 logs/ 在这里）")
	probe := flag.Duration("probe", 0, "调试：跑这么久，打印各端口流量与几条原始事件，然后退出")
	keepDays := flag.Int("keep-days", 14, "连接日志保留天数")
	logFile := flag.String("log", "", "程序自己的日志写到这个文件（计划任务下面没有控制台）；超过 5MB 时轮换一份")
	flag.Parse()
	if *logFile != "" {
		if info, err := os.Stat(*logFile); err == nil && info.Size() > 5<<20 {
			_ = os.Rename(*logFile, *logFile+".1")
		}
		if f, err := os.OpenFile(*logFile, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
			log.SetOutput(f)
		}
	}

	a := &app{dataDir: *dataDir, logDir: filepath.Join(*dataDir, "logs"), traffic: newTraffic(), fw: &firewall{}, started: time.Now(),
		listening: map[knownKey]bool{}, procs: map[uint32]procInfo{}, services: map[uint32][]string{}, tasks: map[uint32]string{}, exeCache: map[uint32]string{},
		logCh: make(chan FlowRecord, 4096)}
	a.hostname, _ = os.Hostname()
	known, err := loadKnownPorts(filepath.Join(*dataDir, "ports.json"))
	if err != nil {
		log.Printf("ports.json: %v（只用内置的端口说明）", err)
	}
	a.known = known
	_ = os.MkdirAll(a.logDir, 0o755)

	a.traffic.isListening = func(proto string, port uint16) bool {
		a.mu.RLock()
		defer a.mu.RUnlock()
		return a.listening[knownKey{proto, port}]
	}
	a.traffic.processOf = func(pid uint32) string {
		a.mu.RLock()
		defer a.mu.RUnlock()
		return a.procs[pid].Name
	}
	a.traffic.sink = func(rec FlowRecord) {
		select {
		case a.logCh <- rec:
		default:
			a.logDropped++
		}
	}

	a.inventory()
	a.refreshTasks()
	a.inventory()

	var probed []NetEvent
	var probeMu sync.Mutex
	session, err := startETW(func(ev NetEvent) {
		if *probe > 0 {
			probeMu.Lock()
			if len(probed) < 40 && ev.Kind == "data" {
				probed = append(probed, ev)
			}
			probeMu.Unlock()
		}
		a.traffic.Record(ev)
	})
	if err != nil {
		a.etwErr = err.Error()
		log.Printf("ETW: %v（没有流量数据，端口列表与开关照常）", err)
	} else {
		a.etw = session
		defer session.stop()
	}

	if *probe > 0 {
		time.Sleep(*probe)
		a.inventory()
		fmt.Printf("ETW: %+v err=%q\n", a.etwStatus(), a.etwErr)
		probeMu.Lock()
		for _, ev := range probed {
			fmt.Printf("  %s recv=%v size=%d pid=%d local=%s remote=%s\n", ev.Proto, ev.Recv, ev.Size, ev.PID, hostPort(ev.LocalIP, ev.LocalPort), hostPort(ev.RemoteIP, ev.RemotePort))
		}
		probeMu.Unlock()
		for _, l := range a.view() {
			if l.Traffic.TotalIn+l.Traffic.TotalOut > 0 || l.Traffic.Open > 0 {
				fmt.Printf("%-10s %-20s in=%d out=%d open=%d est=%d %s\n", l.Key, l.Owner.Process, l.Traffic.TotalIn, l.Traffic.TotalOut, l.Traffic.Open, l.Established, l.Exposure)
			}
		}
		shown := 0
		for _, o := range a.traffic.Outbound() {
			if shown >= 10 && o.Proto != "udp" {
				continue
			}
			shown++
			fmt.Printf("out %-20s %-5s %-28s in=%d out=%d\n", o.Process, o.Proto, o.Remote, o.In, o.Out)
		}
		return
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	go a.writeLogs(*keepDays)
	go a.loop(ctx, 3*time.Second, a.inventory)
	go a.loop(ctx, 60*time.Second, a.refreshTasks)
	go a.loop(ctx, 15*time.Second, a.traffic.Sweep)
	go func() {
		a.fw.refresh()
		a.loop(ctx, 30*time.Second, a.fw.refresh)
	}()

	host, _, _ := net.SplitHostPort(*addr)
	if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() {
		log.Fatalf("界面只能听回环地址（现在是 %s）：它能开关防火墙", *addr)
	}
	srv := &http.Server{Addr: *addr, Handler: a.routes(), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		_ = srv.Close()
	}()
	log.Printf("hub-portwatch 在 http://%s/", *addr)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}

func (a *app) loop(ctx context.Context, every time.Duration, fn func()) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			fn()
		}
	}
}

func (a *app) refreshTasks() {
	tasks, err := readRunningTasks()
	if err != nil {
		log.Printf("计划任务：%v", err)
		return
	}
	a.mu.Lock()
	a.tasks = tasks
	a.mu.Unlock()
}

// inventory 重读端口表、进程、服务，拼成界面上的行。
func (a *app) inventory() {
	sockets, established, err := readSockets()
	procs, perr := readProcesses()
	services, serr := readServices()
	errs := []string{}
	for _, e := range []error{err, perr, serr} {
		if e != nil {
			errs = append(errs, e.Error())
		}
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	if procs != nil {
		a.procs = procs
	}
	if services != nil {
		a.services = services
	}
	a.established = established
	a.invErr = strings.Join(errs, "；")
	a.invAt = time.Now()

	type group struct {
		l     Listener
		addrs []net.IP
	}
	groups := map[knownKey]*group{}
	listening := map[knownKey]bool{}
	for _, s := range sockets {
		k := knownKey{s.Proto, s.Port}
		listening[k] = true
		g := groups[k]
		if g == nil {
			g = &group{l: Listener{Key: fmt.Sprintf("%s/%d", s.Proto, s.Port), Proto: s.Proto, Port: s.Port, Owner: a.ownerLocked(s.PID)}}
			groups[k] = g
		}
		g.addrs = append(g.addrs, s.Addr)
	}
	a.listening = listening
	out := make([]Listener, 0, len(groups))
	for k, g := range groups {
		seen := map[string]bool{}
		for _, ip := range g.addrs {
			if s := ip.String(); !seen[s] {
				seen[s] = true
				g.l.Addrs = append(g.l.Addrs, s)
			}
		}
		sort.Strings(g.l.Addrs)
		g.l.External, g.l.Exposure = exposure(g.addrs)
		g.l.System = systemProcesses[g.l.Owner.Process] && g.l.Owner.Task == ""
		if kp, ok := a.known.lookup(k.proto, k.port, g.l.Owner.Process); ok {
			g.l.Known = &kp
		} else if g.l.System && k.port >= 49152 {
			g.l.Known = &KnownPort{Proto: k.proto, Port: k.port, Name: "RPC 动态端口", Purpose: "Windows 内部 RPC（" + g.l.Owner.Process + "）"}
		}
		out = append(out, g.l)
	}
	for k, kp := range a.known.ports {
		if kp.Expected && !listening[k] {
			kp := kp
			out = append(out, Listener{Key: fmt.Sprintf("%s/%d", k.proto, k.port), Proto: k.proto, Port: k.port, Known: &kp, Missing: true, Exposure: "没在监听"})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Port != out[j].Port {
			return out[i].Port < out[j].Port
		}
		return out[i].Proto < out[j].Proto
	})
	a.listeners = out
}

// ownerLocked 认领一个进程：名字、路径、服务、计划任务（往上找父进程，最多 8 层）。调用方持锁。
func (a *app) ownerLocked(pid uint32) Owner {
	o := Owner{PID: pid, Process: a.procs[pid].Name, Services: a.services[pid]}
	if pid == 4 {
		o.Process = "System"
	}
	exe, ok := a.exeCache[pid]
	if !ok || (exe != "" && !strings.EqualFold(filepath.Base(exe), o.Process)) {
		exe = exePath(pid)
		a.exeCache[pid] = exe
	}
	o.Exe = exe
	cur := pid
	for range 8 {
		if task, ok := a.tasks[cur]; ok {
			o.Task = task
			break
		}
		p, ok := a.procs[cur]
		if !ok || p.Parent == 0 || p.Parent == cur {
			break
		}
		cur = p.Parent
	}
	return o
}

func (a *app) etwStatus() etwStatus {
	if a.etw == nil {
		return etwStatus{Error: a.etwErr}
	}
	return a.etw.status()
}

// view 是带上流量与开关状态的端口列表。
func (a *app) view() []Listener {
	a.mu.RLock()
	rows := append([]Listener(nil), a.listeners...)
	established := a.established
	a.mu.RUnlock()
	estab := map[uint16]int{}
	for _, c := range established {
		estab[c.LocalPort]++
	}
	for i := range rows {
		l := &rows[i]
		s := a.traffic.Summary(l.Proto, l.Port)
		l.Traffic = trafficView{TotalIn: s.TotalIn, TotalOut: s.TotalOut, TodayIn: s.TodayIn, TodayOut: s.TodayOut, RateIn: s.RateIn, RateOut: s.RateOut, Open: s.Open}
		if l.Proto == "tcp" {
			l.Established = estab[l.Port]
		}
		l.Blocked = a.fw.isBlocked(l.Proto, l.Port)
	}
	return rows
}

// ── 日志 ─────────────────────────────────────────────────────────────────────

func (a *app) writeLogs(keepDays int) {
	var file *os.File
	var day string
	var w *bufio.Writer
	flush := time.NewTicker(5 * time.Second)
	prune := time.NewTicker(6 * time.Hour)
	a.pruneLogs(keepDays)
	for {
		select {
		case rec := <-a.logCh:
			d := rec.Start.Format("2006-01-02")
			if d != day || file == nil {
				if w != nil {
					_ = w.Flush()
					_ = file.Close()
				}
				f, err := os.OpenFile(filepath.Join(a.logDir, d+".jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
				if err != nil {
					log.Printf("日志：%v", err)
					file, w = nil, nil
					continue
				}
				file, w, day = f, bufio.NewWriter(f), d
			}
			line, _ := json.Marshal(rec)
			_, _ = w.Write(append(line, '\n'))
		case <-flush.C:
			if w != nil {
				_ = w.Flush()
			}
		case <-prune.C:
			a.pruneLogs(keepDays)
		}
	}
}

func (a *app) pruneLogs(keepDays int) {
	cutoff := time.Now().AddDate(0, 0, -keepDays).Format("2006-01-02")
	entries, _ := os.ReadDir(a.logDir)
	for _, e := range entries {
		name := e.Name()
		if strings.HasSuffix(name, ".jsonl") && strings.TrimSuffix(name, ".jsonl") < cutoff {
			_ = os.Remove(filepath.Join(a.logDir, name))
		}
	}
}

// readLog 读某一天某个端口的记录（新的在前，最多 limit 条）。port 为 0 = 全部。
func (a *app) readLog(day, proto string, port uint16, outbound bool, limit int) ([]FlowRecord, error) {
	if _, err := time.Parse("2006-01-02", day); err != nil {
		return nil, errors.New("日期不对")
	}
	f, err := os.Open(filepath.Join(a.logDir, day+".jsonl"))
	if os.IsNotExist(err) {
		return []FlowRecord{}, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []FlowRecord
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	for sc.Scan() {
		var rec FlowRecord
		if json.Unmarshal(sc.Bytes(), &rec) != nil {
			continue
		}
		if rec.Outbound != outbound || (proto != "" && rec.Proto != proto) || (port != 0 && rec.Port != port) {
			continue
		}
		out = append(out, rec)
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	if len(out) > limit {
		out = out[:limit]
	}
	if out == nil {
		out = []FlowRecord{}
	}
	return out, nil
}

// dailyTotals 从日志里算某个端口最近几天每天的流量（工具重启后「今日」从零算，这里补上历史）。
func (a *app) dailyTotals(proto string, port uint16, days int) []map[string]any {
	out := []map[string]any{}
	for i := days - 1; i >= 0; i-- {
		day := time.Now().AddDate(0, 0, -i).Format("2006-01-02")
		recs, _ := a.readLog(day, proto, port, false, 1<<30)
		var in, outB uint64
		for _, r := range recs {
			in += r.In
			outB += r.Out
		}
		out = append(out, map[string]any{"day": day, "in": in, "out": outB, "sessions": len(recs)})
	}
	return out
}

// ── HTTP ─────────────────────────────────────────────────────────────────────

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// routes：只认回环主机名的 Host（挡 DNS 重绑定；端口不管——经 ssh 隧道时本机那头的端口可以不一样），
// 写操作要带 X-PortWatch 头（挡别的网页跨站提交：自定义头要过 CORS 预检，而这里不答预检）。
func (a *app) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; script-src 'self' 'unsafe-inline'; frame-ancestors 'none'")
		_, _ = w.Write(uiHTML)
	})
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "etw": a.etwStatus()})
	})
	mux.HandleFunc("GET /api/state", func(w http.ResponseWriter, r *http.Request) {
		a.mu.RLock()
		invErr, invAt := a.invErr, a.invAt
		a.mu.RUnlock()
		outbound := a.traffic.Outbound()
		if len(outbound) > 120 {
			outbound = outbound[:120]
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"now": time.Now(), "host": a.hostname, "started": a.started,
			"listeners": a.view(), "outbound": outbound,
			"firewall": a.fw.snapshot(), "etw": a.etwStatus(),
			"inventoryError": invErr, "inventoryAt": invAt, "logDropped": a.logDropped,
		})
	})
	mux.HandleFunc("GET /api/port", func(w http.ResponseWriter, r *http.Request) {
		proto, port, ok := protoPort(r)
		if !ok {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "proto / port 不对"})
			return
		}
		d := a.traffic.Detail(proto, port, 120)
		writeJSON(w, http.StatusOK, map[string]any{"detail": d, "daily": a.dailyTotals(proto, port, 7)})
	})
	mux.HandleFunc("GET /api/log", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		day := q.Get("day")
		if day == "" {
			day = time.Now().Format("2006-01-02")
		}
		proto, port, _ := protoPort(r)
		limit, _ := strconv.Atoi(q.Get("limit"))
		if limit <= 0 || limit > 20000 {
			limit = 2000
		}
		recs, err := a.readLog(day, proto, port, q.Get("outbound") == "1", limit)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, recs)
	})
	mux.HandleFunc("POST /api/firewall/enable", func(w http.ResponseWriter, r *http.Request) {
		if err := a.fw.enable(); err != nil {
			writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error(), "firewall": a.fw.snapshot()})
			return
		}
		log.Printf("启用端口开关（防火墙打开，默认放行）")
		writeJSON(w, http.StatusOK, map[string]any{"firewall": a.fw.snapshot()})
	})
	mux.HandleFunc("POST /api/firewall/restore", func(w http.ResponseWriter, r *http.Request) {
		if err := a.fw.restore(); err != nil {
			writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error(), "firewall": a.fw.snapshot()})
			return
		}
		log.Printf("恢复原状（删掉全部端口规则，关闭防火墙）")
		writeJSON(w, http.StatusOK, map[string]any{"firewall": a.fw.snapshot()})
	})
	mux.HandleFunc("POST /api/port/switch", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Proto   string `json:"proto"`
			Port    uint16 `json:"port"`
			Open    bool   `json:"open"`
			Confirm string `json:"confirm"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求不对"})
			return
		}
		if !req.Open {
			if msg := a.lifelineCheck(req.Proto, req.Port, req.Confirm); msg != "" {
				writeJSON(w, http.StatusConflict, map[string]any{"error": msg, "needConfirm": true})
				return
			}
		}
		if err := a.fw.setBlocked(req.Proto, req.Port, !req.Open); err != nil {
			writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error()})
			return
		}
		log.Printf("端口 %s/%d %s", req.Proto, req.Port, map[bool]string{true: "打开", false: "关闭"}[req.Open])
		writeJSON(w, http.StatusOK, map[string]any{"firewall": a.fw.snapshot()})
	})

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		host = strings.Trim(host, "[]")
		if host != "127.0.0.1" && host != "localhost" && host != "::1" {
			http.Error(w, "forbidden host", http.StatusForbidden)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Header.Get("X-PortWatch") != "1" {
			http.Error(w, "missing X-PortWatch header", http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

// lifelineCheck：关管理通道（SSH、远程桌面）要先确认，而且不许把最后一条管理通道也关掉。
func (a *app) lifelineCheck(proto string, port uint16, confirm string) string {
	kp, ok := a.known.ports[knownKey{proto, port}]
	if !ok || !kp.Lifeline {
		return ""
	}
	others := 0
	for k, other := range a.known.ports {
		if !other.Lifeline || (k.proto == proto && k.port == port) {
			continue
		}
		a.mu.RLock()
		listening := a.listening[k]
		a.mu.RUnlock()
		if listening && !a.fw.isBlocked(k.proto, k.port) {
			others++
		}
	}
	if others == 0 {
		return fmt.Sprintf("%s 是现在唯一开着的管理通道，关掉就进不来了，不允许", kp.Name)
	}
	if strings.TrimSpace(confirm) != "关闭" {
		return fmt.Sprintf("%s 是远程管理通道。确定要关，在确认框里输入「关闭」", kp.Name)
	}
	return ""
}

func protoPort(r *http.Request) (string, uint16, bool) {
	q := r.URL.Query()
	proto := strings.ToLower(q.Get("proto"))
	n, err := strconv.ParseUint(q.Get("port"), 10, 16)
	if (proto != "tcp" && proto != "udp") || err != nil || n == 0 {
		return "", 0, false
	}
	return proto, uint16(n), true
}
