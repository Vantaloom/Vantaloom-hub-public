package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/vantaloom/hub/internal/daemon"
	"github.com/vantaloom/hub/internal/ops"
	"github.com/vantaloom/hub/internal/updater"
)

func shouldUseLegacyFlagMode(args []string) bool {
	if len(args) > 0 {
		switch strings.ToLower(strings.TrimSpace(args[0])) {
		case "start", "stop", "restart", "status", "logs", "update", "reset-2fa", "service",
			"version", "--version", "-v", "help", "--help", "-h", "__supervise", "__serve":
			return false
		}
	}
	for _, a := range args {
		if a == "-addr" || a == "--addr" || strings.HasPrefix(a, "-addr=") || strings.HasPrefix(a, "--addr=") ||
			a == "-db" || a == "--db" || strings.HasPrefix(a, "-db=") || strings.HasPrefix(a, "--db=") {
			return true
		}
	}
	return strings.TrimSpace(os.Getenv("HUB_ADDR")) != ""
}

func runCLI(args []string) int {
	updater.CleanupStaleOldBinary()

	cmd := "start"
	rest := args

	if len(args) > 0 {
		first := strings.TrimSpace(args[0])
		lower := strings.ToLower(first)
		switch lower {
		case "start", "stop", "restart", "status", "logs", "update", "reset-2fa", "service",
			"version", "--version", "-v", "help", "--help", "-h", "__supervise", "__serve":
			cmd = lower
			rest = args[1:]
		default:
			if p, err := strconv.Atoi(first); err == nil && p >= 1 && p <= 65535 {
				cmd = "start"
				rest = append([]string{"--port", strconv.Itoa(p)}, args[1:]...)
			} else if strings.HasPrefix(first, "-") {
				cmd = "start"
				rest = args
			} else {
				fmt.Fprintf(os.Stderr, "未知子命令 %q\n\n", first)
				printCLIUsage()
				return 2
			}
		}
	}

	switch cmd {
	case "version", "--version", "-v":
		fmt.Printf("vantaloom-hub v%s\n", updater.NormalizeVersion(updater.Version))
		return 0
	case "help", "--help", "-h":
		printCLIUsage()
		return 0
	case "start":
		return cmdStart(rest, false)
	case "restart":
		return cmdStart(rest, true)
	case "stop":
		return cmdStop(rest)
	case "status":
		return cmdStatus(rest)
	case "logs":
		return cmdLogs(rest)
	case "update":
		return cmdUpdate(rest)
	case "reset-2fa":
		return cmdReset2FA(rest)
	case "service":
		return cmdService(rest)
	case "__supervise":
		return cmdInternalSupervise(rest)
	case "__serve":
		return cmdInternalServe(rest)
	default:
		printCLIUsage()
		return 2
	}
}

func printCLIUsage() {
	fmt.Printf(`Vantaloom Hub v%s — 多机有向组网、VMH 官方网关与插件市场服务 CLI

用法:
  vantaloom-hub [port]                       启动常驻守护服务（默认本机内部管理端口 9800）
  vantaloom-hub start [--port <端口>]        启动或唤醒常驻服务（端口占用时自动识别 Hub 或避退）
  vantaloom-hub status                       查看守护进程、内部管理端与对外监听状态
  vantaloom-hub stop                         安全停止常驻守护服务
  vantaloom-hub restart [--port <端口>]      平滑重启常驻守护服务
  vantaloom-hub logs [-n 100] [-f]           查看运行日志
  vantaloom-hub update [--mirror <镜像URL>]  从 GitHub Release 检查并自更新
  vantaloom-hub reset-2fa                    在本机终端重置内部运维台 2FA 绑定
  vantaloom-hub service <install|uninstall>  注册/卸载系统开机自启服务
  vantaloom-hub version                      显示当前版本号

常用参数:
  --port, -p <port>        本机内部初始化与运维 WebUI 端口（仅绑定 127.0.0.1，默认 9800）
  --public-port <port>     首次初始化时的默认对外服务端口（默认 6050，可在内部 WebUI 热修改）
  --data-dir <dir>         数据与日志存储目录（默认 ~/.vantaloom-hub 或 $VANTALOOM_HUB_HOME）
  --web <dir>              可选外部静态前端目录（默认使用二进制内置前端）
  --foreground             前台直接运行（适用于容器或调试）
`, updater.NormalizeVersion(updater.Version))
}

type commonFlags struct {
	port       int
	publicPort int
	dataDir    string
	webDir     string
	foreground bool
}

func parseCommonFlags(name string, args []string) (*commonFlags, error) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	out := &commonFlags{}
	fs.IntVar(&out.port, "port", ops.DefaultOpsPort, "internal 127.0.0.1 ops webui port")
	fs.IntVar(&out.port, "p", ops.DefaultOpsPort, "internal 127.0.0.1 ops webui port (shorthand)")
	fs.IntVar(&out.publicPort, "public-port", 0, "initial public listener port")
	fs.StringVar(&out.dataDir, "data-dir", daemon.DefaultDataDir(), "hub data directory")
	fs.StringVar(&out.webDir, "web", "", "optional static web directory override")
	fs.BoolVar(&out.foreground, "foreground", false, "run in foreground without detached supervisor")

	cleaned := make([]string, 0, len(args))
	positionalPort := 0
	flagsWithValue := map[string]bool{
		"-port": true, "--port": true, "-p": true, "--p": true,
		"-public-port": true, "--public-port": true,
		"-data-dir": true, "--data-dir": true,
		"-web": true, "--web": true,
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if flagsWithValue[a] {
			cleaned = append(cleaned, a)
			if i+1 < len(args) {
				i++
				cleaned = append(cleaned, args[i])
			}
			continue
		}
		if !strings.HasPrefix(a, "-") && positionalPort == 0 {
			if p, err := strconv.Atoi(a); err == nil && p >= 1 && p <= 65535 {
				positionalPort = p
				continue
			}
		}
		cleaned = append(cleaned, a)
	}
	if err := fs.Parse(cleaned); err != nil {
		return nil, err
	}
	if positionalPort > 0 && out.port == ops.DefaultOpsPort {
		out.port = positionalPort
	}
	absDir, err := filepath.Abs(out.dataDir)
	if err == nil {
		out.dataDir = absDir
	}
	return out, nil
}

func cmdStart(args []string, isRestart bool) int {
	cf, err := parseCommonFlags("start", args)
	if err != nil {
		return 2
	}
	if err := daemon.EnsureDataLayout(cf.dataDir); err != nil {
		fmt.Fprintf(os.Stderr, "创建数据目录失败: %v\n", err)
		return 1
	}

	if isRestart {
		_ = daemon.StopRunningDaemon(cf.dataDir)
	}

	res, err := daemon.ResolveMgmtPort(cf.port, cf.dataDir, isRestart)
	if err != nil {
		fmt.Fprintf(os.Stderr, "无法分配本机内部运维端口: %v\n", err)
		return 1
	}

	switch res.Action {
	case daemon.ActionAlreadyRunning:
		fmt.Printf("检测到 Vantaloom Hub 已在本机常驻运行 (PID %d, v%s)\n", res.Identify.PID, res.Identify.Version)
		if res.BackedOffFrom > 0 {
			fmt.Printf("  提示: 端口 %d 被其他非 Hub 程序占用，当前使用避退端口 %d\n", res.BackedOffFrom, res.Port)
		}
		printRunningBanner(res.Identify, cf.dataDir)
		return 0
	case daemon.ActionReclaimed:
		fmt.Printf("已接管并清理端口 %d 上的旧 Hub 实例，正在重新拉起服务…\n", res.Port)
	case daemon.ActionBackedOff:
		fmt.Printf("注意: 端口 %d 已被其他非 Hub 程序占用，已自动避退至本机端口 %d\n", res.BackedOffFrom, res.Port)
	}

	if cf.foreground {
		return runManagedHubWorker(cf.dataDir, res.Port, cf.publicPort, cf.webDir)
	}

	exePath, err := os.Executable()
	if err != nil {
		fmt.Fprintf(os.Stderr, "定位当前可执行文件失败: %v\n", err)
		return 1
	}
	var pass []string
	if cf.publicPort > 0 {
		pass = append(pass, "--public-port", strconv.Itoa(cf.publicPort))
	}
	if cf.webDir != "" {
		absWeb, _ := filepath.Abs(cf.webDir)
		pass = append(pass, "--web", absWeb)
	}

	id, err := daemon.StartBackgroundDaemon(exePath, cf.dataDir, res.Port, pass)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		return 1
	}
	fmt.Printf("Vantaloom Hub 常驻守护服务已启动 (Worker PID %d, v%s)\n", id.PID, id.Version)
	printRunningBanner(id, cf.dataDir)
	return 0
}

func printRunningBanner(id *daemon.IdentifyInfo, dataDir string) {
	if id == nil {
		return
	}
	initNote := "已完成 2FA 绑定（输入 6 位动态码登录）"
	if !id.Initialized {
		initNote = "待首次初始化（打开下方本机地址扫码绑定 2FA）"
	}
	pubState := id.PublicAddr
	if !id.PublicRunning {
		pubState = fmt.Sprintf("%s:%d (未就绪，请在本机运维台修改对外端口)", id.PublicHost, id.PublicPort)
	}
	fmt.Printf("  本机内部运维 WebUI : http://127.0.0.1:%d   [%s]\n", id.MgmtPort, initNote)
	fmt.Printf("  对外客户端/面板监听: %s\n", pubState)
	fmt.Printf("  数据与日志目录     : %s\n", dataDir)
}

func cmdStop(args []string) int {
	fs := flag.NewFlagSet("stop", flag.ContinueOnError)
	dataDir := fs.String("data-dir", daemon.DefaultDataDir(), "hub data directory")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	absDir, _ := filepath.Abs(*dataDir)
	st, err := daemon.ReadDaemonState(absDir)
	if err != nil {
		fmt.Printf("未发现运行中的 Vantaloom Hub 常驻实例 (%s)\n", absDir)
		return 0
	}
	if err := daemon.StopRunningDaemon(absDir); err != nil {
		fmt.Fprintf(os.Stderr, "停止失败: %v\n", err)
		return 1
	}
	fmt.Printf("已停止 Vantaloom Hub 常驻服务 (原管理端口 127.0.0.1:%d)\n", st.MgmtPort)
	return 0
}

func cmdStatus(args []string) int {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	dataDir := fs.String("data-dir", daemon.DefaultDataDir(), "hub data directory")
	port := fs.Int("port", 0, "optional ops port to probe")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	absDir, _ := filepath.Abs(*dataDir)

	targetPort := *port
	st, _ := daemon.ReadDaemonState(absDir)
	if targetPort <= 0 && st != nil && st.MgmtPort > 0 {
		targetPort = st.MgmtPort
	}
	if targetPort <= 0 {
		targetPort = ops.DefaultOpsPort
	}

	probe := daemon.ProbePort(targetPort)
	if !probe.Occupied || !probe.IsHub || probe.Identify == nil {
		fmt.Printf("状态: 未运行 (探测端口 127.0.0.1:%d，数据目录 %s)\n", targetPort, absDir)
		return 1
	}
	fmt.Printf("状态: 运行中 (v%s, Worker PID %d", probe.Identify.Version, probe.Identify.PID)
	if st != nil && st.SupervisorPID > 0 && daemon.IsProcessAlive(st.SupervisorPID) {
		fmt.Printf(", 看门狗 PID %d, 累计自愈重启 %d 次", st.SupervisorPID, st.Restarts)
	}
	fmt.Println(")")
	printRunningBanner(probe.Identify, absDir)
	return 0
}

func cmdLogs(args []string) int {
	fs := flag.NewFlagSet("logs", flag.ContinueOnError)
	dataDir := fs.String("data-dir", daemon.DefaultDataDir(), "hub data directory")
	lines := fs.Int("n", 100, "number of lines")
	follow := fs.Bool("f", false, "follow log output")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	absDir, _ := filepath.Abs(*dataDir)
	logFile := daemon.LogFilePath(absDir)

	f, err := os.Open(logFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "日志文件尚不存在: %s\n", logFile)
		return 1
	}
	defer f.Close()

	st, _ := f.Stat()
	var offset int64
	if st != nil && st.Size() > 128<<10 {
		offset = st.Size() - (128 << 10)
		_, _ = f.Seek(offset, io.SeekStart)
	}
	raw, _ := io.ReadAll(f)
	allLines := strings.Split(strings.TrimRight(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n"), "\n")
	if offset > 0 && len(allLines) > 1 {
		allLines = allLines[1:]
	}
	if *lines > 0 && len(allLines) > *lines {
		allLines = allLines[len(allLines)-*lines:]
	}
	for _, l := range allLines {
		if l != "" {
			fmt.Println(l)
		}
	}
	if !*follow {
		return 0
	}

	curPos, _ := f.Seek(0, io.SeekEnd)
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	buf := make([]byte, 4096)
	for {
		select {
		case <-sigCh:
			return 0
		case <-time.After(400 * time.Millisecond):
			fi, err := os.Stat(logFile)
			if err != nil {
				continue
			}
			if fi.Size() < curPos {
				_ = f.Close()
				f, err = os.Open(logFile)
				if err != nil {
					continue
				}
				curPos = 0
			}
			if fi.Size() > curPos {
				_, _ = f.Seek(curPos, io.SeekStart)
				for {
					n, rerr := f.Read(buf)
					if n > 0 {
						_, _ = os.Stdout.Write(buf[:n])
						curPos += int64(n)
					}
					if rerr != nil {
						break
					}
				}
			}
		}
	}
}

func cmdUpdate(args []string) int {
	fs := flag.NewFlagSet("update", flag.ContinueOnError)
	mirror := fs.String("mirror", os.Getenv("VANTALOOM_HUB_MIRROR"), "optional GitHub mirror prefix")
	checkOnly := fs.Bool("check", false, "only check latest version without installing")
	dataDir := fs.String("data-dir", daemon.DefaultDataDir(), "hub data directory")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	absDir, _ := filepath.Abs(*dataDir)

	if *mirror == "" {
		if cfg, existed, err := ops.LoadOrInitConfig(daemon.ConfigFilePath(absDir), ops.DefaultConfigOverrides{}); err == nil && existed {
			*mirror = cfg.MirrorURL
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	opts := updater.Options{MirrorURL: *mirror}

	fmt.Printf("当前版本 v%s，正在查询 %s 最新 Release…\n", updater.NormalizeVersion(updater.Version), updater.DefaultRepo)
	info, err := updater.CheckLatest(ctx, opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "检查更新失败: %v\n", err)
		return 1
	}
	if !info.HasUpdate {
		fmt.Printf("当前已是最新版本 (v%s)\n", info.CurrentVersion)
		return 0
	}
	fmt.Printf("发现新版本 v%s (%s)\n", info.LatestVersion, info.AssetName)
	if *checkOnly {
		return 0
	}

	fmt.Println("正在下载安装包并校验 SHA-256 签名…")
	binBytes, usedMirror, err := updater.DownloadAndVerify(ctx, info, opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "下载校验失败: %v\n", err)
		return 1
	}
	if err := updater.ReplaceExecutable("", binBytes); err != nil {
		fmt.Fprintf(os.Stderr, "替换可执行文件失败: %v\n", err)
		return 1
	}
	if usedMirror != "" {
		fmt.Printf("已通过镜像 (%s) 完成 v%s 校验替换。\n", usedMirror, info.LatestVersion)
	} else {
		fmt.Printf("已完成 v%s 校验替换。\n", info.LatestVersion)
	}

	if st, err := daemon.ReadDaemonState(absDir); err == nil && st.MgmtPort > 0 {
		probe := daemon.ProbePort(st.MgmtPort)
		if probe.Occupied && probe.IsHub {
			fmt.Println("正在平滑重启运行中的 Hub 常驻服务…")
			return cmdStart([]string{"--port", strconv.Itoa(st.MgmtPort), "--data-dir", absDir}, true)
		}
	}
	return 0
}

func cmdInternalSupervise(args []string) int {
	cf, err := parseCommonFlags("__supervise", args)
	if err != nil {
		return 2
	}
	var pass []string
	if cf.publicPort > 0 {
		pass = append(pass, "--public-port", strconv.Itoa(cf.publicPort))
	}
	if cf.webDir != "" {
		pass = append(pass, "--web", cf.webDir)
	}
	if err := daemon.RunSupervisor(cf.dataDir, cf.port, pass); err != nil {
		log.Printf("[supervisor] fatal: %v", err)
		return 1
	}
	return 0
}

func cmdInternalServe(args []string) int {
	cf, err := parseCommonFlags("__serve", args)
	if err != nil {
		return 2
	}
	return runManagedHubWorker(cf.dataDir, cf.port, cf.publicPort, cf.webDir)
}
