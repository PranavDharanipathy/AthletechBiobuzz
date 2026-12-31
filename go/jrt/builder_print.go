package jrt

import (
	"context"
	"io"
	"os"
	"runtime"
	"runtime/pprof"
	"sync"
	"sync/atomic"
	"unsafe"
)

type sink interface{ Write(b []byte, off, n int32) }

type PrintStream struct {
	mu   sync.Mutex
	w    io.Writer
	out  sink
	buf  []byte
	held []byte
	root bool
}

var (
	System_out = &PrintStream{w: os.Stdout, root: true}
	System_err = &PrintStream{w: os.Stderr}
)

func NewPrintStream_OutputStream(o sink) *PrintStream {
	if IsNull(o) {
		throwNull()
	}
	return &PrintStream{out: o}
}

func NewPrintStream_OutputStream_boolean_String(o sink, autoFlush bool, charset string) *PrintStream {
	Charset_forName(charset)
	return NewPrintStream_OutputStream(o)
}

func NewPrintStream_Writer(w io.Writer) *PrintStream { return &PrintStream{w: w} }

func lineSep() string {
	if runtime.GOOS == "windows" {
		return "\r\n"
	}
	return "\n"
}

func (p *PrintStream) emit(b []byte) {
	if hasSurrogate(bstr(b)) {
		b = String_getBytes(bstr(b), StandardCharsets_UTF_8)
	}
	if p.root && captures.Load() > 0 {
		if w := capturedOut(); w != nil {
			w.mu.Lock()
			w.w.Write(b)
			w.mu.Unlock()
			return
		}
	}
	if p.out != nil {
		p.out.Write(b, 0, int32(len(b)))
		return
	}
	if !p.root {
		p.w.Write(b)
		return
	}
	p.held = append(p.held, b...)
	if len(p.held) > 1<<15 {
		p.flushHeld()
	}
}

func (p *PrintStream) flushHeld() {
	if len(p.held) > 0 {
		p.w.Write(p.held)
		p.held = p.held[:0]
	}
}

// System.out is buffered: main's end, System_exit and the test runner call this
func FlushOut() { System_out.Flush() }

func (p *PrintStream) print(s string, line bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.buf = append(p.buf[:0], s...)
	if line {
		p.buf = append(p.buf, lineSep()...)
	}
	p.emit(p.buf)
}

func (p *PrintStream) Println()                 { p.print("", true) }
func (p *PrintStream) Println_String(s string)  { p.print(Str(s), true) }
func (p *PrintStream) Println_Object(x any)     { p.print(ToString(x), true) }
func (p *PrintStream) Println_double(x float64) { p.print(Double_toString(x), true) }
func (p *PrintStream) Println_int(x int32)      { p.print(Str_int(x), true) }
func (p *PrintStream) Println_long(x int64)     { p.print(Str_long(x), true) }
func (p *PrintStream) Println_char(x uint16)    { p.print(Str_char(x), true) }
func (p *PrintStream) Println_boolean(x bool)   { p.print(Str_boolean(x), true) }
func (p *PrintStream) Print_String(s string)    { p.print(Str(s), false) }
func (p *PrintStream) Print_Object(x any)       { p.print(ToString(x), false) }
func (p *PrintStream) Print_double(x float64)   { p.print(Double_toString(x), false) }
func (p *PrintStream) Print_int(x int32)        { p.print(Str_int(x), false) }
func (p *PrintStream) Print_char(x uint16)      { p.print(Str_char(x), false) }
func (p *PrintStream) Print_boolean(x bool)     { p.print(Str_boolean(x), false) }

func (p *PrintStream) Printf_String_Array(f string, a ...any) *PrintStream {
	p.print(String_format_String_Array(f, a...), false)
	return p
}

func (p *PrintStream) Printf_Locale_String_Array(l *Locale, f string, a ...any) *PrintStream {
	p.print(String_format_Locale_String_Array(l, f, a...), false)
	return p
}

func (p *PrintStream) Write(b []byte, off, n int32) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.root && captures.Load() > 0 || p.out == nil {
		p.emit(b[off : off+n])
		return
	}
	p.out.Write(b, off, n)
}

func (p *PrintStream) Flush() {
	p.mu.Lock()
	p.flushHeld()
	p.mu.Unlock()
	if f, ok := p.out.(interface{ Flush() }); ok {
		f.Flush()
	}
}

func (p *PrintStream) Close() {
	p.Flush()
	if f, ok := p.out.(interface{ Close() }); ok {
		f.Close()
	}
}

// System.out of one test: goroutine labels are inherited by every goroutine f starts, so parallel tests don't mix

//go:linkname profLabel runtime/pprof.runtime_getProfLabel
func profLabel() unsafe.Pointer

type capture struct {
	mu sync.Mutex
	w  io.Writer
}

var (
	captures atomic.Int32
	captured sync.Map // label pointer -> *capture
)

func capturedOut() *capture {
	if c, ok := captured.Load(uintptr(profLabel())); ok {
		return c.(*capture)
	}
	return nil
}

// runs f with everything it (and goroutines it starts) prints to System.out going to w
func CaptureOut(w io.Writer, f func()) {
	pprof.Do(context.Background(), pprof.Labels("jrt", "out"), func(context.Context) {
		k := uintptr(profLabel())
		captured.Store(k, &capture{w: w})
		captures.Add(1)
		defer func() {
			captures.Add(-1)
			captured.Delete(k)
		}()
		f()
	})
}
