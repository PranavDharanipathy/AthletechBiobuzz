package daemon

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"biobuzz/internal/cycle/build"
	"biobuzz/internal/cycle/job"
	"biobuzz/internal/proc"
	"biobuzz/internal/repo"
)

const idleMinutes = "30"

var javacParts = []string{"api", "code", "comp", "file", "jvm", "main", "model", "parser", "processing", "resources", "tree", "util"}

// C1 only: a quarter of the processor time and as fast for a javac that runs a few times an hour
var jvmFlags = []string{"-Xms64m", "-Xmx400m", "-Xss2m", "-XX:MaxMetaspaceSize=160m", "-XX:ReservedCodeCacheSize=48m", "-XX:TieredStopAtLevel=1", "-XX:+UseSerialGC", "-XX:MinHeapFreeRatio=10", "-XX:MaxHeapFreeRatio=30",
	"-XX:-UsePerfData", "-Xlog:disable", "-Xlog:all=error:stderr"}

type server struct{ home, id string }

func current() (*server, error) {
	home, err := jdk()
	if err != nil {
		return nil, err
	}
	src := repo.Path("go/translate/Server.java")
	s := build.ReadFile(src)
	if build.Absent(s) {
		return nil, errors.New("no " + src)
	}
	release := build.ReadFile(home + "/release")
	return &server{home, build.HashBytes([]byte(s.Hash + release.Hash + home + strings.Join(jvmFlags, " ")))[:12]}, nil
}

func (s *server) jar() string { return out("server-" + s.id + ".jar") }

func exports() []string {
	var a []string
	for _, p := range javacParts {
		a = append(a, "--add-exports", "jdk.compiler/com.sun.tools.javac."+p+"=ALL-UNNAMED")
	}
	return a
}

// one request: its reply lines, split
func (s *server) ask(ctx context.Context, args ...string) ([][]string, int, error) {
	for try := range 3 {
		info, err := s.running()
		if err != nil {
			if info, err = s.start(ctx); err != nil {
				return nil, 0, err
			}
		}
		lines, code, err := talk(ctx, info, args)
		if err == nil || ctx.Err() != nil || try == 2 {
			return lines, code, errors.Join(err, ctx.Err())
		}
		//it went away between the look and the call, or died answering
		forget(info)
	}
	panic("not reached")
}

type address struct {
	port, token, pid, id string
	text                 string
}

func readAddress() (address, error) {
	b, err := os.ReadFile(out("server.txt"))
	if err != nil {
		return address{}, err
	}
	l := strings.Split(string(b), "\n")
	if len(l) < 5 {
		return address{}, errors.New("server.txt is cut short")
	}
	return address{l[0], l[1], l[2], l[3], string(b)}, nil
}

func (s *server) running() (address, error) {
	a, err := readAddress()
	if err == nil && a.id != s.id {
		return a, errors.New("another version is running")
	}
	return a, err
}

func forget(a address) {
	if now, err := readAddress(); err == nil && now.text == a.text {
		os.Remove(out("server.txt"))
	}
}

func talk(ctx context.Context, a address, args []string) ([][]string, int, error) {
	d := net.Dialer{Timeout: 2 * time.Second}
	c, err := d.DialContext(ctx, "tcp", "127.0.0.1:"+a.port)
	if err != nil {
		return nil, 0, err
	}
	defer c.Close()
	stop := context.AfterFunc(ctx, func() { c.Close() })
	defer stop()
	var b strings.Builder
	b.WriteString(a.token + "\n")
	for _, x := range args {
		b.WriteString(escape.Replace(x) + "\n")
	}
	b.WriteString("\n")
	if _, err := c.Write([]byte(b.String())); err != nil {
		return nil, 0, err
	}
	var lines [][]string
	in := bufio.NewReaderSize(c, 1<<16)
	for {
		l, err := in.ReadString('\n')
		if err != nil {
			return nil, 0, fmt.Errorf("the javac server stopped answering: %w", err)
		}
		p := strings.Split(strings.TrimSuffix(l, "\n"), "\t")
		for i := range p {
			p[i] = unescape(p[i])
		}
		if p[0] == "X" && len(p) == 2 {
			code, err := strconv.Atoi(p[1])
			return lines, code, err
		}
		lines = append(lines, p)
	}
}

var escape = strings.NewReplacer(`\`, `\\`, "\n", `\n`, "\t", `\t`)

func unescape(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 == len(s) {
			b.WriteByte(s[i])
			continue
		}
		i++
		switch s[i] {
		case 'n':
			b.WriteByte('\n')
		case 't':
			b.WriteByte('\t')
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

func (s *server) start(ctx context.Context) (address, error) {
	unlock, err := build.Lock(ctx, out("server.lock"))
	if err != nil {
		return address{}, err
	}
	defer unlock()
	if a, err := s.running(); err == nil {
		return a, nil
	}
	if a, err := readAddress(); err == nil {
		short, cancel := context.WithTimeout(ctx, 3*time.Second)
		talk(short, a, []string{"stop"})
		cancel()
		forget(a)
	}
	if err := s.compile(ctx); err != nil {
		return address{}, err
	}
	args := append(append([]string(nil), jvmFlags...), exports()...)
	args = append(args, "-cp", s.jar(), "Server", out(""), s.id, idleMinutes)
	c := proc.Command(tool(s.home, "java"), args...)
	c.Dir = out("")
	log, err := os.Create(out("server-log.txt"))
	if err != nil {
		return address{}, err
	}
	defer log.Close()
	c.Stdout, c.Stderr = log, log
	if err := job.Leave(c, false); err != nil {
		return address{}, err
	}
	gone := make(chan struct{})
	go func() { c.Process.Wait(); close(gone) }()
	for limit := time.Now().Add(30 * time.Second); time.Now().Before(limit); {
		if a, err := s.running(); err == nil {
			return a, nil
		}
		select {
		case <-ctx.Done():
			return address{}, ctx.Err()
		case <-gone:
			b, _ := os.ReadFile(out("server-log.txt"))
			return address{}, fmt.Errorf("the javac server didn't start:\n%s", tail(string(b), 10))
		case <-time.After(4 * time.Millisecond):
		}
	}
	return address{}, errors.New("the javac server took over 30 s to start (go/.bb/server-log.txt)")
}

func (s *server) compile(ctx context.Context) error {
	if _, err := os.Stat(s.jar()); err == nil {
		return nil
	}
	dir, err := os.MkdirTemp(out(""), "server-classes")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	args := append([]string{"-J-Xshare:auto", "-J-XX:+UseSerialGC", "-J-XX:TieredStopAtLevel=1", "-nowarn", "-proc:none", "-encoding", "UTF-8", "-d", dir}, exports()...)
	c := job.New(ctx, tool(s.home, "javac"), append(args, repo.Path("go/translate/Server.java"))...)
	c.Normal = true
	text, err := c.CombinedOutput()
	if err != nil {
		return fmt.Errorf("Server.java doesn't compile: %w\n%s", err, tail(string(text), 20))
	}
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	es, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range es {
		c, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return err
		}
		w, err := z.CreateHeader(&zip.FileHeader{Name: e.Name(), Method: zip.Store})
		if err == nil {
			_, err = w.Write(c)
		}
		if err != nil {
			return err
		}
	}
	if err := z.Close(); err != nil {
		return err
	}
	s.sweep()
	return build.WriteFile(s.jar(), b.Bytes())
}

// other versions' files; one that's still in use can't be removed and goes next time
func (s *server) sweep() {
	old, _ := filepath.Glob(out("server-*"))
	for _, p := range old {
		if strings.HasSuffix(p, ".jar") && !strings.Contains(p, s.id) {
			os.Remove(p)
		}
	}
}
