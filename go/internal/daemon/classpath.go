package daemon

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"biobuzz/internal/cycle/build"
	"biobuzz/internal/cycle/job"
	"biobuzz/internal/repo"
)

type Classpath struct {
	File      string // lines "boot<tab>path" and "cp<tab>path", what Server.java reads
	Boot, Jar []string
}

// what the classpath follows from; a jar gradle has moved shows up as a missing file
var gradleFiles = []string{
	"settings.gradle", "build.gradle", "build.common.gradle", "build.dependencies.gradle", "gradle.properties", "local.properties",
	"gradle/wrapper/gradle-wrapper.properties", "TeamCode/build.gradle", "FtcRobotController/build.gradle", "TeamCode/build.release.gradle",
}

const classpathTask = `gradle.projectsEvaluated {
    def tc = gradle.rootProject.project(':TeamCode')
    tc.tasks.register('bbClasspath') {
        def jc = tc.tasks.named('compileDebugJavaWithJavac').get()
        def boot = tc.android.bootClasspath
        doLast {
            boot.each { println "BB_BOOT\t" + it }
            jc.classpath.files.each { println "BB_CP\t" + it }
            def kt = tc.tasks.findByName('compileDebugKotlin')
            if (kt != null) println "BB_CP\t" + kt.destinationDirectory.get().asFile
        }
    }
}
`

func classpath(ctx context.Context) (*Classpath, error) {
	key := "2 " + repo.Root() + "\n"
	for _, f := range gradleFiles {
		key += f + " " + build.ReadFile(repo.Path(f)).Hash + "\n"
	}
	file := out("classpath-" + build.HashBytes([]byte(key))[:12] + ".txt")
	if c, err := readClasspath(file); err == nil {
		return c, nil
	}
	unlock, err := build.Lock(ctx, out("classpath.lock"))
	if err != nil {
		return nil, err
	}
	defer unlock()
	if c, err := readClasspath(file); err == nil {
		return c, nil
	}
	fmt.Fprintln(os.Stderr, "bb: asking gradle for TeamCode's classpath (once, until a gradle file changes)")
	init := out("classpath.gradle")
	if err := os.WriteFile(init, []byte(classpathTask), 0o644); err != nil {
		return nil, err
	}
	text, err := Gradle(ctx, nil, "--offline", "-q", "--console=plain", "--init-script", filepath.FromSlash(init), ":TeamCode:bbClasspath")
	if err != nil {
		return nil, fmt.Errorf("gradle couldn't give TeamCode's classpath: %w\n%s", err, tail(text, 15))
	}
	var b strings.Builder
	for l := range strings.Lines(strings.ReplaceAll(text, "\r\n", "\n")) {
		l = strings.TrimRight(l, "\n")
		if p, ok := strings.CutPrefix(l, "BB_BOOT\t"); ok {
			b.WriteString("boot\t" + filepath.ToSlash(p) + "\n")
		}
		if p, ok := strings.CutPrefix(l, "BB_CP\t"); ok {
			b.WriteString("cp\t" + filepath.ToSlash(p) + "\n")
		}
	}
	if err := build.WriteFile(file, []byte(b.String())); err != nil {
		return nil, err
	}
	c, err := readClasspath(file)
	if err != nil {
		return nil, fmt.Errorf("TeamCode's classpath from gradle isn't usable: %w", err)
	}
	return c, nil
}

func readClasspath(file string) (*Classpath, error) {
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	c := &Classpath{File: file}
	for l := range strings.Lines(string(b)) {
		kind, p, _ := strings.Cut(strings.TrimSpace(l), "\t")
		switch kind {
		case "boot":
			c.Boot = append(c.Boot, p)
		case "cp":
			c.Jar = append(c.Jar, p)
		}
		//a build folder comes and goes, a jar of the gradle cache must be there
		if _, err := os.Stat(p); err != nil && !strings.HasPrefix(p, repo.Root()) {
			return nil, err
		}
	}
	if len(c.Boot) == 0 || len(c.Jar) < 5 {
		return nil, errors.New("too short: " + file)
	}
	return c, nil
}

// "level<tab>class or class#member" for everything android.jar has that the hub doesn't
func apiFile(c *Classpath) (string, error) {
	in := ""
	for _, b := range c.Boot {
		if filepath.Base(b) == "android.jar" {
			in = filepath.ToSlash(filepath.Join(filepath.Dir(b), "data/api-versions.xml"))
		}
	}
	i, err := os.Stat(in)
	if err != nil {
		return "", fmt.Errorf("no api-versions.xml beside android.jar: %w", err)
	}
	file := out("api-" + build.HashBytes(fmt.Appendf(nil, "%s %d %d %d", in, i.Size(), i.ModTime().UnixNano(), hubAPI))[:12] + ".txt")
	if _, err := os.Stat(file); err == nil {
		return file, nil
	}
	f, err := os.Open(in)
	if err != nil {
		return "", err
	}
	defer f.Close()
	lines, err := newerThan(f, hubAPI)
	if err != nil {
		return "", err
	}
	if len(lines) < 1000 {
		return "", fmt.Errorf("%s: only %d newer calls, its format must have changed", in, len(lines))
	}
	return file, build.WriteFile(file, []byte(strings.Join(lines, "\n")+"\n"))
}

func newerThan(r io.Reader, hub int) ([]string, error) {
	var lines []string
	class, whole := "", false
	d := xml.NewDecoder(r)
	for {
		t, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		e, ok := t.(xml.StartElement)
		if !ok {
			continue
		}
		name, since := "", ""
		for _, a := range e.Attr {
			switch a.Name.Local {
			case "name":
				name = a.Value
			case "since":
				since = a.Value
			}
		}
		major, _, _ := strings.Cut(since, ".")
		level, _ := strconv.Atoi(major)
		switch e.Name.Local {
		case "class":
			class, whole = name, level > hub
			if whole {
				lines = append(lines, major+"\t"+class)
			}
		case "method", "field":
			if level > hub && !whole {
				lines = append(lines, major+"\t"+class+"#"+name)
			}
		}
	}
	sort.Slice(lines, func(i, j int) bool {
		_, a, _ := strings.Cut(lines[i], "\t")
		_, b, _ := strings.Cut(lines[j], "\t")
		return a < b
	})
	return lines, nil
}

// Gradle runs the wrapper without gradlew.bat's window; w (or nil) sees the output as it comes
func Gradle(ctx context.Context, w io.Writer, args ...string) (string, error) {
	home, err := jdk()
	if err != nil {
		return "", err
	}
	jar := repo.Path("gradle/wrapper/gradle-wrapper.jar")
	if _, err := os.Stat(jar); err != nil {
		return "", err
	}
	c := job.New(ctx, tool(home, "java"), append([]string{"-Xmx64m", "-Dorg.gradle.appname=gradlew", "-classpath", jar, "org.gradle.wrapper.GradleWrapperMain"}, args...)...)
	c.Dir = repo.Root()
	c.Env = append(append(os.Environ(), sdk()...), "JAVA_HOME="+filepath.FromSlash(home))
	b := &tee{w: w}
	c.Stdout, c.Stderr = b, b
	c.Loose = true
	err = c.Run()
	return string(b.all), err
}

// a fresh clone has no local.properties until Android Studio opens it
func sdk() []string {
	if _, err := os.Stat(repo.Path("local.properties")); err == nil || os.Getenv("ANDROID_HOME") != "" || os.Getenv("ANDROID_SDK_ROOT") != "" {
		return nil
	}
	home, _ := os.UserHomeDir()
	for _, d := range []string{filepath.Join(os.Getenv("LOCALAPPDATA"), "Android/Sdk"), filepath.Join(home, "Library/Android/sdk"), filepath.Join(home, "Android/Sdk")} {
		if _, err := os.Stat(filepath.Join(d, "platforms")); err == nil {
			return []string{"ANDROID_HOME=" + d}
		}
	}
	return nil
}

type tee struct {
	all []byte
	w   io.Writer
}

func (t *tee) Write(p []byte) (int, error) {
	t.all = append(t.all, p...)
	if t.w != nil {
		t.w.Write(p)
	}
	return len(p), nil
}

func tail(text string, n int) string {
	l := strings.Split(strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n")), "\n")
	return strings.Join(l[max(0, len(l)-n):], "\n")
}
