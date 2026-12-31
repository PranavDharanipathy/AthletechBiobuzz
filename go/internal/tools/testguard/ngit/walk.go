package ngit

import (
	"io/fs"
	"os"
	"slices"
	"strings"
	"sync"

	"biobuzz/internal/tools/testguard/pytext"
)

type File struct {
	Path    string // from the root
	Ignored bool   // git wouldn't list it as untracked
	Entry   fs.DirEntry
}

// Skip says which folders ("a/b/") not to go into. nil: the ignored ones.
type Skip func(dir string, ignored bool) bool

// more at once only makes them wait for each other in Windows and the virus scanner
const atOnce = 8

var reading = make(chan struct{}, atOnce)

// Walk lists every file under dir ("" = all) as os.walk does: a folder's own files, then its folders, in the disk's order.
// It doesn't follow links or enter another repo's folder.
func (r *Repo) Walk(dir string, skip Skip) []File {
	if skip == nil {
		skip = func(_ string, ignored bool) bool { return ignored }
	}
	stack := r.global()
	at := ""
	in := false
	if dir != "" {
		stack = append(slices.Clone(stack), r.rulesIn("")...)
		parts := strings.Split(strings.Trim(dir, "/"), "/")
		for i, p := range parts {
			at += p
			in = in || ignored(stack, at, true)
			at += "/"
			if i < len(parts)-1 {
				stack = append(slices.Clone(stack), r.rulesIn(at)...)
			}
		}
	}
	return r.walk(at, stack, in, skip)
}

func (r *Repo) rulesIn(at string) []*rules {
	b, err := os.ReadFile(r.Root + "/" + at + ".gitignore")
	if err != nil {
		return nil
	}
	return []*rules{parseRules(at, string(b))}
}

func (r *Repo) walk(at string, stack []*rules, in bool, skip Skip) []File {
	reading <- struct{}{}
	list, err := readDir(r.Root + "/" + at)
	<-reading
	if err != nil {
		return nil
	}
	for _, e := range list {
		if e.Name() == ".gitignore" && !e.IsDir() {
			stack = append(slices.Clone(stack), r.rulesIn(at)...)
		}
		if e.Name() == ".git" && at != "" {
			return nil
		}
	}
	var out []File
	var dirs []string
	var dirsIn []bool
	for _, e := range list {
		path := at + e.Name()
		ig := in || ignored(stack, path, e.IsDir())
		if !e.IsDir() {
			out = append(out, File{path, ig, e})
			continue
		}
		if e.Name() == ".git" || skip(path+"/", ig) {
			continue
		}
		dirs = append(dirs, path+"/")
		dirsIn = append(dirsIn, ig)
	}
	subs := make([][]File, len(dirs))
	var wg sync.WaitGroup
	for i, d := range dirs {
		wg.Go(func() { subs[i] = r.walk(d, stack, dirsIn[i], skip) })
	}
	wg.Wait()
	for _, s := range subs {
		out = append(out, s...)
	}
	return out
}

func readDir(dir string) ([]fs.DirEntry, error) {
	f, err := os.Open(dir)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	list, err := f.ReadDir(-1)
	slices.SortFunc(list, pytext.ByName)
	return list, err
}
