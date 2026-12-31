package jrt

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"os"
)

type InputStream interface {
	Read(b []byte) int32 //-1 at the end
	Close()
}

type OutputStream interface {
	Write(b []byte, off, n int32)
}

type Reader interface {
	Read() int32 //one UTF-16 unit, -1 at the end
	Close()
	source() *textIn
}

type Writer interface {
	Write_int(c int32)
	Write_String(s string)
	Flush()
	Close()
}

// a Java stream over a Go reader
type goStream struct {
	r   io.Reader
	err error
}

func (g *goStream) Read(b []byte) int32 {
	if b == nil {
		throwNull()
	}
	if len(b) == 0 {
		return 0
	}
	for g.err == nil {
		var n int
		n, g.err = g.r.Read(b)
		if n > 0 {
			return int32(n)
		}
	}
	if g.err == io.EOF {
		return -1
	}
	panic(streamError(g.err))
}

func streamError(err error) *Throwable {
	if t, ok := err.(*Throwable); ok {
		return t
	}
	if errors.Is(err, os.ErrClosed) {
		return NewIOException("Stream Closed")
	}
	return NewIOException(reason(err))
}

func (g *goStream) Close() {
	if c, ok := g.r.(io.Closer); ok {
		if err := c.Close(); err != nil && !errors.Is(err, os.ErrClosed) {
			panic(streamError(err))
		}
	}
}

func (g *goStream) goReader() io.Reader { return g.r }

// any InputStream as a Go reader, skipping the Java layer where there's one of ours
func asGoReader(in InputStream) io.Reader {
	if g, ok := in.(interface{ goReader() io.Reader }); ok {
		return g.goReader()
	}
	return streamReader{in}
}

type streamReader struct{ in InputStream }

func (s streamReader) Read(b []byte) (int, error) {
	if n := s.in.Read(b); n >= 0 {
		return int(n), nil
	}
	return 0, io.EOF
}

type FileInputStream struct{ goStream }

func fileMissing(f *File, err error) *Throwable {
	why := "Access is denied"
	if err != nil {
		why = reason(err)
	} else if !onWindows {
		why = "Is a directory"
	}
	return NewFileNotFoundException_String(f.path + " (" + why + ")")
}

func NewFileInputStream(f *File) *FileInputStream {
	h, err := os.Open(f.path)
	if err != nil {
		panic(fileMissing(f, err))
	}
	if s, err := h.Stat(); err == nil && s.IsDir() {
		h.Close()
		panic(fileMissing(f, nil))
	}
	return &FileInputStream{goStream{r: h}}
}

type ByteArrayInputStream struct{ goStream }

func NewByteArrayInputStream(b []byte) *ByteArrayInputStream {
	if b == nil {
		throwNull()
	}
	return &ByteArrayInputStream{goStream{r: bytes.NewReader(b)}}
}

type FileOutputStream struct{ f *os.File }

func NewFileOutputStream(f *File) *FileOutputStream {
	h, err := os.Create(f.path)
	if err != nil {
		if f.IsDirectory() {
			err = nil
		}
		panic(fileMissing(f, err))
	}
	return &FileOutputStream{h}
}

func (o *FileOutputStream) Write(b []byte, off, n int32) {
	if _, err := o.f.Write(b[off : off+n]); err != nil {
		panic(streamError(err))
	}
}

func (o *FileOutputStream) Flush() {}

func (o *FileOutputStream) Close() {
	if err := o.f.Close(); err != nil && !errors.Is(err, os.ErrClosed) {
		panic(streamError(err))
	}
}

type ByteArrayOutputStream struct{ b []byte }

func NewByteArrayOutputStream() *ByteArrayOutputStream { return &ByteArrayOutputStream{} }

func (o *ByteArrayOutputStream) Write(b []byte, off, n int32) { o.b = append(o.b, b[off:off+n]...) }
func (o *ByteArrayOutputStream) Write_int(c int32)            { o.b = append(o.b, byte(c)) }
func (o *ByteArrayOutputStream) ToByteArray() []byte          { return append([]byte{}, o.b...) }
func (o *ByteArrayOutputStream) Size() int32                  { return int32(len(o.b)) }
func (o *ByteArrayOutputStream) Reset()                       { o.b = o.b[:0] }
func (o *ByteArrayOutputStream) Flush()                       {}
func (o *ByteArrayOutputStream) Close()                       {}

func (o *ByteArrayOutputStream) ToString(charset string) string {
	return NewString(o.b, charsetNamed(charset))
}

// a charset by name where Java throws UnsupportedEncodingException
func charsetNamed(name string) (c *Charset) {
	nn(name)
	defer func() {
		if t := Caught(recover()); t != nil {
			panic(NewUnsupportedEncodingException_String(name))
		}
	}()
	return Charset_forName(name)
}

// decoded text in: lines and UTF-16 units. strict (Files.newBufferedReader) throws on bad bytes, the others read U+FFFD
type textIn struct {
	in     InputStream
	b      *bufio.Reader
	cs     *Charset
	strict bool
	skipLF bool
	crlf   bool   //the line before the last readLine ended in \r\n
	low    uint16 //second half of a pair, still to give
	long   []byte
}

func newTextIn(in InputStream, cs *Charset, strict bool) *textIn {
	return &textIn{in: in, b: bufio.NewReaderSize(asGoReader(in), 1<<16), cs: cs, strict: strict}
}

func (t *textIn) source() *textIn { return t }
func (t *textIn) Close()          { t.in.Close() }

func (t *textIn) text(b []byte) string {
	if t.strict {
		return string(strictText(b, t.cs))
	}
	return NewString(b, t.cs)
}

func (t *textIn) check(err error) bool {
	if err == nil {
		return false
	}
	if err == io.EOF {
		return true
	}
	panic(streamError(err))
}

func (t *textIn) Read() int32 {
	if t.low != 0 {
		c := t.low
		t.low = 0
		return int32(c)
	}
	b, err := t.b.ReadByte()
	if t.check(err) {
		return -1
	}
	if t.skipLF {
		t.skipLF = false
		if b == '\n' {
			return t.Read()
		}
	}
	if b < 0x80 || t.cs == StandardCharsets_ISO_8859_1 {
		return int32(b)
	}
	if t.cs == StandardCharsets_US_ASCII {
		u := toUTF16(t.text([]byte{b}))
		return int32(u[0])
	}
	t.b.UnreadByte()
	p, err := t.b.Peek(4)
	if len(p) < 4 {
		t.check(err)
	}
	n, _ := utf8Part(p)
	u := toUTF16(t.text(p[:n]))
	t.b.Discard(n)
	if len(u) > 1 {
		t.low = u[1]
	}
	return int32(u[0])
}

func (t *textIn) readLine() string {
	t.crlf = false
	if t.skipLF {
		t.skipLF = false
		if p, err := t.b.Peek(1); err == nil && p[0] == '\n' {
			t.b.Discard(1)
			t.crlf = true
		}
	}
	t.long = t.long[:0]
	if t.low != 0 {
		t.long = appendChar(t.long, t.low)
		t.low = 0
	}
	for {
		if t.b.Buffered() == 0 {
			_, err := t.b.Peek(1)
			if t.check(err) {
				if len(t.long) == 0 {
					return NullString
				}
				return t.text(t.long)
			}
		}
		p, _ := t.b.Peek(t.b.Buffered())
		i := bytes.IndexByte(p, '\n')
		if i < 0 {
			i = len(p)
		}
		if j := bytes.IndexByte(p[:i], '\r'); j >= 0 {
			i = j
		}
		if i == len(p) {
			t.long = append(t.long, p...)
			t.b.Discard(i)
			continue
		}
		t.skipLF = p[i] == '\r'
		var s string
		if len(t.long) == 0 {
			s = t.text(p[:i])
		} else {
			s = t.text(append(t.long, p[:i]...))
		}
		t.b.Discard(i + 1)
		return s
	}
}

type InputStreamReader struct{ *textIn }

func NewInputStreamReader_InputStream_Charset(in InputStream, cs *Charset) *InputStreamReader {
	if IsNull(in) {
		throwNull()
	}
	return &InputStreamReader{newTextIn(in, NotNull(cs), false)}
}

func NewInputStreamReader_InputStream_String(in InputStream, cs string) *InputStreamReader {
	return NewInputStreamReader_InputStream_Charset(in, charsetNamed(cs))
}

type FileReader struct{ *textIn }

func NewFileReader(f *File) *FileReader {
	return &FileReader{newTextIn(NewFileInputStream(f), StandardCharsets_UTF_8, false)}
}

type BufferedReader struct{ *textIn }

func NewBufferedReader(r Reader) *BufferedReader { return &BufferedReader{r.source()} }

func (r *BufferedReader) ReadLine() string { return r.readLine() }

// encoded text out, in 8k pieces
type textOut struct {
	out    OutputStream
	cs     *Charset
	b      []byte
	strict bool //Files.newBufferedWriter: half a pair is an error, the others write ?
	closed bool
}

func (t *textOut) room() {
	if t.closed {
		panic(NewIOException("Stream closed"))
	}
	if len(t.b) >= 1<<16 {
		t.send(false)
	}
}

func (t *textOut) send(all bool) {
	n := len(t.b)
	if !all && n >= 3 && t.b[n-3] == 0xED && t.b[n-2] >= 0xA0 { //half a pair, the other half may come
		n -= 3
	}
	if n > 0 {
		b := t.b[:n]
		if t.strict && hasSurrogate(bstr(b)) {
			t.b = t.b[:0]
			panic(NewMalformedInputException_String("Input length = 1"))
		}
		if t.cs != StandardCharsets_UTF_8 || hasSurrogate(bstr(b)) {
			b = String_getBytes(bstr(b), t.cs)
		}
		t.out.Write(b, 0, int32(len(b)))
	}
	t.b = append(t.b[:0], t.b[n:]...)
}

func (t *textOut) Write_String(s string) {
	nn(s)
	t.room()
	if startsLow(s) {
		u := toUTF16(s)
		for _, c := range u {
			t.b = appendChar(t.b, c)
		}
		return
	}
	t.b = append(t.b, s...)
}

func (t *textOut) Write_int(c int32) {
	t.room()
	t.b = appendChar(t.b, uint16(c))
}

func (t *textOut) Flush() {
	t.room()
	t.send(false)
	if f, ok := t.out.(interface{ Flush() }); ok {
		f.Flush()
	}
}

func (t *textOut) Close() {
	if t.closed {
		return
	}
	defer func() {
		if c, ok := t.out.(AutoCloseable); ok {
			c.Close()
		}
	}()
	t.send(true)
	t.closed = true
}

type OutputStreamWriter struct{ textOut }

func NewOutputStreamWriter(out OutputStream, cs *Charset) *OutputStreamWriter {
	if IsNull(out) {
		throwNull()
	}
	return &OutputStreamWriter{textOut{out: out, cs: NotNull(cs)}}
}

type BufferedWriter struct{ textOut }

func (w *BufferedWriter) NewLine() { w.Write_String(lineSep()) }
