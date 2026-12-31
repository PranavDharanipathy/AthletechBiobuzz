package review

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"biobuzz/internal/repo"
)

func javaFiles(dirs ...string) (out []string) {
	for _, d := range dirs {
		filepath.WalkDir(repo.Path(d), func(p string, e fs.DirEntry, err error) error {
			if err == nil && !e.IsDir() && strings.HasSuffix(p, ".java") {
				out = append(out, filepath.ToSlash(p))
			}
			return nil
		})
	}
	return
}

func TestParsesEveryJavaFile(t *testing.T) {
	n := 0
	files := javaFiles("TeamCode/src", "Sim/src", "FtcRobotController/src")
	for _, p := range files {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		f := parseFile(p, string(b))
		n += len(f.toks)
		for _, e := range f.errs {
			t.Errorf("%s:%d: %s", p, e.line, e.msg)
		}
		for _, e := range f.java9 {
			t.Errorf("%s:%d: java9 %s", p, e.line, e.msg)
		}
	}
	t.Logf("%d files, %d tokens", len(files), n)
}
