package build

import (
	"os"
	"syscall"
	"unsafe"
)

var (
	kernel32   = syscall.NewLazyDLL("kernel32.dll")
	lockFileEx = kernel32.NewProc("LockFileEx")
)

func tryLock(f *os.File) (bool, error) {
	var o syscall.Overlapped
	r, _, e := lockFileEx.Call(f.Fd(), 3, 0, 1, 0, uintptr(unsafe.Pointer(&o)))
	if r != 0 {
		return true, nil
	}
	if e == syscall.Errno(33) || e == syscall.ERROR_IO_PENDING {
		return false, nil
	}
	return false, e
}
