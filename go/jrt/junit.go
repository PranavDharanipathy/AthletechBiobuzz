package jrt

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

// *testing.T, without importing testing
type TestingT interface {
	Helper()
	Log(args ...any)
	Fatal(args ...any)
	Skip(args ...any)
}

type TestRule interface {
	before()
	after()
}

// one test's registrations, run in JUnit's order by RunTest
type TestRun struct {
	class         string
	out           bytes.Buffer
	rules         []TestRule
	before, after []func()
	test          func()
}

type classState struct {
	name  string
	set   map[string]bool
	after []func()
	err   *Throwable
}

// the class whose @BeforeClass has run. A test of another class closes it first, as JUnit does class by class
var testClass struct {
	sync.Mutex
	classState
}

func (r *TestRun) BeforeClass(name string, f func()) {
	s := &testClass
	key := "before " + name + " " + funcName(f)
	if s.err != nil {
		panic(s.err)
	}
	if s.set[key] {
		return
	}
	s.set[key] = true
	n := r.out.Len()
	s.err = Try(f)
	r.out.Truncate(n) //not part of the test's own output
	if s.err != nil {
		panic(s.err)
	}
}

func (r *TestRun) AfterClass(name string, f func()) {
	s := &testClass
	key := "after " + name + " " + funcName(f)
	if !s.set[key] {
		s.set[key] = true
		s.after = append(s.after, f)
	}
}

func (r *TestRun) Rule(x TestRule)   { r.rules = append(r.rules, x) }
func (r *TestRun) Before(f func())   { r.before = append(r.before, f) }
func (r *TestRun) After(f func())    { r.after = append(r.after, f) }
func (r *TestRun) Test(f func())     { r.test = f }
func (r *TestRun) ClassName() string { return r.class }

func enterClass(name string) {
	s := &testClass
	if s.name != name {
		leaveClass()
		s.name, s.set = name, map[string]bool{}
	}
}

func leaveClass() *Throwable {
	s := &testClass
	var first *Throwable
	for _, f := range s.after {
		if t := Try(f); t != nil && first == nil {
			first = t
		}
	}
	if first != nil {
		os.Stderr.WriteString("@AfterClass of " + s.name + ": " + first.ToString() + "\n")
	}
	s.classState = classState{}
	return first
}

// runs f: nil, or what it threw
func Try(f func()) (t *Throwable) {
	defer func() { t = Caught(recover()) }()
	f()
	return nil
}

// JUnit reports each failure on its own, the last one is the status
func (r *TestRun) run(setup func(*TestRun)) *Throwable {
	last := Try(func() { setup(r) })
	if last != nil {
		return last
	}
	if r.test == nil {
		return NewError_String("no Test registered")
	}
	try := func(f func()) bool {
		if t := Try(f); t != nil {
			last = t
			return false
		}
		return true
	}
	ok, opened := true, 0
	for i := len(r.rules) - 1; i >= 0 && ok; i-- {
		if ok = try(r.rules[i].before); ok {
			opened++
		}
	}
	if ok {
		for _, f := range r.before {
			if ok = try(f); !ok {
				break
			}
		}
		if ok {
			try(r.test)
		}
		for _, f := range r.after {
			try(f)
		}
	}
	for i := len(r.rules) - opened; i < len(r.rules); i++ {
		try(r.rules[i].after)
	}
	return last
}

// "PASS", "SKIP" or "FAIL Type: message", as ref/RefRun.java writes it
func Status(t *Throwable) string {
	switch {
	case t == nil:
		return "PASS"
	case t.Is(AssumptionViolatedException_class):
		return "SKIP"
	}
	return "FAIL " + failText(t)
}

func failText(t *Throwable) string {
	n := t.Class.Name
	return n[strings.LastIndexAny(n, ".$")+1:] + ": " + Str(t.Message)
}

func RunTest(t TestingT, name string, setup func(r *TestRun)) {
	t.Helper()
	testClass.Lock()
	defer testClass.Unlock()
	class, _, _ := strings.Cut(name, ".")
	enterClass(class)
	r := &TestRun{class: class}
	var bad *Throwable
	if dir := os.Getenv("JRT_OUT"); dir != "" {
		CaptureOut(&r.out, func() { bad = r.run(setup) })
		for ext, b := range map[string][]byte{".out": r.out.Bytes(), ".status": []byte(Status(bad))} {
			if err := os.WriteFile(filepath.Join(dir, name+ext), b, 0o666); err != nil {
				t.Fatal(err)
			}
		}
	} else {
		bad = r.run(setup)
		FlushOut()
	}
	if bad == nil {
		return
	}
	if bad.Is(AssumptionViolatedException_class) {
		t.Skip(Str(bad.Message))
		return
	}
	if os.Getenv("JRT_TRACE") != "" {
		t.Log(bad.StackTrace())
	}
	t.Fatal(failText(bad))
}

// a test binary's TestMain: the Java tests run in the Sim folder (JRT_SIM says which, if the binary runs outside the repo)
func RunMain(m interface{ Run() int }) int {
	sim := os.Getenv("JRT_SIM")
	if sim == "" {
		sim = simFolder()
	}
	if sim == "" {
		os.Stderr.WriteString("jrt.RunMain: no Sim folder above the current one\n")
		return 2
	}
	if out := os.Getenv("JRT_OUT"); out != "" {
		a, err := filepath.Abs(out)
		if err == nil {
			err = os.MkdirAll(a, 0o777)
		}
		if err != nil {
			os.Stderr.WriteString(err.Error() + "\n")
			return 2
		}
		os.Setenv("JRT_OUT", a)
	}
	if err := os.Chdir(sim); err != nil {
		os.Stderr.WriteString(err.Error() + "\n")
		return 2
	}
	code := m.Run()
	testClass.Lock()
	defer testClass.Unlock()
	if leaveClass() != nil && code == 0 {
		code = 1
	}
	DeleteTempFiles()
	FlushOut()
	return code
}

func funcName(f func()) string { return runtime.FuncForPC(funcPC(f)).Name() }

// org.junit.rules.TemporaryFolder
type TemporaryFolder struct {
	parent, folder *File
}

func NewTemporaryFolder() *TemporaryFolder               { return &TemporaryFolder{} }
func NewTemporaryFolder_File(p *File) *TemporaryFolder   { return &TemporaryFolder{parent: p} }
func (f *TemporaryFolder) Create()                       { f.folder = f.make() }
func (f *TemporaryFolder) before()                       { f.Create() }
func (f *TemporaryFolder) after()                        { f.Delete() }
func (f *TemporaryFolder) NewFile_String(n string) *File { return f.newFile(n) }

func (f *TemporaryFolder) make() *File {
	dir := ""
	if f.parent != nil {
		dir = f.parent.path
	}
	d, err := os.MkdirTemp(dir, "junit")
	if err != nil {
		panic(NewIOException(reason(err)))
	}
	return NewFile_String(d)
}

func (f *TemporaryFolder) GetRoot() *File {
	if f.folder == nil {
		panic(NewIllegalStateException_String("the temporary folder has not yet been created"))
	}
	return f.folder
}

func (f *TemporaryFolder) newFile(name string) *File {
	x := NewFile_File_String(f.GetRoot(), name)
	h, err := os.OpenFile(x.path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o666)
	if os.IsExist(err) {
		panic(NewIOException("a file with the name '" + name + "' already exists in the test folder"))
	}
	if err != nil {
		panic(NewIOException(reason(err)))
	}
	h.Close()
	return x
}

func (f *TemporaryFolder) NewFile() *File {
	h, err := os.CreateTemp(f.GetRoot().path, "junit*.tmp")
	if err != nil {
		panic(NewIOException(reason(err)))
	}
	h.Close()
	return NewFile_String(h.Name())
}

func (f *TemporaryFolder) NewFolder() *File {
	d, err := os.MkdirTemp(f.GetRoot().path, "junit")
	if err != nil {
		panic(NewIOException(reason(err)))
	}
	return NewFile_String(d)
}

func (f *TemporaryFolder) NewFolder_String(names ...string) *File {
	x := f.GetRoot()
	for i, n := range names {
		x = NewFile_File_String(x, n)
		if !x.Mkdir() && (i == len(names)-1 || !x.IsDirectory()) {
			panic(NewIOException("a folder with the path '" + strings.Join(names, sepStr) + "' already exists"))
		}
	}
	return x
}

func (f *TemporaryFolder) Delete() {
	if f.folder != nil {
		os.RemoveAll(f.folder.path)
	}
}
