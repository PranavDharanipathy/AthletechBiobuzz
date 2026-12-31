package skills

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type box struct {
	*testing.T
	root string
}

func (b box) write(path, text string) {
	b.Helper()
	p := b.root + "/.claude/" + path
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		b.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		b.Fatal(err)
	}
}

func (b box) run(args ...string) (string, int) {
	var out bytes.Buffer
	code := run(b.root, &out, &out, args)
	return out.String(), code
}

func newBox(t *testing.T) box {
	b := box{t, filepath.ToSlash(t.TempDir())}
	for _, n := range []string{"pinpoint", "ftc-vision", "ftc-diagnostics"} {
		b.write("skills/"+n+"/SKILL.md", "---\nname: "+n+"\ndescription: about\n  "+n+"\n---\nbody\n")
	}
	return b
}

func TestCheck(t *testing.T) {
	const at = "skills/pinpoint/SKILL.md"
	head := "---\nname: pinpoint\ndescription: a\n---\n"
	for _, c := range []struct {
		name, text, says string
		code             int
	}{
		{"fine", head + "[a](SKILL.md) [b](https://x.y/z) [c](#d)\n", "0 errors, 0 warnings", 0},
		{"crlf", strings.ReplaceAll(head, "\n", "\r\n"), "0 errors, 0 warnings", 0},
		{"no frontmatter", "x\n", "ERROR .claude/" + at + ": no frontmatter", 1},
		{"other name", "---\nname: it's\ndescription: a\n---\n", `: name "it's" != folder 'pinpoint'`, 1},
		{"no description", "---\nname: pinpoint\n---\n", ": no description", 1},
		{"long description", "---\ndescription: " + strings.Repeat("é", 1537) + "\n---\n", "1537 chars > 1536", 1},
		{"long body", head + strings.Repeat("word", 5001), "WARN  .claude/" + at + ": body ~5001 tokens > 5000", 0},
		{"fork", "---\ndescription: a\ncontext: fork\n---\n", "forked skill without $ARGUMENTS gets no task", 0},
		{"banned", head + "\n\ncom.pedropathing:ftc:2.1\n\n", at + ":7: Pedro 2 artifact (com\\.pedropathing:ftc) recommended", 1},
		{"banned, and says so", head + "\n\nnever\ncom.pedropathing:ftc:2.1\n\n", "0 errors, 0 warnings", 0},
		{"broken link", head + "[a](b.md)", ": broken link b.md", 1},
		{"no such script", head + "scripts/a.py", "mentions scripts/a.py, not found in the skill", 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			b := newBox(t)
			b.write(at, c.text)
			if out, code := b.run("check"); code != c.code || !strings.Contains(out, c.says) {
				t.Errorf("exit %d, %q\nwant %d, %q", code, out, c.code, c.says)
			}
		})
	}
}

func TestSwitching(t *testing.T) {
	b := newBox(t)
	for _, c := range []struct {
		args, want string
		code       int
	}{
		{"off ftc nothing", "ftc-diagnostics -> skills-off\nftc-vision -> skills-off\nno skill nothing\n", 0},
		{"off ftc-vision", "", 0},
		{"on ../skills-off/ftc-vision", "no skill ../skills-off/ftc-vision\n", 0},
		{"focus libs", "ftc-diagnostics -> skills\n", 0},
		{"focus ftc", "ftc-vision -> skills\npinpoint -> skills-off\n", 0},
		{"all", "pinpoint -> skills\n", 0},
		{"check", "skills: 3 on, 0 off, listing 51 chars, 0 errors, 0 warnings\n", 0},
	} {
		if out, code := b.run(strings.Fields(c.args)...); out != c.want || code != c.code {
			t.Errorf("%s: exit %d %q, want %q", c.args, code, out, c.want)
		}
	}
	if exists(b.root + "/.claude/skills-off") {
		t.Error("an empty skills-off stayed")
	}
	b.write("skills-off/pinpoint/SKILL.md", "x")
	if out, code := b.run("on", "pinpoint"); code != 1 || !strings.Contains(out, "is in both") {
		t.Errorf("exit %d %q", code, out)
	}
	if _, code := b.run("nonsense"); code != 2 {
		t.Errorf("exit %d", code)
	}
}
