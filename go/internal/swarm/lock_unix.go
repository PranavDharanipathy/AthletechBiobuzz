//go:build !windows

package swarm

import (
	"errors"
	"os"
	"syscall"
)

func tryLock(f *os.File) (bool, error) {
	err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EINTR) {
		return false, nil
	}
	return false, err
}

func busy(err error) bool { return false }

func swapIn(tmp, target string, unchanged func() (bool, error)) (bool, error) {
	same, err := unchanged()
	if err != nil || !same {
		return false, err
	}
	return true, os.Rename(tmp, target)
}
