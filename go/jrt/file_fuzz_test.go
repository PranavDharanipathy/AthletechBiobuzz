package jrt

import (
	"bufio"
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"
)

// JRT_FUZZ=<file testdata/Fuzz.java wrote>: the same random inputs, every line has to match

type fuzz struct{ x uint64 }

func (f *fuzz) next(n int) int {
	f.x ^= f.x << 13
	f.x ^= f.x >> 7
	f.x ^= f.x << 17
	return int((f.x >> 1) % uint64(n))
}

func (f *fuzz) str(abc string, most int) string {
	b := make([]byte, f.next(most))
	for i := range b {
		b[i] = abc[f.next(len(abc))]
	}
	return string(b)
}

var fuzzBytes = []byte{'a', '\n', '\r', 0x80, 0xbf, 0xc2, 0xc3, 0xa9, 0xe0, 0xe2, 0x98, 0x83, 0xed, 0xa0, 0xef, 0xf0, 0x90, 0x9f, 0x8f, 0xf4, 0xf5, 0xff, 0xc0, 'z'}

func (f *fuzz) bytes() []byte {
	b := make([]byte, f.next(9))
	for i := range b {
		b[i] = fuzzBytes[f.next(len(fuzzBytes))]
	}
	return b
}

func sortedProps(p *Properties) string {
	var ks []string
	for k := range p.StringPropertyNames().All() {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	s := ""
	for _, k := range ks {
		s += k + ">" + p.GetProperty_String(k) + ";"
	}
	return s
}

func plainLines(r *BufferedReader) string {
	s := ""
	for l := r.ReadLine(); l != NullString; l = r.ReadLine() {
		s += "<" + l + ">"
	}
	return s
}

func TestFuzzLikeJava(t *testing.T) {
	name := os.Getenv("JRT_FUZZ")
	if name == "" || !onWindows {
		t.Skip("needs JRT_FUZZ")
	}
	h, err := os.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	in := bufio.NewScanner(h)
	in.Buffer(nil, 1<<24)
	esc := strings.NewReplacer(`\`, `\\`, "\n", `\n`, "\r", `\r`, "\t", `\t`, "\f", `\f`, "\x00", `\0`)
	n, bad := 0, 0
	check := func(kind, what string, f func() string) {
		n++
		var g string
		if e := Try(func() { g = "=" + f() }); e != nil {
			g = "!" + failText(e)
		}
		if g = kind + esc.Replace(g); !in.Scan() || in.Text() != g {
			if bad++; bad < 20 {
				t.Errorf("%d %q\n java %s\n go   %s", n, what, in.Text(), g)
			}
		}
	}
	r := &fuzz{88172645463325252}
	for range 60000 {
		s := r.str("ab=: \\\\\\\n\n\r#!u0041\t\f", 24)
		check("P", s, func() string { p := NewProperties(); p.Load_Reader(stringReader(s)); return sortedProps(p) })
	}
	const abc = `abC::..//\\ `
	for range 60000 {
		s, u := r.str(abc, 11), r.str(abc, 9)
		check("N", s, func() string {
			p := Paths_get(s)
			return fmt.Sprint(p.ToString(), "|", pathText(p.GetParent()), "|", pathText(p.GetFileName()), "|", pathText(p.GetRoot()), "|", p.IsAbsolute(), "|", p.Normalize().ToString(), "|", p.GetNameCount(), "|", p.ToFile().ToString(), "|", p.HashCode())
		})
		check("R", s+" , "+u, func() string {
			p, q := Paths_get(s), Paths_get(u)
			return fmt.Sprint(p.Resolve_Path(q).ToString(), "|", p.ResolveSibling_Path(q).ToString(), "|", p.EndsWith(q), "|", p.StartsWith(q), "|", p.CompareTo(q), "|", p.Equals(q))
		})
		check("F", s+" , "+u, func() string {
			p := NewFile_String(s)
			q := NewFile_File_String(p, u)
			return fmt.Sprint(p.ToString(), "|", p.GetName(), "|", Str(p.GetParent()), "|", p.IsAbsolute(), "|", q.ToString(), "|", q.GetName(), "|", Str(q.GetParent()), "|", p.CompareTo(NewFile_String(u)), "|", q.HashCode())
		})
	}
	utf := StandardCharsets_UTF_8
	for range 100000 {
		b := r.bytes()
		what := string(b)
		check("U", what, func() string {
			s := ""
			for _, c := range toUTF16(NewString(b, utf)) {
				s += Str_int(int32(c)) + " "
			}
			return s
		})
		reader := func() *InputStreamReader {
			return NewInputStreamReader_InputStream_Charset(NewByteArrayInputStream(b), utf)
		}
		check("L", what, func() string { return plainLines(NewBufferedReader(reader())) })
		check("C", what, func() string {
			g, s := reader(), ""
			for c := g.Read(); c >= 0; c = g.Read() {
				s += Str_int(c) + " "
			}
			return s
		})
	}
	f := Files_createTempFile("fuzz", ".txt")
	defer Files_deleteIfExists(f)
	for range 6000 {
		b := r.bytes()
		Files_write(f, b)
		check("A", string(b), func() string { return listText(Files_readAllLines(f, utf)) })
		check("B", string(b), func() string {
			g := Files_newBufferedReader(f, utf)
			defer g.Close()
			return plainLines(g)
		})
	}
	for _, q := range strings.Fields(os.Getenv("JRT_FUZZ_PROPS")) {
		check("Q", q, func() string {
			g := Files_newInputStream(Paths_get(q))
			defer g.Close()
			p := NewProperties()
			p.Load_InputStream(g)
			return sortedProps(p)
		})
	}
	if in.Scan() {
		t.Error("Java has more lines")
	}
	t.Logf("%d checks, %d differ", n, bad)
}
