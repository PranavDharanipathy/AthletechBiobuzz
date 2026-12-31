package pyfmt

import (
	"os"
	"runtime"
	"strings"
)

// WriteText writes like Python's text mode: \n becomes \r\n on Windows.
func WriteText(path, s string) error {
	if runtime.GOOS == "windows" {
		s = strings.ReplaceAll(s, "\n", "\r\n")
	}
	return os.WriteFile(path, []byte(s), 0o644)
}

// CSVRow is one row of a python csv.writer (\r\n ended).
func CSVRow(b *strings.Builder, fields ...string) {
	for i, f := range fields {
		if i > 0 {
			b.WriteByte(',')
		}
		if strings.ContainsAny(f, ",\"\r\n") || len(fields) == 1 && f == "" {
			f = `"` + strings.ReplaceAll(f, `"`, `""`) + `"`
		}
		b.WriteString(f)
	}
	b.WriteString("\r\n")
}
