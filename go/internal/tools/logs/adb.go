package logs

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"biobuzz/internal/logdirs"
	"biobuzz/internal/proc"
)

const activeSeconds = 60

type robot struct{ serial string }

type result struct {
	code        int
	out, errOut string
}

// err only if adb itself didn't run or ran out of time
func (r *robot) run(timeout time.Duration, args ...string) (result, error) {
	full := args
	if r.serial != "" && args[0] != "devices" {
		full = append([]string{"-s", r.serial}, args...)
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	c := exec.CommandContext(ctx, logdirs.ADB(), full...)
	proc.Hide(c)
	c.WaitDelay = 5 * time.Second
	var out, errOut strings.Builder
	c.Stdout, c.Stderr = &out, &errOut
	err := c.Run()
	res := result{0, logdirs.Universal(out.String()), logdirs.Universal(errOut.String())}
	if ctx.Err() != nil {
		return res, fmt.Errorf("adb %s: no answer in %s", args[0], timeout)
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		res.code = exit.ExitCode()
		return res, nil
	}
	//adb's server, started by this very command, can hold on to its output
	if errors.Is(err, exec.ErrWaitDelay) {
		err = nil
	}
	return res, err
}

const endMark = "bb-end:"

// a robot that drops halfway can look like one with fewer files (adb may even exit 0), so every command says when it's done and with
// what exit code. The python took such a drop for "no files" and said it was safe to unplug
func (r *robot) shell(cmd string) (out string, code int, err error) {
	res, err := r.run(600*time.Second, "shell", cmd+"; echo "+endMark+"$?")
	if err != nil {
		return "", 0, err
	}
	at := strings.LastIndex(res.out, endMark)
	if at >= 0 {
		code, err = strconv.Atoi(strings.TrimSpace(res.out[at+len(endMark):]))
	}
	if at < 0 || err != nil {
		return "", 0, fmt.Errorf("the robot stopped answering (unplugged?) %s", tail(strings.TrimSpace(res.errOut), 120))
	}
	return res.out[:at], code, nil
}

func device() (*robot, error) {
	r := &robot{}
	res, err := r.run(15*time.Second, "devices")
	if err != nil {
		return nil, err
	}
	var serials []string
	lines := strings.Split(res.out, "\n")
	for _, l := range lines[1:] {
		if strings.HasSuffix(strings.TrimSpace(l), "device") {
			serials = append(serials, strings.Fields(l)[0])
		}
	}
	if len(serials) == 0 {
		return nil, errors.New("no robot on adb (USB or Wi-Fi adb connect 192.168.43.1:5555)")
	}
	if len(serials) > 1 {
		return nil, errors.New("more than one device on adb: unplug the others")
	}
	r.serial = serials[0]
	return r, nil
}

type remoteFile struct {
	rel, md5    string
	dated       bool
	mtime, size int64
}

// first n-1 words and the rest of the line
func words(line string, n int) []string {
	var out []string
	rest := strings.TrimSpace(line)
	for len(out) < n-1 {
		i := strings.IndexAny(rest, " \t")
		if i < 0 {
			break
		}
		out = append(out, rest[:i])
		rest = strings.TrimLeft(rest[i:], " \t")
	}
	if rest != "" {
		out = append(out, rest)
	}
	return out
}

type dated struct {
	rel         string
	mtime, size int64
}

func (r *robot) dates(path string) ([]dated, error) {
	text, _, err := r.shell(fmt.Sprintf("cd %s 2>/dev/null && find %s -type f -exec stat -c '%%Y %%s %%n' {} + 2>/dev/null", logdirs.RobotData, path))
	if err != nil {
		return nil, err
	}
	var out []dated
	for _, line := range strings.Split(text, "\n") {
		p := words(line, 3)
		if len(p) != 3 {
			continue
		}
		mtime, e1 := strconv.ParseInt(p[0], 10, 64)
		size, e2 := strconv.ParseInt(p[1], 10, 64)
		if e1 != nil || e2 != nil {
			return nil, fmt.Errorf("robot stat: %q", line)
		}
		out = append(out, dated{p[2], mtime, size})
	}
	return out, nil
}

// files under one kind in md5sum's order, and the robot's clock. The clock is read last: read first, a file written while the robot was
// still hashing looked like it came from the future, which means "not being written"
func (r *robot) listing(kind string) (files []*remoteFile, now int64, err error) {
	sums, _, err := r.shell(fmt.Sprintf("cd %s 2>/dev/null && find %s -type f -exec md5sum {} + 2>/dev/null", logdirs.RobotData, kind))
	if err != nil {
		return nil, 0, err
	}
	dates, err := r.dates(kind)
	if err != nil {
		return nil, 0, err
	}
	date, _, err := r.shell("date +%s")
	if err != nil {
		return nil, 0, err
	}
	if now, err = strconv.ParseInt(strings.TrimSpace(date), 10, 64); err != nil {
		return nil, 0, fmt.Errorf("robot clock: %q", strings.TrimSpace(date))
	}
	byName := map[string]*remoteFile{}
	file := func(rel string) *remoteFile {
		f := byName[rel]
		if f == nil {
			f = &remoteFile{rel: rel}
			byName[rel] = f
			files = append(files, f)
		}
		return f
	}
	for _, line := range strings.Split(sums, "\n") {
		if p := words(line, 2); len(p) == 2 {
			file(p[1]).md5 = p[0]
		}
	}
	//one without an md5 can never verify, so its folder is never deleted
	for _, d := range dates {
		f := file(d.rel)
		f.dated, f.mtime, f.size = true, d.mtime, d.size
	}
	return files, now, nil
}

// the folder still holds exactly the files that were checked
func (r *robot) unchanged(item string, group []*remoteFile) error {
	now, err := r.dates(quote(item))
	if err != nil {
		return err
	}
	want := map[dated]bool{}
	for _, f := range group {
		want[dated{f.rel, f.mtime, f.size}] = true
	}
	for _, d := range now {
		if !want[d] {
			return fmt.Errorf("%s was written meanwhile", d.rel)
		}
	}
	if len(now) != len(want) {
		return fmt.Errorf("%d files there, %d checked", len(now), len(want))
	}
	return nil
}

func (r *robot) kinds() (known, unknown []string, err error) {
	names, _, err := r.shell(fmt.Sprintf("ls %s 2>/dev/null", logdirs.RobotData))
	if err != nil {
		return nil, nil, err
	}
	for _, n := range strings.Split(names, "\n") {
		n = strings.TrimSpace(n)
		if n == "" {
			continue
		}
		if _, ok := logdirs.Kinds[n]; ok {
			known = append(known, n)
		} else {
			unknown = append(unknown, n)
		}
	}
	return known, unknown, nil
}

func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
