//go:build windows

package daemon

import (
	"os"
	"os/exec"
	"syscall"
	"unsafe"
)

const (
	winDetachedProcess        = 0x00000008
	winCreateNewProcessGroup  = 0x00000200
	winCreateBreakawayFromJob = 0x01000000
	winCreateNoWindow         = 0x08000000
	winProcessQueryLimited    = 0x00001000
	winStillActive            = 259
)

var (
	modKernel32            = syscall.NewLazyDLL("kernel32.dll")
	procGetExitCodeProcess = modKernel32.NewProc("GetExitCodeProcess")
)

func SpawnDetached(exe string, args []string, env []string, workDir string, logPath string) (int, error) {
	openLog := func() (*os.File, error) {
		if logPath == "" {
			return os.OpenFile(os.DevNull, os.O_WRONLY, 0)
		}
		return os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	}

	tryStart := func(flags uint32) (int, error) {
		devNull, _ := os.OpenFile(os.DevNull, os.O_RDONLY, 0)
		outFile, err := openLog()
		if err != nil {
			if devNull != nil {
				_ = devNull.Close()
			}
			return 0, err
		}
		cmd := exec.Command(exe, args...)
		cmd.Dir = workDir
		cmd.Env = env
		cmd.Stdin = devNull
		cmd.Stdout = outFile
		cmd.Stderr = outFile
		cmd.SysProcAttr = &syscall.SysProcAttr{
			HideWindow:    true,
			CreationFlags: flags,
		}
		startErr := cmd.Start()
		if devNull != nil {
			_ = devNull.Close()
		}
		_ = outFile.Close()
		if startErr != nil {
			return 0, startErr
		}
		pid := cmd.Process.Pid
		_ = cmd.Process.Release()
		return pid, nil
	}

	baseFlags := uint32(winCreateNoWindow | winDetachedProcess | winCreateNewProcessGroup)
	pid, err := tryStart(baseFlags | winCreateBreakawayFromJob)
	if err != nil {
		// 受限 Job Object 不允许 breakaway 时回退不带该标志
		pid, err = tryStart(baseFlags)
	}
	return pid, err
}

func configureWorkerCmd(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: winCreateNoWindow | winCreateNewProcessGroup,
	}
}

func IsProcessAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	h, err := syscall.OpenProcess(winProcessQueryLimited, false, uint32(pid))
	if err != nil {
		return false
	}
	defer syscall.CloseHandle(h)
	var code uint32
	r1, _, _ := procGetExitCodeProcess.Call(uintptr(h), uintptr(unsafe.Pointer(&code)))
	if r1 == 0 {
		return false
	}
	return code == winStillActive
}

func KillProcessHard(pid int) error {
	if pid <= 0 {
		return nil
	}
	p, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	return p.Kill()
}
