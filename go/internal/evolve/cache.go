package evolve

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

type cached struct {
	Key     string            `json:"k"`
	Cost    number            `json:"c"`
	Metrics map[string]number `json:"m,omitempty"`
	Err     string            `json:"e,omitempty"`
	Seconds float64           `json:"s,omitempty"`
}

// every job ever answered by this build on this data: what makes a stopped run resume, and a repeated one instant. One file a run, so
// two at once don't mix lines
type Cache struct {
	mu   sync.Mutex
	dir  string
	all  map[string]Outcome
	seen map[string]bool
	out  map[string]*os.File
	hits int
}

func NewCache(dir string) *Cache {
	return &Cache{dir: dir, all: map[string]Outcome{}, seen: map[string]bool{}, out: map[string]*os.File{}}
}

func (t Task) key() string {
	h := sha256.Sum256(fmt.Appendf(nil, "%s\n%s\n%s\n%d\n%s", t.Bin.ID, t.Scorer, t.World, t.Seed, t.Set))
	return hex.EncodeToString(h[:16])
}

func (c *Cache) load(bin string) error {
	if c.dir == "" || c.seen[bin] {
		return nil
	}
	c.seen[bin] = true
	dir := filepath.Join(c.dir, bin)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	now := time.Now()
	os.Chtimes(dir, now, now)
	files, err := filepath.Glob(filepath.Join(dir, "*.jsonl"))
	if err != nil {
		return err
	}
	for _, f := range files {
		if err := c.read(f); err != nil {
			return err
		}
	}
	out, err := os.CreateTemp(dir, now.Format("20060102-150405-*.jsonl"))
	c.out[bin] = out
	return err
}

func (c *Cache) read(file string) error {
	in, err := os.Open(file)
	if err != nil {
		return err
	}
	defer in.Close()
	r := bufio.NewReaderSize(in, 1<<18)
	for {
		line, err := r.ReadBytes('\n')
		if err != nil {
			//the end, or a line cut off when the run was stopped
			return nil
		}
		var x cached
		if json.Unmarshal(line, &x) != nil || x.Key == "" {
			continue
		}
		o := Outcome{Cost: float64(x.Cost), Err: x.Err, Seconds: x.Seconds, Metrics: make(map[string]float64, len(x.Metrics))}
		for n, v := range x.Metrics {
			o.Metrics[n] = float64(v)
		}
		c.all[x.Key] = o
	}
}

func (c *Cache) get(t Task) (Outcome, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.load(t.Bin.ID); err != nil {
		return Outcome{}, false, err
	}
	o, ok := c.all[t.key()]
	if ok {
		c.hits++
	}
	return o, ok, nil
}

func (c *Cache) put(t Task, o Outcome) error {
	if o.Crash || o.Cancelled {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	k := t.key()
	c.all[k] = o
	f := c.out[t.Bin.ID]
	if f == nil {
		return nil
	}
	x := cached{Key: k, Cost: number(o.Cost), Err: o.Err, Seconds: o.Seconds, Metrics: make(map[string]number, len(o.Metrics))}
	for n, v := range o.Metrics {
		x.Metrics[n] = number(v)
	}
	b, err := json.Marshal(x)
	if err != nil {
		return err
	}
	_, err = f.Write(append(b, '\n'))
	return err
}

// what a build answered turned out not to be repeatable
func (c *Cache) forget(bin string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if f := c.out[bin]; f != nil {
		f.Close()
		delete(c.out, bin)
	}
	c.all, c.seen = map[string]Outcome{}, map[string]bool{}
	if c.dir == "" {
		return nil
	}
	return os.RemoveAll(filepath.Join(c.dir, bin))
}

func (c *Cache) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, f := range c.out {
		if f == nil {
			continue
		}
		at, _ := f.Seek(0, 1)
		f.Close()
		if at == 0 {
			os.Remove(f.Name())
		}
	}
	c.out = map[string]*os.File{}
}

// the newest builds' results stay
func (c *Cache) prune(keep int) error {
	dirs, err := os.ReadDir(c.dir)
	if err != nil {
		return err
	}
	type old struct {
		path string
		when time.Time
	}
	var list []old
	for _, d := range dirs {
		if info, err := d.Info(); err == nil && d.IsDir() {
			list = append(list, old{filepath.Join(c.dir, d.Name()), info.ModTime()})
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].when.After(list[j].when) })
	for i := keep; i < len(list); i++ {
		if err := os.RemoveAll(list[i].path); err != nil {
			return err
		}
	}
	return nil
}
