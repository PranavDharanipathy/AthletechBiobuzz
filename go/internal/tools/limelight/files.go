package limelight

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"biobuzz/internal/repo"
	. "biobuzz/internal/tools/matchreview/pyfmt"
)

var asset = regexp.MustCompile(`^p(\d)_.+\.(py|json)$`)

var notWord = regexp.MustCompile(`[^a-z0-9]+`)

func join(p ...string) string { return filepath.Join(p...) }

func sorted(a []string) []string {
	a = slices.Clone(a)
	slices.Sort(a)
	return a
}

func (e env) repoRoot() string {
	r := e.root
	if r == "" {
		r = repo.Root()
	}
	return filepath.FromSlash(r)
}

func (e env) assets() string {
	return join(e.repoRoot(), "TeamCode", "src", "main", "assets", "limelight")
}

func (e env) outDir() string { return join(e.repoRoot(), "tools", "out") }

func (e env) rel(path string) string {
	r, err := filepath.Rel(e.repoRoot(), path)
	if err != nil {
		return path
	}
	return r
}

func stamp() string { return time.Now().Format("20060102_150405") }

// names in the folder's own order, like os.listdir
func names(dir string) []string {
	f, err := os.Open(dir)
	if err != nil {
		return nil
	}
	defer f.Close()
	out, _ := f.Readdirnames(-1)
	return out
}

func cmdPull(e env, a Values) error {
	ll, err := connect(e, a)
	if err != nil {
		return err
	}
	dir := e.assets()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	var indexes []int
	if s := a.Str("index"); s == "all" {
		indexes = []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}
	} else {
		i, ok := Whole(s)
		if !ok {
			return fmt.Errorf("index must be a number or all, got %s", s)
		}
		indexes = []int{i}
	}
	for _, i := range indexes {
		v, err := ll.pipeline(i)
		if err != nil {
			return err
		}
		p, ok := v.(*Obj)
		if !ok {
			fmt.Fprintf(e.out, "pipeline %d: nothing\n", i)
			continue
		}
		name := ""
		for _, n := range names(dir) {
			if strings.HasPrefix(n, fmt.Sprintf("p%d_", i)) && strings.HasSuffix(n, ".json") {
				name = n
				break
			}
		}
		if name == "" {
			slug := strings.Trim(notWord.ReplaceAllString(strings.ToLower(or(p, "desc", "pipeline")), "_"), "_")
			if slug == "" {
				slug = "pipeline"
			}
			name = fmt.Sprintf("p%d_%s.json", i, slug)
		}
		if err := os.WriteFile(join(dir, name), []byte(Dumps(p, 1, true)+"\n"), 0o644); err != nil {
			return err
		}
		fmt.Fprintf(e.out, "pipeline %d -> %s\n", i, e.rel(join(dir, name)))
	}
	return nil
}

type upload struct {
	index      int
	kind, path string
	body       []byte
}

// readLine is input(): one byte at a time so nothing past the line is eaten
func readLine(r io.Reader) (string, error) {
	var line []byte
	b := make([]byte, 1)
	for {
		n, err := r.Read(b)
		if n == 1 {
			if b[0] == '\n' {
				return string(line), nil
			}
			line = append(line, b[0])
		}
		if err == io.EOF && len(line) > 0 {
			return string(line), nil
		}
		if err != nil {
			return "", errors.New("no answer (end of input)")
		}
	}
}

func cmdPush(e env, a Values) error {
	ll, err := connect(e, a)
	if err != nil {
		return err
	}
	var files []string
	for _, f := range a.Strs("files") {
		abs, err := filepath.Abs(f)
		if err != nil {
			return err
		}
		files = append(files, abs)
	}
	if len(files) == 0 {
		dir := e.assets()
		for _, n := range sorted(names(dir)) {
			if asset.MatchString(n) {
				files = append(files, join(dir, n))
			}
		}
	}
	if len(files) == 0 {
		return fmt.Errorf("nothing to push in %s", e.assets())
	}
	var plan []upload
	for _, path := range files {
		m := asset.FindStringSubmatch(filepath.Base(path))
		if m == nil {
			return fmt.Errorf("%s: name it p<index>_<name>.py or .json", path)
		}
		i, _ := strconv.Atoi(m[1])
		plan = append(plan, upload{index: i, kind: m[2], path: path})
	}
	slices.SortStableFunc(plan, func(x, y upload) int {
		if (x.kind == "json") != (y.kind == "json") {
			if x.kind == "json" {
				return -1
			}
			return 1
		}
		return x.index - y.index
	})
	for _, u := range plan {
		fmt.Fprintf(e.out, "  pipeline %d <- %s\n", u.index, e.rel(u.path))
	}
	if !a.Bool("yes") {
		io.WriteString(e.out, "Overwrite those pipelines on the camera? [y/N] ")
		type reply struct {
			line string
			err  error
		}
		said := make(chan reply, 1)
		go func() {
			line, err := readLine(e.in)
			said <- reply{line, err}
		}()
		var answer string
		select {
		case <-e.ctx().Done():
			return e.ctx().Err()
		case r := <-said:
			if r.err != nil {
				return r.err
			}
			answer = r.line
		}
		if strings.ToLower(strings.TrimSpace(answer)) != "y" {
			fmt.Fprintln(e.out, "cancelled")
			return nil
		}
	}
	// every file is checked before the camera changes, so a broken one can't leave it half pushed
	for i := range plan {
		u := &plan[i]
		if u.body, err = os.ReadFile(u.path); err != nil {
			return err
		}
		if u.kind == "json" {
			if _, err := Loads(string(u.body)); err != nil || !utf8.Valid(u.body) {
				return fmt.Errorf("%s: not valid JSON, nothing was pushed: %v", u.path, err)
			}
		}
	}
	backup := join(e.outDir(), "limelight_backup_"+stamp())
	if err := os.MkdirAll(backup, 0o755); err != nil {
		return err
	}
	var indexes []int
	for _, u := range plan {
		indexes = append(indexes, u.index)
	}
	slices.Sort(indexes)
	for _, i := range slices.Compact(indexes) {
		p, err := ll.pipeline(i)
		if err != nil {
			return err
		}
		if err := WriteText(join(backup, fmt.Sprintf("p%d.json", i)), Dumps(p, 1, true)); err != nil {
			return err
		}
	}
	fmt.Fprintf(e.out, "backed up camera pipelines to %s\n", e.rel(backup))
	current, err := ll.currentIndex()
	if err != nil {
		return err
	}
	for _, u := range plan {
		path, kind := "/upload-pipeline", ""
		if u.kind != "json" {
			path, kind = "/upload-python", "text/plain"
		}
		if err := ll.post(path+"?index="+strconv.Itoa(u.index), u.body, kind); err != nil {
			return err
		}
		fmt.Fprintf(e.out, "  uploaded %s\n", filepath.Base(u.path))
	}
	if err := ll.post("/pipeline-switch?index="+strconv.Itoa(current), nil, ""); err != nil {
		return err
	}
	if err := ll.post("/reload-pipeline", nil, ""); err != nil {
		return err
	}
	fmt.Fprintf(e.out, "reloaded pipeline %d\n", current)
	return nil
}
