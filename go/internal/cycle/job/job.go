// Package job runs child processes hidden and takes their whole tree down with the context. They run below normal priority, so a cycle
// never slows down whoever is typing, except the short ones that say Normal.
package job

import (
	"context"
	"errors"
	"os/exec"
	"sync"
	"time"

	"biobuzz/internal/proc"
)

type Cmd struct {
	*exec.Cmd
	ctx  context.Context
	tree tree
	done chan struct{}

	Peak   int // MB the tree held at most, after Wait
	Normal bool
	Loose  bool // what it starts is left alone (gradle's daemon)
}

func New(ctx context.Context, name string, args ...string) *Cmd {
	c := &Cmd{Cmd: proc.Command(name, args...), ctx: ctx, done: make(chan struct{})}
	c.WaitDelay = time.Minute //for what it printed to get here on a busy PC
	return c
}

func (c *Cmd) Start() error {
	if err := c.ctx.Err(); err != nil {
		return err
	}
	if c.Loose {
		c.WaitDelay = 2 * time.Second //gradle's daemon may keep the pipe
	}
	c.tree.prepare(c.Cmd, c.Loose, !c.Normal)
	if err := c.Cmd.Start(); err != nil {
		c.tree.close()
		return err
	}
	c.tree.adopt(c.Cmd)
	go func() {
		select {
		case <-c.ctx.Done():
			c.End()
		case <-c.done:
		}
	}()
	return nil
}

func (c *Cmd) Wait() error {
	err := c.Cmd.Wait()
	if c.Loose && errors.Is(err, exec.ErrWaitDelay) && c.ProcessState.Success() {
		err = nil
	}
	close(c.done)
	c.Peak = c.tree.peakMB()
	c.tree.close()
	if e := c.ctx.Err(); e != nil && err != nil {
		return e
	}
	return err
}

func (c *Cmd) Run() error {
	if err := c.Start(); err != nil {
		return err
	}
	return c.Wait()
}

// End stops it and everything it started
func (c *Cmd) End() { c.tree.end(c.Process) }

type buffer struct {
	sync.Mutex
	b []byte
}

func (l *buffer) Write(p []byte) (int, error) {
	l.Lock()
	defer l.Unlock()
	l.b = append(l.b, p...)
	return len(p), nil
}

func (c *Cmd) CombinedOutput() ([]byte, error) {
	b := &buffer{}
	c.Stdout, c.Stderr = b, b
	err := c.Run()
	return b.b, err
}

// Output is what it printed, and what it complained about apart
func (c *Cmd) Output() (out, errs []byte, err error) {
	a, b := &buffer{}, &buffer{}
	c.Stdout, c.Stderr = a, b
	err = c.Run()
	return a.b, b.b, err
}

func ExitCode(err error) int {
	if err == nil {
		return 0
	}
	if x, ok := err.(*exec.ExitError); ok {
		return x.ExitCode()
	}
	return -1
}
