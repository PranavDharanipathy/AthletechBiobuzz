package jrt

import (
	"bytes"
	"compress/gzip"
	"encoding/hex"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// the same calls as testdata/IoProbe.java, against what JDK 25 printed (testdata/io.java.txt)

var nan, inf, negZero = math.NaN(), math.Inf(1), math.Copysign(0, -1)

type probe struct {
	t    *testing.T
	root string
	out  []string
}

var escText = strings.NewReplacer("\r", `\r`, "\n", `\n`, "\x00", `\0`)

func (p *probe) clean(s string) string {
	return escText.Replace(strings.ReplaceAll(string(String_getBytes(Str(s), StandardCharsets_UTF_8)), p.root, "ROOT"))
}

func (p *probe) try(name string, f func() any) {
	var r string
	if t := Try(func() { r = "=" + ToString(f()) }); t != nil {
		r = "!" + failText(t)
	}
	p.out = append(p.out, name+"|"+p.clean(r))
}

func (p *probe) compare(file string) {
	b, err := os.ReadFile(filepath.Join("testdata", file))
	if err != nil {
		p.t.Fatal(err)
	}
	want := strings.Split(strings.TrimSuffix(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n"), "\n")
	if len(want) != len(p.out) {
		p.t.Errorf("%d lines, Java has %d", len(p.out), len(want))
	}
	for i := range min(len(want), len(p.out)) {
		w, g := want[i], p.out[i]
		if k := strings.Index(w, "|!NullPointerException: "); k >= 0 { //the JVM explains, we can't
			w, g = w[:k+23], g[:min(len(g), k+23)]
		}
		if w != g {
			p.t.Errorf("line %d\n  java %s\n  go   %s", i+1, w, g)
		}
	}
}

func ok(f func()) any { f(); return "ok" }

func readAll(in InputStream) []byte {
	out, b := NewByteArrayOutputStream(), make([]byte, 7)
	for n := in.Read(b); n > 0; n = in.Read(b) {
		out.Write(b, 0, n)
	}
	return out.ToByteArray()
}

func allLines(r *BufferedReader) string {
	var l []string
	for s := r.ReadLine(); s != NullString; s = r.ReadLine() {
		l = append(l, "<"+s+">")
	}
	r.Close()
	return "[" + strings.Join(l, ", ") + "]"
}

func listText[T any](l *List[T]) string {
	var s []string
	for i := range l.Size() {
		s = append(s, ToString(l.Get(i)))
	}
	return "[" + strings.Join(s, ", ") + "]"
}

func filesText(fs []*File) string {
	var s []string
	for _, f := range fs {
		s = append(s, f.ToString())
	}
	return "[" + strings.Join(s, ", ") + "]"
}

func streamText(s *Stream[*Path]) string {
	x := ""
	Stream_forEach(s, func(p *Path) { x += p.ToString() + " " })
	return x
}

func arrayHash(b []byte) int32 {
	h := int32(1)
	for _, x := range b {
		h = 31*h + int32(int8(x))
	}
	return h
}

func signum(x int32) int32 { return cmpOrdered(x, 0) }

func pathText(p *Path) string {
	if p == nil {
		return "null"
	}
	return p.ToString()
}

type textReader struct{ *textIn }

func stringReader(s string) Reader {
	return textReader{newTextIn(NewByteArrayInputStream([]byte(s)), StandardCharsets_UTF_8, false)}
}

func propsText(s string, bytes bool) string {
	p := NewProperties()
	if bytes {
		p.Load_InputStream(NewByteArrayInputStream([]byte(s)))
	} else {
		p.Load_Reader(stringReader(s))
	}
	return p.sorted()
}

func gzipped(b []byte) []byte {
	var o bytes.Buffer
	z := gzip.NewWriter(&o)
	z.Write(b)
	z.Close()
	return o.Bytes()
}

var javaPaths = []string{"", ".", "..", "a", "a/b", `a\b`, "a//b/", "/a", `\a`, "C:", "C:/", `C:\a\..\b`, "C:a", "c:/A/b.txt", "a/./b", "a/../..", "../a", "//srv/share/x", `\\srv\share\x\y`, "a/b/c.tar.gz", "x ", "a b/c", "/", "h\u00e9/\u2603", "a/..", "./a", "C:/..", "a/b/..", "../../x", "/C:/x", `\\\a`}

func TestLikeJava(t *testing.T) {
	if !onWindows {
		t.Skip("testdata is from Windows")
	}
	root := filepath.Join(t.TempDir(), "io")
	p := &probe{t: t, root: root}
	r := Paths_get(root)
	Files_createDirectories(r)
	p.paths()
	p.files(r.Resolve_String("d"))
	p.streams()
	p.asserts()
	p.compare("io.java.txt")
}

func (p *probe) paths() {
	for _, s := range javaPaths {
		p.try("path "+s, func() any {
			q := Paths_get(s)
			return strings.Join([]string{q.ToString(), pathText(q.GetParent()), pathText(q.GetFileName()), pathText(q.GetRoot()), Str_boolean(q.IsAbsolute()), q.Normalize().ToString(), Str_int(q.GetNameCount()),
				q.Resolve_String("z").ToString(), q.ResolveSibling("z").ToString(), q.ToFile().ToString(), Str_int(q.HashCode())}, " | ")
		})
		p.try("file "+s, func() any {
			f := NewFile_String(s)
			return strings.Join([]string{f.GetPath(), f.GetName(), Str(f.GetParent()), Str_boolean(f.IsAbsolute()), NewFile_File_String(f, "k").ToString(), NewFile_File_String(f, "/k/").ToString(),
				Str_int(f.HashCode()), NewFile_String_String(s, s).ToString()}, " | ")
		})
	}
	for _, x := range []string{"a/b", "C:/m", "C:", "", "/r", "//s/h/", `c:\a\b`} {
		for _, y := range []string{"a/b", "/x", "C:x", "D:/q", "", "..", `A\B`} {
			p.try("resolve "+x+" "+y, func() any {
				a, b := Paths_get(x), Paths_get(y)
				return fmt.Sprint(a.Resolve_Path(b).ToString(), " | ", a.ResolveSibling_Path(b).ToString(), " | ", a.EndsWith(b), " | ", a.StartsWith(b), " | ", a.Equals(b), " | ", signum(a.CompareTo(b)), " | ",
					signum(NewFile_String(x).CompareTo(NewFile_String(y))))
			})
		}
	}
	for _, s := range []string{"/a<b", "/ab:", "/C:x", "//s/h/a:b", "C:/a/b<c", "/:", `\a\b?`, "a<b", "a:b", "ab?", "a\x01", `a"`, "a|b", "C:/x:y", "//srv", "//", "a /b"} {
		p.try("bad "+s, func() any { return Paths_get(s) })
	}
	p.try("get more", func() any { return Paths_get("a", "b", "", "c/d") })
	p.try("get null", func() any { return Paths_get(NullString) })
}

func (p *probe) files(d *Path) {
	utf := StandardCharsets_UTF_8
	at := d.Resolve_String
	try := p.try
	try("mk", func() any { return Files_createDirectories(at("x/y")) })
	try("mk again", func() any { return Files_createDirectories(at("x/y")) })
	try("write", func() any { return Files_write(at("f.txt"), []byte("l1\nl2\r\nl3\rl4\n\nend")) })
	try("mk over file", func() any { return Files_createDirectories(at("f.txt")) })
	try("mk under file", func() any { return Files_createDirectories(at("f.txt/sub/z")) })
	try("size", func() any { return Files_size(at("f.txt")) })
	try("size no", func() any { return Files_size(at("nope")) })
	try("read no", func() any { return Files_readAllBytes(at("nope")) })
	try("read no2", func() any { return Files_readAllBytes(at("no/nope")) })
	try("read under file", func() any { return Files_readAllBytes(at("f.txt/nope")) })
	try("read dir", func() any { return Files_readAllBytes(d) })
	try("write dir", func() any { return Files_write(d, make([]byte, 1)) })
	try("write no", func() any { return Files_write(at("no/f"), make([]byte, 1)) })
	try("lines", func() any { return listText(Files_readAllLines(at("f.txt"), utf)) })
	try("lines size", func() any { return Files_readAllLines(at("f.txt"), utf).Size() })
	try("lines no", func() any { return Files_readAllLines(at("nope"), utf).Size() })
	try("empty", func() any { Files_write(at("e"), []byte{}); return Files_readAllLines(at("e"), utf).Size() })
	try("one nl", func() any { Files_write(at("e"), []byte("\n")); return listText(Files_readAllLines(at("e"), utf)) })
	try("two cr", func() any { Files_write(at("e"), []byte("\r\r\n\n\r")); return Files_readAllLines(at("e"), utf).Size() })
	for i, x := range []string{"\xff", "a\xc3", "\xe2\x98x", "\xe2\x98\x83k", "\xf0\x9f\x98\x80", "\xf0\x9fa", "\xed\xa0\x80", "\xc0\x80", "\xe2xyz", "\xf5\x01\x02\x03", "\x80\nb", "\xe2\x98", "\xf0\x9f\x98"} {
		n := fmt.Sprint(" ", i)
		b := []byte(x)
		try("bad utf"+n, func() any { Files_write(at("e"), b); return listText(Files_readAllLines(at("e"), utf)) })
		try("bad utf reader"+n, func() any { Files_write(at("e"), b); return allLines(Files_newBufferedReader(at("e"), utf)) })
		try("bad utf isr"+n, func() any {
			return allLines(NewBufferedReader(NewInputStreamReader_InputStream_Charset(NewByteArrayInputStream(b), utf)))
		})
		try("bad utf chars"+n, func() any {
			g, s := NewInputStreamReader_InputStream_Charset(NewByteArrayInputStream(b), utf), ""
			for c := g.Read(); c >= 0; c = g.Read() {
				s += Str_int(c) + " "
			}
			return s
		})
	}
	try("isr charset", func() any {
		return NewInputStreamReader_InputStream_String(NewByteArrayInputStream([]byte{}), "nope-8") == nil
	})
	try("bufreader", func() any { return allLines(NewBufferedReader(NewFileReader(at("f.txt").ToFile()))) })
	try("mixed read", func() any {
		g := Files_newBufferedReader(at("f.txt"), utf)
		s := Str_char(uint16(g.Read()))
		s += g.ReadLine()
		s += g.ReadLine()
		s += g.ReadLine()
		s += Str_char(uint16(g.Read()))
		s += g.ReadLine()
		s += g.ReadLine() + "/"
		s += Str(g.ReadLine())
		s += Str(g.ReadLine())
		return s + Str_int(g.Read())
	})
	write := func(f func(w *BufferedWriter)) {
		w := Files_newBufferedWriter(at("w"), utf)
		defer w.Close()
		f(w)
	}
	try("writer", func() any {
		write(func(w *BufferedWriter) {
			w.Write_String("h\u00e9\U0001F600")
			w.Write_int('\n')
			w.Write_int(0xd83d)
			w.Write_int(0xde00)
			w.Write_int(0xd83d)
			w.Write_String("x")
		})
		return fmt.Sprintf("%x", Files_readAllBytes(at("w")))
	})
	try("writer closed", func() any {
		w := Files_newBufferedWriter(at("w"), utf)
		w.Close()
		w.Close()
		w.Write_String("x")
		w.Flush()
		return "?"
	})
	try("writer null", func() any { write(func(w *BufferedWriter) { w.Write_String(NullString) }); return "?" })
	try("osw", func() any {
		w := NewOutputStreamWriter(NewFileOutputStream(at("w").ToFile()), Charset_forName("UTF-8"))
		for i := range int32(30000) {
			w.Write_String("line " + Str_int(i) + "\n")
		}
		w.Close()
		return Files_size(at("w"))
	})
	in := func(s string) *File { return NewFile_File_String(d.ToFile(), s) }
	try("fis no", func() any { return ok(func() { NewFileInputStream(in("nope")) }) })
	try("fis no2", func() any { return ok(func() { NewFileInputStream(in("no/nope")) }) })
	try("fis dir", func() any { return ok(func() { NewFileInputStream(d.ToFile()) }) })
	try("fos dir", func() any { return ok(func() { NewFileOutputStream(d.ToFile()) }) })
	try("fos no", func() any { return ok(func() { NewFileOutputStream(in("no/f")) }) })
	try("nis no", func() any { return ok(func() { Files_newInputStream(at("nope")) }) })
	try("nbr no", func() any { return ok(func() { Files_newBufferedReader(at("nope"), utf) }) })
	try("nbw no", func() any { return ok(func() { Files_newBufferedWriter(at("no/f"), utf) }) })
	try("append", func() any {
		Files_write(at("ap"), []byte("a"), StandardOpenOption_CREATE, StandardOpenOption_APPEND)
		Files_write(at("ap"), []byte("b"), StandardOpenOption_CREATE, StandardOpenOption_APPEND)
		return string(Files_readAllBytes(at("ap")))
	})
	try("create new", func() any {
		return Files_write(at("ap"), []byte("a"), StandardOpenOption_CREATE_NEW, StandardOpenOption_WRITE)
	})
	rep := StandardCopyOption_REPLACE_EXISTING
	try("copy", func() any { return Files_copy(at("f.txt"), at("g.txt")) })
	try("copy again", func() any { return Files_copy(at("f.txt"), at("g.txt")) })
	try("copy rep", func() any { return Files_copy(at("ap"), at("g.txt"), rep) })
	try("copy rep size", func() any { return Files_size(at("g.txt")) })
	try("copy time", func() any { return at("g.txt").ToFile().LastModified() == at("ap").ToFile().LastModified() })
	try("copy no", func() any { return Files_copy(at("nope"), at("g.txt"), rep) })
	try("copy no dir", func() any { return Files_copy(at("ap"), at("no/g.txt"), rep) })
	try("copy full dir", func() any { return Files_copy(at("ap"), at("x"), rep) })
	try("empty file", func() any {
		f, w := NewFile_String(""), NewFile_String(cwd())
		return fmt.Sprint(f.Exists(), " ", f.IsDirectory(), " ", f.IsFile(), " ", len(f.ListFiles()) == len(w.ListFiles()), " ", f.GetAbsolutePath() == w.GetPath(), " ", f.GetName(), "/", Str(f.GetParent()))
	})
	try("list", func() any { return streamText(Files_list(d)) })
	try("list no", func() any { return streamText(Files_list(at("nope"))) })
	try("list file", func() any { return streamText(Files_list(at("ap"))) })
	try("walk", func() any { return streamText(Files_walk(d)) })
	try("walk no", func() any { return streamText(Files_walk(at("nope"))) })
	try("listFiles", func() any { return filesText(d.ToFile().ListFiles()) })
	try("listFiles dirs", func() any { return filesText(d.ToFile().ListFiles_FileFilter((*File).IsDirectory)) })
	try("listFiles no", func() any { return at("nope").ToFile().ListFiles() == nil })
	try("listFiles file", func() any { return at("ap").ToFile().ListFiles() == nil })
	try("mkdirs", func() any {
		f, e := at("m/n/o").ToFile(), NewFile_String("")
		return fmt.Sprint(f.Mkdirs(), " ", f.Mkdirs(), " ", f.IsDirectory(), " ", f.Exists(), " ", f.IsFile(), " ", f.Delete(), " ", f.Delete(), " ", d.ToFile().Delete(), " ", e.Exists(), " ", e.Mkdirs())
	})
	try("is", func() any {
		return fmt.Sprint(Files_isDirectory(d), " ", Files_isRegularFile(d), " ", Files_isRegularFile(at("ap")), " ", Files_isDirectory(at("nope")), " ", Files_isRegularFile(at("nope")), " ", Files_exists(d))
	})
	try("del", func() any { return fmt.Sprint(Files_deleteIfExists(at("ap")), " ", Files_deleteIfExists(at("ap"))) })
	try("del full", func() any { return Files_deleteIfExists(at("x")) })
	try("abs", func() any {
		w, _ := os.Getwd()
		return fmt.Sprint(Paths_get("q/r").ToAbsolutePath().Equals(Paths_get(w).Resolve_String("q/r")), " ", NewFile_String("q").GetAbsolutePath() == w+`\q`, " ", NewFile_String("").GetAbsolutePath() == w)
	})
}

func (p *probe) streams() {
	try := p.try
	text := make([]byte, 20000)
	for i := range text {
		text[i] = byte(i * i >> 3)
	}
	z := javaGzip(p.t)
	p.out = append(p.out, fmt.Sprintf("gzdata|%x", z))
	if !bytes.Equal(readAll(NewGZIPInputStream(NewByteArrayInputStream(z))), text) {
		p.t.Error("the gzip data isn't the text")
	}
	un := func(b []byte) []byte { return readAll(NewGZIPInputStream(NewByteArrayInputStream(b))) }
	flip := func(i int) []byte { c := bytes.Clone(z); c[len(c)-i] ^= 1; return c }
	try("gz", func() any { return arrayHash(un(z)) })
	try("gz two", func() any { return arrayHash(un(append(bytes.Clone(z), gzipped([]byte("two\n"))...))) })
	try("gz tail", func() any { return arrayHash(un(append(bytes.Clone(z), make([]byte, 30)...))) })
	try("gz cut", func() any { return len(un(z[:len(z)/2])) })
	for _, k := range []int{1000, 3333, len(z) - 20, len(z) - 9, len(z) - 8} {
		try(fmt.Sprint("gz cut ", k), func() any { return cutGzip(append(bytes.Clone(z), make([]byte, 5000)...)[:k]) })
	}
	try("gz cut trailer", func() any { return len(un(z[:len(z)-3])) })
	try("gz cut head", func() any { return len(un(z[:5])) })
	try("gz empty", func() any { return len(un([]byte{})) })
	try("gz not", func() any { return len(un([]byte("hello, not gzip"))) })
	try("gz crc", func() any { return len(un(flip(6))) })
	try("gz size", func() any { return len(un(flip(2))) })
	try("sha", func() any { return fmt.Sprintf("%x", MessageDigest_getInstance("SHA-256").Digest([]byte("abc"))) })
	try("sha no", func() any { return MessageDigest_getInstance("SHA-999") == nil })

	b := ByteBuffer_wrap([]byte{1, 2, 3, 4, 5, 6, 7, 8, 0xf0, 0x3f})
	some := func() string {
		return Str_int(b.GetInt(0)) + " " + Str_long(b.GetLong(1)) + " " + Str_double(b.GetDouble(2)) + " " + Str_float(b.GetFloat(3)) + " "
	}
	try("bb", func() any { return some() + Str_int(b.Capacity()) })
	try("bb le", func() any { return some2(b.Order(ByteOrder_LITTLE_ENDIAN), some) })
	try("bb over", func() any { return b.GetDouble(3) })
	try("bb neg", func() any { return b.GetDouble(-1) })
	try("bb far", func() any { return b.GetInt(1000) })

	for _, i := range [][2]int64{{0, 0}, {1, 1}, {1700000000, 123000000}, {1700000000, 123456000}, {1700000000, 123456789}, {-1, 5}, {-1, 999999999}, {1830000000, -1}, {253402300800, 0}, {-62167219201, 0}, {-62167219200, 0}, {-99999999999, 7}, {1700000000, 1000}, {5, 1500000000}} {
		try(fmt.Sprint("instant ", i[0], " ", i[1]), func() any {
			x := Instant_ofEpochSecond(i[0], i[1])
			return strings.Join([]string{x.ToString(), x.TruncatedTo(ChronoUnit_SECONDS).ToString(), x.TruncatedTo(ChronoUnit_MILLIS).ToString(), x.TruncatedTo(ChronoUnit_MINUTES).ToString(),
				x.TruncatedTo(ChronoUnit_DAYS).ToString(), Str_long(x.ToEpochMilli()), Str_int(x.HashCode()), Str_int(x.CompareTo(Instant_ofEpochSecond(0, 0)))}, " ")
		})
	}

	for i, s := range []string{"a=b", " a = b ", "a:b\nc d\ne\n", "# x\n! y\na=1\r\nb=2\rc=3", "a\\=b=c", "a=b\\\n   c", "a=b\\\\\nc=d", "a=\\u0041\\t\\n\\q", "a=\\u00zz", "a==b", "a : = b", "\\ a=b", "a\\:b c", "a=b\\",
		"a=1\\\n\\\n2", "a=1\\\n#not\nb=2", "=v", ":", "a\tb", "a=x\\\\\\\n y", "a\fb", "h\u00e9=\u2603", "a=1\na=2", "\n\n  \nz=1", "a=b\\\n\nc=d", "a=b\\\n", "a\\", "k=v\\\n\\\\\nx=1", "k=a\\\n\\", "a=\\u12"} {
		try(fmt.Sprint("props ", i), func() any { return propsText(s, false) })
	}
	try("props bytes", func() any { return propsText("a=h\u00e9", true) })
}

// how much comes out of a cut file before it fails, in the size the code reads with
func cutGzip(b []byte) string {
	in, n, last := NewGZIPInputStream(NewByteArrayInputStream(b)), int32(0), ""
	t := Try(func() {
		c := make([]byte, 1<<16)
		for k := in.Read(c); k > 0; k = in.Read(c) {
			n += k
			last = Str_int(int32(int8(c[k-1])))
		}
	})
	if t == nil {
		return Str_int(n) + " " + last
	}
	return Str_int(n) + " " + last + " " + failText(t)
}

func javaGzip(t *testing.T) []byte {
	b, err := os.ReadFile(filepath.Join("testdata", "io.java.txt"))
	if err != nil {
		t.Fatal(err)
	}
	_, s, _ := strings.Cut(string(b), "\ngzdata|")
	s, _, _ = strings.Cut(s, "\n")
	z, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return z
}

func some2(b *ByteBuffer, f func() string) string { return f() + ByteOrder_LITTLE_ENDIAN.ToString() }

// a TreeMap's text, whatever order Properties keeps
func (p *Properties) sorted() string {
	var kv []string
	s := strings.TrimSuffix(strings.TrimPrefix(p.ToString(), "{"), "}")
	if s != "" {
		kv = strings.Split(s, ", ")
	}
	sort.Strings(kv)
	return "{" + strings.Join(kv, ", ") + "}"
}

func (p *probe) asserts() {
	try := p.try
	quick := "the quick brown fox jumps over the lazy dog"
	for i, x := range [][2]any{{"abc", "abd"}, {quick, quick + "!"}, {quick, strings.Replace(quick, "jumps", "leaps", 1)}, {"", "x"}, {"x", ""}, {nil, "x"}, {"x", nil}, {"a", int32(1)}, {int32(1), int64(1)}, {1.0, int32(1)}, {nil, nil},
		{"aa", "a"}, {"abab", "ab"}, {0.0, negZero}, {nan, nan}, {uint16('a'), "a"}, {true, false}, {"\U0001F600", "\U0001F601"}, {"null", nil}, {2.5, 2.25}} {
		n := fmt.Sprint(" ", i)
		try("eq"+n, func() any { return ok(func() { Assert_assertEquals_Object_Object(x[0], x[1]) }) })
		try("eq m"+n, func() any { return ok(func() { Assert_assertEquals_String_Object_Object("msg", x[0], x[1]) }) })
		try("eq e"+n, func() any { return ok(func() { Assert_assertEquals_String_Object_Object("", x[0], x[1]) }) })
		try("ne"+n, func() any { return ok(func() { Assert_assertNotEquals_Object_Object(x[0], x[1]) }) })
		try("ne m"+n, func() any { return ok(func() { Assert_assertNotEquals_String_Object_Object("msg", x[0], x[1]) }) })
	}
	for i, x := range [][3]float64{{1, 1.1, 0.05}, {1, 1.1, 0.2}, {0, negZero, 0}, {nan, nan, 0}, {nan, 1, 9}, {1, nan, 9}, {1, 2, nan}, {inf, inf, 0}, {inf, 1, inf}, {1, 1, -1}, {1, 2, -1}, {0, negZero, -1}, {1e20, 1.5e-7, 1}} {
		n := fmt.Sprint(" ", i)
		try("eqd"+n, func() any { return ok(func() { Assert_assertEquals_double_double_double(x[0], x[1], x[2]) }) })
		try("eqd m"+n, func() any {
			return ok(func() { Assert_assertEquals_String_double_double_double("msg", x[0], x[1], x[2]) })
		})
		try("ned"+n, func() any { return ok(func() { Assert_assertNotEquals_double_double_double(x[0], x[1], x[2]) }) })
		try("eqf"+n, func() any {
			return ok(func() { Assert_assertEquals_float_float_float(float32(x[0]), float32(x[1]), float32(x[2])) })
		})
	}
	do := func(n string, f func()) { try(n, func() any { return ok(f) }) }
	do("eql", func() { Assert_assertEquals_long_long(3, 4) })
	do("eql m", func() { Assert_assertEquals_String_long_long("m", 3, 4) })
	do("eql ok", func() { Assert_assertEquals_String_long_long("m", 4, 4) })
	do("nel", func() { Assert_assertNotEquals_long_long(4, 4) })
	do("true", func() { Assert_assertTrue_boolean(false) })
	do("true m", func() { Assert_assertTrue_String_boolean("m", false) })
	do("true null", func() { Assert_assertTrue_String_boolean(NullString, false) })
	do("false", func() { Assert_assertFalse_boolean(true) })
	do("false m", func() { Assert_assertFalse_String_boolean("m", true) })
	do("nn", func() { Assert_assertNotNull(NullString) })
	do("nn m", func() { Assert_assertNotNull_String_Object("m", (*File)(nil)) })
	do("nn ok", func() { Assert_assertNotNull("x") })
	do("null", func() { Assert_assertNull_Object("x") })
	do("null m", func() { Assert_assertNull_String_Object("m", BoxOf(2.0)) })
	do("null e", func() { Assert_assertNull_String_Object("", 2.0) })
	do("null ok", func() { Assert_assertNull_Object(Box[float64]{}) })
	do("fail", func() { Assert_fail() })
	do("fail m", func() { Assert_fail_String("m") })
	do("fail null", func() { Assert_fail_String(NullString) })
	do("assume", func() { Assume_assumeTrue_boolean(false) })
	do("assume m", func() { Assume_assumeTrue_String_boolean("m", false) })
	as := [][]float64{{1, 2, 3}, {1, 2}, {1, 2, 4}, {}, nil, {1, 2.0000001, 3}}
	for i, x := range as {
		for j, y := range as {
			n := fmt.Sprint(" ", i, " ", j)
			do("arr"+n, func() { Assert_assertArrayEquals_doubleArray_doubleArray_double(x, y, 1e-3) })
			do("arr m"+n, func() { Assert_assertArrayEquals_String_doubleArray_doubleArray_double("msg", x, y, 1e-3) })
		}
	}
	do("arr i", func() { Assert_assertArrayEquals_intArray_intArray([]int32{1, 2}, []int32{1, 3}) })
	do("arr b", func() { Assert_assertArrayEquals_byteArray_byteArray([]byte{1, 0xfe}, []byte{1, 3}) })
	do("arr s", func() { Assert_assertArrayEquals_ObjectArray_ObjectArray([]string{"a", "bcd"}, []string{"a", "bxd"}) })
	do("arr s null", func() {
		Assert_assertArrayEquals_ObjectArray_ObjectArray([]string{"a", NullString}, []string{"a", "bxd"})
	})
	do("arr s ok", func() {
		Assert_assertArrayEquals_ObjectArray_ObjectArray([]string{"a", NullString}, []string{"a", NullString})
	})
	do("arr l", func() { Assert_assertArrayEquals_longArray_longArray([]int64{1, 2}, []int64{1, 3}) })
	do("arr z", func() { Assert_assertArrayEquals_booleanArray_booleanArray([]bool{true}, []bool{false}) })
}
