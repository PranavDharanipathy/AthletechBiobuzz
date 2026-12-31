package evolve

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"
)

// one build of the robot's code. ID is the hash of the program and of the data it reads
type Binary struct {
	ID   string
	Path string
	Args []string
	Env  []string
	Dir  string
}

type Task struct {
	Bin    *Binary
	Scorer string
	World  string
	Seed   int64
	Set    Set
}

type Outcome struct {
	Cost    float64
	Metrics map[string]float64
	Err     string
	//the process died or hung: says nothing repeatable, so it's never cached
	Crash     bool
	Cancelled bool
	Seconds   float64
}

// runs tasks; cancel(i) is asked before each start, done is called one at a time, in any order
type Evaluator interface {
	Run(ctx context.Context, tasks []Task, cancel func(i int) bool, done func(i int, o Outcome)) error
}

const (
	depth    = 2
	attempts = 2
	//for a process to start on a machine that's full
	startTime = time.Minute
)

type Pool struct {
	Size    int
	Timeout time.Duration
	//a new process for every job
	Fresh bool

	mu      sync.Mutex
	idle    []*proc
	started int
	died    int
}

func NewPool(size int) *Pool {
	if size <= 0 {
		size = max(1, runtime.NumCPU()-2)
		if free := freeMemory(); free > 0 {
			size = min(size, max(1, int(free/(128<<20))))
		}
	}
	return &Pool{Size: size, Timeout: 120 * time.Second}
}

type proc struct {
	bin     *Binary
	cmd     *exec.Cmd
	in      io.WriteCloser
	replies chan reply
	gone    chan struct{}
	tail    *tail
	garbled error
	served  int
	up      bool
}

func (p *proc) allow(job time.Duration) time.Duration {
	if p.up {
		return job
	}
	return job + startTime
}

type tail struct {
	mu    sync.Mutex
	lines []string
}

func (t *tail) add(line string) {
	line = strings.TrimRight(line, "\r\n")
	if line == "" {
		return
	}
	if len(line) > 300 {
		line = line[:300]
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	//the first lines name the panic, the last ones where it stood
	if len(t.lines) >= 12 {
		t.lines = append(t.lines[:6], t.lines[7:]...)
	}
	t.lines = append(t.lines, line)
}

func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return strings.Join(t.lines, " | ")
}

func start(b *Binary) (*proc, error) {
	c := exec.Command(b.Path, b.Args...)
	c.Dir = b.Dir
	c.Env = append(os.Environ(), workerEnv+"=1", "BB_SET=", "GOMAXPROCS=2", "GOGC=200", "GOMEMLIMIT=256MiB")
	c.Env = append(c.Env, b.Env...)
	quiet(c)
	in, err := c.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := c.StdoutPipe()
	if err != nil {
		return nil, err
	}
	errs, err := c.StderrPipe()
	if err != nil {
		return nil, err
	}
	if err := c.Start(); err != nil {
		return nil, fmt.Errorf("can't start %s: %w", b.Path, err)
	}
	p := &proc{bin: b, cmd: c, in: in, replies: make(chan reply, depth+2), gone: make(chan struct{}), tail: &tail{}}
	var readers sync.WaitGroup
	readers.Go(func() {
		r := bufio.NewReaderSize(out, 1<<16)
		for {
			line, err := r.ReadBytes('\n')
			if a, is, bad := unframe(line); is {
				if bad != nil {
					p.garbled = bad
					c.Process.Kill()
					io.Copy(io.Discard, r)
					return
				}
				p.replies <- a
			} else {
				p.tail.add(string(line))
			}
			if err != nil {
				return
			}
		}
	})
	readers.Go(func() {
		r := bufio.NewReader(errs)
		for {
			line, err := r.ReadString('\n')
			p.tail.add(line)
			if err != nil {
				return
			}
		}
	})
	go func() {
		readers.Wait()
		if err := c.Wait(); err != nil && p.tail.String() == "" {
			p.tail.add(err.Error())
		}
		if p.garbled != nil {
			p.tail.add(p.garbled.Error())
		}
		close(p.gone)
	}()
	return p, nil
}

func (p *proc) send(q request) error {
	b, err := json.Marshal(q)
	if err != nil {
		return err
	}
	_, err = p.in.Write(append(b, '\n'))
	return err
}

func (p *proc) kill() {
	p.in.Close()
	p.cmd.Process.Kill()
	for {
		select {
		case <-p.replies:
		case <-p.gone:
			return
		}
	}
}

func (l *Pool) take(b *Binary) *proc {
	l.mu.Lock()
	defer l.mu.Unlock()
	for i := len(l.idle) - 1; i >= 0; i-- {
		if l.idle[i].bin.ID == b.ID && l.idle[i].bin.Path == b.Path {
			p := l.idle[i]
			l.idle = append(l.idle[:i], l.idle[i+1:]...)
			return p
		}
	}
	return nil
}

func (l *Pool) give(p *proc) {
	l.mu.Lock()
	l.idle = append(l.idle, p)
	var old *proc
	if len(l.idle) > l.Size {
		old, l.idle = l.idle[0], l.idle[1:]
	}
	l.mu.Unlock()
	if old != nil {
		old.kill()
	}
}

func (l *Pool) Close() {
	l.mu.Lock()
	idle := l.idle
	l.idle = nil
	l.mu.Unlock()
	for _, p := range idle {
		p.kill()
	}
}

func (l *Pool) begin(b *Binary) (*proc, error) {
	p, err := start(b)
	if err == nil {
		l.mu.Lock()
		l.started++
		l.mu.Unlock()
	}
	return p, err
}

// the scorers and constants a build has
func (l *Pool) Describe(ctx context.Context, b *Binary) (reply, error) {
	p, err := l.begin(b)
	if err != nil {
		return reply{}, err
	}
	if err := p.send(request{Info: true}); err != nil {
		p.kill()
		return reply{}, fmt.Errorf("%s doesn't take jobs: %w: %s", b.Path, err, p.tail)
	}
	timer := time.NewTimer(p.allow(l.Timeout))
	defer timer.Stop()
again:
	select {
	case a := <-p.replies:
		if a.Up {
			p.up = true
			goto again
		}
		l.give(p)
		return a, nil
	case <-p.gone:
		for {
			select {
			case a := <-p.replies:
				if a.Up {
					continue
				}
				return a, nil
			default:
			}
			break
		}
		return reply{}, fmt.Errorf("%s ended before it said what it has: %s", b.Path, p.tail)
	case <-timer.C:
		p.kill()
		return reply{}, fmt.Errorf("%s said nothing for %v", b.Path, l.Timeout)
	case <-ctx.Done():
		p.kill()
		return reply{}, ctx.Err()
	}
}

type queue struct {
	mu     sync.Mutex
	tasks  []Task
	next   []int
	tries  []int
	cancel func(int) bool
	done   func(int, Outcome)
	//crashes since the last answer, over all processes
	streak int
	limit  int
	broken error
}

func (q *queue) pop(b *Binary) (int, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.broken != nil {
		return 0, false
	}
	for at := 0; at < len(q.next); {
		i := q.next[at]
		if q.cancel != nil && q.cancel(i) {
			q.next = append(q.next[:at], q.next[at+1:]...)
			q.done(i, Outcome{Cancelled: true})
			continue
		}
		if b == nil || q.tasks[i].Bin == b {
			if at == 0 {
				q.next = q.next[1:]
			} else {
				q.next = append(q.next[:at], q.next[at+1:]...)
			}
			return i, true
		}
		at++
	}
	return 0, false
}

func (q *queue) finish(i int, o Outcome) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if !o.Crash {
		q.streak = 0
	}
	q.done(i, o)
}

func (q *queue) back(list []int) {
	if len(list) == 0 {
		return
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	q.next = append(append([]int(nil), list...), q.next...)
}

// the job at the head of a process that died: once more elsewhere, then it's the job's fault
func (q *queue) crashed(i int, why string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.tries[i]++
	q.streak++
	if q.streak >= q.limit && q.broken == nil {
		q.broken = fmt.Errorf("%d processes died in a row, the last: %s", q.streak, why)
	}
	if q.tries[i] < attempts {
		q.next = append([]int{i}, q.next...)
		return
	}
	q.done(i, Outcome{Err: why, Crash: true})
}

func (l *Pool) Run(ctx context.Context, tasks []Task, cancel func(i int) bool, done func(i int, o Outcome)) error {
	q := &queue{tasks: tasks, tries: make([]int, len(tasks)), cancel: cancel, done: done, limit: 3*l.Size + 10}
	for i := range tasks {
		q.next = append(q.next, i)
	}
	ctx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	var slots sync.WaitGroup
	for range min(l.Size, len(tasks)) {
		slots.Go(func() {
			if err := l.slot(ctx, q); err != nil {
				stop(err)
			}
		})
	}
	slots.Wait()
	if err := context.Cause(ctx); err != nil {
		return err
	}
	return q.broken
}

func (l *Pool) slot(ctx context.Context, q *queue) error {
	var p *proc
	var flying []int
	drop := func() {
		if p != nil {
			p.kill()
			p = nil
		}
	}
	timer := time.NewTimer(l.Timeout)
	defer timer.Stop()
	want := depth
	if l.Fresh {
		want = 1
	}
	for {
		if ctx.Err() != nil {
			drop()
			return nil
		}
		for len(flying) < want {
			var only *Binary
			if p != nil {
				only = p.bin
			}
			i, ok := q.pop(only)
			if !ok && len(flying) == 0 && p != nil {
				//nothing more for this build: another one's jobs may be left
				if i, ok = q.pop(nil); ok {
					l.give(p)
					p = nil
				}
			}
			if !ok {
				break
			}
			t := q.tasks[i]
			if p == nil {
				if !l.Fresh {
					p = l.take(t.Bin)
				}
				if p == nil {
					var err error
					if p, err = l.begin(t.Bin); err != nil {
						return err
					}
				}
			}
			//a process that can't be written to has died; what it was doing is still ahead in flying
			p.send(request{ID: i + 1, Scorer: t.Scorer, World: t.World, Seed: t.Seed, Set: t.Set})
			flying = append(flying, i)
			if len(flying) == 1 {
				timer.Reset(p.allow(l.Timeout))
			}
		}
		if len(flying) == 0 {
			if p != nil {
				l.give(p)
			}
			return nil
		}
		var a reply
		why := ""
		select {
		case a = <-p.replies:
		case <-p.gone:
			//what it said last still counts
			select {
			case a = <-p.replies:
			default:
				why = "the process died: " + p.tail.String()
			}
		case <-timer.C:
			why = fmt.Sprintf("no answer in %v", l.Timeout)
		case <-ctx.Done():
			drop()
			return nil
		}
		if why == "" && a.Up {
			p.up = true
			timer.Reset(l.Timeout)
			continue
		}
		if why == "" && a.ID != flying[0]+1 {
			why = fmt.Sprintf("it answered job %d, not %d", a.ID, flying[0]+1)
		}
		if why != "" {
			l.mu.Lock()
			l.died++
			l.mu.Unlock()
			drop()
			q.back(flying[1:])
			q.crashed(flying[0], why)
			flying = nil
			continue
		}
		o := Outcome{Cost: float64(a.Cost), Err: a.Err, Seconds: a.Seconds, Metrics: make(map[string]float64, len(a.Metrics))}
		for n, v := range a.Metrics {
			o.Metrics[n] = float64(v)
		}
		p.served++
		q.finish(flying[0], o)
		flying = flying[1:]
		if len(flying) > 0 {
			timer.Reset(l.Timeout)
		}
		if a.Last || l.Fresh {
			q.back(flying)
			flying = nil
			drop()
		}
	}
}
