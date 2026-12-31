package evolve

import (
	"testing"
	"time"
)

func BenchmarkStart(b *testing.B) {
	_, bin := realPool(b)
	for b.Loop() {
		t0 := time.Now()
		p, err := start(bin)
		if err != nil {
			b.Fatal(err)
		}
		t1 := time.Now()
		p.send(request{Info: true})
		<-p.replies
		<-p.replies
		t2 := time.Now()
		p.kill()
		b.Logf("start %v, first answer %v, end %v", t1.Sub(t0), t2.Sub(t1), time.Since(t2))
	}
}

func BenchmarkJobs(b *testing.B) {
	pool, bin := realPool(b)
	n := 0
	for b.Loop() {
		var tasks []Task
		for range 5000 {
			n++
			tasks = append(tasks, fakeTask(bin, int64(n), "Fake.A=2"))
		}
		answers(b, pool, tasks)
	}
	b.ReportMetric(float64(n)/b.Elapsed().Seconds(), "jobs/s")
}
