package pycompat

import (
	"io"
	"runtime"
)

// InOrder writes text(from, to) for 0..n in parts, made on every core and written in order. text appends to b.
func InOrder(w io.Writer, n, part int, text func(b []byte, from, to int) []byte) error {
	type job struct {
		from, to int
		done     chan []byte
	}
	workers := min(runtime.GOMAXPROCS(0), (n+part-1)/part)
	todo, order := make(chan job), make(chan job, 2*workers)
	spare := make(chan []byte, 3*workers)
	stop := make(chan struct{})
	defer close(stop)
	for range workers {
		go func() {
			for j := range todo {
				var b []byte
				select {
				case b = <-spare:
				default:
				}
				j.done <- text(b[:0], j.from, j.to)
			}
		}()
	}
	go func() {
		defer close(order)
		defer close(todo)
		for from := 0; from < n; from += part {
			j := job{from, min(from+part, n), make(chan []byte, 1)}
			select {
			case order <- j:
			case <-stop:
				return
			}
			todo <- j
		}
	}()
	for j := range order {
		b := <-j.done
		if _, err := w.Write(b); err != nil {
			return err
		}
		select {
		case spare <- b:
		default:
		}
	}
	return nil
}
