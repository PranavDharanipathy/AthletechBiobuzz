//go:build !windows

package swarm

import (
	"os/exec"
	"syscall"
)

type tree struct{ c *exec.Cmd }

func startTree(c *exec.Cmd) (*tree, error) {
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := c.Start(); err != nil {
		return nil, err
	}
	return &tree{c}, nil
}

func (t *tree) kill() { syscall.Kill(-t.c.Process.Pid, syscall.SIGKILL) }

func (t *tree) close() {}

func shell() string { return "sh" }
