package daemon

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"biobuzz/internal/cycle/build"
	"biobuzz/internal/repo"
)

// What javac needs and only gradle makes: the classes of TeamCode's Kotlin, R and the FtcRobotController library. They count while what
// they're made from and they themselves are the bytes gradle left; else gradle makes them again. sig says which ones these are
func products(ctx context.Context, cp *Classpath) (sig, note string, bad Problems, err error) {
	marker := out("products.txt")
	kept := func() (string, bool) {
		b, _ := os.ReadFile(marker)
		sig = made(cp)
		return sig, sig != "" && string(b) == ingredients()+"\n"+sig+"\n"
	}
	if s, ok := kept(); ok {
		return s, "", nil, nil
	}
	unlock, err := build.Lock(ctx, out("products.lock"))
	if err != nil {
		return "", "", nil, err
	}
	defer unlock()
	if s, ok := kept(); ok {
		return s, "", nil, nil
	}
	fmt.Fprintln(os.Stderr, "bb: gradle compiles TeamCode's Kotlin and resources (until they change)")
	from, t := ingredients(), time.Now()
	args := []string{"--offline", "-q", "--console=plain"}
	//that one takes tuner runs off the robot and writes constants
	if b, _ := os.ReadFile(repo.Path("TeamCode/build.gradle")); strings.Contains(string(b), "tasks.register('tuning')") {
		args = append(args, "-x", "tuning")
	}
	text, err := Gradle(ctx, nil, append(args, ":TeamCode:compileDebugKotlin")...)
	sig = made(cp)
	if err != nil {
		if bad = kotlinErrors(text); len(bad) > 0 && ctx.Err() == nil {
			return sig, "", bad, nil
		}
		return "", "", nil, fmt.Errorf("gradle couldn't compile TeamCode's Kotlin and resources: %w\n%s", err, tail(text, 15))
	}
	if sig == "" {
		return "", "", nil, errors.New("gradle is happy, but the Kotlin classes, R.jar or the FtcRobotController classes aren't there")
	}
	//saved meanwhile: who knows which one gradle saw
	if from == ingredients() {
		err = build.WriteFile(marker, []byte(from+"\n"+sig+"\n"))
	}
	return sig, fmt.Sprintf("gradle compiled the Kotlin and resources again (%.0f s)", time.Since(t).Seconds()), nil, err
}

var word = regexp.MustCompile(`[A-Za-z_]\w*`)

func ingredients() string {
	var files, java []string
	words := map[string]bool{}
	walk := func(dir string, each func(p string)) {
		filepath.WalkDir(repo.Path(dir), func(p string, e fs.DirEntry, err error) error {
			if err == nil && e.IsDir() && e.Name() == "assets" {
				return fs.SkipDir
			}
			if err == nil && !e.IsDir() {
				each(filepath.ToSlash(p))
			}
			return nil
		})
	}
	walk("TeamCode/src/main", func(p string) {
		switch filepath.Ext(p) {
		case ".java":
			java = append(java, p)
			return
		case ".kt":
			b, _ := os.ReadFile(p)
			for _, w := range word.FindAllString(string(b), -1) {
				words[w] = true
			}
		}
		files = append(files, p)
	})
	//Java that the Kotlin uses
	for _, p := range java {
		if words[strings.TrimSuffix(filepath.Base(p), ".java")] {
			files = append(files, p)
		}
	}
	walk("FtcRobotController/src/main", func(p string) { files = append(files, p) })
	for _, f := range gradleFiles {
		files = append(files, repo.Path(f))
	}
	return hashed(files)
}

// "" when some are missing
func made(cp *Classpath) string {
	var files []string
	for _, p := range cp.Jar {
		if !strings.HasPrefix(p, repo.Root()+"/") {
			continue
		}
		i, err := os.Stat(p)
		if err != nil {
			return ""
		}
		if !i.IsDir() {
			files = append(files, p)
			continue
		}
		filepath.WalkDir(p, func(p string, e fs.DirEntry, err error) error {
			if err == nil && !e.IsDir() {
				files = append(files, filepath.ToSlash(p))
			}
			return nil
		})
	}
	return hashed(files)
}

func hashed(files []string) string {
	slices.Sort(files)
	files = slices.Compact(files)
	got := make([]string, len(files))
	build.Parallel(len(files), runtime.NumCPU(), func(i int) { got[i] = files[i] + " " + build.ReadFile(files[i]).Hash })
	return build.HashBytes([]byte(strings.Join(got, "\n")))
}

var kotlinError = regexp.MustCompile(`(?m)^e: file:///?(.*\.kt):(\d+):(\d+):? (.*?)\r?$`)

func kotlinErrors(text string) Problems {
	var l Problems
	for _, m := range kotlinError.FindAllStringSubmatch(text, -1) {
		if p, err := url.PathUnescape(m[1]); err == nil {
			m[1] = p
		}
		line, _ := strconv.Atoi(m[2])
		col, _ := strconv.Atoi(m[3])
		if p := (Problem{inRepo(m[1]), line, col, m[4]}); len(l) == 0 || l[len(l)-1].String() != p.String() {
			l = append(l, p)
		}
	}
	return l
}
