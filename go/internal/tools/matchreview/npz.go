package matchreview

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"
)

// glyphs.npz as numpy writes it: one float32 (count, 24, 16) array a character
const glyphW, glyphH = 16, 24

type template struct {
	ch    string
	stack [][]float32
}

var npyShape = regexp.MustCompile(`'shape':\s*\((\d+),\s*24,\s*16\)`)

func loadTemplates(path string) ([]template, error) {
	z, err := zip.OpenReader(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	defer z.Close()
	var out []template
	for _, f := range z.File {
		bad := errText(path + ": " + f.Name + " is not a glyph array")
		r, err := f.Open()
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(io.LimitReader(r, 64<<20))
		r.Close()
		if err != nil {
			return nil, err
		}
		if len(data) < 10 || string(data[:6]) != "\x93NUMPY" || data[6] != 1 {
			return nil, bad
		}
		head := 10 + int(binary.LittleEndian.Uint16(data[8:]))
		if head > len(data) || !strings.Contains(string(data[10:head]), "'<f4'") {
			return nil, bad
		}
		m := npyShape.FindSubmatch(data[10:head])
		if m == nil {
			return nil, bad
		}
		n, err := strconv.Atoi(string(m[1]))
		if err != nil || n < 1 || n > 1e5 || len(data)-head != n*glyphW*glyphH*4 {
			return nil, bad
		}
		t := template{ch: strings.TrimSuffix(f.Name, ".npy")}
		for i := range n {
			g := make([]float32, glyphW*glyphH)
			for j := range g {
				g[j] = math.Float32frombits(binary.LittleEndian.Uint32(data[head+4*(i*len(g)+j):]))
			}
			t.stack = append(t.stack, g)
		}
		out = append(out, t)
	}
	return out, nil
}

func saveTemplates(path string, all []template) error {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for _, t := range all {
		w, err := z.CreateHeader(&zip.FileHeader{Name: t.ch + ".npy", Method: zip.Store})
		if err != nil {
			return err
		}
		head := fmt.Sprintf("{'descr': '<f4', 'fortran_order': False, 'shape': (%d, %d, %d), }", len(t.stack), glyphH, glyphW)
		head += strings.Repeat(" ", 63-(10+len(head))%64) + "\n"
		data := append([]byte("\x93NUMPY\x01\x00"), byte(len(head)), byte(len(head)>>8))
		data = append(data, head...)
		for _, g := range t.stack {
			for _, v := range g {
				data = binary.LittleEndian.AppendUint32(data, math.Float32bits(v))
			}
		}
		if _, err := w.Write(data); err != nil {
			return err
		}
	}
	if err := z.Close(); err != nil {
		return err
	}
	return os.WriteFile(path, b.Bytes(), 0o644)
}
