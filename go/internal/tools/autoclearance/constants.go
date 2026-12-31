package autoclearance

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	"biobuzz/internal/repo"
	"biobuzz/internal/tools/fieldgeometry/py"
)

var (
	arrayLine  = regexp.MustCompile(`public static double\[\]\s+([\p{L}\p{N}_]+)\s*=\s*\{([^}]*)\}`)
	scalarLine = regexp.MustCompile(`public static double\s+([^;]+);`)
)

// an auto's constants; a missing or short one is remembered and reported once
type constants struct {
	arrays  map[string][]float64
	scalars map[string]float64
	err     error
}

func readConstants(color string) (*constants, error) {
	first := []rune(color)
	if len(first) == 0 {
		return nil, errors.New("no color")
	}
	name := string(unicode.ToUpper(first[0])) + strings.ToLower(string(first[1:])) + "TwoTipGardenConstants.java"
	src, err := os.ReadFile(filepath.FromSlash(repo.Path(repo.TeamCode, "Constants", "Autos", name)))
	if err != nil {
		return nil, err
	}
	c := &constants{arrays: map[string][]float64{}, scalars: map[string]float64{}}
	for _, m := range arrayLine.FindAllStringSubmatch(string(src), -1) {
		var v []float64
		for _, x := range strings.Split(m[2], ",") {
			f, err := py.ParseFloat(x)
			if err != nil {
				return nil, fmt.Errorf("%s %s: %w", name, m[1], err)
			}
			v = append(v, f)
		}
		c.arrays[m[1]] = v
	}
	for _, m := range scalarLine.FindAllStringSubmatch(string(src), -1) {
		for _, part := range strings.Split(m[1], ",") {
			k, v, ok := strings.Cut(part, "=")
			if !ok || strings.Contains(v, "=") {
				return nil, fmt.Errorf("%s: can't read %q", name, strings.TrimSpace(part))
			}
			f, err := py.ParseFloat(v)
			if err != nil {
				return nil, fmt.Errorf("%s %s: %w", name, strings.TrimSpace(k), err)
			}
			c.scalars[strings.TrimSpace(k)] = f
		}
	}
	return c, nil
}

func (c *constants) num(k string) float64 {
	v, ok := c.scalars[k]
	if !ok {
		c.fail(k)
	}
	return v
}

func (c *constants) array(k string, n int) []float64 {
	v, ok := c.arrays[k]
	if !ok || len(v) < n {
		c.fail(k)
		return make([]float64, n)
	}
	return v
}

func (c *constants) fail(k string) {
	if c.err == nil {
		c.err = fmt.Errorf("KeyError: %s", py.Quote(k))
	}
}

func (c *constants) pose(k string) pose { return pose(c.array(k, 3)) }

func (c *constants) controls(k string) [2]point {
	v := c.array(k, 4)
	return [2]point{{v[0], v[1]}, {v[2], v[3]}}
}

func (c *constants) set(k string, p pose) { c.arrays[k] = p[:] }
