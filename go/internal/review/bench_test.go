package review

import "testing"

func BenchmarkReview(b *testing.B) {
	t, err := readTree(javaDirs...)
	if err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		check(load(t))
	}
}
