package evolve

import (
	"bytes"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"math"
	"strconv"

	"biobuzz/internal/evolve/scorers"
)

const workerEnv = "BB_EVOLVE_WORKER"

type request struct {
	ID     int       `json:"id"`
	Info   bool      `json:"info,omitempty"`
	Scorer string    `json:"scorer,omitempty"`
	World  string    `json:"world,omitempty"`
	Seed   int64     `json:"seed,omitempty"`
	Set    []Setting `json:"set,omitempty"`
}

type VarInfo struct {
	Kind  string `json:"kind"`
	Value string `json:"value"`
}

type reply struct {
	ID      int                `json:"id"`
	Cost    number             `json:"cost"`
	Metrics map[string]number  `json:"metrics,omitempty"`
	Err     string             `json:"err,omitempty"`
	Seconds float64            `json:"seconds,omitempty"`
	Scorers []scorers.Info     `json:"scorers,omitempty"`
	Vars    map[string]VarInfo `json:"vars,omitempty"`
	//the first thing a process says: it's up, a job's time counts from here
	Up bool `json:"up,omitempty"`
	//the process ends after this: a panic can leave its statics half changed
	Last bool `json:"last,omitempty"`
}

// JSON has no NaN
type number float64

func (n number) MarshalJSON() ([]byte, error) {
	x := float64(n)
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return []byte(strconv.Quote(strconv.FormatFloat(x, 'g', -1, 64))), nil
	}
	return strconv.AppendFloat(nil, x, 'g', -1, 64), nil
}

func (n *number) UnmarshalJSON(b []byte) error {
	x, err := strconv.ParseFloat(string(bytes.Trim(b, `"`)), 64)
	*n = number(x)
	return err
}

// a reply shares stdout with whatever the sim prints: it starts on its own line with a mark and its checksum
const mark = "\x1ebb1 "

func frame(r reply) ([]byte, error) {
	b, err := json.Marshal(r)
	if err != nil {
		return nil, err
	}
	return fmt.Appendf(nil, "\n%s%08x %s\n", mark, crc32.ChecksumIEEE(b), b), nil
}

// is it a reply at all, and is it whole
func unframe(line []byte) (r reply, is bool, err error) {
	if !bytes.HasPrefix(line, []byte(mark)) {
		return r, false, nil
	}
	body := bytes.TrimRight(line[len(mark):], "\r\n")
	if len(body) < 10 || body[8] != ' ' {
		return r, true, fmt.Errorf("a cut-off reply")
	}
	if fmt.Sprintf("%08x", crc32.ChecksumIEEE(body[9:])) != string(body[:8]) {
		return r, true, fmt.Errorf("a garbled reply")
	}
	return r, true, json.Unmarshal(body[9:], &r)
}
