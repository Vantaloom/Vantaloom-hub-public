package daemon

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/vantaloom/hub/internal/ops"
	"github.com/vantaloom/hub/internal/updater"
)

const (
	EnvSupervised   = "VANTALOOM_HUB_SUPERVISED"
	EnvRestartCount = "VANTALOOM_HUB_RESTART_COUNT"
	EnvControlToken = "VANTALOOM_HUB_CONTROL_TOKEN"
)

type IdentifyInfo struct {
	Service       string `json:"service"`
	Version       string `json:"version"`
	PID           int    `json:"pid"`
	MgmtPort      int    `json:"mgmtPort"`
	Initialized   bool   `json:"initialized"`
	PublicHost    string `json:"publicHost"`
	PublicPort    int    `json:"publicPort"`
	PublicAddr    string `json:"publicAddr"`
	PublicRunning bool   `json:"publicRunning"`
	StartedAt     string `json:"startedAt"`
}

type DaemonState struct {
	SupervisorPID int       `json:"supervisorPid"`
	WorkerPID     int       `json:"workerPid"`
	MgmtPort      int       `json:"mgmtPort"`
	PublicHost    string    `json:"publicHost,omitempty"`
	PublicPort    int       `json:"publicPort,omitempty"`
	Version       string    `json:"version"`
	StartedAt     time.Time `json:"startedAt"`
	Restarts      int       `json:"restarts"`
	DataDir       string    `json:"dataDir"`
}

type PortAction string

const (
	ActionClean          PortAction = "clean"
	ActionAlreadyRunning PortAction = "already_running"
	ActionReclaimed      PortAction = "reclaimed"
	ActionBackedOff      PortAction = "backed_off"
)

type PortResolution struct {
	Port          int
	BackedOffFrom int
	Action        PortAction
	Identify      *IdentifyInfo
}

type PortProbe struct {
	Occupied bool
	IsHub    bool
	HasOps   bool
	Identify *IdentifyInfo
}

// DefaultDataDir 返回常驻守护模式的默认数据根目录（可通过 VANTALOOM_HUB_HOME 覆盖）。
func DefaultDataDir() string {
	if v := strings.TrimSpace(os.Getenv("VANTALOOM_HUB_HOME")); v != "" {
		abs, err := filepath.Abs(v)
		if err == nil {
			return abs
		}
		return v
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		abs, _ := filepath.Abs(".vantaloom-hub")
		return abs
	}
	return filepath.Join(home, ".vantaloom-hub")
}

func EnsureDataLayout(dataDir string) error {
	for _, sub := range []string{
		dataDir,
		filepath.Join(dataDir, "runtime"),
		filepath.Join(dataDir, "logs"),
		filepath.Join(dataDir, "skills"),
		filepath.Join(dataDir, "plugins"),
	} {
		if err := os.MkdirAll(sub, 0o700); err != nil {
			return err
		}
	}
	return nil
}

func StateFilePath(dataDir string) string {
	return filepath.Join(dataDir, "runtime", "daemon.json")
}

func ControlTokenPath(dataDir string) string {
	return filepath.Join(dataDir, "runtime", "control.tok")
}

func SigningKeyPath(dataDir string) string {
	return filepath.Join(dataDir, "runtime", "signing.tok")
}

func StopSignalPath(dataDir string) string {
	return filepath.Join(dataDir, "runtime", "stop.signal")
}

func LogFilePath(dataDir string) string {
	return filepath.Join(dataDir, "logs", "hub.log")
}

func SupervisorLogPath(dataDir string) string {
	return filepath.Join(dataDir, "logs", "supervisor.log")
}

func ConfigFilePath(dataDir string) string {
	return filepath.Join(dataDir, "hub-config.json")
}

func DBFilePath(dataDir string) string {
	return filepath.Join(dataDir, "hub.db")
}

// LoadOrCreateSigningKey 持久化保存 JWT 与 2FA 密封派生主密钥（0600），确保重启后 2FA 与会话不失效。
func LoadOrCreateSigningKey(dataDir string) (string, error) {
	if envKey := strings.TrimSpace(os.Getenv("HUB_JWT_SECRET")); envKey != "" {
		return envKey, nil
	}
	p := SigningKeyPath(dataDir)
	if raw, err := os.ReadFile(p); err == nil {
		if s := strings.TrimSpace(string(raw)); len(s) >= 32 {
			return s, nil
		}
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return "", err
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	key := hex.EncodeToString(buf)
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, []byte(key+"\n"), 0o600); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, p); err != nil {
		return "", err
	}
	return key, nil
}

func LoadOrCreateControlToken(dataDir string) (string, error) {
	p := ControlTokenPath(dataDir)
	if raw, err := os.ReadFile(p); err == nil {
		if s := strings.TrimSpace(string(raw)); len(s) >= 32 {
			return s, nil
		}
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return "", err
	}
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	tok := hex.EncodeToString(buf)
	if err := os.WriteFile(p, []byte(tok+"\n"), 0o600); err != nil {
		return "", err
	}
	return tok, nil
}

func ReadDaemonState(dataDir string) (*DaemonState, error) {
	raw, err := os.ReadFile(StateFilePath(dataDir))
	if err != nil {
		return nil, err
	}
	var st DaemonState
	if err := json.Unmarshal(raw, &st); err != nil {
		return nil, err
	}
	return &st, nil
}

func WriteDaemonState(dataDir string, st *DaemonState) error {
	if st == nil {
		return nil
	}
	p := StateFilePath(dataDir)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, append(raw, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// ProbePort 检测本机回环端口是否被占用，并识别占用者是否为 Vantaloom Hub。
func ProbePort(port int) PortProbe {
	if !ops.IsLoopbackPortOccupied(port) {
		return PortProbe{Occupied: false}
	}
	client := &http.Client{Timeout: 750 * time.Millisecond}

	// 1. 探测新版内部运维身份接口
	if resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/api/ops/identify", port)); err == nil {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
		_ = resp.Body.Close()
		var id IdentifyInfo
		if resp.StatusCode == http.StatusOK && json.Unmarshal(body, &id) == nil && id.Service == "vantaloom-hub-ops" {
			return PortProbe{
				Occupied: true,
				IsHub:    true,
				HasOps:   true,
				Identify: &id,
			}
		}
	}

	// 2. 探测旧版或对外 Hub /api/health 接口
	if resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/api/health", port)); err == nil {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
		var h map[string]any
		if resp.StatusCode == http.StatusOK && json.Unmarshal(body, &h) == nil && h["service"] == "vantaloom-hub" {
			return PortProbe{
				Occupied: true,
				IsHub:    true,
				HasOps:   false,
				Identify: &IdentifyInfo{Service: "vantaloom-hub", MgmtPort: port},
			}
		}
	}

	return PortProbe{Occupied: true, IsHub: false}
}

// ResolveMgmtPort 实现端口冲突策略：
//   - 未被占用 -> 直接使用
//   - 被占用且确认为 Vantaloom Hub -> 若已健康运行则直接复用汇报状态；若要求接管/重启或为旧版残留则优雅停止并回收端口
//   - 被占用且不是 Vantaloom Hub -> 自动向后顺延避退至空闲端口
func ResolveMgmtPort(requestedPort int, dataDir string, reclaimHub bool) (PortResolution, error) {
	if requestedPort <= 0 || requestedPort > 65535 {
		requestedPort = ops.DefaultOpsPort
	}

	// 若当前 dataDir 已有避退运行的常驻实例且未指定强制换端口，先核查存量实例
	if existingState, err := ReadDaemonState(dataDir); err == nil && existingState.MgmtPort > 0 && existingState.MgmtPort != requestedPort {
		if existingProbe := ProbePort(existingState.MgmtPort); existingProbe.Occupied && existingProbe.IsHub {
			if reclaimHub {
				_ = StopRunningDaemon(dataDir)
			} else if requestedPort == ops.DefaultOpsPort && existingProbe.HasOps {
				// 默认端口曾因占用避退过：若现在默认端口仍被外部程序占用，直接附着已有实例
				defProbe := ProbePort(requestedPort)
				if defProbe.Occupied && !defProbe.IsHub {
					return PortResolution{
						Port:          existingState.MgmtPort,
						BackedOffFrom: requestedPort,
						Action:        ActionAlreadyRunning,
						Identify:      existingProbe.Identify,
					}, nil
				}
			}
		}
	}

	probe := ProbePort(requestedPort)
	if !probe.Occupied {
		return PortResolution{Port: requestedPort, Action: ActionClean}, nil
	}

	if probe.IsHub {
		if !reclaimHub && probe.HasOps && probe.Identify != nil {
			return PortResolution{
				Port:     requestedPort,
				Action:   ActionAlreadyRunning,
				Identify: probe.Identify,
			}, nil
		}
		// 回收旧 Hub / 重启接管该端口
		_ = stopHubOnPort(requestedPort, dataDir, probe.Identify)
		deadline := time.Now().Add(4 * time.Second)
		for time.Now().Before(deadline) {
			if !ops.IsLoopbackPortOccupied(requestedPort) {
				return PortResolution{Port: requestedPort, Action: ActionReclaimed}, nil
			}
			time.Sleep(120 * time.Millisecond)
		}
	}

	// 占用者不是 Vantaloom Hub（或旧进程仍未释放） -> 自动向后顺延避退
	for delta := 1; delta <= 100; delta++ {
		cand := requestedPort + delta
		if cand > 65535 {
			break
		}
		p := ProbePort(cand)
		if !p.Occupied {
			return PortResolution{
				Port:          cand,
				BackedOffFrom: requestedPort,
				Action:        ActionBackedOff,
			}, nil
		}
		if p.IsHub && p.HasOps && !reclaimHub {
			if st, err := ReadDaemonState(dataDir); err == nil && st.MgmtPort == cand {
				return PortResolution{
					Port:          cand,
					BackedOffFrom: requestedPort,
					Action:        ActionAlreadyRunning,
					Identify:      p.Identify,
				}, nil
			}
		}
	}
	return PortResolution{}, fmt.Errorf("端口 %d 及其后续 100 个候选端口均不可用", requestedPort)
}

func stopHubOnPort(port int, dataDir string, id *IdentifyInfo) error {
	_ = StopRunningDaemon(dataDir)
	if tokRaw, err := os.ReadFile(ControlTokenPath(dataDir)); err == nil {
		tok := strings.TrimSpace(string(tokRaw))
		if tok != "" {
			_ = sendControlStop(port, tok, false)
		}
	}
	if id != nil && id.PID > 0 && id.PID != os.Getpid() && IsProcessAlive(id.PID) {
		_ = KillProcessHard(id.PID)
	}
	return nil
}

func sendControlStop(mgmtPort int, controlToken string, restart bool) error {
	body, _ := json.Marshal(map[string]bool{"restart": restart})
	req, err := http.NewRequest(
		http.MethodPost,
		fmt.Sprintf("http://127.0.0.1:%d/api/ops/control/stop", mgmtPort),
		bytes.NewReader(body),
	)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Vantaloom-Control-Token", controlToken)
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	_ = resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("control stop HTTP %d", resp.StatusCode)
	}
	return nil
}

// StopRunningDaemon 优雅关停指定 dataDir 下的常驻守护进程与工作子进程。
func StopRunningDaemon(dataDir string) error {
	if err := os.MkdirAll(filepath.Join(dataDir, "runtime"), 0o700); err == nil {
		_ = os.WriteFile(StopSignalPath(dataDir), []byte(time.Now().UTC().Format(time.RFC3339)+"\n"), 0o600)
	}

	st, err := ReadDaemonState(dataDir)
	if err != nil {
		return nil
	}
	if tokRaw, terr := os.ReadFile(ControlTokenPath(dataDir)); terr == nil && st.MgmtPort > 0 {
		_ = sendControlStop(st.MgmtPort, strings.TrimSpace(string(tokRaw)), false)
	}

	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		supAlive := st.SupervisorPID > 0 && IsProcessAlive(st.SupervisorPID)
		wrkAlive := st.WorkerPID > 0 && IsProcessAlive(st.WorkerPID)
		if !supAlive && !wrkAlive {
			_ = os.Remove(StateFilePath(dataDir))
			return nil
		}
		time.Sleep(120 * time.Millisecond)
	}

	if st.WorkerPID > 0 && st.WorkerPID != os.Getpid() && IsProcessAlive(st.WorkerPID) {
		_ = KillProcessHard(st.WorkerPID)
	}
	if st.SupervisorPID > 0 && st.SupervisorPID != os.Getpid() && IsProcessAlive(st.SupervisorPID) {
		_ = KillProcessHard(st.SupervisorPID)
	}
	_ = os.Remove(StateFilePath(dataDir))
	return nil
}

// StartBackgroundDaemon 在后台拉起无窗口常驻看门狗守护进程，并等待内部运维端口就绪。
func StartBackgroundDaemon(exePath string, dataDir string, mgmtPort int, extraArgs []string) (*IdentifyInfo, error) {
	if err := EnsureDataLayout(dataDir); err != nil {
		return nil, err
	}
	_ = os.Remove(StopSignalPath(dataDir))
	if _, err := LoadOrCreateSigningKey(dataDir); err != nil {
		return nil, err
	}
	if _, err := LoadOrCreateControlToken(dataDir); err != nil {
		return nil, err
	}

	args := []string{
		"__supervise",
		"--data-dir", dataDir,
		"--port", strconv.Itoa(mgmtPort),
	}
	args = append(args, extraArgs...)

	supPID, err := SpawnDetached(exePath, args, os.Environ(), dataDir, SupervisorLogPath(dataDir))
	if err != nil {
		return nil, fmt.Errorf("启动后台常驻守护进程失败: %w", err)
	}

	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		probe := ProbePort(mgmtPort)
		if probe.Occupied && probe.IsHub && probe.Identify != nil {
			return probe.Identify, nil
		}
		if !IsProcessAlive(supPID) {
			break
		}
		time.Sleep(150 * time.Millisecond)
	}
	return nil, fmt.Errorf("等待 Hub 守护进程就绪超时（请检查日志 %s）", LogFilePath(dataDir))
}

// RunSupervisor 是常驻服务器看门狗循环：
//   - 管理轮转日志 (10 MiB × 5)
//   - 捕获子进程崩溃并按指数退避 (1s..30s) 无限自愈拉起
//   - 收到自更新退出码 (42) 时零延迟切换至磁盘新二进制
//   - 每 15 秒对内部环回端口做死锁探活，连续 4 次超时自动回收卡死子进程
func RunSupervisor(dataDir string, mgmtPort int, passThroughArgs []string) error {
	if err := EnsureDataLayout(dataDir); err != nil {
		return err
	}
	_ = os.Remove(StopSignalPath(dataDir))

	rotLog, err := NewRotatingFileWriter(LogFilePath(dataDir), 10<<20, 5)
	if err != nil {
		return err
	}
	defer rotLog.Close()

	logger := log.New(rotLog, "[watchdog] ", log.LstdFlags)
	ctrlToken, err := LoadOrCreateControlToken(dataDir)
	if err != nil {
		return err
	}
	if _, err := LoadOrCreateSigningKey(dataDir); err != nil {
		return err
	}

	sigCh := make(chan os.Signal, 2)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	restarts := 0
	backoffSteps := []time.Duration{
		1 * time.Second,
		2 * time.Second,
		4 * time.Second,
		8 * time.Second,
		15 * time.Second,
		30 * time.Second,
	}
	consecutiveFastCrashes := 0

	for {
		if isStopRequested(dataDir) {
			logger.Printf("stop signal detected before spawn; exiting cleanly")
			_ = os.Remove(StateFilePath(dataDir))
			return nil
		}

		exePath, err := os.Executable()
		if err != nil {
			logger.Printf("os.Executable failed: %v", err)
			time.Sleep(2 * time.Second)
			continue
		}

		workerArgs := []string{
			"__serve",
			"--data-dir", dataDir,
			"--port", strconv.Itoa(mgmtPort),
		}
		workerArgs = append(workerArgs, passThroughArgs...)

		cmd := exec.Command(exePath, workerArgs...)
		cmd.Dir = dataDir
		cmd.Stdout = rotLog
		cmd.Stderr = rotLog
		cmd.Env = append(os.Environ(),
			EnvSupervised+"=1",
			EnvRestartCount+"="+strconv.Itoa(restarts),
			EnvControlToken+"="+ctrlToken,
		)
		configureWorkerCmd(cmd)

		spawnedAt := time.Now().UTC()
		if err := cmd.Start(); err != nil {
			logger.Printf("failed to start hub worker: %v", err)
			time.Sleep(3 * time.Second)
			restarts++
			continue
		}

		workerPID := cmd.Process.Pid
		logger.Printf("started hub worker pid=%d mgmt=127.0.0.1:%d restarts=%d", workerPID, mgmtPort, restarts)
		_ = WriteDaemonState(dataDir, &DaemonState{
			SupervisorPID: os.Getpid(),
			WorkerPID:     workerPID,
			MgmtPort:      mgmtPort,
			Version:       updater.NormalizeVersion(updater.Version),
			StartedAt:     spawnedAt,
			Restarts:      restarts,
			DataDir:       dataDir,
		})

		waitCh := make(chan error, 1)
		go func() {
			waitCh <- cmd.Wait()
		}()

		// 主动死锁探活协程（启动 20s 宽限期后每 15s 探测一次，连续 4 次失败判定假死并回收）
		probeCtx, probeCancel := context.WithCancel(context.Background())
		go runLivenessProbe(probeCtx, logger, mgmtPort, workerPID, dataDir)

		var waitErr error
		select {
		case sig := <-sigCh:
			logger.Printf("received OS signal %v; stopping worker pid=%d", sig, workerPID)
			probeCancel()
			_ = sendControlStop(mgmtPort, ctrlToken, false)
			select {
			case <-waitCh:
			case <-time.After(3 * time.Second):
				_ = KillProcessHard(workerPID)
				<-waitCh
			}
			_ = os.Remove(StateFilePath(dataDir))
			return nil

		case waitErr = <-waitCh:
			probeCancel()
		}

		exitCode := 0
		if waitErr != nil {
			var exitErr *exec.ExitError
			if errors.As(waitErr, &exitErr) {
				exitCode = exitErr.ExitCode()
			} else {
				exitCode = 1
			}
		}

		if isStopRequested(dataDir) || exitCode == 0 {
			logger.Printf("worker pid=%d exited cleanly (code=%d); supervisor shutting down", workerPID, exitCode)
			_ = os.Remove(StateFilePath(dataDir))
			_ = os.Remove(StopSignalPath(dataDir))
			return nil
		}

		restarts++
		if exitCode == updater.ExitCodeUpdateRestart {
			logger.Printf("worker requested immediate restart (code=%d, self-update/rebind); respawning now", exitCode)
			consecutiveFastCrashes = 0
			continue
		}

		if time.Since(spawnedAt) >= 60*time.Second {
			consecutiveFastCrashes = 0
		} else {
			consecutiveFastCrashes++
		}
		idx := consecutiveFastCrashes - 1
		if idx < 0 {
			idx = 0
		}
		if idx >= len(backoffSteps) {
			idx = len(backoffSteps) - 1
		}
		delay := backoffSteps[idx]
		logger.Printf("worker pid=%d exited unexpectedly (code=%d, err=%v); restarting in %s (restart #%d)", workerPID, exitCode, waitErr, delay, restarts)

		select {
		case sig := <-sigCh:
			logger.Printf("received OS signal %v during backoff; exiting", sig)
			_ = os.Remove(StateFilePath(dataDir))
			return nil
		case <-time.After(delay):
		}
	}
}

func isStopRequested(dataDir string) bool {
	_, err := os.Stat(StopSignalPath(dataDir))
	return err == nil
}

func runLivenessProbe(ctx context.Context, logger *log.Logger, mgmtPort int, workerPID int, dataDir string) {
	select {
	case <-ctx.Done():
		return
	case <-time.After(20 * time.Second):
	}

	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	client := &http.Client{Timeout: 3 * time.Second}
	failures := 0

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if isStopRequested(dataDir) {
				return
			}
			resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/api/ops/identify", mgmtPort))
			if err == nil {
				_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
				_ = resp.Body.Close()
				if resp.StatusCode == http.StatusOK {
					failures = 0
					continue
				}
			}
			failures++
			if failures >= 4 {
				logger.Printf("liveness probe failed 4 consecutive times on 127.0.0.1:%d; recycling hung worker pid=%d", mgmtPort, workerPID)
				_ = KillProcessHard(workerPID)
				return
			}
		}
	}
}

// InstallBootService 注册跨平台开机自启服务（Linux systemd / macOS launchd / Windows Scheduled Task）。
func InstallBootService(exePath, dataDir string, mgmtPort int) (string, error) {
	exePath, err := filepath.Abs(exePath)
	if err != nil {
		return "", err
	}
	dataDir, err = filepath.Abs(dataDir)
	if err != nil {
		return "", err
	}
	if mgmtPort <= 0 {
		mgmtPort = ops.DefaultOpsPort
	}

	switch runtime.GOOS {
	case "linux":
		unit := fmt.Sprintf(`[Unit]
Description=Vantaloom Hub Coordination Server
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
ExecStart=%s start --foreground --port %d --data-dir %s
Restart=always
RestartSec=3
LimitNOFILE=65535
WorkingDirectory=%s

[Install]
WantedBy=multi-user.target
`, exePath, mgmtPort, dataDir, dataDir)
		unitPath := "/etc/systemd/system/vantaloom-hub.service"
		isUser := os.Geteuid() != 0
		if isUser {
			home, _ := os.UserHomeDir()
			unitPath = filepath.Join(home, ".config", "systemd", "user", "vantaloom-hub.service")
		}
		if err := os.MkdirAll(filepath.Dir(unitPath), 0o755); err != nil {
			return "", err
		}
		if err := os.WriteFile(unitPath, []byte(unit), 0o644); err != nil {
			return "", err
		}
		sysArgs := []string{"daemon-reload"}
		enableArgs := []string{"enable", "--now", "vantaloom-hub.service"}
		if isUser {
			sysArgs = append([]string{"--user"}, sysArgs...)
			enableArgs = append([]string{"--user"}, enableArgs...)
		}
		_ = exec.Command("systemctl", sysArgs...).Run()
		if out, err := exec.Command("systemctl", enableArgs...).CombinedOutput(); err != nil {
			return unitPath, fmt.Errorf("写入 %s 成功，但启用 systemd 失败: %v (%s)", unitPath, err, strings.TrimSpace(string(out)))
		}
		return unitPath, nil

	case "darwin":
		home, _ := os.UserHomeDir()
		plistPath := filepath.Join(home, "Library", "LaunchAgents", "dev.vantaloom.hub.plist")
		plist := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>
  <string>dev.vantaloom.hub</string>
  <key>ProgramArguments</key>
  <array>
    <string>%s</string>
    <string>start</string>
    <string>--foreground</string>
    <string>--port</string>
    <string>%d</string>
    <string>--data-dir</string>
    <string>%s</string>
  </array>
  <key>RunAtLoad</key>
  <true/>
  <key>KeepAlive</key>
  <true/>
  <key>WorkingDirectory</key>
  <string>%s</string>
</dict>
</plist>
`, exePath, mgmtPort, dataDir, dataDir)
		if err := os.MkdirAll(filepath.Dir(plistPath), 0o755); err != nil {
			return "", err
		}
		if err := os.WriteFile(plistPath, []byte(plist), 0o644); err != nil {
			return "", err
		}
		_ = exec.Command("launchctl", "unload", plistPath).Run()
		if out, err := exec.Command("launchctl", "load", "-w", plistPath).CombinedOutput(); err != nil {
			return plistPath, fmt.Errorf("launchctl load 失败: %v (%s)", err, strings.TrimSpace(string(out)))
		}
		return plistPath, nil

	case "windows":
		taskCmd := fmt.Sprintf(`"%s" start --port %d --data-dir "%s"`, exePath, mgmtPort, dataDir)
		out, err := exec.Command("schtasks", "/Create", "/TN", "VantaloomHub", "/TR", taskCmd, "/SC", "ONLOGON", "/F").CombinedOutput()
		if err != nil {
			return "", fmt.Errorf("注册计划任务失败: %v (%s)", err, strings.TrimSpace(string(out)))
		}
		return "ScheduledTask:VantaloomHub", nil

	default:
		return "", fmt.Errorf("当前操作系统 %s 暂不支持自动注册服务", runtime.GOOS)
	}
}

func UninstallBootService() error {
	switch runtime.GOOS {
	case "linux":
		if os.Geteuid() == 0 {
			_ = exec.Command("systemctl", "disable", "--now", "vantaloom-hub.service").Run()
			_ = os.Remove("/etc/systemd/system/vantaloom-hub.service")
			_ = exec.Command("systemctl", "daemon-reload").Run()
		} else {
			home, _ := os.UserHomeDir()
			_ = exec.Command("systemctl", "--user", "disable", "--now", "vantaloom-hub.service").Run()
			_ = os.Remove(filepath.Join(home, ".config", "systemd", "user", "vantaloom-hub.service"))
			_ = exec.Command("systemctl", "--user", "daemon-reload").Run()
		}
		return nil
	case "darwin":
		home, _ := os.UserHomeDir()
		plistPath := filepath.Join(home, "Library", "LaunchAgents", "dev.vantaloom.hub.plist")
		_ = exec.Command("launchctl", "unload", "-w", plistPath).Run()
		_ = os.Remove(plistPath)
		return nil
	case "windows":
		_, _ = exec.Command("schtasks", "/Delete", "/TN", "VantaloomHub", "/F").CombinedOutput()
		return nil
	default:
		return nil
	}
}
