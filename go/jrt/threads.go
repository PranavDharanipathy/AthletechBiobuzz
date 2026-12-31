package jrt

import "runtime"

type Thread struct{ id int64 }

// goroutines have no id Java code could use: every one is "main"
var mainThread = &Thread{1}

func Thread_currentThread() *Thread { return mainThread }

func (t *Thread) GetId() int64    { return t.id }
func (t *Thread) ThreadId() int64 { return t.id }
func (t *Thread) GetName() string { return "main" }

type ThreadMXBean struct{}

var threadBean = &ThreadMXBean{}

func ManagementFactory_getThreadMXBean() *ThreadMXBean { return threadBean }

func (*ThreadMXBean) IsThreadAllocatedMemorySupported() bool  { return true }
func (*ThreadMXBean) IsThreadAllocatedMemoryEnabled() bool    { return true }
func (*ThreadMXBean) SetThreadAllocatedMemoryEnabled(on bool) {}

// Go only counts for the whole process
func (*ThreadMXBean) GetThreadAllocatedBytes(id int64) int64 {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return int64(m.TotalAlloc)
}
