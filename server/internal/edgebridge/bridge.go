package edgebridge

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/vantaloom/hub/internal/netstats"
)

const (
	ModeOff     = "off"
	ModeProbe   = "probe"
	ModeManaged = "managed"

	DefaultBasePort = 17850
	DefaultLanes    = 4
)

var (
	validSSHUserRe = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
	validSSHHostRe = regexp.MustCompile(`^[A-Za-z0-9.-]+$`)
)

// Config 描述香港/境外跳板多车道 Cloudflare 边缘加速桥配置（私钥不存于此结构体，由 Ops 层 AES-GCM 密封入库）。
type Config struct {
	Mode          string `json:"mode"`                    // "off" | "probe" | "managed"
	JumpTarget    string `json:"jumpTarget,omitempty"`    // 如 root@hk.example.com:22
	BasePort      int    `json:"basePort,omitempty"`      // 默认 17850（占用 17851..17858）
	Lanes         int    `json:"lanes,omitempty"`         // 默认 4（每车道 2 个边缘端口）
	KnownHostLine string `json:"knownHostLine,omitempty"` // 可选固定服务端公钥行；填写后启用 StrictHostKeyChecking=yes
}

func DefaultConfig() Config {
	return Config{
		Mode:     ModeOff,
		BasePort: DefaultBasePort,
		Lanes:    DefaultLanes,
	}
}

func (c *Config) Normalize() {
	switch strings.ToLower(strings.TrimSpace(c.Mode)) {
	case ModeProbe:
		c.Mode = ModeProbe
	case ModeManaged:
		c.Mode = ModeManaged
	default:
		c.Mode = ModeOff
	}
	c.JumpTarget = strings.TrimSpace(c.JumpTarget)
	if c.BasePort < 1024 || c.BasePort > 65000 {
		c.BasePort = DefaultBasePort
	}
	if c.Lanes < 1 {
		c.Lanes = DefaultLanes
	}
	if c.Lanes > 8 {
		c.Lanes = 8
	}
	c.KnownHostLine = strings.TrimSpace(c.KnownHostLine)
}

// ParseJumpTarget 严格按 fail-closed 校验并拆解跳板机地址（拒绝任何以 '-' 开头的参数注入或特殊字符）。
func ParseJumpTarget(raw string) (userHost string, port int, err error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", 0, errors.New("跳板机地址不能为空")
	}
	if strings.HasPrefix(raw, "-") || strings.ContainsAny(raw, " \t\r\n;|&`$'\"\\/") {
		return "", 0, errors.New("跳板机地址包含非法字符")
	}

	user := "root"
	hostPort := raw
	if at := strings.IndexByte(raw, '@'); at >= 0 {
		if strings.Count(raw, "@") > 1 {
			return "", 0, errors.New("跳板机地址格式无效")
		}
		user = raw[:at]
		hostPort = raw[at+1:]
	}
	if user == "" || strings.HasPrefix(user, "-") || !validSSHUserRe.MatchString(user) {
		return "", 0, errors.New("跳板机用户名不合法")
	}

	host := hostPort
	port = 22
	if colon := strings.LastIndexByte(hostPort, ':'); colon >= 0 {
		host = hostPort[:colon]
		pStr := hostPort[colon+1:]
		p, perr := strconv.Atoi(pStr)
		if perr != nil || p < 1 || p > 65535 {
			return "", 0, errors.New("跳板机 SSH 端口无效")
		}
		port = p
	}
	if host == "" || strings.HasPrefix(host, "-") || !validSSHHostRe.MatchString(host) {
		return "", 0, errors.New("跳板机主机名或 IP 不合法")
	}
	return user + "@" + host, port, nil
}

type LaneStatus struct {
	Lane      int    `json:"lane"`
	Ports     []int  `json:"ports"`
	Online    bool   `json:"online"`
	PID       int    `json:"pid,omitempty"`
	UptimeSec int64  `json:"uptimeSec,omitempty"`
	Restarts  int    `json:"restarts,omitempty"`
	LastError string `json:"lastError,omitempty"`
}

type Status struct {
	Mode               string       `json:"mode"`
	JumpTarget         string       `json:"jumpTarget,omitempty"`
	BasePort           int          `json:"basePort"`
	Lanes              int          `json:"lanes"`
	HasPrivateKey      bool         `json:"hasPrivateKey"`
	OnlineLanes        int          `json:"onlineLanes"`
	TotalRestarts      int          `json:"totalRestarts"`
	CloudflaredReady   bool         `json:"cloudflaredReady"`
	CloudflaredCommand string       `json:"cloudflaredCommand"`
	CheckedAt          string       `json:"checkedAt,omitempty"`
	LaneItems          []LaneStatus `json:"laneItems"`
}

type laneRuntime struct {
	cmd       *exec.Cmd
	pid       int
	startedAt time.Time
	restarts  int
	delaySec  int
	nextTry   time.Time
	lastErr   string
	wasOnline bool
	stderrBuf tailBuffer
}

type tailBuffer struct {
	mu  sync.Mutex
	buf []byte
}

func (b *tailBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.buf = append(b.buf, p...)
	if len(b.buf) > 1024 {
		b.buf = append([]byte(nil), b.buf[len(b.buf)-1024:]...)
	}
	return len(p), nil
}

func (b *tailBuffer) Reset() {
	b.mu.Lock()
	b.buf = b.buf[:0]
	b.mu.Unlock()
}

func (b *tailBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	s := strings.TrimSpace(string(bytes.ReplaceAll(b.buf, []byte("\r"), nil)))
	lines := strings.Split(s, "\n")
	if len(lines) > 2 {
		lines = lines[len(lines)-2:]
	}
	return strings.Join(lines, " | ")
}

type Options struct {
	RootDir       string
	InitialConfig Config
	PrivateKeyPEM string
	Stats         *netstats.Tracker
}

type Service struct {
	rootDir string
	stats   *netstats.Tracker

	mu            sync.Mutex
	cfg           Config
	privateKeyPEM string
	lanes         []*laneRuntime
	checkedAt     time.Time
	cfReady       bool
	wakeCh        chan struct{}
}

func NewService(opts Options) (*Service, error) {
	cfg := opts.InitialConfig
	cfg.Normalize()
	if opts.RootDir != "" {
		if err := os.MkdirAll(opts.RootDir, 0o700); err != nil {
			return nil, err
		}
	}
	s := &Service{
		rootDir:       opts.RootDir,
		stats:         opts.Stats,
		cfg:           cfg,
		privateKeyPEM: strings.TrimSpace(opts.PrivateKeyPEM),
		wakeCh:        make(chan struct{}, 1),
	}
	s.rebuildLanesLocked()
	return s, nil
}

// DetectExternalProbeOnBoot 检测本机 127.0.0.1:17851 是否已有外部边缘隧道转发进程在跑（如系统级计划任务）。
func DetectExternalProbeOnBoot(basePort int) bool {
	if basePort <= 0 {
		basePort = DefaultBasePort
	}
	return probeLocalTCP(basePort+1, 200*time.Millisecond)
}

func (s *Service) rebuildLanesLocked() {
	s.stopManagedProcsLocked()
	s.lanes = make([]*laneRuntime, s.cfg.Lanes)
	for i := 0; i < s.cfg.Lanes; i++ {
		s.lanes[i] = &laneRuntime{delaySec: 3}
	}
}

func (s *Service) stopManagedProcsLocked() {
	for _, ln := range s.lanes {
		if ln != nil && ln.cmd != nil && ln.cmd.Process != nil {
			_ = ln.cmd.Process.Kill()
			ln.cmd = nil
			ln.pid = 0
		}
	}
}

func (s *Service) UpdateConfig(next Config, nextKeyPEM *string) error {
	next.Normalize()
	s.mu.Lock()
	newKey := s.privateKeyPEM
	if nextKeyPEM != nil {
		newKey = strings.TrimSpace(*nextKeyPEM)
	}
	if next.Mode == ModeManaged {
		if _, _, err := ParseJumpTarget(next.JumpTarget); err != nil {
			s.mu.Unlock()
			return err
		}
		if newKey == "" {
			s.mu.Unlock()
			return errors.New("启用内置多车道 SSH 守护需要先填写专用 SSH 私钥")
		}
		if !strings.Contains(newKey, "PRIVATE KEY") {
			s.mu.Unlock()
			return errors.New("SSH 私钥格式无效（需要标准 PEM OpenSSH/PKCS#8 私钥）")
		}
	}
	needRebuild := s.cfg.Mode != next.Mode ||
		s.cfg.JumpTarget != next.JumpTarget ||
		s.cfg.BasePort != next.BasePort ||
		s.cfg.Lanes != next.Lanes ||
		s.cfg.KnownHostLine != next.KnownHostLine ||
		s.privateKeyPEM != newKey

	s.cfg = next
	s.privateKeyPEM = newKey
	if needRebuild {
		s.rebuildLanesLocked()
	}
	s.mu.Unlock()

	select {
	case s.wakeCh <- struct{}{}:
	default:
	}
	return nil
}

func (s *Service) Start(ctx context.Context) {
	s.tick(ctx)
	ticker := time.NewTicker(4 * time.Second)
	defer ticker.Stop()
	defer func() {
		s.mu.Lock()
		s.stopManagedProcsLocked()
		s.mu.Unlock()
	}()
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.wakeCh:
			s.tick(ctx)
		case <-ticker.C:
			s.tick(ctx)
		}
	}
}

func (s *Service) tick(ctx context.Context) {
	s.mu.Lock()
	mode := s.cfg.Mode
	basePort := s.cfg.BasePort
	laneCount := s.cfg.Lanes
	jumpTarget := s.cfg.JumpTarget
	knownHost := s.cfg.KnownHostLine
	keyPEM := s.privateKeyPEM
	s.mu.Unlock()

	if mode == ModeOff {
		return
	}

	cfReady := probeCloudflaredReady()

	if mode == ModeManaged {
		s.maintainManagedLanes(ctx, jumpTarget, basePort, laneCount, knownHost, keyPEM)
	}

	onlineFlags := make([]bool, laneCount)
	for i := 0; i < laneCount; i++ {
		p1 := basePort + i*2 + 1
		p2 := basePort + i*2 + 2
		onlineFlags[i] = probeLocalTCP(p1, 250*time.Millisecond) && probeLocalTCP(p2, 250*time.Millisecond)
	}

	now := time.Now().UTC()
	s.mu.Lock()
	s.checkedAt = now
	s.cfReady = cfReady
	for i := 0; i < len(s.lanes) && i < len(onlineFlags); i++ {
		prev := s.lanes[i].wasOnline
		cur := onlineFlags[i]
		s.lanes[i].wasOnline = cur
		if prev && !cur && s.stats != nil {
			s.stats.RecordAnomaly("", "net_edge_lane_down", fmt.Sprintf("edge-lane-%d", i+1),
				fmt.Sprintf("香港/境外边缘隧道车道 #%d (127.0.0.1:%d/%d) 探活中断", i+1, basePort+i*2+1, basePort+i*2+2))
		}
	}
	s.mu.Unlock()
}

func (s *Service) maintainManagedLanes(ctx context.Context, jumpTarget string, basePort, laneCount int, knownHost, keyPEM string) {
	userHost, sshPort, err := ParseJumpTarget(jumpTarget)
	if err != nil || keyPEM == "" || s.rootDir == "" {
		return
	}
	keyFile := filepath.Join(s.rootDir, "id_ed25519")
	normalizedKey := strings.ReplaceAll(strings.TrimSpace(keyPEM), "\r\n", "\n") + "\n"
	if err := os.WriteFile(keyFile, []byte(normalizedKey), 0o600); err != nil {
		return
	}
	knownHostsFile := filepath.Join(s.rootDir, "known_hosts")
	strictCheck := "accept-new"
	if knownHost != "" {
		_ = os.WriteFile(knownHostsFile, []byte(knownHost+"\n"), 0o600)
		strictCheck = "yes"
	}

	sshBin := resolveSSHBinary()
	now := time.Now()

	s.mu.Lock()
	defer s.mu.Unlock()

	for lane := 0; lane < len(s.lanes) && lane < laneCount; lane++ {
		rt := s.lanes[lane]
		if rt.cmd != nil && rt.cmd.ProcessState == nil {
			continue
		}
		if rt.cmd != nil && rt.cmd.ProcessState != nil {
			uptime := now.Sub(rt.startedAt)
			errMsg := rt.stderrBuf.String()
			rt.lastErr = errMsg
			rt.restarts++
			if uptime >= 2*time.Minute {
				rt.delaySec = 3
			} else {
				rt.delaySec *= 2
				if rt.delaySec > 60 {
					rt.delaySec = 60
				}
			}
			rt.nextTry = now.Add(time.Duration(rt.delaySec) * time.Second)
			rt.cmd = nil
			rt.pid = 0
			if s.stats != nil {
				detail := fmt.Sprintf("SSH 边缘车道 #%d 退出（存活 %ds），%ds 后重连", lane+1, int(uptime.Seconds()), rt.delaySec)
				if errMsg != "" {
					detail += ": " + errMsg
				}
				s.stats.RecordAnomaly("", "net_edge_ssh_exit", fmt.Sprintf("edge-lane-%d", lane+1), detail)
			}
		}
		if now.Before(rt.nextTry) {
			continue
		}

		p1 := basePort + lane*2 + 1
		p2 := basePort + lane*2 + 2
		args := []string{
			"-F", "none",
			"-N",
			"-p", strconv.Itoa(sshPort),
			"-i", keyFile,
			"-o", "IdentitiesOnly=yes",
			"-o", "BatchMode=yes",
			"-o", "UserKnownHostsFile=" + knownHostsFile,
			"-o", "StrictHostKeyChecking=" + strictCheck,
			"-o", "ExitOnForwardFailure=yes",
			"-o", "ServerAliveInterval=15",
			"-o", "ServerAliveCountMax=3",
			"-o", "ConnectTimeout=15",
			"-L", fmt.Sprintf("127.0.0.1:%d:region1.v2.argotunnel.com:7844", p1),
			"-L", fmt.Sprintf("127.0.0.1:%d:region2.v2.argotunnel.com:7844", p2),
			userHost,
		}
		rt.stderrBuf.Reset()
		cmd := exec.CommandContext(ctx, sshBin, args...)
		cmd.Stderr = &rt.stderrBuf
		if err := cmd.Start(); err != nil {
			rt.lastErr = err.Error()
			rt.restarts++
			rt.nextTry = now.Add(10 * time.Second)
			if s.stats != nil {
				s.stats.RecordAnomaly("", "net_edge_ssh_start_failed", fmt.Sprintf("edge-lane-%d", lane+1), "启动 ssh 失败: "+err.Error())
			}
			continue
		}
		rt.cmd = cmd
		rt.pid = cmd.Process.Pid
		rt.startedAt = now
		go func(c *exec.Cmd) {
			_ = c.Wait()
		}(cmd)
	}
}

func resolveSSHBinary() string {
	if runtime.GOOS == "windows" {
		const winOpenSSH = `C:\Program Files\OpenSSH-Win64\ssh.exe`
		if _, err := os.Stat(winOpenSSH); err == nil {
			return winOpenSSH
		}
	}
	return "ssh"
}

func probeLocalTCP(port int, timeout time.Duration) bool {
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), timeout)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

func probeCloudflaredReady() bool {
	cli := &http.Client{Timeout: 350 * time.Millisecond}
	resp, err := cli.Get("http://127.0.0.1:20241/ready")
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode >= 200 && resp.StatusCode < 300
}

func BuildCloudflaredCommand(basePort, lanes int) string {
	if basePort <= 0 {
		basePort = DefaultBasePort
	}
	if lanes <= 0 {
		lanes = DefaultLanes
	}
	var parts []string
	parts = append(parts, "cloudflared tunnel --protocol http2")
	for i := 1; i <= lanes*2; i++ {
		parts = append(parts, fmt.Sprintf("--edge 127.0.0.1:%d", basePort+i))
	}
	parts = append(parts, "run --token <CLOUDFLARE_TUNNEL_TOKEN>")
	return strings.Join(parts, " ")
}

func (s *Service) Status() Status {
	s.mu.Lock()
	cfg := s.cfg
	hasKey := s.privateKeyPEM != ""
	checked := s.checkedAt
	cfReady := s.cfReady
	items := make([]LaneStatus, len(s.lanes))
	onlineCount := 0
	totalRestarts := 0
	now := time.Now()
	for i, rt := range s.lanes {
		p1 := cfg.BasePort + i*2 + 1
		p2 := cfg.BasePort + i*2 + 2
		online := rt.wasOnline
		if cfg.Mode != ModeOff && checked.IsZero() {
			online = probeLocalTCP(p1, 150*time.Millisecond) && probeLocalTCP(p2, 150*time.Millisecond)
		}
		if online {
			onlineCount++
		}
		totalRestarts += rt.restarts
		var up int64
		if rt.pid > 0 && !rt.startedAt.IsZero() {
			up = int64(now.Sub(rt.startedAt).Seconds())
		}
		items[i] = LaneStatus{
			Lane:      i + 1,
			Ports:     []int{p1, p2},
			Online:    online,
			PID:       rt.pid,
			UptimeSec: up,
			Restarts:  rt.restarts,
			LastError: rt.lastErr,
		}
	}
	s.mu.Unlock()

	checkedStr := ""
	if !checked.IsZero() {
		checkedStr = checked.Format(time.RFC3339)
	}
	return Status{
		Mode:               cfg.Mode,
		JumpTarget:         cfg.JumpTarget,
		BasePort:           cfg.BasePort,
		Lanes:              cfg.Lanes,
		HasPrivateKey:      hasKey,
		OnlineLanes:        onlineCount,
		TotalRestarts:      totalRestarts,
		CloudflaredReady:   cfReady,
		CloudflaredCommand: BuildCloudflaredCommand(cfg.BasePort, cfg.Lanes),
		CheckedAt:          checkedStr,
		LaneItems:          items,
	}
}
