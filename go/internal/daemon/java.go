// Package daemon is the hot javac behind bb build and the Java -> Go translation (go/translate/Server.java).
package daemon

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"

	"biobuzz/internal/repo"
)

// the hub runs Android 7.1; Server.java names the same number in its messages
const hubAPI = 25

func out(name string) string { return repo.Path("go/.bb", name) }

func tool(home, name string) string {
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.ToSlash(filepath.Join(home, "bin", name))
}

// a JDK with a compiler: JAVA_HOME, Android Studio's, the one on PATH
var jdk = sync.OnceValues(func() (string, error) {
	home, _ := os.UserHomeDir()
	try := []string{
		os.Getenv("JAVA_HOME"),
		"C:/Program Files/Android/Android Studio/jbr",
		"/Applications/Android Studio.app/Contents/jbr/Contents/Home",
		filepath.Join(home, "Applications/Android Studio.app/Contents/jbr/Contents/Home"),
		"/opt/android-studio/jbr",
	}
	if p, err := exec.LookPath("javac"); err == nil {
		if real, err := filepath.EvalSymlinks(p); err == nil {
			p = real
		}
		try = append(try, filepath.Dir(filepath.Dir(p)))
	}
	for _, h := range try {
		if h == "" {
			continue
		}
		if _, err := os.Stat(tool(h, "javac")); err == nil {
			return filepath.ToSlash(h), nil
		}
	}
	return "", errors.New("no JDK found: set JAVA_HOME (Android Studio's jbr folder works)")
})

// JDK is the folder of the JDK that bb uses
func JDK() (string, error) { return jdk() }
