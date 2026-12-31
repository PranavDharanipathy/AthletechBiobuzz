//go:build !windows

package cycle

import (
	"context"
	"io/fs"
	"path/filepath"
	"strings"
	"time"
)

// looks at every file's time five times a second
func watchTree(ctx context.Context, root string, saves chan<- string) error {
	type at struct {
		size int64
		time time.Time
	}
	look := func() map[string]at {
		m := map[string]at{}
		filepath.WalkDir(root, func(p string, e fs.DirEntry, err error) error {
			rel, _ := filepath.Rel(root, p)
			if err != nil {
				return nil
			}
			if e.IsDir() {
				for _, i := range ignored {
					if strings.HasPrefix(rel+"/", i) {
						return fs.SkipDir
					}
				}
				return nil
			}
			if i, err := e.Info(); err == nil && counts(rel) {
				m[rel] = at{i.Size(), i.ModTime()}
			}
			return nil
		})
		return m
	}
	was := look()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
		now := look()
		for p, a := range now {
			if was[p] != a {
				saves <- p
			}
		}
		for p := range was {
			if _, ok := now[p]; !ok {
				saves <- p
			}
		}
		was = now
	}
}
