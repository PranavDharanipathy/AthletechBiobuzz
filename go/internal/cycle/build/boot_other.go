//go:build !windows && !darwin

package build

import (
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Booted is when this PC started
var Booted = sync.OnceValue(func() int64 {
	b, _ := os.ReadFile("/proc/uptime")
	up, _, _ := strings.Cut(string(b), " ")
	s, err := strconv.ParseFloat(up, 64)
	if err != nil {
		return 0
	}
	return time.Now().Add(-time.Duration(s * float64(time.Second))).UnixNano()
})
