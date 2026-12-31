package swarm

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"unsafe"

	"biobuzz/internal/proc"
)

var (
	createJob = kernel32.NewProc("CreateJobObjectW")
	setJob    = kernel32.NewProc("SetInformationJobObject")
	putInJob  = kernel32.NewProc("AssignProcessToJobObject")
	endJob    = kernel32.NewProc("TerminateJobObject")
)

func quiet(c *exec.Cmd) {
	const belowNormal, newGroup = 0x4000, 0x200
	proc.Hide(c)
	c.SysProcAttr.CreationFlags |= belowNormal | newGroup
}

type tree struct {
	c   *exec.Cmd
	job syscall.Handle
}

// everything it starts dies with it, and with us
func startTree(c *exec.Cmd) (*tree, error) {
	quiet(c)
	// JOBOBJECT_EXTENDED_LIMIT_INFORMATION, only LimitFlags set: kill on close
	var lim [144]byte
	*(*uint32)(unsafe.Pointer(&lim[16])) = 0x2000
	h, _, _ := createJob.Call(0, 0)
	t := &tree{c: c, job: syscall.Handle(h)}
	if h != 0 {
		setJob.Call(h, 9, uintptr(unsafe.Pointer(&lim[0])), unsafe.Sizeof(lim))
	}
	if err := c.Start(); err != nil {
		t.close()
		return nil, err
	}
	const quotaAndTerminate = 0x0100 | 0x0001
	if p, err := syscall.OpenProcess(quotaAndTerminate, false, uint32(c.Process.Pid)); err == nil {
		putInJob.Call(h, uintptr(p))
		syscall.CloseHandle(p)
	}
	return t, nil
}

func (t *tree) kill() {
	endJob.Call(uintptr(t.job), 1)
	t.c.Process.Kill()
}

func (t *tree) close() {
	if t.job != 0 {
		syscall.CloseHandle(t.job)
	}
}

// not the bash in System32: that one is WSL
func shell() string {
	if p, err := exec.LookPath("sh"); err == nil {
		return p
	}
	for _, d := range []string{os.Getenv("ProgramFiles"), filepath.Join(os.Getenv("LocalAppData"), "Programs")} {
		if p := filepath.Join(d, "Git", "bin", "sh.exe"); d != "" {
			if _, err := os.Stat(p); err == nil {
				return p
			}
		}
	}
	return "sh"
}
