package daemon

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const versions = `<?xml version="1.0"?><api version="3">
<class name="java/util/List" since="1"><implements name="java/util/SequencedCollection" since="35"/>
<method name="get(I)Ljava/lang/Object;"/><method name="of()Ljava/util/List;" since="30"/><method name="stream()V" since="24"/></class>
<class name="java/nio/file/Path" since="26"><method name="of()V" since="34"/><method name="toFile()V"/></class>
<class name="android/A" since="21"><field name="X" since="33.1"/><method name="&lt;init>()V" since="25"/></class></api>`

func TestNewerThanTheHub(t *testing.T) {
	got, err := newerThan(strings.NewReader(versions), 25)
	if err != nil {
		t.Fatal(err)
	}
	want := "33\tandroid/A#X|26\tjava/nio/file/Path|30\tjava/util/List#of()Ljava/util/List;"
	if strings.Join(got, "|") != want {
		t.Fatalf("%q", got)
	}
}

func TestProblemsIn(t *testing.T) {
	p := problemsIn("C:\\r\\TeamCode\\src\\X.java:12: error: ';' expected\n    int x\n         ^\nat Foo.bar(Foo.java:3)\nY.java:3: no such method\n1 error\n")
	want := "C:/r/TeamCode/src/X.java:12: ';' expected|Y.java:3: no such method"
	if strings.ReplaceAll(p.Error(), "\n", "|") != want {
		t.Fatalf("%q", p.Error())
	}
	if p := problemsIn("out of memory\n"); len(p) != 1 || p[0].Text != "out of memory" {
		t.Fatalf("%q", p)
	}
}

func TestEscapeReadsBack(t *testing.T) {
	for _, s := range []string{"", `C:\new\table`, "a\tb\nc", `\\n`, "ü \\"} {
		if unescape(escape.Replace(s)) != s {
			t.Errorf("%q came back as %q", s, unescape(escape.Replace(s)))
		}
	}
}

func TestClasspathNeedsItsJars(t *testing.T) {
	d := t.TempDir()
	var b strings.Builder
	for i := range 7 {
		p := filepath.Join(d, fmt.Sprint(i, ".jar"))
		os.WriteFile(p, nil, 0o644)
		kind := "cp"
		if i == 0 {
			kind = "boot"
		}
		b.WriteString(kind + "\t" + filepath.ToSlash(p) + "\n")
	}
	f := filepath.Join(d, "cp.txt")
	os.WriteFile(f, []byte(b.String()), 0o644)
	if c, err := readClasspath(f); err != nil || len(c.Jar) != 6 || len(c.Boot) != 1 {
		t.Fatal(c, err)
	}
	os.Remove(filepath.Join(d, "3.jar"))
	if _, err := readClasspath(f); err == nil {
		t.Fatal("gradle moved a jar and the old classpath still counted")
	}
}

func TestKotlinErrors(t *testing.T) {
	t.Setenv("BB_ROOT", "C:/a b/r")
	text := "w: file:///C:/a%20b/r/TeamCode/src/main/java/R.kt:1:1 deprecated\r\ne: file:///C:/a%20b/r/TeamCode/src/main/java/R.kt:40:9 Unresolved reference 'x'.\r\n" +
		"e: file:///C:/a%20b/r/TeamCode/src/main/java/R.kt:40:12 Unresolved reference 'x'.\r\n"
	l := kotlinErrors(text)
	if len(l) != 1 || l[0].Line != 40 || l[0].Col != 9 || l[0].Text != "Unresolved reference 'x'." || !strings.HasSuffix(l[0].File, "TeamCode/src/main/java/R.kt") {
		t.Fatalf("%+v", l)
	}
}
