package turretfit

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"biobuzz/internal/logdirs"
	"biobuzz/internal/tools/flywheelfit/np"
)

var traceCols = [][2]string{{"time", "t"}, {"loop", "loop_ms"}, {"pose", "omega"}, {"shooter", "aim_raw"}, {"shooter", "auto_aim"}, {"shooter", "locked"}, {"shooter", "aim_rate"}}

func export() error {
	out := filepath.Join(logdirs.Root(), "Sim", "out", "turret-traces")
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	var dirs []string
	for _, n := range globbed(logdirs.Runs()) {
		if strings.HasSuffix(n, "TeleOp") {
			dirs = append(dirs, filepath.Join(logdirs.Runs(), n))
		}
	}
	wrote := make([]bool, len(dirs))
	errs := make([]error, len(dirs))
	np.Parallel(len(dirs), func(i int) {
		wrote[i], errs[i] = trace(dirs[i], filepath.Join(out, filepath.Base(dirs[i])+".csv"))
	})
	for i, d := range dirs {
		if errs[i] != nil {
			return errs[i]
		}
		if wrote[i] {
			fmt.Println("exported", filepath.Base(d))
		}
	}
	return nil
}

func trace(dir, to string) (bool, error) {
	lines, err := logdirs.Lines(filepath.Join(dir, "channels.tsv"))
	if err != nil {
		return false, err
	}
	if len(lines) > 0 {
		lines = lines[1:]
	}
	index := map[[2]string]int{}
	for _, l := range lines {
		c := strings.Split(l, "\t")
		if len(c) < 3 {
			return false, fmt.Errorf("%s: bad channels.tsv line %q", dir, l)
		}
		k, err := strconv.Atoi(strings.TrimSpace(c[0]))
		if err != nil {
			return false, fmt.Errorf("%s: channels.tsv: %w", dir, err)
		}
		index[[2]string{c[1], c[2]}] = k
	}
	n := len(lines)
	at := make([]int, len(traceCols))
	for i, c := range traceCols {
		k, ok := index[c]
		if !ok {
			return false, nil
		}
		if k < 0 || k >= n {
			return false, fmt.Errorf("%s: channel %d of %d", dir, k, n)
		}
		at[i] = k
	}
	raw, err := logdirs.ReadBytes(filepath.Join(dir, "frames.bin"))
	if err != nil {
		return false, err
	}
	rows := len(raw) / 8 / n
	get := func(row, k int) float64 {
		return math.Float64frombits(binary.LittleEndian.Uint64(raw[(row*n+k)*8:]))
	}
	if rows < 2000 {
		return false, nil
	}
	var omega []float64
	for r := range rows {
		if v := math.Abs(get(r, at[2])); !math.IsNaN(v) {
			omega = append(omega, v)
		}
	}
	if np.Percentile(omega, 90) < 20 {
		return false, nil
	}
	b := make([]byte, 0, rows*56)
	for i, c := range traceCols {
		if i > 0 {
			b = append(b, ',')
		}
		b = append(b, c[1]...)
	}
	b = append(b, np.Newline...)
	for r := range rows {
		for i, k := range at {
			if i > 0 {
				b = append(b, ',')
			}
			v := get(r, k)
			switch {
			case math.IsNaN(v):
				b = append(b, "nan"...)
			case math.IsInf(v, 1):
				b = append(b, "inf"...)
			case math.IsInf(v, -1):
				b = append(b, "-inf"...)
			default:
				b = strconv.AppendFloat(b, v, 'g', 6, 64)
			}
		}
		b = append(b, np.Newline...)
	}
	return true, os.WriteFile(to, b, 0o644)
}
