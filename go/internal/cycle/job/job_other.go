//go:build !windows

package job

import (
	"bufio"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
)

type tree struct{ loose, low bool }

func (t *tree) prepare(c *exec.Cmd, loose, low bool) {
	t.loose, t.low = loose, low
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

func (t *tree) adopt(c *exec.Cmd) {
	if t.low {
		syscall.Setpriority(syscall.PRIO_PGRP, c.Process.Pid, 5)
	}
}

func (t *tree) end(p *os.Process) {
	if p != nil && t.loose {
		p.Signal(syscall.SIGTERM)
	} else if p != nil {
		syscall.Kill(-p.Pid, syscall.SIGKILL)
	}
}

func (t *tree) close() {}

func (t *tree) peakMB() int { return 0 }

func Leave(c *exec.Cmd, low bool) error {
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return c.Start()
}

func Load() (idle, all int64) {
	b, err := os.ReadFile("/proc/stat")
	l, _, _ := strings.Cut(string(b), "\n")
	f := strings.Fields(l)
	if err != nil || len(f) < 6 || f[0] != "cpu" {
		return 0, 0
	}
	for i, x := range f[1:min(len(f), 9)] { //what comes after is in user already
		n, _ := strconv.ParseInt(x, 10, 64)
		all += n
		if i == 3 || i == 4 {
			idle += n
		}
	}
	return idle, all
}

func FreeMB() int {
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		out, err := exec.Command("vm_stat").Output()
		if err != nil {
			return 4096
		}
		return vmStat(string(out))
	}
	defer f.Close()
	for s := bufio.NewScanner(f); s.Scan(); {
		if p := strings.Fields(s.Text()); len(p) > 1 && p[0] == "MemAvailable:" {
			kb, _ := strconv.Atoi(p[1])
			return kb >> 10
		}
	}
	return 4096
}

func vmStat(text string) int {
	page, free := 4096, 0
	for l := range strings.Lines(text) {
		if _, x, ok := strings.Cut(l, "page size of "); ok {
			page, _ = strconv.Atoi(strings.Fields(x)[0])
		}
		k, v, ok := strings.Cut(l, ":")
		if ok && (k == "Pages free" || k == "Pages inactive" || k == "Pages purgeable") {
			n, _ := strconv.Atoi(strings.Trim(strings.TrimSpace(v), "."))
			free += n
		}
	}
	return free * (page >> 10) >> 10
}
