package tuningpull

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"biobuzz/internal/proc"
	"biobuzz/internal/repo"
)

// a run is new when its key file is; rewritten: the robot writes that file again after it was pulled
type runSet struct {
	dir, file string
	name      *regexp.Regexp
	rewritten bool
}

const robotData = "/sdcard/FIRST/data/"

var (
	stamp   = regexp.MustCompile(`^\d{8}-\d{6}$`)
	sumLine = regexp.MustCompile(`^([0-9a-f]{32}) [ *]?(/.*)$`)
	sets    = []runSet{
		{"TunerTeleOp", "loop.csv", stamp, false},
		{"TurretAutotune", "result.csv", regexp.MustCompile(`^\d{8}-\d{6}(-[a-z]+)?$`), false},
		{"DriveAutotune", "result.csv", stamp, false},
		{"ShooterHyperTuning", "gains.csv", stamp, false},
		{"FlywheelAgent/agent", "result.properties", stamp, true},
		{"FlywheelAgent/human", "plant.properties", stamp, false},
		{"MatchLoadTuner", "result.properties", stamp, false},
		{"RobotLog", "frames.bin", regexp.MustCompile(`^\d{8}-\d{6}-[A-Za-z0-9]+$`), false},
	}
)

type puller struct {
	adb  func(timeout time.Duration, args ...string) (string, error)
	logs string
}

// SDK folder: local.properties, then the environment, then where Android Studio puts it
func findADB() string {
	var sdks []string
	if p, err := readProperties(repo.Path("local.properties")); err == nil {
		sdks = append(sdks, p.m["sdk.dir"])
	}
	home, _ := os.UserHomeDir()
	sdks = append(sdks, os.Getenv("ANDROID_HOME"), os.Getenv("ANDROID_SDK_ROOT"), filepath.Join(os.Getenv("LOCALAPPDATA"), "Android", "Sdk"), filepath.Join(home, "Library", "Android", "sdk"), filepath.Join(home, "Android", "Sdk"))
	exe := "adb"
	if runtime.GOOS == "windows" {
		exe = "adb.exe"
	}
	for _, sdk := range sdks {
		if p := filepath.Join(sdk, "platform-tools", exe); sdk != "" && isFile(p) {
			return p
		}
	}
	p, _ := exec.LookPath("adb")
	return p
}

func runADB(exe string) func(time.Duration, ...string) (string, error) {
	return func(timeout time.Duration, args ...string) (string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		c := exec.CommandContext(ctx, exe, args...)
		proc.Hide(c)
		//the first call may start the adb server, which keeps our pipe open for good
		c.WaitDelay = 300 * time.Millisecond
		var out bytes.Buffer
		c.Stdout, c.Stderr = &out, &out
		err := c.Run()
		if errors.Is(err, exec.ErrWaitDelay) {
			err = nil
		}
		if ctx.Err() != nil {
			err = fmt.Errorf("no answer in %v", timeout)
		}
		return out.String(), err
	}
}

// a running adb server answers in a millisecond, a new adb process takes 50
func serverDevices() (string, error) {
	if os.Getenv("ANDROID_ADB_SERVER_PORT") != "" || os.Getenv("ADB_SERVER_SOCKET") != "" {
		return "", errors.New("the server is somewhere else")
	}
	c, err := net.DialTimeout("tcp", "127.0.0.1:5037", 100*time.Millisecond)
	if err != nil {
		return "", err
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(2 * time.Second))
	const ask = "host:devices"
	if _, err := fmt.Fprintf(c, "%04x%s", len(ask), ask); err != nil {
		return "", err
	}
	reply, err := io.ReadAll(c)
	if err != nil {
		return "", err
	}
	if len(reply) < 8 || string(reply[:4]) != "OKAY" {
		return "", errors.New("not an adb server")
	}
	return string(reply[8:]), nil
}

func (p *puller) devices() []string {
	var out []string
	text, err := serverDevices()
	if err != nil {
		if text, err = p.adb(10*time.Second, "devices"); err != nil {
			return nil
		}
	}
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r", ""), "\n") {
		if serial, ok := strings.CutSuffix(line, "\tdevice"); ok {
			out = append(out, serial)
		}
	}
	return out
}

// the robot is the device with the FTC folder (a phone may be plugged in too)
func (p *puller) robot() string {
	all := p.devices()
	if len(all) < 2 {
		return strings.Join(all, "")
	}
	for _, serial := range all {
		if out, err := p.adb(5*time.Second, "-s", serial, "shell", "ls -d "+robotData+" 2>/dev/null"); err == nil && strings.Contains(out, robotData) {
			return serial
		}
	}
	return all[0]
}

type remoteRun struct {
	set  runSet
	name string
	size int64
	sum  string // md5, of the files that get rewritten
}

// one adb round trip lists every set's runs
func (p *puller) list(serial string) (map[string][]remoteRun, error) {
	var globs, again []string
	for _, s := range sets {
		globs = append(globs, robotData+s.dir+"/*/"+s.file)
		if s.rewritten {
			again = append(again, robotData+s.dir+"/*/"+s.file)
		}
	}
	//a new table is often as long as the old one, to the byte
	text, err := p.adb(20*time.Second, "-s", serial, "shell", "stat -c '%n %s' "+strings.Join(globs, " ")+" 2>/dev/null; md5sum "+strings.Join(again, " ")+" 2>/dev/null; true")
	if err != nil {
		return nil, err
	}
	out := map[string][]remoteRun{}
	sums := map[string]string{}
	for _, line := range strings.Split(text, "\n") {
		if m := sumLine.FindStringSubmatch(strings.TrimSpace(line)); m != nil {
			sums[m[2]] = m[1]
			continue
		}
		file, size, ok := strings.Cut(strings.TrimSpace(line), " ")
		n, err := strconv.ParseInt(size, 10, 64)
		if !ok || err != nil {
			continue
		}
		folder := path.Dir(file)
		for _, s := range sets {
			if robotData+s.dir == path.Dir(folder) && s.file == path.Base(file) && s.name.MatchString(path.Base(folder)) {
				out[s.dir] = append(out[s.dir], remoteRun{set: s, name: path.Base(folder), size: n})
			}
		}
	}
	for dir, list := range out {
		for i, r := range list {
			list[i].sum = sums[robotData+dir+"/"+r.name+"/"+r.set.file]
		}
	}
	return out, nil
}

// bytes of a pulled key file; a gzipped one says its size in its last 4 bytes. -1: not here
func localSize(file string) int64 {
	if s, err := os.Stat(file); err == nil {
		return s.Size()
	}
	f, err := os.Open(file + ".gz")
	if err != nil {
		return -1
	}
	defer f.Close()
	var b [4]byte
	s, err := f.Stat()
	if err != nil || s.Size() < 4 {
		return -1
	}
	if _, err := f.ReadAt(b[:], s.Size()-4); err != nil {
		return -1
	}
	return int64(binary.LittleEndian.Uint32(b[:]))
}

func (p *puller) needs(r remoteRun) bool {
	folder := filepath.Join(p.logs, filepath.FromSlash(r.set.dir), r.name)
	have := localSize(filepath.Join(folder, r.set.file))
	if r.set.rewritten {
		sum, err := fileSum(filepath.Join(folder, r.set.file))
		return have != r.size || r.sum != "" && err == nil && sum != r.sum
	}
	if have < 0 {
		_, err := os.Stat(folder)
		return err != nil
	}
	//a pull that was cut off, or a run that was still being recorded
	return have < r.size
}

// into a side folder first, so a pulled run is either all there or not there
func (p *puller) fetch(serial string, r remoteRun, side string) error {
	tmp := filepath.Join(side, strings.ReplaceAll(r.set.dir, "/", "-"))
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		return err
	}
	if out, err := p.adb(120*time.Second, "-s", serial, "pull", robotData+r.set.dir+"/"+r.name, tmp); err != nil {
		lines := strings.Split(strings.TrimSpace(out), "\n")
		return fmt.Errorf("%w: %s", err, strings.ReplaceAll(strings.TrimSpace(lines[len(lines)-1]), serial, "robot"))
	}
	got := filepath.Join(tmp, r.name)
	if n := localSize(filepath.Join(got, r.set.file)); n < r.size {
		return fmt.Errorf("only %d of %d bytes of %s came", max(n, 0), r.size, r.set.file)
	}
	to := filepath.Join(p.logs, filepath.FromSlash(r.set.dir), r.name)
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	if _, err := os.Stat(to); err != nil {
		return move(got, to)
	}
	return filepath.WalkDir(got, func(file string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(got, file)
		if err != nil {
			return err
		}
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(to, rel), 0o755)
		}
		return move(file, filepath.Join(to, rel))
	})
}

// a virus scanner holds new files open for a moment
func move(from, to string) error {
	err := os.Rename(from, to)
	for wait := 20 * time.Millisecond; err != nil && !errors.Is(err, fs.ErrNotExist) && wait < 2*time.Second; wait *= 2 {
		time.Sleep(wait)
		err = os.Rename(from, to)
	}
	return err
}

func (p *puller) sideFolder() (string, error) {
	if err := os.MkdirAll(p.logs, 0o755); err != nil {
		return "", err
	}
	left, _ := filepath.Glob(filepath.Join(p.logs, ".pull-*"))
	for _, old := range left {
		if s, err := os.Stat(old); err == nil && time.Since(s.ModTime()) > time.Hour {
			os.RemoveAll(old)
		}
	}
	return os.MkdirTemp(p.logs, ".pull-")
}

// Pull brings the robot's new tuner runs into logs/, if a robot is on adb. It never fails: what went wrong is in the lines.
func Pull() []string {
	exe := findADB()
	if exe == "" {
		return []string{"tuning: no adb, not pulling"}
	}
	p := &puller{adb: runADB(exe), logs: repo.Path("logs")}
	return p.pull()
}

func (p *puller) pull() []string {
	serial := p.robot()
	if serial == "" {
		return []string{"tuning: no robot on adb, not pulling"}
	}
	return p.from(serial)
}

func (p *puller) from(serial string) []string {
	found, err := p.list(serial)
	if err != nil {
		return []string{fmt.Sprintf("tuning: couldn't list the robot's runs (%v), going on without them", err)}
	}
	var todo []remoteRun
	for _, s := range sets {
		for _, r := range found[s.dir] {
			if p.needs(r) {
				todo = append(todo, r)
			}
		}
	}
	errs := make([]error, len(todo))
	if len(todo) > 0 {
		side, err := p.sideFolder()
		if err != nil {
			return []string{fmt.Sprintf("tuning: can't write into logs (%v), not pulling", err)}
		}
		defer os.RemoveAll(side)
		var wg sync.WaitGroup
		slots := make(chan struct{}, 3)
		for i, r := range todo {
			wg.Go(func() {
				slots <- struct{}{}
				defer func() { <-slots }()
				errs[i] = p.fetch(serial, r, side)
			})
		}
		wg.Wait()
	}
	var out []string
	for _, s := range sets {
		if len(found[s.dir]) == 0 {
			out = append(out, "tuning: nothing in "+robotData+s.dir)
			continue
		}
		pulled := 0
		for i, r := range todo {
			if r.set.dir != s.dir {
				continue
			}
			if errs[i] != nil {
				out = append(out, fmt.Sprintf("tuning: couldn't pull %s (%v)", r.name, errs[i]))
				continue
			}
			pulled++
		}
		out = append(out, fmt.Sprintf("tuning: pulled %d new from %s%s", pulled, robotData, s.dir))
	}
	return out
}
