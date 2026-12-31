package build

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"biobuzz/internal/cycle/job"
)

// The go command compiles every package above a changed one again. Here a package is only compiled again when its own files changed or
// what a package below it shows (its export data) did. The tools, flags and libraries are the go command's.

type source struct {
	path string // the real file
	seen Seen
	text []byte // read when it's compiled
}

// a source as it was when it was last read
type Seen struct {
	File
	Skeleton string
	At       int64
}

// the sources a target has read, so the next look only asks for sizes and times
type seen struct {
	sync.Mutex
	files map[string]Seen
	news  bool
}

func readSeen(file string) *seen {
	s := &seen{files: map[string]Seen{}}
	if b, err := os.ReadFile(file); err != nil || json.Unmarshal(b, &s.files) != nil {
		s.files = map[string]Seen{}
	}
	return s
}

func (s *seen) look(path string) Seen {
	info, err := os.Stat(path)
	if err != nil {
		return Seen{File: File{Size: -1}}
	}
	s.Lock()
	old, ok := s.files[path]
	s.Unlock()
	mtime := info.ModTime().UnixNano()
	if ok && old.Size == info.Size() && old.Mtime == mtime && old.At-mtime > settle && old.At > Booted() {
		return old
	}
	at := time.Now().UnixNano()
	text, err := os.ReadFile(path)
	if err != nil {
		return Seen{File: File{Size: -1}}
	}
	now := Seen{File{int64(len(text)), mtime, HashBytes(text)}, skeleton(path, text), at}
	s.Lock()
	s.files[path], s.news = now, true
	s.Unlock()
	return now
}

func (s *seen) save(file string, used map[string]File) {
	for p := range s.files {
		if _, ok := used[p]; !ok {
			delete(s.files, p)
			s.news = true
		}
	}
	if s.news {
		if b, err := json.Marshal(s.files); err == nil {
			WriteFile(file, b)
		}
	}
}

// a file isn't what it was when the build looked at it
var errMoved = errors.New("the sources changed while they were compiled")

func (s *source) read() error {
	b, err := os.ReadFile(s.path)
	if err != nil || HashBytes(b) != s.seen.Hash {
		return errMoved
	}
	s.text = b
	return nil
}

// GoVersion is the file that changes with Go itself
func GoVersion() string {
	g, err := lookGo()
	if err != nil {
		return ""
	}
	return filepath.Join(filepath.Dir(filepath.Dir(g)), "VERSION")
}

func (old *seen) sources(u *unit) (string, []source) {
	kind := GoCode
	if u.Test {
		kind = GoAll
	}
	n, infos := names(u.Dir, kind)
	list := make([]source, 0, len(infos))
	for f := range infos {
		list = append(list, source{path: u.Dir + "/" + f})
	}
	slices.SortFunc(list, func(a, b source) int { return cmp.Compare(a.path, b.path) })
	Parallel(len(list), runtime.NumCPU(), func(i int) { list[i].seen = old.look(list[i].path) })
	return n, list
}

// Take, without reading what was read before
func (old *seen) take(dirs, files []string) *Stamp {
	s := &Stamp{Dirs: map[string]string{}, Files: map[string]File{}, At: time.Now().UnixNano()}
	for _, d := range dirs {
		n, infos := names(d, GoCode)
		s.Dirs[string(GoCode)+" "+d] = n
		for f := range infos {
			files = append(files, d+"/"+f)
		}
	}
	got := make([]File, len(files))
	Parallel(len(files), runtime.NumCPU(), func(i int) {
		files[i] = filepath.ToSlash(files[i])
		got[i] = old.look(files[i]).File
	})
	for i, f := range files {
		s.Files[f] = got[i]
	}
	return s
}

type snapshot struct {
	stamp *Stamp
	files map[string][]source // by package
	key   string
	cold  string
}

func (t Target) snapshot(p *buildPlan) *snapshot {
	s := &snapshot{files: map[string][]source{}, stamp: &Stamp{Dirs: map[string]string{}, Files: map[string]File{}, At: time.Now().UnixNano(), Padded: true}}
	var b strings.Builder
	old := readSeen(t.out(t.Name + ".seen"))
	for _, u := range p.Hot {
		if u.Dir == "" {
			continue
		}
		n, list := old.sources(u)
		s.files[u.Path] = list
		kind := GoCode
		if u.Test {
			kind = GoAll
		}
		s.stamp.Dirs[string(kind)+" "+u.Dir] = n
		b.WriteString(u.Path + " " + n + "\n")
		for _, f := range list {
			s.stamp.Files[f.path] = f.seen.File
			b.WriteString(f.seen.Skeleton + "\n")
		}
	}
	s.key = HashBytes([]byte(b.String()))
	cold := t.cold(p.Colds, old)
	s.cold = cold.Hash()
	s.stamp.Join(cold)
	old.save(t.out(t.Name+".seen"), s.stamp.Files)
	return s
}

func (t Target) fast(ctx context.Context, tmp string) (*Stamp, error) {
	n := &notes{from: time.Now()}
	s, err := t.steps(ctx, tmp, n)
	os.WriteFile(t.out(t.Name+".steps"), []byte(n.b.String()), 0o644)
	return s, err
}

// what the last build did, when (in s) and on how much processor time
type notes struct {
	sync.Mutex
	from time.Time
	b    strings.Builder
}

func (n *notes) add(what string, from time.Time, c *job.Cmd) {
	n.Lock()
	defer n.Unlock()
	fmt.Fprintf(&n.b, "%-14s %6.2f to %6.2f", what, from.Sub(n.from).Seconds(), time.Since(n.from).Seconds())
	if c != nil && c.ProcessState != nil {
		fmt.Fprintf(&n.b, "  cpu %6.2f", (c.ProcessState.UserTime() + c.ProcessState.SystemTime()).Seconds())
	}
	n.b.WriteByte('\n')
}

func (t Target) steps(ctx context.Context, tmp string, n *notes) (*Stamp, error) {
	file := t.out(t.Name + ".plan")
	p := readPlan(file)
	var s, last *snapshot
	if p != nil && (p.Of != t.Dir || p.How != t.how()) {
		p = nil
	}
	if p != nil {
		if s = t.snapshot(p); s.key != p.Key || s.cold != p.Cold || !p.there() {
			p = nil
		}
	}
	for try := 0; p == nil; try++ {
		start := time.Now().UnixNano()
		made, err := t.makePlan(ctx)
		if err != nil {
			return nil, err
		}
		last, s = s, t.snapshot(made)
		//nobody wrote anything during the plan: by the clock, or because the look before it saw the same
		if s.stamp.TouchedSince(start) && (last == nil || !s.stamp.Same(last.stamp)) {
			if try > 10 {
				return nil, errMoved
			}
			continue
		}
		made.Key, made.Cold = s.key, s.cold
		p = made
		b, err := json.Marshal(p)
		if err == nil {
			err = WriteFile(file, b)
		}
		if err != nil {
			return nil, err
		}
	}
	n.add("look", n.from, nil)
	flags := []string{"-lang=go" + lang(p.Lang), "-complete", "-dwarf=false", "-nolocalimports", "-goversion", p.Ver}
	flags = append(flags, mathFlags(goarch)...)
	object := map[string]string{}
	for path, f := range p.Libs {
		object[path] = f
	}
	//each package as soon as the ones it imports are there
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	all := map[string]*compiled{}
	for _, u := range p.Hot {
		m, need := &compiled{done: make(chan struct{})}, map[string]*compiled{}
		for _, i := range u.Imports {
			if n := all[i]; n != nil {
				need[i] = n
			}
		}
		all[u.Path] = m
		go func() {
			defer close(m.done)
			if m.err = t.fresh(ctx, p, u, s.files[u.Path], need, flags, m, n); m.err != nil {
				stop()
			}
		}()
	}
	var err error
	for _, u := range p.Hot {
		m := all[u.Path]
		<-m.done
		//what was stopped because another one failed isn't the reason
		if m.err != nil && (err == nil || errors.Is(err, context.Canceled)) {
			err = m.err
		}
	}
	if err != nil {
		return nil, err
	}
	for path, m := range all {
		object[path] = m.object
	}
	t.sweepPackages(object)
	if err := t.link(ctx, p, object, tmp, n); err != nil {
		return nil, err
	}
	return s.stamp, os.WriteFile(tmp+".list", []byte(p.tests()), 0o644)
}

var testLine = regexp.MustCompile(`(?m)^\t\{"(Test[^"]*)", `)

// ListEnd is the last line of a list of tests: one that was cut short would leave tests out
const ListEnd = "end\n"

// their names, as the program's own -test.list has them
func (p *buildPlan) tests() string {
	var b strings.Builder
	for _, m := range testLine.FindAllStringSubmatch(p.Main, -1) {
		b.WriteString(m[1] + "\n")
	}
	return b.String() + ListEnd
}

type compiled struct {
	done           chan struct{}
	object, export string
	err            error
}

func short(path string) string {
	return strings.ReplaceAll(path[strings.Index(path, "/")+1:], "/", "_")
}

// the compiled package, from the last time if nothing it's made of changed
func (t Target) fresh(ctx context.Context, p *buildPlan, u *unit, files []source, need map[string]*compiled, flags []string, m *compiled, log *notes) error {
	object := map[string]string{}
	var key strings.Builder
	fmt.Fprintln(&key, p.Ver, flags, stride, u.Path, u.Used)
	for _, f := range files {
		fmt.Fprintln(&key, f.path, f.seen.Hash)
	}
	if u.Path == "main" {
		key.WriteString(p.Main)
	}
	for _, i := range u.Imports {
		n := need[i]
		if n == nil {
			object[i] = p.Libs[i]
			fmt.Fprintln(&key, i, p.Shows[i])
			continue
		}
		if <-n.done; n.err != nil {
			return n.err
		}
		object[i] = n.object
		fmt.Fprintln(&key, i, n.export)
	}
	m.object = t.out("pkg/" + short(u.Path) + "-" + HashBytes([]byte(key.String()))[:16] + ".a")
	x, ok := kept(m.object)
	if !ok {
		var err error
		if x, err = t.compile(ctx, p, u, files, object, flags, m.object, log); err != nil {
			return err
		}
	}
	m.export = x
	return nil
}

// what a package compiled before shows to others. The .export beside it has that and the package's own hash, which is
// looked at when the PC was started since: a power cut can leave half of it
func kept(object string) (string, bool) {
	i, err := os.Stat(object + ".export")
	if err != nil {
		return "", false
	}
	b, err := os.ReadFile(object + ".export")
	l := strings.Split(string(b), "\n")
	if err != nil || len(l) != 4 || l[2] != "end" {
		return "", false
	}
	if i.ModTime().UnixNano() < Booted() {
		a, err := os.ReadFile(object)
		if err != nil || HashBytes(a) != l[1] {
			return "", false
		}
	} else if _, err := os.Stat(object); err != nil {
		return "", false
	}
	now := time.Now()
	os.Chtimes(object+".export", now, now)
	return l[0], true
}

// 1.27 or 1.27.1 -> 1.27
func lang(v string) string {
	p := strings.SplitN(v, ".", 3)
	return strings.Join(p[:min(2, len(p))], ".")
}

func (t Target) compile(ctx context.Context, p *buildPlan, u *unit, files []source, object map[string]string, flags []string, to string, log *notes) (string, error) {
	began := time.Now()
	dir := t.out("src/" + short(u.Path))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return "", err
	}
	files = slices.DeleteFunc(slices.Clone(files), func(f source) bool { return !slices.Contains(u.Files, filepath.Base(f.path)) })
	if u.Path == "main" {
		files = []source{{path: "_testmain.go", text: []byte(p.Main)}}
	}
	errs := make([]error, len(files))
	args := append([]string{"-o", to + ".new", "-p", u.Path, "-trimpath", filepath.FromSlash(dir) + "=>" + filepath.FromSlash(u.Dir), "-importcfg", dir + "/importcfg", "-pack", "-c=" + strconv.Itoa(min(runtime.NumCPU(), 32))}, flags...)
	Parallel(len(files), runtime.NumCPU(), func(i int) {
		if files[i].text == nil {
			if errs[i] = files[i].read(); errs[i] != nil {
				return
			}
		}
		text := files[i].text
		if u.Used {
			text, _, _ = Spread(text)
		}
		at := dir + "/" + filepath.Base(files[i].path)
		if old, err := os.ReadFile(at); err != nil || !bytes.Equal(old, text) {
			errs[i] = os.WriteFile(at, text, 0o644)
		}
	})
	if err := errors.Join(errs...); err != nil {
		return "", err
	}
	for _, f := range files {
		args = append(args, dir+"/"+filepath.Base(f.path))
	}
	var cfg strings.Builder
	for _, i := range u.Imports {
		if i != "unsafe" {
			if object[i] == "" {
				return "", errPlain
			}
			cfg.WriteString("packagefile " + i + "=" + object[i] + "\n")
		}
	}
	if err := os.WriteFile(dir+"/importcfg", []byte(cfg.String()), 0o644); err != nil {
		return "", err
	}
	c := p.tool(ctx, "compile", args)
	text, err := c.CombinedOutput()
	log.add(short(u.Path), began, c)
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		os.Remove(to + ".new")
		return "", &CompileError{t.words(u, files, string(text), err)}
	}
	x, err := exportHash(to + ".new")
	if err != nil {
		return "", err
	}
	a, err := os.ReadFile(to + ".new")
	if err == nil {
		err = Rename(to+".new", to)
	}
	if err != nil {
		return "", err
	}
	return x, WriteFile(to+".export", []byte(x+"\n"+HashBytes(a)+"\nend\n"))
}

func (p *buildPlan) tool(ctx context.Context, name string, args []string) *job.Cmd {
	c := job.New(ctx, p.Tools+"/"+name+exeSuffix(), args...)
	c.Normal = true
	c.Env = append(append(os.Environ(), plain()...), "GOROOT="+p.Goroot)
	return c
}

var goPlace = regexp.MustCompile(`(?m)^(.*[\\/])?([\w.-]+\.go):(\d+)`)

// the compiler's errors with real lines, paths from the repo root
func (t Target) words(u *unit, files []source, text string, err error) string {
	texts := map[string][]byte{}
	for _, f := range files {
		texts[filepath.Base(f.path)] = f.text
	}
	rel, _ := filepath.Rel(filepath.Dir(t.Dir), u.Dir)
	text = goPlace.ReplaceAllStringFunc(strings.ReplaceAll(text, "\r\n", "\n"), func(m string) string {
		g := goPlace.FindStringSubmatch(m)
		n, _ := strconv.Atoi(g[3])
		if u.Used {
			n = RealLine(texts[g[2]], n)
		}
		return fmt.Sprintf("%s/%s:%d", filepath.ToSlash(rel), g[2], n)
	})
	return cmp.Or(strings.TrimSpace(text), err.Error())
}

// the part of the archive that other packages read
func exportHash(a string) (string, error) {
	f, err := os.Open(a)
	if err != nil {
		return "", err
	}
	defer f.Close()
	head := make([]byte, 68)
	if _, err := f.Read(head); err != nil {
		return "", err
	}
	size, err := strconv.Atoi(strings.TrimSpace(string(head[56:66])))
	if err != nil || !strings.HasPrefix(string(head[8:]), "__.PKGDEF") {
		return "", errPlain
	}
	b := make([]byte, size)
	if _, err := f.ReadAt(b, 68); err != nil {
		return "", err
	}
	i := bytes.Index(b, []byte("$$B\n"))
	if i < 0 {
		return "", errPlain
	}
	return HashBytes(b[i:]), nil
}

func (t Target) link(ctx context.Context, p *buildPlan, object map[string]string, to string, log *notes) error {
	began := time.Now()
	var cfg strings.Builder
	for path, f := range object {
		if path != "main" {
			cfg.WriteString("packagefile " + path + "=" + f + "\n")
		}
	}
	file := t.out("src/link.cfg")
	if err := os.WriteFile(file, []byte(cfg.String()), 0o644); err != nil {
		return err
	}
	mode := "exe"
	if goos == "darwin" {
		mode = "pie"
	}
	c := p.tool(ctx, "link", []string{"-o", to, "-importcfg", file, "-buildmode=" + mode, "-s", "-w", "-X", "testing.testBinary=1", "-extld=" + p.CC, object["main"]})
	text, err := c.CombinedOutput()
	log.add("link", began, c)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		//the go command knows more ways to link, or says better what is missing
		log.add("link: "+strings.TrimSpace(string(text)), began, nil)
		return errPlain
	}
	return nil
}

// of each package the one in use and the last before it stay (they're big): going back to what it was is free
func (t Target) sweepPackages(object map[string]string) {
	type aged struct {
		path string
		at   time.Time
	}
	used, names := map[string]bool{}, map[string]bool{}
	for path, a := range object {
		used[a], names[short(path)] = true, true
	}
	all, _ := filepath.Glob(t.out("pkg/*.a.export"))
	old := map[string][]aged{}
	for _, x := range all {
		a := strings.TrimSuffix(filepath.ToSlash(x), ".export")
		if i, err := os.Stat(x); err == nil && !used[a] {
			n := a[strings.LastIndex(a, "/")+1 : strings.LastIndex(a, "-")]
			old[n] = append(old[n], aged{a, i.ModTime()})
		}
	}
	for n, l := range old {
		slices.SortFunc(l, func(a, b aged) int { return b.at.Compare(a.at) })
		for i, x := range l {
			if i > 0 || !names[n] {
				os.Remove(x.path + ".export")
				os.Remove(x.path)
			}
		}
	}
}
