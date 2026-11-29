//go:build !windows

package daemon

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
)

func SpawnDetached(exe string, args []string, env []string, workDir string, logPath string) (int, error) {
	devNull, _ := os.OpenFile(os.DevNull, os.O_RDONLY, 0)
	var outFile *os.File
	var err error
	if logPath == "" {
		outFile, err = os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	} else {
		outFile, err = os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	}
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
		Setsid: true,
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

func configureWorkerCmd(cmd *exec.Cmd) {
	// Unix 下由常驻 supervisor 直接管理子进程信号
	_ = cmd
}

func IsProcessAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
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
