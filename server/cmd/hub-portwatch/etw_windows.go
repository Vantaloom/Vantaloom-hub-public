//go:build windows

package main

import (
	"errors"
	"fmt"
	"sync/atomic"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// 内核网络事件：一个实时 ETW 会话订阅 Microsoft-Windows-Kernel-Network（资源监视器的网络页也是读它）。
// TCP / UDP 的每次收发、TCP 的建连 / 断开都有一条事件，带本机与对端的地址端口、字节数、进程号。
//
// 只用 advapi32 的几个函数，结构体按 Windows SDK 的 x64 布局手写（init 里核对大小）。

var (
	advapi32             = windows.NewLazySystemDLL("advapi32.dll")
	procStartTraceW      = advapi32.NewProc("StartTraceW")
	procControlTraceW    = advapi32.NewProc("ControlTraceW")
	procEnableTraceEx2   = advapi32.NewProc("EnableTraceEx2")
	procOpenTraceW       = advapi32.NewProc("OpenTraceW")
	procProcessTrace     = advapi32.NewProc("ProcessTrace")
	procCloseTrace       = advapi32.NewProc("CloseTrace")
	kernelNetworkGUID    = windows.GUID{Data1: 0x7DD42A49, Data2: 0x5329, Data3: 0x4832, Data4: [8]byte{0x8D, 0xFD, 0x43, 0xD9, 0x79, 0x15, 0x3A, 0x88}}
	invalidProcessHandle = ^uint64(0)
)

const (
	wnodeFlagTracedGUID       = 0x00020000
	eventTraceRealTimeMode    = 0x00000100
	eventTraceControlStop     = 1
	eventControlEnableProv    = 1
	traceLevelVerbose         = 5
	keywordIPv4               = 0x10
	keywordIPv6               = 0x20
	processTraceRealTime      = 0x00000100
	processTraceEventRecord   = 0x10000000
	errorAlreadyExists        = 183
	errorWMIInstanceNotFound  = 4201
	sessionName               = "VantaloomPortWatch"
	eventTracePropertiesBytes = 120
)

type wnodeHeader struct {
	BufferSize        uint32
	ProviderID        uint32
	HistoricalContext uint64
	TimeStamp         int64
	GUID              windows.GUID
	ClientContext     uint32
	Flags             uint32
}

type eventTraceProperties struct {
	Wnode               wnodeHeader
	BufferSize          uint32
	MinimumBuffers      uint32
	MaximumBuffers      uint32
	MaximumFileSize     uint32
	LogFileMode         uint32
	FlushTimer          uint32
	EnableFlags         uint32
	AgeLimit            int32
	NumberOfBuffers     uint32
	FreeBuffers         uint32
	EventsLost          uint32
	BuffersWritten      uint32
	LogBuffersLost      uint32
	RealTimeBuffersLost uint32
	LoggerThreadID      uintptr
	LogFileNameOffset   uint32
	LoggerNameOffset    uint32
}

// propertiesWithName 是 EVENT_TRACE_PROPERTIES 后面紧跟会话名的那块内存。
type propertiesWithName struct {
	props eventTraceProperties
	name  [128]uint16
}

type eventTraceLogfile struct {
	LogFileName         *uint16
	LoggerName          *uint16
	CurrentTime         int64
	BuffersRead         uint32
	ProcessTraceMode    uint32
	CurrentEvent        [88]byte
	LogfileHeader       [280]byte
	BufferCallback      uintptr
	BufferSize          uint32
	Filled              uint32
	EventsLost          uint32
	_                   uint32
	EventRecordCallback uintptr
	IsKernelTrace       uint32
	_                   uint32
	Context             uintptr
}

type eventDescriptor struct {
	ID      uint16
	Version uint8
	Channel uint8
	Level   uint8
	Opcode  uint8
	Task    uint16
	Keyword uint64
}

type eventHeader struct {
	Size            uint16
	HeaderType      uint16
	Flags           uint16
	EventProperty   uint16
	ThreadID        uint32
	ProcessID       uint32
	TimeStamp       int64
	ProviderID      windows.GUID
	EventDescriptor eventDescriptor
	ProcessorTime   uint64
	ActivityID      windows.GUID
}

type eventRecord struct {
	EventHeader       eventHeader
	BufferContext     uint32
	ExtendedDataCount uint16
	UserDataLength    uint16
	ExtendedData      unsafe.Pointer
	UserData          unsafe.Pointer
	UserContext       unsafe.Pointer
}

func init() {
	// 与 Windows SDK 的 x64 布局逐字节一致，错一点就是读错内存。
	if unsafe.Sizeof(wnodeHeader{}) != 48 || unsafe.Sizeof(eventTraceProperties{}) != eventTracePropertiesBytes ||
		unsafe.Sizeof(eventTraceLogfile{}) != 448 || unsafe.Sizeof(eventHeader{}) != 80 || unsafe.Sizeof(eventRecord{}) != 112 {
		panic("hub-portwatch: ETW 结构体布局与 Windows SDK 不一致")
	}
}

// etwStatus 给界面报 ETW 的状态。
type etwStatus struct {
	Running bool              `json:"running"`
	Error   string            `json:"error,omitempty"`
	Events  uint64            `json:"events"`
	Lost    uint32            `json:"lost"`
	ByID    map[string]uint64 `json:"byId,omitempty"`
}

type etwSession struct {
	handle   uint64
	trace    uint64
	props    *propertiesWithName
	onEvent  func(NetEvent)
	received atomic.Uint64
	err      atomic.Value // string
	running  atomic.Bool
}

var activeSession atomic.Pointer[etwSession]

// eventIDCounts：每个事件编号收到多少条（诊断用：哪类事件没来一眼就看得出）。
var eventIDCounts [256]atomic.Uint64

// 回调只建一次（syscall.NewCallback 数量有上限）；事件交给当前会话。
var eventCallback = syscall.NewCallback(func(rec *eventRecord) uintptr {
	s := activeSession.Load()
	if s == nil || rec == nil || rec.EventHeader.ProviderID != kernelNetworkGUID || rec.UserData == nil {
		return 0
	}
	s.received.Add(1)
	if id := rec.EventHeader.EventDescriptor.ID; id < 256 {
		eventIDCounts[id].Add(1)
	}
	data := unsafe.Slice((*byte)(rec.UserData), int(rec.UserDataLength))
	if ev, ok := parseKernelNetwork(rec.EventDescriptor().ID, data); ok {
		s.onEvent(ev)
	}
	return 0
})

func (r *eventRecord) EventDescriptor() eventDescriptor { return r.EventHeader.EventDescriptor }

func newProperties() *propertiesWithName {
	p := &propertiesWithName{}
	p.props.Wnode.BufferSize = uint32(unsafe.Sizeof(*p))
	p.props.Wnode.Flags = wnodeFlagTracedGUID
	p.props.Wnode.ClientContext = 1 // QPC 时间戳
	p.props.LogFileMode = eventTraceRealTimeMode
	p.props.BufferSize = 64 // KB
	p.props.MinimumBuffers = 16
	p.props.MaximumBuffers = 128
	p.props.FlushTimer = 1
	p.props.LoggerNameOffset = uint32(unsafe.Offsetof(p.name))
	return p
}

// stopSession 停掉同名的旧会话（上次进程被杀时留下的）。
func stopSession(name *uint16) {
	p := newProperties()
	_, _, _ = procControlTraceW.Call(0, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&p.props)), eventTraceControlStop)
}

// startETW 起会话、订阅内核网络事件、在后台线程上跑 ProcessTrace。onEvent 在 ETW 的线程上调用。
func startETW(onEvent func(NetEvent)) (*etwSession, error) {
	name, _ := windows.UTF16PtrFromString(sessionName)
	stopSession(name)
	s := &etwSession{props: newProperties(), onEvent: onEvent}
	r, _, _ := procStartTraceW.Call(uintptr(unsafe.Pointer(&s.handle)), uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&s.props.props)))
	if r != 0 {
		return nil, fmt.Errorf("StartTrace: %w", syscall.Errno(r))
	}
	r, _, _ = procEnableTraceEx2.Call(uintptr(s.handle), uintptr(unsafe.Pointer(&kernelNetworkGUID)), eventControlEnableProv,
		traceLevelVerbose, keywordIPv4|keywordIPv6, 0, 0, 0)
	if r != 0 {
		s.stop()
		return nil, fmt.Errorf("EnableTraceEx2: %w", syscall.Errno(r))
	}
	logfile := eventTraceLogfile{
		LoggerName:          name,
		ProcessTraceMode:    processTraceRealTime | processTraceEventRecord,
		EventRecordCallback: eventCallback,
	}
	r, _, _ = procOpenTraceW.Call(uintptr(unsafe.Pointer(&logfile)))
	s.trace = uint64(r)
	if s.trace == invalidProcessHandle {
		s.stop()
		return nil, errors.New("OpenTrace 失败")
	}
	activeSession.Store(s)
	s.running.Store(true)
	go func() {
		handles := [1]uint64{s.trace}
		r, _, _ := procProcessTrace.Call(uintptr(unsafe.Pointer(&handles[0])), 1, 0, 0)
		s.running.Store(false)
		if r != 0 {
			s.err.Store(fmt.Sprintf("ProcessTrace 退出：%v", syscall.Errno(r)))
		}
	}()
	return s, nil
}

func (s *etwSession) stop() {
	if s.trace != 0 && s.trace != invalidProcessHandle {
		_, _, _ = procCloseTrace.Call(uintptr(s.trace))
	}
	if s.handle != 0 {
		p := newProperties()
		_, _, _ = procControlTraceW.Call(uintptr(s.handle), 0, uintptr(unsafe.Pointer(&p.props)), eventTraceControlStop)
	}
	activeSession.CompareAndSwap(s, nil)
}

// status 查会话丢了多少事件（缓冲满了才会丢）。
func (s *etwSession) status() etwStatus {
	st := etwStatus{Running: s.running.Load(), Events: s.received.Load(), ByID: map[string]uint64{}}
	for id := range eventIDCounts {
		if n := eventIDCounts[id].Load(); n > 0 {
			st.ByID[fmt.Sprint(id)] = n
		}
	}
	if msg, ok := s.err.Load().(string); ok {
		st.Error = msg
	}
	name, _ := windows.UTF16PtrFromString(sessionName)
	p := newProperties()
	const eventTraceControlQuery = 0
	if r, _, _ := procControlTraceW.Call(0, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&p.props)), eventTraceControlQuery); r == 0 {
		st.Lost = p.props.EventsLost + p.props.RealTimeBuffersLost
	}
	return st
}
