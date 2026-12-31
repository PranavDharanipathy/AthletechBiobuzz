package shotvideo

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"

	"biobuzz/internal/logdirs"
)

var outcomes = []string{"score", "short", "long", "left", "right", "rim", "blocked", "none", "unknown"}
var fields = []string{"ball", "run", "log_t", "video_t", "burst", "in_burst", "x", "y", "heading", "turret_x", "turret_y", "distance", "goal_distance", "cell", "goal_x", "goal_y", "approach", "slow_room", "fast_room",
	"target", "probe", "speed_at_contact", "raw_at_contact", "dip", "lowest", "target_minus_speed", "battery", "robot_speed", "omega", "turret_error", "aim_ready",
	"outcome", "conf", "note"}

func reviews() string { return filepath.Join(logdirs.Root(), "tuning-data", "video-reviews") }

func constants(name string) string {
	return filepath.Join(logdirs.Root(), "TeamCode", "src", "main", "java", "org", "firstinspires", "ftc", "teamcode", "Constants", name)
}

func shooterPath() string { return constants("ShooterConstants.java") }

func folder(name string) string {
	if filepath.IsAbs(name) {
		return name
	}
	return reviews() + string(filepath.Separator) + name // as typed, like os.path.join
}

func inFolder(name string, parts ...string) string {
	path := folder(name)
	for _, p := range parts {
		if !os.IsPathSeparator(path[len(path)-1]) {
			path += string(filepath.Separator)
		}
		path += p
	}
	return path
}

func load(name string) (*obj, error) {
	path := inFolder(name, "review.json")
	if !logdirs.IsFile(path) {
		return nil, die("no review %s (make it with: new %s VIDEO RUN)", pyRepr(name), name)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	v, err := decodeJSON(data)
	if err != nil {
		return nil, die("%s: %v", path, err)
	}
	o, ok := v.(*obj)
	if !ok || o.obj("video") == nil || o.get("runs") == nil {
		return nil, die("%s: not a review (no video / runs)", path)
	}
	return o, nil
}

func save(name string, review *obj) error {
	return writeText(inFolder(name, "review.json"), dumps(review))
}

func runEntries(review *obj) []*obj {
	var out []*obj
	for _, e := range review.list("runs") {
		if o, ok := e.(*obj); ok {
			out = append(out, o)
		}
	}
	return out
}

func offsetOf(entry *obj) (float64, bool) { return number(entry.get("offset")) }

func entryFor(review *obj, run string) (*obj, error) {
	for _, r := range runEntries(review) {
		if strings.Contains(r.str("name"), run) {
			return r, nil
		}
	}
	return nil, die("no run like %s in this review", pyRepr(run))
}

type row map[string]string

func shotsPath(name string) string { return inFolder(name, "shots.csv") }

// Python's csv reader, excel dialect
func parseCSV(s string) [][]string {
	var out [][]string
	var rec []string
	var field strings.Builder
	quoted, started := false, false
	end := func() {
		rec = append(rec, field.String())
		field.Reset()
		started = false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quoted:
			if c != '"' {
				field.WriteByte(c)
			} else if i+1 < len(s) && s[i+1] == '"' {
				field.WriteByte('"')
				i++
			} else {
				quoted = false
			}
		case c == '"' && !started:
			quoted, started = true, true
		case c == ',':
			end()
		case c == '\r' || c == '\n':
			if c == '\r' && i+1 < len(s) && s[i+1] == '\n' {
				i++
			}
			if len(rec) > 0 || started {
				end()
				out = append(out, rec)
				rec = nil
			}
		default:
			field.WriteByte(c)
			started = true
		}
	}
	if len(rec) > 0 || started {
		end()
		out = append(out, rec)
	}
	return out
}

func readShots(name string) ([]row, error) {
	path := shotsPath(name)
	if !logdirs.IsFile(path) {
		return nil, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if !utf8.Valid(data) {
		return nil, die("%s: not utf-8", path)
	}
	recs := parseCSV(strings.TrimPrefix(string(data), "\ufeff")) // a spreadsheet saves it with a BOM
	if len(recs) == 0 {
		return nil, nil
	}
	head := recs[0]
	var out []row
	for _, rec := range recs[1:] {
		r := row{}
		for i, h := range head {
			if i < len(rec) {
				r[h] = rec[i]
			} else {
				r[h] = ""
			}
		}
		out = append(out, r)
	}
	return out, nil
}

func csvLine(b *strings.Builder, rec []string) {
	for i, f := range rec {
		if i > 0 {
			b.WriteByte(',')
		}
		if strings.ContainsAny(f, ",\"\r\n") {
			b.WriteString("\"" + strings.ReplaceAll(f, "\"", "\"\"") + "\"")
		} else {
			b.WriteString(f)
		}
	}
	b.WriteString("\r\n")
}

func writeShots(name string, rows []row) error {
	var b strings.Builder
	csvLine(&b, fields)
	rec := make([]string, len(fields))
	for _, r := range rows {
		for i, k := range fields {
			rec[i] = r[k]
		}
		csvLine(&b, rec)
	}
	return os.WriteFile(shotsPath(name), []byte(b.String()), 0o666)
}

func num(r row, k string) (float64, error) {
	v, err := parseFloat(r[k])
	if err != nil {
		return 0, die("ball %s: %s is not a number: %s", r["ball"], k, pyRepr(r[k]))
	}
	return v, nil
}

func logKey(r row) (string, error) {
	t, err := num(r, "log_t")
	return r["run"] + "\x00" + ff(t, 2), err
}

// re-find balls (new offsets give new video times) but keep every mark already made
func refreshShots(name string, review *obj) ([]row, error) {
	prevRows, err := readShots(name)
	if err != nil {
		return nil, err
	}
	old := map[string]row{}
	for _, r := range prevRows {
		k, err := logKey(r)
		if err != nil {
			return nil, err
		}
		old[k] = r
	}
	rows, err := ballRows(review)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		k, err := logKey(r)
		if err != nil {
			return nil, err
		}
		if prev, ok := old[k]; ok {
			for _, f := range []string{"outcome", "conf", "note"} {
				r[f] = prev[f]
			}
		}
	}
	return rows, writeShots(name, rows)
}

// every review folder that has a shots.csv, sorted
func reviewNames() []string {
	entries, err := os.ReadDir(reviews())
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if logdirs.IsFile(filepath.Join(reviews(), e.Name(), "shots.csv")) {
			out = append(out, e.Name())
		}
	}
	sort.Strings(out)
	return out
}
