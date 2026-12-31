package repo

import (
	"os"
	"path/filepath"
	"strings"
	"sync"

	"biobuzz/internal/proc"
)

const TeamCode = "TeamCode/src/main/java/org/firstinspires/ftc/teamcode"

// BB_ROOT, else the folder above this one that has settings.gradle and AGENTS.md
var Root = sync.OnceValue(func() string {
	if r := os.Getenv("BB_ROOT"); r != "" {
		return filepath.ToSlash(r)
	}
	d, _ := os.Getwd()
	for {
		if exists(filepath.Join(d, "settings.gradle")) && exists(filepath.Join(d, "AGENTS.md")) {
			return filepath.ToSlash(d)
		}
		up := filepath.Dir(d)
		if up == d {
			panic("not inside the robot repo (set BB_ROOT)")
		}
		d = up
	}
})

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func Path(rel ...string) string {
	return filepath.ToSlash(filepath.Join(append([]string{Root()}, rel...)...))
}

func Git(args ...string) (string, error) {
	c := proc.Command("git", args...)
	c.Dir = Root()
	out, err := c.Output()
	return strings.ReplaceAll(string(out), "\r\n", "\n"), err
}
