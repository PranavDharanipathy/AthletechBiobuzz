package build

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
)

// how the test binary is put together. The go command says it once; until an import, a file name or a Test function changes it stays true
type buildPlan struct {
	Of     string            `json:"of"`   // the go folder
	How    string            `json:"how"`  // the settings of the go command
	Key    string            `json:"key"`  // names, imports and Test functions of the hot packages
	Cold   string            `json:"cold"` // contents of the packages the go command compiles, go.mod, the Go version
	Lang   string            `json:"lang"`
	Tools  string            `json:"tools"`
	Goroot string            `json:"goroot"`
	Ver    string            `json:"version"`
	CC     string            `json:"cc"`
	Hot    []*unit           `json:"hot"` // the packages bb compiles itself, each after the ones it needs
	Colds  []string          `json:"colds"`
	Libs   map[string]string `json:"libs"`  // import path -> compiled package of the go cache
	Shows  map[string]string `json:"shows"` // what the cold ones show to others
	Main   string            `json:"main"`  // the go command's _testmain.go
}

type unit struct {
	Path    string   `json:"path"`
	Dir     string   `json:"dir"`
	Test    bool     `json:"test"`
	Files   []string `json:"files"`
	Imports []string `json:"imports"`
	Used    bool     `json:"used"` // another hot package imports it
}

type listed struct {
	ImportPath, Dir, Name, ForTest, DefaultGODEBUG       string
	Standard                                             bool
	GoFiles, SFiles, CgoFiles, EmbedFiles, Imports, Deps []string
	Module                                               *struct{ GoVersion string }
	Error                                                *struct{ Err string }
}

// the plain go command has to do it
var errPlain = errors.New("not a build bb can do itself")

var (
	directive = regexp.MustCompile(`(?m)^(?://go:(?:build|embed)|// ?\+build).*`)
	testName  = regexp.MustCompile(`^(?:Test|Benchmark|Fuzz|Example)`)
)

// what of a file the go command's plan follows from: package, imports, build tags and, in a test file, the test functions
func skeleton(path string, text []byte) string {
	mode, tests := parser.ImportsOnly, strings.HasSuffix(path, "_test.go")
	if tests {
		mode = parser.SkipObjectResolution
	}
	f, err := parser.ParseFile(token.NewFileSet(), "", text, mode)
	if err != nil {
		return HashBytes(text)
	}
	l := append(directive.FindAllString(strings.ReplaceAll(string(text), "\r", ""), -1), f.Name.Name)
	for _, i := range f.Imports {
		l = append(l, i.Path.Value)
	}
	for _, d := range f.Decls {
		if d, ok := d.(*ast.FuncDecl); ok && d.Recv == nil && testName.MatchString(d.Name.Name) {
			l = append(l, strings.TrimSpace(string(text[d.Pos()-f.FileStart:d.Type.End()-f.FileStart])))
		}
	}
	return HashBytes([]byte(strings.Join(l, "\n")))
}

// the module's packages the go command compiles, go.mod and Go itself
func (t Target) cold(dirs []string, old *seen) *Stamp {
	return old.take(dirs, []string{filepath.Join(t.Dir, "go.mod"), GoVersion()})
}

func readPlan(file string) *buildPlan {
	p := &buildPlan{}
	if b, err := os.ReadFile(file); err != nil || json.Unmarshal(b, p) != nil || len(p.Hot) == 0 {
		return nil
	}
	return p
}

func (t Target) how() string {
	return recipe + " " + strings.Join(settings(goos, goarch, !t.NoSQL), " ") + " " + os.Getenv("CC")
}

func (t Target) makePlan(ctx context.Context) (*buildPlan, error) {
	text, errs, err := t.golang(ctx, "list", "-deps", "-test", "-json=ImportPath,Dir,Name,ForTest,DefaultGODEBUG,Standard,GoFiles,SFiles,CgoFiles,EmbedFiles,Imports,Deps,Module,Error", t.Pkg).Output()
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("%w: %s", errPlain, errs)
	}
	var all []*listed
	for d := json.NewDecoder(strings.NewReader(string(text))); d.More(); {
		l := &listed{}
		if err := d.Decode(l); err != nil {
			return nil, err
		}
		if l.Error != nil {
			return nil, errPlain
		}
		all = append(all, l)
	}
	p := &buildPlan{Of: t.Dir, How: t.how(), Libs: map[string]string{}}
	env, _, err := t.golang(ctx, "env", "GOTOOLDIR", "GOROOT", "GOVERSION", "CC").Output()
	e := strings.Split(strings.ReplaceAll(strings.TrimSpace(string(env)), "\r\n", "\n"), "\n")
	if err != nil || len(e) != 4 {
		return nil, errPlain
	}
	p.Tools, p.Goroot, p.Ver, p.CC = filepath.ToSlash(e[0]), e[1], e[2], e[3]

	//assembler, cgo and embedded files are the go command's, and so is what such a package needs
	cold := map[string]bool{}
	for i := len(all) - 1; i >= 0; i-- {
		l := all[i]
		if l.Standard || l.ForTest != "" || !cold[l.ImportPath] && len(l.SFiles)+len(l.CgoFiles)+len(l.EmbedFiles) == 0 {
			continue
		}
		cold[l.ImportPath] = true
		for _, x := range l.Imports {
			cold[x] = true
		}
	}
	hot := map[string]bool{}
	var main *listed
	roots := map[string]bool{}
	for _, l := range all {
		if l.Name == "main" && strings.HasSuffix(l.ImportPath, ".test") {
			main = l
			continue
		}
		//the tested package without its tests isn't in the binary
		if l.Standard || l.ForTest == "" && filepath.Clean(l.Dir) == filepath.Clean(filepath.Join(t.Dir, t.Pkg)) {
			continue
		}
		if cold[l.ImportPath] {
			p.Colds = append(p.Colds, filepath.ToSlash(l.Dir))
			roots[l.ImportPath] = true
			continue
		}
		if len(l.SFiles)+len(l.CgoFiles)+len(l.EmbedFiles) > 0 || l.Module == nil {
			return nil, errPlain
		}
		hot[l.ImportPath] = true
		p.Lang = l.Module.GoVersion
		path, _, _ := strings.Cut(l.ImportPath, " ")
		u := &unit{Path: path, Dir: filepath.ToSlash(l.Dir), Test: l.ForTest != "", Files: l.GoFiles, Imports: l.Imports}
		sort.Strings(u.Files)
		p.Hot = append(p.Hot, u)
	}
	if main == nil || len(main.GoFiles) != 1 || main.DefaultGODEBUG != "" {
		return nil, errPlain
	}
	text, err = os.ReadFile(main.GoFiles[0])
	if err != nil {
		return nil, errPlain
	}
	p.Main = string(text)
	p.Hot = append(p.Hot, &unit{Path: "main", Imports: main.Imports})
	tests := 0
	for _, u := range p.Hot {
		if u.Test {
			tests++
		}
		for i, x := range u.Imports {
			if !hot[x] {
				roots[x] = true
			}
			u.Imports[i], _, _ = strings.Cut(x, " ")
			for _, o := range p.Hot {
				o.Used = o.Used || o.Path == u.Imports[i] && u.Path != "main"
			}
		}
		sort.Strings(u.Imports)
	}
	if tests != 1 {
		return nil, errPlain
	}
	if err := t.libraries(ctx, p, roots); err != nil {
		return nil, err
	}
	p.Shows = map[string]string{}
	for _, l := range all {
		if !l.Standard && cold[l.ImportPath] {
			if p.Shows[l.ImportPath], err = exportHash(p.Libs[l.ImportPath]); err != nil {
				return nil, err
			}
		}
	}
	return p, nil
}

// the go command compiles the rest, once
func (t Target) libraries(ctx context.Context, p *buildPlan, roots map[string]bool) error {
	args := []string{"list", "-export", "-deps", "-f", "{{.ImportPath}}\t{{.Export}}"}
	for r := range roots {
		if r != "unsafe" {
			args = append(args, r)
		}
	}
	sort.Strings(args[5:])
	text, err := t.golang(ctx, args...).CombinedOutput()
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errPlain
	}
	for l := range strings.Lines(string(text)) {
		path, file, ok := strings.Cut(strings.TrimRight(l, "\r\n"), "\t")
		if ok && path != "unsafe" {
			if file == "" {
				return errPlain
			}
			p.Libs[path] = filepath.ToSlash(file)
		}
	}
	return nil
}

func (p *buildPlan) there() bool {
	paths := make([]string, 0, len(p.Libs))
	for _, f := range p.Libs {
		paths = append(paths, f)
	}
	ok := make([]bool, len(paths))
	Parallel(len(paths), runtime.NumCPU(), func(i int) {
		_, err := os.Stat(paths[i])
		ok[i] = err == nil
	})
	for _, o := range ok {
		if !o {
			return false
		}
	}
	return len(paths) > 0
}
