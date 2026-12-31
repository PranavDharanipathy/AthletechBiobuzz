package build

import (
	"sync"
	"time"
)

var ticks = kernel32.NewProc("GetTickCount64")

// Booted is when this PC started
var Booted = sync.OnceValue(func() int64 {
	ms, _, _ := ticks.Call()
	return time.Now().Add(-time.Duration(ms) * time.Millisecond).UnixNano()
})
