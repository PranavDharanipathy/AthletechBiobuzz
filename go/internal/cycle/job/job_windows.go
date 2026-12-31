package job

import (
	"os"
	"os/exec"
	"sync"
	"syscall"
	"unsafe"
)

const (
	belowNormal  = 0x4000
	breakaway    = 0x01000000
	killOnClose  = 0x2000
	breakawayOK  = 0x800
	silentAway   = 0x1000
	extendedInfo = 9
)

var (
	kernel32   = syscall.NewLazyDLL("kernel32.dll")
	createJob  = kernel32.NewProc("CreateJobObjectW")
	setJob     = kernel32.NewProc("SetInformationJobObject")
	queryJob   = kernel32.NewProc("QueryInformationJobObject")
	assignJob  = kernel32.NewProc("AssignProcessToJobObject")
	endJob     = kernel32.NewProc("TerminateJobObject")
	memoryStat = kernel32.NewProc("GlobalMemoryStatusEx")
	systemTime = kernel32.NewProc("GetSystemTimes")
)

type limits struct {
	perProcess, perJob int64
	flags              uint32
	minSet, maxSet     uintptr
	active             uint32
	affinity           uintptr
	priority, class    uint32
	io                 [6]uint64
	processMemory      uintptr
	jobMemory          uintptr
	peakProcess        uintptr
	peakJob            uintptr
}

type tree struct {
	sync.Mutex
	job syscall.Handle
}

func (t *tree) prepare(c *exec.Cmd, loose, low bool) {
	if low {
		c.SysProcAttr.CreationFlags |= belowNormal
	}
	h, _, _ := createJob.Call(0, 0)
	if h == 0 {
		return
	}
	l := limits{flags: killOnClose | breakawayOK}
	if loose {
		l.flags |= silentAway
	}
	if r, _, _ := setJob.Call(h, extendedInfo, uintptr(unsafe.Pointer(&l)), unsafe.Sizeof(l)); r == 0 {
		syscall.CloseHandle(syscall.Handle(h))
		return
	}
	t.job = syscall.Handle(h)
}

func (t *tree) adopt(c *exec.Cmd) {
	if t.job == 0 {
		return
	}
	c.Process.WithHandle(func(h uintptr) {
		if r, _, _ := assignJob.Call(uintptr(t.job), h); r == 0 {
			t.close()
		}
	})
}

func (t *tree) end(p *os.Process) {
	t.Lock()
	defer t.Unlock()
	if t.job != 0 {
		endJob.Call(uintptr(t.job), 1)
	}
	if p != nil {
		p.Kill()
	}
}

func (t *tree) close() {
	t.Lock()
	defer t.Unlock()
	if t.job != 0 {
		syscall.CloseHandle(t.job)
		t.job = 0
	}
}

func (t *tree) peakMB() int {
	t.Lock()
	defer t.Unlock()
	var l limits
	if t.job == 0 {
		return 0
	}
	if r, _, _ := queryJob.Call(uintptr(t.job), extendedInfo, uintptr(unsafe.Pointer(&l)), unsafe.Sizeof(l), 0); r == 0 {
		return 0
	}
	return int(l.peakJob >> 20)
}

// Leave starts a background process that outlives the caller and the job the caller runs in
func Leave(c *exec.Cmd, low bool) error {
	flags := c.SysProcAttr.CreationFlags
	if low {
		flags |= belowNormal
	}
	c.SysProcAttr = &syscall.SysProcAttr{CreationFlags: flags | breakaway}
	if c.Start() == nil {
		return nil
	}
	again := exec.Command(c.Path, c.Args[1:]...)
	again.Dir, again.Env, again.Stdin, again.Stdout, again.Stderr = c.Dir, c.Env, c.Stdin, c.Stdout, c.Stderr
	again.SysProcAttr = &syscall.SysProcAttr{CreationFlags: flags}
	err := again.Start()
	c.Process = again.Process
	return err
}

// Load is the time all processors had nothing to do, and all of their time, since the PC was started. 0, 0: can't say
func Load() (idle, all int64) {
	var i, kernel, user int64 //kernel has the idle time in it
	if r, _, _ := systemTime.Call(uintptr(unsafe.Pointer(&i)), uintptr(unsafe.Pointer(&kernel)), uintptr(unsafe.Pointer(&user))); r == 0 {
		return 0, 0
	}
	return i, kernel + user
}

// FreeMB is the memory that can be used without paging
func FreeMB() int {
	var m struct {
		length, load                    uint32
		total, free                     uint64
		totalPage, freePage             uint64
		totalVirtual, freeVirtual, more uint64
	}
	m.length = uint32(unsafe.Sizeof(m))
	if r, _, _ := memoryStat.Call(uintptr(unsafe.Pointer(&m))); r == 0 {
		return 4096
	}
	return int(min(m.free, m.freePage) >> 20)
}
