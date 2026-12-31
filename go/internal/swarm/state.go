package swarm

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type sliceFile struct {
	Path  string   `json:"path"`
	Whole bool     `json:"whole"`
	Hash  string   `json:"hash"`
	Keys  []string `json:"keys,omitempty"`
	Sigs  []string `json:"sigs,omitempty"`
	Lines string   `json:"lines"`
}

type need struct {
	From string `json:"from"`
	Name string `json:"name"`
	Sig  string `json:"sig"`
	Kind string `json:"kind"`
}

type slice struct {
	ID    string      `json:"id"`
	Lines int         `json:"lines"`
	Head  bool        `json:"shared_head,omitempty"`
	Files []sliceFile `json:"files"`
	Needs []need      `json:"needs,omitempty"`
}

type claim struct {
	By   string `json:"by"`
	At   int64  `json:"at"`
	Last int64  `json:"last"`
	Done bool   `json:"done,omitempty"`
}

type jobState struct {
	Job    string                       `json:"job"`
	Made   int64                        `json:"made"`
	Slices []slice                      `json:"slices"`
	Claims map[string]*claim            `json:"claims"`
	Added  map[string]map[string]string `json:"added"` // file -> new member -> slice
}

func loadJob(job string) (*jobState, bool, error) {
	st := &jobState{Job: job}
	there, err := readState(jobDir(job, "state.json"), st)
	if st.Claims == nil {
		st.Claims = map[string]*claim{}
	}
	if st.Added == nil {
		st.Added = map[string]map[string]string{}
	}
	return st, there, err
}

func (j *jobState) save() error {
	return writeState(jobDir(j.Job, "state.json"), j)
}

func (j *jobState) slice(id string) *slice {
	for i := range j.Slices {
		if strings.EqualFold(j.Slices[i].ID, id) {
			return &j.Slices[i]
		}
	}
	return nil
}

func samePath(a, b string) bool {
	return slug(a) == slug(b)
}

func (j *jobState) plans(rel string) bool {
	for _, s := range j.Slices {
		for _, f := range s.Files {
			if samePath(f.Path, rel) {
				return true
			}
		}
	}
	return false
}

// slice of a whole file ("" when it's cut up) and member -> slice
func (j *jobState) owners(rel string) (string, map[string]string) {
	keys := map[string]string{}
	whole := ""
	for _, s := range j.Slices {
		for _, f := range s.Files {
			if !samePath(f.Path, rel) {
				continue
			}
			if f.Whole {
				whole = s.ID
			}
			for _, k := range f.Keys {
				keys[k] = s.ID
			}
		}
	}
	for k, id := range j.Added[slug(rel)] {
		keys[k] = id
	}
	return whole, keys
}

func (j *jobState) heldBy(id, by string) (other string) {
	c := j.Claims[id]
	if c == nil || c.Done || c.By == by {
		return ""
	}
	return c.By
}

// what everyone's tool calls did to one file, over all jobs; kept under the file's lock
type fileState struct {
	Path    string            `json:"path"`
	Hash    string            `json:"hash"`
	Members map[string]*touch `json:"members"`
	Jobs    []string          `json:"jobs"`
}

type touch struct {
	Hash string `json:"hash"`
	By   string `json:"by"`
	Job  string `json:"job"`
	At   int64  `json:"at"`
}

func loadFile(rel string) (*fileState, error) {
	st := &fileState{Path: rel}
	_, err := readState(home("_files", slug(rel)+".json"), st)
	if st.Members == nil {
		st.Members = map[string]*touch{}
	}
	return st, err
}

func (f *fileState) save() error {
	return writeState(home("_files", slug(f.Path)+".json"), f)
}

func (f *fileState) addJob(job string) bool {
	for _, j := range f.Jobs {
		if strings.EqualFold(j, job) {
			return false
		}
	}
	f.Jobs = append(f.Jobs, job)
	return true
}

type hunk struct {
	Line   int    `json:"line"`
	Before string `json:"above"`
	Old    string `json:"old"`
	New    string `json:"new"`
	After  string `json:"below"`
}

type entry struct {
	N      int      `json:"n"`
	At     int64    `json:"at"`
	By     string   `json:"by"`
	Kind   string   `json:"kind"`
	File   string   `json:"file"`
	Before string   `json:"before"`
	After  string   `json:"after"`
	Keys   []string `json:"keys,omitempty"`
	Hunks  []hunk   `json:"hunks,omitempty"`
	Why    string   `json:"why,omitempty"`
}

func readJournal(job string) ([]entry, error) {
	b, _, err := readFile(jobDir(job, "journal.jsonl"))
	if err != nil {
		return nil, err
	}
	var out []entry
	for _, line := range bytes.Split(b, []byte("\n")) {
		var e entry
		// a line cut short by a crash never went with a write
		if len(line) > 0 && json.Unmarshal(line, &e) == nil {
			out = append(out, e)
		}
	}
	return out, nil
}

// caller holds the job lock
func appendJournal(job string, e entry) error {
	if err := mkdir(jobDir(job)); err != nil {
		return err
	}
	b, err := json.Marshal(e)
	if err != nil {
		return err
	}
	p := jobDir(job, "journal.jsonl")
	return patiently(func() error {
		f, err := os.OpenFile(p, os.O_RDWR|os.O_CREATE, 0o644)
		if err != nil {
			return err
		}
		defer f.Close()
		size, err := f.Seek(0, 2)
		if err != nil {
			return err
		}
		line := append(append([]byte(nil), b...), '\n')
		if size > 0 {
			last := make([]byte, 1)
			if _, err := f.ReadAt(last, size-1); err != nil {
				return err
			}
			if last[0] != '\n' {
				line = append([]byte{'\n'}, line...)
			}
		}
		_, err = f.WriteAt(line, size)
		return err
	})
}

func keepBlob(job string, b []byte, there bool) (string, error) {
	if !there {
		return absent, nil
	}
	h := hash(b)
	p := jobDir(job, "blobs", h)
	if st, err := os.Stat(p); err == nil && st.Size() == int64(len(b)) {
		return h, nil
	}
	if err := mkdir(filepath.Dir(p)); err != nil {
		return "", err
	}
	// half a blob after a crash has the wrong size, and no journal line names it yet
	return h, patiently(func() error { return os.WriteFile(p, b, 0o644) })
}

func blob(job, h string) ([]byte, bool, error) {
	if h == absent {
		return nil, false, nil
	}
	b, there, err := readFile(jobDir(job, "blobs", h))
	if err == nil && (!there || hash(b) != h) {
		err = fmt.Errorf("the saved copy %s of job %s is gone", h, job)
	}
	return b, true, err
}

func jobs() ([]string, error) {
	ds, err := os.ReadDir(home())
	if os.IsNotExist(err) {
		return nil, nil
	}
	var out []string
	for _, d := range ds {
		if d.IsDir() && !strings.HasPrefix(d.Name(), "_") {
			out = append(out, d.Name())
		}
	}
	sort.Strings(out)
	return out, err
}

func sweepTemp() {
	filepath.WalkDir(home("_tmp"), func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if in, err := d.Info(); err == nil && now()-in.ModTime().UnixMicro() > 3600e6 {
			os.Remove(p)
		}
		return nil
	})
}
