package cycle

import (
	"context"
	"path/filepath"
	"syscall"
	"unsafe"
)

// sends each changed file under root, "" when Windows lost count
func watchTree(ctx context.Context, root string, saves chan<- string) error {
	p, err := syscall.UTF16PtrFromString(filepath.FromSlash(root))
	if err != nil {
		return err
	}
	h, err := syscall.CreateFile(p, syscall.FILE_LIST_DIRECTORY, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE|syscall.FILE_SHARE_DELETE, nil, syscall.OPEN_EXISTING, syscall.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return err
	}
	bad := make(chan error, 1)
	go func() { bad <- follow(h, saves) }()
	select {
	case err := <-bad:
		syscall.CloseHandle(h)
		return err
	case <-ctx.Done():
		//the read can't be interrupted for sure: it ends with the process
		syscall.CancelIoEx(h, nil)
		return ctx.Err()
	}
}

func follow(h syscall.Handle, saves chan<- string) error {
	const names, sizes, writes = 0x1 | 0x2, 0x8, 0x10
	buf := make([]uint32, 16<<10)
	for {
		var n uint32
		if err := syscall.ReadDirectoryChanges(h, (*byte)(unsafe.Pointer(&buf[0])), uint32(len(buf)*4), true, names|sizes|writes, &n, nil, 0); err != nil {
			return err
		}
		if n == 0 {
			saves <- ""
			continue
		}
		b := unsafe.Slice((*byte)(unsafe.Pointer(&buf[0])), n)
		for {
			e := (*syscall.FileNotifyInformation)(unsafe.Pointer(&b[0]))
			name := syscall.UTF16ToString(unsafe.Slice(&e.FileName, e.FileNameLength/2))
			if rel := filepath.ToSlash(name); counts(rel) {
				saves <- rel
			}
			if e.NextEntryOffset == 0 {
				break
			}
			b = b[e.NextEntryOffset:]
		}
	}
}
