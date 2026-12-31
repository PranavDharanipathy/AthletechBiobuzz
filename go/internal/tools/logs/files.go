package logs

import (
	"compress/gzip"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"biobuzz/internal/logdirs"
)

// f(0..n-1), a few at a time
func parallel(n int, f func(i int)) {
	var wg sync.WaitGroup
	slots := make(chan struct{}, 4)
	for i := range n {
		slots <- struct{}{}
		wg.Add(1)
		go func() {
			defer wg.Done()
			f(i)
			<-slots
		}()
	}
	wg.Wait()
}

// md5 of the content (a .gz is unpacked)
func md5File(path string) (string, error) {
	f, err := logdirs.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := md5.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", fmt.Errorf("%s: %w", path, err)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// "" if neither form is here
func localFile(rel string) string {
	p := filepath.Join(logdirs.Logs(), filepath.FromSlash(rel))
	if logdirs.IsFile(p) {
		return p
	}
	if logdirs.IsFile(p + ".gz") {
		return p + ".gz"
	}
	return ""
}

// a local copy that reads back as the robot's file; a broken .gz is just not it
func matches(f *remoteFile) bool {
	p := localFile(f.rel)
	if p == "" || f.md5 == "" {
		return false
	}
	sum, err := md5File(p)
	return err == nil && sum == f.md5
}

func writeGzip(path, to string) error {
	in, err := os.Open(path)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(to)
	if err != nil {
		return err
	}
	defer out.Close()
	g, err := gzip.NewWriterLevel(out, 6)
	if err != nil {
		return err
	}
	g.Name = filepath.Base(path)
	if _, err := io.Copy(g, in); err != nil {
		return err
	}
	if err := g.Close(); err != nil {
		return err
	}
	return out.Close()
}

// the path the content is at now: path.gz if it was big enough and read back the same. want = its md5 if it's known
func compress(path, want string) (string, error) {
	if strings.HasSuffix(path, ".gz") || !logdirs.GzipNames[filepath.Base(path)] {
		return path, nil
	}
	s, err := os.Stat(path)
	if err != nil {
		return path, err
	}
	if s.Size() <= logdirs.GzipOver {
		return path, nil
	}
	if want == "" {
		if want, err = md5File(path); err != nil {
			return path, err
		}
	}
	gz := path + ".gz"
	err = writeGzip(path, gz)
	sum := ""
	if err == nil {
		sum, err = md5File(gz)
	}
	if err != nil || sum != want {
		os.Remove(gz)
		return path, err
	}
	if err := os.Remove(path); err != nil {
		return path, err
	}
	return gz, nil
}

// every file under dir: a folder's own files first, then its folders, names ordered like NTFS
func walk(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	slices.SortStableFunc(entries, func(a, b fs.DirEntry) int {
		return strings.Compare(strings.ToUpper(a.Name()), strings.ToUpper(b.Name()))
	})
	var files, dirs []string
	for _, e := range entries {
		p := filepath.Join(dir, e.Name())
		if e.IsDir() {
			dirs = append(dirs, p)
		} else {
			files = append(files, p)
		}
	}
	for _, d := range dirs {
		sub, err := walk(d)
		if err != nil {
			return nil, err
		}
		files = append(files, sub...)
	}
	return files, nil
}

func rel(p string) string {
	r, err := filepath.Rel(logdirs.Root(), p)
	if err != nil {
		return p
	}
	return r
}
