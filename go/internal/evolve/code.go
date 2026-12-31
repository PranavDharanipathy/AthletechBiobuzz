package evolve

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"biobuzz/internal/repo"
)

// translates a whole TeamCode java folder (its org/... below root) into Go files in out, without touching go/gen. The translator sets it
var Translate func(ctx context.Context, root, out string) error

// the changed files of a variant: path under TeamCode/src/main/java -> the file standing in for it
func variantFiles(dir string) (map[string]string, error) {
	byName := map[string][]string{}
	root := repo.Path(where.java)
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(p, ".java") {
			rel, _ := filepath.Rel(root, p)
			byName[d.Name()] = append(byName[d.Name()], filepath.ToSlash(rel))
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	err = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		rel = filepath.ToSlash(rel)
		if !strings.HasSuffix(rel, ".java") {
			return fmt.Errorf("%s isn't a robot Java file: a variant can't bring tests, sims or data of its own", rel)
		}
		if strings.HasPrefix(rel, "Sim/") || strings.Contains(rel, "/athletech/sim/") || strings.Contains(rel, "src/test/") {
			return fmt.Errorf("%s is a sim or a test: a variant can only change the robot's code", rel)
		}
		to := ""
		switch {
		case strings.HasPrefix(rel, where.java+"/"):
			to = strings.TrimPrefix(rel, where.java+"/")
		case strings.HasPrefix(rel, "org/"):
			to = rel
		default:
			var hits []string
			for _, h := range byName[d.Name()] {
				if strings.HasSuffix("/"+h, "/"+rel) {
					hits = append(hits, h)
				}
			}
			if len(hits) != 1 {
				return fmt.Errorf("%s matches %d files of TeamCode: put it in its folder (org/firstinspires/...)", rel, len(hits))
			}
			to = hits[0]
		}
		if was, twice := out[to]; twice {
			return fmt.Errorf("%s and %s are the same file", was, p)
		}
		out[to] = p
		return nil
	})
	if err != nil {
		return nil, err
	}
	for to, from := range out {
		a, err := os.ReadFile(from)
		if err != nil {
			return nil, err
		}
		b, err := os.ReadFile(filepath.Join(root, to))
		if err == nil && bytes.Equal(bytes.ReplaceAll(a, []byte("\r\n"), []byte("\n")), bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n"))) {
			delete(out, to)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%s changes nothing", dir)
	}
	return out, nil
}

func copyFile(from, to string) error {
	b, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	return os.WriteFile(to, b, 0o644)
}

// TeamCode as this variant would have it
func shadow(changed map[string]string, to string) error {
	root := repo.Path(where.java)
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		if changed[filepath.ToSlash(rel)] != "" {
			return nil
		}
		return copyFile(p, filepath.Join(to, rel))
	})
	if err != nil {
		return err
	}
	for rel, from := range changed {
		if err := copyFile(from, filepath.Join(to, rel)); err != nil {
			return err
		}
	}
	return nil
}

// go/gen/robot -> the variant's: changed and new files, and nothing in place of the ones it no longer has
func genOverlay(gen, out string) (map[string]string, error) {
	repl := map[string]string{}
	list := func(dir string) (map[string][]byte, error) {
		files, err := filepath.Glob(filepath.Join(dir, "*.go"))
		m := map[string][]byte{}
		for _, f := range files {
			if m[filepath.Base(f)], err = os.ReadFile(f); err != nil {
				return nil, err
			}
		}
		return m, err
	}
	now, err := list(gen)
	if err != nil {
		return nil, err
	}
	mine, err := list(out)
	if err != nil {
		return nil, err
	}
	if len(mine) == 0 {
		return nil, errors.New("the translator wrote nothing")
	}
	for n, b := range mine {
		if !bytes.Equal(b, now[n]) {
			repl[filepath.ToSlash(filepath.Join(gen, n))] = filepath.ToSlash(filepath.Join(out, n))
		}
	}
	for n := range now {
		if _, ok := mine[n]; !ok {
			repl[filepath.ToSlash(filepath.Join(gen, n))] = ""
		}
	}
	return repl, nil
}

type variant struct {
	name  string
	files []string
	bin   *Binary
	//doesn't translate or build: out, the others go on
	err error
}

func buildVariants(ctx context.Context, work string, dirs []string) ([]variant, error) {
	if Translate == nil {
		return nil, errors.New("the translator isn't connected (evolve.Translate)")
	}
	out := make([]variant, len(dirs))
	names := map[string]bool{}
	for i, d := range dirs {
		abs, err := filepath.Abs(d)
		if err != nil {
			return nil, err
		}
		if s, err := os.Stat(abs); err != nil || !s.IsDir() {
			return nil, fmt.Errorf("%s isn't a folder of changed Java files", d)
		}
		name := filepath.Base(abs)
		for k := 2; names[name]; k++ {
			name = fmt.Sprintf("%s-%d", filepath.Base(abs), k)
		}
		names[name] = true
		out[i] = variant{name: name}
		dirs[i] = abs
	}
	var wait sync.WaitGroup
	slots := make(chan struct{}, 4)
	for i := range out {
		wait.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			v := &out[i]
			v.err = func() error {
				changed, err := variantFiles(dirs[i])
				if err != nil {
					return err
				}
				for f := range changed {
					v.files = append(v.files, f)
				}
				sort.Strings(v.files)
				src, gen := filepath.Join(work, v.name, "java"), filepath.Join(work, v.name, "go")
				defer os.RemoveAll(src)
				if err := os.RemoveAll(gen); err != nil {
					return err
				}
				if err := os.MkdirAll(gen, 0o755); err != nil {
					return err
				}
				if err := shadow(changed, src); err != nil {
					return err
				}
				if err := Translate(ctx, src, gen); err != nil {
					return fmt.Errorf("%s doesn't translate: %w", v.name, err)
				}
				repl, err := genOverlay(repo.Path(where.robot), gen)
				if err != nil {
					return err
				}
				java, err := readJava(filepath.Join(src, strings.TrimPrefix(where.team, where.java+"/")))
				if err != nil {
					return err
				}
				v.bin, err = buildSims(ctx, v.name, repl, java)
				return err
			}()
		})
	}
	wait.Wait()
	return out, ctx.Err()
}
