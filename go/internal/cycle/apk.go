package cycle

import (
	"context"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"time"

	"biobuzz/internal/daemon"
	"biobuzz/internal/repo"
)

const apkFile = "TeamCode/build/outputs/apk/debug/TeamCode-debug.apk"

var (
	javaError   = regexp.MustCompile(`^(?:.*?/)?((?:TeamCode|FtcRobotController|Sim)/.*\.(?:java|kt|xml|gradle)):(\d+):(?:\d+:)? (?:error: )?(.*)$`)
	kotlinError = regexp.MustCompile(`^e: file:///?(.*\.kt):(\d+):\d+:? (.*)$`)
)

func apk(ctx context.Context, more []string, w io.Writer) *outcome {
	o := &outcome{name: "apk"}
	args := append([]string{"--console=plain", ":TeamCode:assembleDebug"}, more...)
	text, err := daemon.Gradle(ctx, w, append([]string{"--offline"}, args...)...)
	if err != nil && ctx.Err() == nil && (strings.Contains(text, "for offline mode") || strings.Contains(text, "is not available in offline")) {
		o.detail = append(o.detail, "a library isn't in gradle's cache: building again online")
		text, err = daemon.Gradle(ctx, w, args...)
	}
	if err != nil {
		o.line = "gradle failed (" + err.Error() + ")"
		o.detail = append(o.detail, gradleErrors(text)...)
		return o
	}
	i, err := os.Stat(repo.Path(apkFile))
	if err != nil {
		o.line = "gradle is happy but there is no " + apkFile
		return o
	}
	o.ok = true
	o.line = fmt.Sprintf("%s, %.1f MB, written %s", apkFile, float64(i.Size())/1e6, i.ModTime().Format("15:04:05"))
	if time.Since(i.ModTime()) > time.Hour {
		o.line += " (nothing changed since)"
	}
	return o
}

// the compilers' errors, else gradle's own reason, never its "try running with --stacktrace"
func gradleErrors(text string) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	var l []string
	seen := map[string]bool{}
	for line := range strings.SplitSeq(strings.ReplaceAll(text, `\`, "/"), "\n") {
		m := kotlinError.FindStringSubmatch(line)
		if m == nil {
			m = javaError.FindStringSubmatch(line)
			if m != nil && strings.HasPrefix(m[3], "warning:") {
				m = nil
			}
		}
		if m == nil {
			continue
		}
		e := fmt.Sprintf("%s:%s: %s", strings.TrimPrefix(m[1], repo.Root()+"/"), m[2], m[3])
		if !seen[e] {
			seen[e] = true
			l = append(l, e)
		}
	}
	if len(l) > 0 {
		return some(l, "bb apk -v")
	}
	_, why, ok := strings.Cut(text, "* What went wrong:\n")
	if !ok {
		p := strings.Split(strings.TrimSpace(text), "\n")
		return []string{strings.Join(p[max(0, len(p)-10):], "\n")}
	}
	why, _, _ = strings.Cut(why, "\n* Try:")
	return []string{clip(why, 10)}
}
