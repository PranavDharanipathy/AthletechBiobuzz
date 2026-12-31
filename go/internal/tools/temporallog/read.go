package temporallog

import (
	"cmp"
	"encoding/binary"
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"biobuzz/internal/logdirs"
	"biobuzz/internal/robotlog"
)

const (
	recordSize = 24 // <qiid
	flagBit    = 1 << 30
)

type Record struct {
	T        float64 // s
	Key, Aux int32
	Value    float64
}

type Key struct {
	ID         int
	Kind, Name string
	Labels     map[int]string
}

type Keys struct {
	Order []*Key // file order
	ByID  map[int]*Key
}

func (k *Keys) kind(id int32) string {
	if v := k.ByID[int(id)]; v != nil {
		return v.Kind
	}
	return "?"
}

func (k *Keys) name(id int32) string {
	if v := k.ByID[int(id)]; v != nil {
		return v.Name
	}
	return "key" + strconv.Itoa(int(id))
}

// Resolve takes a session folder, or "latest".
func Resolve(session string) (string, error) {
	if session != "latest" {
		return session, nil
	}
	local := logdirs.Temporal()
	if !logdirs.IsDir(local) {
		return "", fmt.Errorf("no temporal-logs/ yet: run pull first")
	}
	var runs []string
	for _, d := range robotlog.Names(local) {
		if logdirs.Exists(filepath.Join(local, d, "events.bin")) {
			runs = append(runs, d)
		}
	}
	if len(runs) == 0 {
		return "", fmt.Errorf("no sessions in temporal-logs/")
	}
	return filepath.Join(local, runs[len(runs)-1]), nil
}

func digits(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func LoadKeys(session string) (*Keys, error) {
	lines, err := logdirs.Lines(filepath.Join(session, "keys.tsv"))
	if err != nil {
		return nil, err
	}
	keys := &Keys{ByID: map[int]*Key{}}
	for i := 1; i < len(lines); i++ {
		parts := strings.Split(lines[i], "\t")
		if len(parts) < 3 || !digits(parts[0]) {
			continue
		}
		id, err := strconv.Atoi(parts[0])
		if err != nil {
			continue
		}
		labels := map[int]string{}
		if len(parts) > 3 && parts[3] != "" {
			for _, item := range strings.Split(parts[3], "|") {
				k, v, _ := strings.Cut(item, "=")
				if digits(strings.TrimLeft(k, "-")) {
					if n, err := strconv.Atoi(k); err == nil {
						labels[n] = v
					}
				}
			}
		}
		key := &Key{ID: id, Kind: parts[1], Name: parts[2], Labels: labels}
		if old := keys.ByID[id]; old != nil {
			*old = *key
			continue
		}
		keys.ByID[id] = key
		keys.Order = append(keys.Order, key)
	}
	return keys, nil
}

// Records are sorted by time (Blaze's background reads land a loop late in the file).
func Records(session string) ([]Record, error) {
	data, err := logdirs.ReadBytes(filepath.Join(session, "events.bin"))
	if err != nil {
		return nil, err
	}
	out := make([]Record, len(data)/recordSize)
	const part = 1 << 16
	var wg sync.WaitGroup
	for from := 0; from < len(out); from += part {
		wg.Go(func() {
			to := min(from+part, len(out))
			b := data[from*recordSize : to*recordSize]
			for i := range out[from:to] {
				r := b[i*recordSize : (i+1)*recordSize]
				out[from+i] = Record{
					T:     float64(int64(binary.LittleEndian.Uint64(r))) * 1e-9,
					Key:   int32(binary.LittleEndian.Uint32(r[8:])),
					Aux:   int32(binary.LittleEndian.Uint32(r[12:])),
					Value: math.Float64frombits(binary.LittleEndian.Uint64(r[16:])),
				}
			}
		})
	}
	wg.Wait()
	sortByTime(out)
	return out, nil
}

// stable; only the late records move. One that is late came after a bigger time, so an equal time that is not late was before it.
func sortByTime(rows []Record) {
	var late []Record
	n := 0
	for _, r := range rows {
		if n > 0 && r.T < rows[n-1].T {
			late = append(late, r)
			continue
		}
		rows[n] = r
		n++
	}
	slices.SortStableFunc(late, func(a, b Record) int { return cmp.Compare(a.T, b.T) })
	for to, l := len(rows)-1, len(late)-1; l >= 0; to-- {
		if n > 0 && rows[n-1].T > late[l].T {
			n--
			rows[to] = rows[n]
		} else {
			rows[to] = late[l]
			l--
		}
	}
}

// byKey finds one T per key id without a map lookup per record
type byKey[T any] struct {
	low   []*T
	other map[int32]*T
}

func (m *byKey[T]) get(id int32) *T {
	if id >= 0 && int(id) < len(m.low) {
		return m.low[id]
	}
	return m.other[id]
}

func (m *byKey[T]) put(id int32, v *T) {
	if id < 0 || id >= 1<<16 {
		if m.other == nil {
			m.other = map[int32]*T{}
		}
		m.other[id] = v
		return
	}
	if int(id) >= len(m.low) {
		m.low = append(m.low, make([]*T, int(id)+256-len(m.low))...)
	}
	m.low[id] = v
}

func integer(v float64) bool { return !math.IsInf(v, 0) && v == math.Trunc(v) }

func label(labels map[int]string, v float64) string {
	if len(labels) > 0 && integer(v) && math.Abs(v) < 1e18 {
		return labels[int(v)]
	}
	return ""
}

func appendValue(b []byte, v float64) []byte {
	switch {
	case math.IsNaN(v):
		return append(b, "NaN"...)
	case math.IsInf(v, 1):
		return append(b, "inf"...)
	case math.IsInf(v, -1):
		return append(b, "-inf"...)
	case v == math.Trunc(v) && math.Abs(v) < 1e15:
		return strconv.AppendInt(b, int64(v), 10)
	}
	return strconv.AppendFloat(b, v, 'g', 9, 64)
}
