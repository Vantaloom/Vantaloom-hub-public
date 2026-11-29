//go:build windows

package main

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"net"
	"os/exec"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// 清点：TCP 监听 / UDP 绑定（GetExtendedTcpTable / GetExtendedUdpTable，带进程号）、进程（名字、
// 路径、父进程）、服务（哪个服务跑在哪个进程里）、计划任务（正在跑的任务的进程，往下按父子关系认领）。

var (
	iphlpapi                = windows.NewLazySystemDLL("iphlpapi.dll")
	procGetExtendedTcpTable = iphlpapi.NewProc("GetExtendedTcpTable")
	procGetExtendedUdpTable = iphlpapi.NewProc("GetExtendedUdpTable")
)

const (
	afInet              = 2
	afInet6             = 23
	tcpTableOwnerPIDAll = 5
	udpTableOwnerPID    = 1
	tcpStateListen      = 2
	tcpStateEstablished = 5
)

func extendedTable(proc *windows.LazyProc, af, class uint32) ([]byte, error) {
	var size uint32
	var buf []byte
	for range 6 {
		var ptr uintptr
		if size > 0 {
			buf = make([]byte, size)
			ptr = uintptr(unsafe.Pointer(&buf[0]))
		}
		r, _, _ := proc.Call(ptr, uintptr(unsafe.Pointer(&size)), 0, uintptr(af), uintptr(class), 0)
		switch r {
		case 0:
			return buf, nil
		case uintptr(windows.ERROR_INSUFFICIENT_BUFFER):
			size += 4096 // 两次调用之间表会变长
		default:
			return nil, syscall.Errno(r)
		}
	}
	return nil, errors.New("表一直在变长")
}

func portOf(b []byte) uint16 { return uint16(b[0])<<8 | uint16(b[1]) }

// TCPConn 是一条 TCP 连接（已建立）。
type TCPConn struct {
	LocalPort  uint16
	RemoteIP   net.IP
	RemotePort uint16
	PID        uint32
}

// readSockets 读全部 TCP 监听、TCP 已建立连接、UDP 绑定。
func readSockets() (listen []Socket, established []TCPConn, err error) {
	if buf, e := extendedTable(procGetExtendedTcpTable, afInet, tcpTableOwnerPIDAll); e == nil && len(buf) >= 4 {
		n := int(binary.LittleEndian.Uint32(buf))
		for i := 0; i < n && 4+(i+1)*24 <= len(buf); i++ {
			r := buf[4+i*24:]
			state := binary.LittleEndian.Uint32(r[0:])
			local := net.IPv4(r[4], r[5], r[6], r[7]).To4()
			pid := binary.LittleEndian.Uint32(r[20:])
			switch state {
			case tcpStateListen:
				listen = append(listen, Socket{Proto: "tcp", Addr: local, Port: portOf(r[8:]), PID: pid})
			case tcpStateEstablished:
				established = append(established, TCPConn{LocalPort: portOf(r[8:]), RemoteIP: net.IPv4(r[12], r[13], r[14], r[15]).To4(), RemotePort: portOf(r[16:]), PID: pid})
			}
		}
	} else if e != nil {
		err = e
	}
	if buf, e := extendedTable(procGetExtendedTcpTable, afInet6, tcpTableOwnerPIDAll); e == nil && len(buf) >= 4 {
		n := int(binary.LittleEndian.Uint32(buf))
		for i := 0; i < n && 4+(i+1)*56 <= len(buf); i++ {
			r := buf[4+i*56:]
			local := net.IP(append([]byte(nil), r[0:16]...))
			state := binary.LittleEndian.Uint32(r[48:])
			pid := binary.LittleEndian.Uint32(r[52:])
			switch state {
			case tcpStateListen:
				listen = append(listen, Socket{Proto: "tcp", Addr: local, Port: portOf(r[20:]), PID: pid})
			case tcpStateEstablished:
				established = append(established, TCPConn{LocalPort: portOf(r[20:]), RemoteIP: net.IP(append([]byte(nil), r[24:40]...)), RemotePort: portOf(r[44:]), PID: pid})
			}
		}
	} else if e != nil && err == nil {
		err = e
	}
	if buf, e := extendedTable(procGetExtendedUdpTable, afInet, udpTableOwnerPID); e == nil && len(buf) >= 4 {
		n := int(binary.LittleEndian.Uint32(buf))
		for i := 0; i < n && 4+(i+1)*12 <= len(buf); i++ {
			r := buf[4+i*12:]
			listen = append(listen, Socket{Proto: "udp", Addr: net.IPv4(r[0], r[1], r[2], r[3]).To4(), Port: portOf(r[4:]), PID: binary.LittleEndian.Uint32(r[8:])})
		}
	} else if e != nil && err == nil {
		err = e
	}
	if buf, e := extendedTable(procGetExtendedUdpTable, afInet6, udpTableOwnerPID); e == nil && len(buf) >= 4 {
		n := int(binary.LittleEndian.Uint32(buf))
		for i := 0; i < n && 4+(i+1)*28 <= len(buf); i++ {
			r := buf[4+i*28:]
			listen = append(listen, Socket{Proto: "udp", Addr: net.IP(append([]byte(nil), r[0:16]...)), Port: portOf(r[20:]), PID: binary.LittleEndian.Uint32(r[24:])})
		}
	} else if e != nil && err == nil {
		err = e
	}
	return listen, established, err
}

// procInfo 是一个进程。
type procInfo struct {
	Name   string
	Parent uint32
	Exe    string
}

// readProcesses 读全部进程（名字、父进程）。路径按需另取（exePath）。
func readProcesses() (map[uint32]procInfo, error) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(snap)
	out := map[uint32]procInfo{}
	var pe windows.ProcessEntry32
	pe.Size = uint32(unsafe.Sizeof(pe))
	for err = windows.Process32First(snap, &pe); err == nil; err = windows.Process32Next(snap, &pe) {
		out[pe.ProcessID] = procInfo{Name: windows.UTF16ToString(pe.ExeFile[:]), Parent: pe.ParentProcessID}
	}
	return out, nil
}

func exePath(pid uint32) string {
	if pid == 0 || pid == 4 {
		return ""
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, 1024)
	n := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &n); err != nil {
		return ""
	}
	return windows.UTF16ToString(buf[:n])
}

// readServices：进程号 → 跑在里面的服务名。
func readServices() (map[uint32][]string, error) {
	scm, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_ENUMERATE_SERVICE)
	if err != nil {
		return nil, err
	}
	defer windows.CloseServiceHandle(scm)
	var needed, returned, resume uint32
	size := uint32(64 * 1024)
	for range 4 {
		buf := make([]byte, size)
		err = windows.EnumServicesStatusEx(scm, windows.SC_ENUM_PROCESS_INFO, windows.SERVICE_WIN32, windows.SERVICE_ACTIVE,
			&buf[0], size, &needed, &returned, &resume, nil)
		if err == windows.ERROR_MORE_DATA {
			size = needed + 4096
			resume = 0
			continue
		}
		if err != nil {
			return nil, err
		}
		out := map[uint32][]string{}
		entries := unsafe.Slice((*windows.ENUM_SERVICE_STATUS_PROCESS)(unsafe.Pointer(&buf[0])), returned)
		for _, e := range entries {
			pid := e.ServiceStatusProcess.ProcessId
			if pid != 0 {
				out[pid] = append(out[pid], windows.UTF16PtrToString(e.ServiceName))
			}
		}
		return out, nil
	}
	return nil, errors.New("服务列表一直在变长")
}

// readRunningTasks：正在跑的计划任务 → 它直接起的那个进程号。走 PowerShell 的任务计划 COM 接口
// （一分钟一次，够用）。
func readRunningTasks() (map[uint32]string, error) {
	script := `[Console]::OutputEncoding=[Text.Encoding]::UTF8;$s=New-Object -ComObject Schedule.Service;$s.Connect();ConvertTo-Json -Compress -InputObject @($s.GetRunningTasks(1)|ForEach-Object{[pscustomobject]@{p=$_.Path;i=[int]$_.EnginePID}})`
	var rows []struct {
		Path string `json:"p"`
		PID  uint32 `json:"i"`
	}
	if err := powershellJSON(script, 20*time.Second, &rows); err != nil {
		return nil, err
	}
	out := map[uint32]string{}
	for _, r := range rows {
		if r.PID != 0 {
			out[r.PID] = strings.TrimPrefix(r.Path, `\`)
		}
	}
	return out, nil
}

// powershellJSON 跑一段 PowerShell，把它打印的 JSON 解进 out。脚本要输出数组时用
// ConvertTo-Json -InputObject @(...)：走管道的话，一个元素的数组会被打平成对象。
func powershellJSON(script string, timeout time.Duration, out any) error {
	raw, err := powershell(script, timeout)
	if err != nil {
		return err
	}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		raw = "null"
	}
	if err := json.Unmarshal([]byte(raw), out); err != nil {
		return errors.New("PowerShell 输出解析不了：" + truncate(raw, 200))
	}
	return nil
}

func powershell(script string, timeout time.Duration) (string, error) {
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	done := make(chan struct{})
	var out []byte
	var err error
	go func() {
		out, err = cmd.CombinedOutput()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(timeout):
		_ = cmd.Process.Kill()
		<-done
		return "", errors.New("PowerShell 超时")
	}
	if err != nil {
		return "", errors.New(strings.TrimSpace(truncate(string(out), 400)))
	}
	return string(out), nil
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}
