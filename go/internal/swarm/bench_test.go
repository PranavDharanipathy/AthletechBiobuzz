package swarm

import (
	"fmt"
	"testing"
)

func benchPut(b *testing.B, rel, text string) string {
	if err := writeBytes(absPath(rel), []byte(text)); err != nil {
		b.Fatal(err)
	}
	return rel
}

func BenchmarkEdit(b *testing.B) {
	f := benchPut(b, "bench/Big.java", bigJava(300))
	i := 0
	for b.Loop() {
		i++
		k := i % 300
		if n, out := sw(edits(fmt.Sprintf("int m%d(int a) {\n", k), fmt.Sprintf("int m%d(int a) { // %d\n", k, i)), "edit", f, "--by", "x", "--job", "bench"); n != 0 {
			if n, out = sw(`[{"append":"// more\n"}]`, "edit", f, "--by", "x", "--job", "bench"); n != 0 {
				b.Fatal(out)
			}
		}
	}
}

func BenchmarkWriteBytes(b *testing.B) {
	for b.Loop() {
		benchPut(b, "bench/state.json", "{}")
	}
}

func BenchmarkScan(b *testing.B) {
	src := []byte(bigJava(300))
	for b.Loop() {
		s := scan(src, java)
		s.walk(func(m *member) { s.lines(m) })
	}
}
