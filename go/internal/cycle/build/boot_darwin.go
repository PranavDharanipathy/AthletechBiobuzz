package build

import (
	"encoding/binary"
	"sync"
	"syscall"
	"time"
)

// Booted is when this Mac started
var Booted = sync.OnceValue(func() int64 {
	s, err := syscall.Sysctl("kern.boottime")
	if err != nil || len(s) < 8 {
		return 0
	}
	return int64(binary.LittleEndian.Uint64([]byte(s[:8]))) * int64(time.Second)
})
