package swarm

import (
	"errors"
	"os"
	"syscall"
	"unsafe"
)

var (
	kernel32    = syscall.NewLazyDLL("kernel32.dll")
	lockFileEx  = kernel32.NewProc("LockFileEx")
	setFileInfo = kernel32.NewProc("SetFileInformationByHandle")
)

const (
	errSharing   = syscall.Errno(32)
	errLockHeld  = syscall.Errno(33)
	errIoPending = syscall.Errno(997)
)

// the kernel drops the lock when the process dies, however it dies. The locked byte is far past the text, so anyone can read who holds it
func tryLock(f *os.File) (bool, error) {
	ov := syscall.Overlapped{Offset: 1 << 30}
	r, _, e := lockFileEx.Call(f.Fd(), 3, 0, 1, 0, uintptr(unsafe.Pointer(&ov)))
	if r != 0 {
		return true, nil
	}
	if e == errLockHeld || e == errIoPending {
		return false, nil
	}
	return false, e
}

func busy(err error) bool {
	return errors.Is(err, errSharing) || errors.Is(err, errLockHeld) || errors.Is(err, syscall.ERROR_ACCESS_DENIED)
}

// holds the target closed to writers while it checks nobody changed it, then renames over it (POSIX rename: allowed while we hold it)
func swapIn(tmp, target string, unchanged func() (bool, error)) (bool, error) {
	tp, err := syscall.UTF16PtrFromString(target)
	if err != nil {
		return false, err
	}
	guard, err := syscall.CreateFile(tp, syscall.GENERIC_READ, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_DELETE, nil, syscall.OPEN_EXISTING, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil && !errors.Is(err, syscall.ERROR_FILE_NOT_FOUND) {
		return false, err
	}
	if err == nil {
		defer syscall.CloseHandle(guard)
	}
	same, err := unchanged()
	if err != nil || !same {
		return false, err
	}
	return true, posixRename(tmp, target)
}

func posixRename(from, to string) error {
	fp, err := syscall.UTF16PtrFromString(from)
	if err != nil {
		return err
	}
	const deleteAccess = 0x10000
	h, err := syscall.CreateFile(fp, deleteAccess, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE|syscall.FILE_SHARE_DELETE, nil, syscall.OPEN_EXISTING, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return err
	}
	name, err := syscall.UTF16FromString(to)
	if err != nil {
		syscall.CloseHandle(h)
		return err
	}
	// FILE_RENAME_INFO: flags uint32, root handle, name length in bytes, name
	root := unsafe.Sizeof(uintptr(0))
	head := root*2 + 4
	buf := make([]byte, head+uintptr(len(name))*2+8)
	*(*uint32)(unsafe.Pointer(&buf[0])) = 3 // replace | posix
	*(*uint32)(unsafe.Pointer(&buf[root*2])) = uint32(len(name)-1) * 2
	for i, c := range name {
		buf[int(head)+i*2] = byte(c)
		buf[int(head)+i*2+1] = byte(c >> 8)
	}
	r, _, e := setFileInfo.Call(uintptr(h), 22, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	syscall.CloseHandle(h)
	if r != 0 {
		return nil
	}
	if busy(e) {
		return e
	}
	return os.Rename(from, to) // not NTFS
}
