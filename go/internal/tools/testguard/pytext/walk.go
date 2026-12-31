package pytext

import (
	"io/fs"
	"os"
	"slices"
	"strings"
	"sync"
)

// NTFS lists names in upper-case order, and that's the order os.walk and the reports had
func ByName(a, b fs.DirEntry) int {
	return strings.Compare(strings.ToUpper(a.Name()), strings.ToUpper(b.Name()))
}

// Walk is os.walk's files, each from base: a folder's own files, then its folders.
func Walk(base, dir string) []string {
	list, err := os.ReadDir(base + "/" + dir)
	if err != nil {
		return nil
	}
	slices.SortFunc(list, ByName)
	var out, dirs []string
	for _, e := range list {
		if e.IsDir() {
			dirs = append(dirs, dir+"/"+e.Name())
		} else {
			out = append(out, dir+"/"+e.Name())
		}
	}
	subs := make([][]string, len(dirs))
	var wg sync.WaitGroup
	for i, d := range dirs {
		wg.Go(func() { subs[i] = Walk(base, d) })
	}
	wg.Wait()
	return append(out, slices.Concat(subs...)...)
}
