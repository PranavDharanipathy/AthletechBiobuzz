package review

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"

	"biobuzz/internal/repo"
)

const srcRoot = "TeamCode/src/main/java"

var javaDirs = []string{srcRoot}

func wantFile(p string) bool {
	return strings.HasSuffix(p, ".java") && !strings.HasSuffix(p, "package-info.java") && !strings.Contains(p, "/build/") && !strings.Contains(p, "/pedro/") && !strings.Contains(p, "/ftcStubs/")
}

type Finding struct {
	File       string `json:"file"`
	Line       int    `json:"line"`
	Rule       string `json:"category"`
	Claim      string `json:"summary"`
	Scenario   string `json:"failure_scenario"`
	Severity   string `json:"severity"` //important | nit
	Confidence int    `json:"confidence"`
	Method     string `json:"method,omitempty"`
	Code       string `json:"code,omitempty"`
	OnDiff     bool   `json:"on_diff,omitempty"`
	Why        string `json:"accepted,omitempty"`
	key        string
}

func itoa(n int) string { return strconv.Itoa(n) }

// everything runs on all the cores
func each(n int, f func(i int)) {
	w := min(runtime.GOMAXPROCS(0), n)
	next := make(chan int, n)
	for i := range n {
		next <- i
	}
	close(next)
	var wg sync.WaitGroup
	for range w {
		wg.Go(func() {
			for i := range next {
				f(i)
			}
		})
	}
	wg.Wait()
}

type tree map[string]string //repo path -> text

func readTree(dirs ...string) (tree, error) {
	var paths []string
	root := repo.Root()
	for _, d := range dirs {
		err := filepath.WalkDir(filepath.Join(root, d), func(p string, e fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if e.IsDir() && (e.Name() == "build" || e.Name() == "pedro") {
				return fs.SkipDir
			}
			if wantFile(filepath.ToSlash(p)) {
				paths = append(paths, p)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	text := make([]string, len(paths))
	errs := make([]error, len(paths))
	each(len(paths), func(i int) {
		b, err := os.ReadFile(paths[i])
		text[i], errs[i] = string(b), err
	})
	t := tree{}
	for i, p := range paths {
		if errs[i] != nil {
			return nil, errs[i]
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return nil, err
		}
		t[filepath.ToSlash(rel)] = text[i]
	}
	return t, nil
}

func parseTree(t tree) []*file {
	paths := make([]string, 0, len(t))
	for p := range t {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	files := make([]*file, len(paths))
	each(len(paths), func(i int) {
		files[i] = parseFile(paths[i], strings.ReplaceAll(t[paths[i]], "\r\n", "\n"))
	})
	return files
}

// parsed, typed, call graph built: what the rules and the packer work on
type program struct {
	*index
	missing []missing
}

func load(t tree) *program {
	p := &program{index: buildIndex(parseTree(t))}
	types := make([][]missing, len(p.files))
	each(len(p.files), func(i int) {
		for _, c := range p.files[i].classes {
			types[i] = append(types[i], p.typeClass(c).missing...)
		}
	})
	for _, m := range types {
		p.missing = append(p.missing, m...)
	}
	p.buildCalls()
	p.countUses()
	return p
}

func (p *program) countUses() {
	of := map[*node]*method{}
	for _, m := range p.methods {
		if m.lambda != nil {
			of[m.lambda] = m
		}
	}
	for _, m := range p.methods {
		if p.parent[m] != nil {
			continue //its parent's walk has it
		}
		var in func(n *node, write bool)
		in = func(n *node, write bool) {
			if n == nil {
				return
			}
			if l := of[n]; l != nil {
				old := m
				m = l
				defer func() { m = old }()
			}
			for i, k := range n.kids {
				//x++ or x = y whose value is used
				if k != nil && k.isAssign() && n.k != kExpr && n.k != kList && !(n.k == kLambda && i == len(n.kids)-1) {
					if f, ok := k.kids[0].ref.(*field); ok {
						f.reads++
						f.readers = append(f.readers, m)
					}
				}
			}
			switch n.k {
			case kName, kField, kMethodRef, kCall, kNew:
				switch r := n.ref.(type) {
				case *field:
					if write {
						r.writes++
						r.writers = append(r.writers, m)
					} else {
						r.reads++
						r.readers = append(r.readers, m)
					}
				case *method:
					r.uses++
				}
				for _, k := range n.kids {
					in(k, false)
				}
			case kAssign:
				l := n.kids[0]
				if f, ok := l.ref.(*field); ok && n.op == "=" {
					r := n.kids[1]
					f.values = append(f.values, n.kids[1])
					for r.k == kAssign {
						r = r.kids[1]
					}
					if r.k == kLit && r.op == "null" {
						f.nullable = true
					}
					if isNaNLit(r) {
						f.nan = true
					}
				}
				in(l, true)
				if n.op != "=" {
					//x += y alone is not a read of x that anyone sees
					if f, ok := l.ref.(*field); ok && f != nil {
						f.compound++
					}
				}
				in(n.kids[1], false)
			case kUnary, kPostfix:
				step := n.op == "++" || n.op == "--"
				if f := n.kids[0].field(); f != nil && step {
					f.steps++
				}
				in(n.kids[0], step)
			case kIndex:
				in(n.kids[0], false)
				in(n.kids[1], false)
			default:
				for _, k := range n.kids {
					in(k, false)
				}
			}
		}
		in(m.body, false)
	}
	for _, c := range p.classes {
		for _, f := range c.fields {
			if f.init != nil {
				f.values = append(f.values, f.init)
			}
			if isNaNLit(f.init) {
				f.nan = true
			}
			if f.init == nil && isBoxed(f.t) && !f.mods.final || f.init != nil && f.init.k == kLit && f.init.op == "null" {
				f.nullable = true
			}
		}
	}
}

func isNaNLit(n *node) bool {
	return n != nil && n.k == kField && n.s == "NaN"
}
