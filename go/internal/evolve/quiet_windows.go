package evolve

import (
	"os/exec"
	"syscall"
	"unsafe"

	hidden "biobuzz/internal/proc"
)

// no window, and below normal priority: the PC stays usable
func quiet(c *exec.Cmd) {
	hidden.Hide(c)
	c.SysProcAttr.CreationFlags |= 0x4000
}

var memoryStatus = syscall.NewLazyDLL("kernel32.dll").NewProc("GlobalMemoryStatusEx")

// bytes of memory nobody uses, 0: unknown
func freeMemory() uint64 {
	var m struct {
		length, load                                                         uint32
		total, free, totalPage, freePage, totalVirtual, freeVirtual, further uint64
	}
	m.length = uint32(unsafe.Sizeof(m))
	if ok, _, _ := memoryStatus.Call(uintptr(unsafe.Pointer(&m))); ok == 0 {
		return 0
	}
	return m.free
}
