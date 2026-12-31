package jrt

import (
	"bufio"
	"compress/flate"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"io"
)

// java.util.zip.GZIPInputStream: compress/gzip can't tell a cut trailer from cut data, Java does
type GZIPInputStream struct {
	goStream
	in InputStream
}

type gzipReader struct {
	b    *bufio.Reader
	z    io.ReadCloser
	crc  uint32
	size uint32
	err  error
}

func NewGZIPInputStream(in InputStream) *GZIPInputStream {
	if IsNull(in) {
		throwNull()
	}
	g := &gzipReader{b: bufio.NewReaderSize(asGoReader(in), 1<<16)}
	if err := g.header(); err != nil {
		panic(streamError(err))
	}
	return &GZIPInputStream{goStream{r: g}, in}
}

func (g *GZIPInputStream) Close() { g.in.Close() }

func (g *gzipReader) bytes(b []byte) error {
	_, err := io.ReadFull(g.b, b)
	if err == io.EOF || err == io.ErrUnexpectedEOF {
		return NewEOFException()
	}
	return err
}

func (g *gzipReader) header() error {
	var h [10]byte
	if err := g.bytes(h[:2]); err != nil {
		return err
	}
	if h[0] != 0x1f || h[1] != 0x8b {
		return NewZipException_String("Not in GZIP format")
	}
	if err := g.bytes(h[2:3]); err != nil {
		return err
	}
	if h[2] != 8 {
		return NewZipException_String("Unsupported compression method")
	}
	if err := g.bytes(h[3:]); err != nil {
		return err
	}
	crc := crc32.ChecksumIEEE(h[:])
	flags := h[3]
	take := func(b []byte) error {
		err := g.bytes(b)
		crc = crc32.Update(crc, crc32.IEEETable, b)
		return err
	}
	if flags&4 != 0 {
		var n [2]byte
		if err := take(n[:]); err != nil {
			return err
		}
		if err := take(make([]byte, binary.LittleEndian.Uint16(n[:]))); err != nil {
			return err
		}
	}
	for _, f := range [2]byte{8, 16} { //name, comment
		for c := []byte{1}; flags&f != 0 && c[0] != 0; {
			if err := take(c); err != nil {
				return err
			}
		}
	}
	if flags&2 != 0 {
		want := uint16(crc)
		var n [2]byte
		if err := g.bytes(n[:]); err != nil {
			return err
		}
		if binary.LittleEndian.Uint16(n[:]) != want {
			return NewZipException_String("Corrupt GZIP header")
		}
	}
	g.crc, g.size = 0, 0
	if g.z == nil {
		g.z = flate.NewReader(g.b)
		return nil
	}
	return g.z.(flate.Resetter).Reset(g.b, nil)
}

func (g *gzipReader) Read(b []byte) (int, error) {
	for g.err == nil {
		n, err := g.z.Read(b)
		g.crc = crc32.Update(g.crc, crc32.IEEETable, b[:n])
		g.size += uint32(n)
		var bad flate.CorruptInputError
		switch {
		case err == nil:
		case err == io.EOF:
			g.err = g.trailer()
		case err == io.ErrUnexpectedEOF:
			g.err = NewEOFException_String("Unexpected end of ZLIB input stream")
		case errors.As(err, &bad):
			g.err = NewZipException_String("invalid compressed data")
		default:
			g.err = err
		}
		if n > 0 {
			return n, nil
		}
	}
	return 0, g.err
}

// nil: another member follows. Whatever else follows is ignored, as in Java
func (g *gzipReader) trailer() error {
	var t [8]byte
	if err := g.bytes(t[:]); err != nil {
		return err
	}
	if binary.LittleEndian.Uint32(t[:]) != g.crc || binary.LittleEndian.Uint32(t[4:]) != g.size {
		return NewZipException_String("Corrupt GZIP trailer")
	}
	if g.header() != nil {
		return io.EOF
	}
	return nil
}
