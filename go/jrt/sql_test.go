package jrt

import (
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"biobuzz/internal/proc"
)

func connect(t *testing.T, path string) *Connection {
	needSqlite(t)
	c := DriverManager_getConnection("jdbc:sqlite:" + path)
	t.Cleanup(c.Close)
	return c
}

func TestSqlBits(t *testing.T) {
	c := connect(t, ":memory:")
	c.CreateStatement().Execute("CREATE TABLE d(id INTEGER PRIMARY KEY, a, r REAL, i INTEGER)")
	n := 400000
	if testing.Short() {
		n = 20000
	}
	rnd := rand.New(rand.NewPCG(1, 2))
	bits := make([]uint64, n)
	for i := range bits {
		bits[i] = rnd.Uint64()
		if i%4 == 0 { //near 1, where a rounding would show
			bits[i] = bits[i]>>12 | uint64(1023+rnd.IntN(40)-20)<<52
		}
	}
	copy(bits, []uint64{1 << 63, 1, 0x7fefffffffffffff, 0x7ff0000000000000, 0xfff0000000000000, 0x000fffffffffffff, 0x0010000000000000, 0})
	c.SetAutoCommit(false)
	q := c.PrepareStatement_String("INSERT INTO d(a, r, i) VALUES (?, ?, ?)")
	for _, b := range bits {
		v := math.Float64frombits(b)
		q.SetDouble(1, v)
		q.SetDouble(2, v)
		q.SetLong(3, int64(b))
		q.AddBatch()
	}
	for _, k := range q.ExecuteBatch() {
		if k != 1 {
			t.Fatal("count", k)
		}
	}
	c.Commit()
	rs := c.CreateStatement().ExecuteQuery("SELECT a, r, i FROM d ORDER BY id")
	for _, b := range bits {
		if !rs.Next() {
			t.Fatal("short")
		}
		v := math.Float64frombits(b)
		a, r := rs.GetDouble_int(1), rs.GetDouble_String("r")
		if v != v {
			rs.GetDouble_int(1)
			if !rs.WasNull() || a != 0 {
				t.Fatalf("NaN %x came back %v", b, a)
			}
		} else if math.Float64bits(a) != b || r != v {
			t.Fatalf("%x came back %x, %x", b, math.Float64bits(a), math.Float64bits(r))
		}
		if i := rs.GetLong_int(3); uint64(i) != b {
			t.Fatalf("long %d came back %d", int64(b), i)
		}
	}
	if rs.Next() {
		t.Fatal("long")
	}
}

func TestSqlText(t *testing.T) {
	c := connect(t, ":memory:")
	q := c.PrepareStatement_String("SELECT ?1, length(?1), ?1 IS NULL")
	for _, s := range []string{"", "a", "a\x00b", "h\u00e9 \u2603 \U0001F600", strings.Repeat("0123456789", 100000), "NaN", " "} {
		q.SetString(1, s)
		rs := q.ExecuteQuery()
		rs.Next()
		if g := rs.GetString_int(1); g != s || rs.GetInt_int(3) != 0 {
			t.Errorf("%.20q came back %.20q", s, g)
		}
	}
	q.SetString(1, NullString)
	rs := q.ExecuteQuery()
	rs.Next()
	if rs.GetString_int(1) != NullString || !rs.WasNull() || rs.GetInt_int(3) != 1 {
		t.Error("null")
	}
}

// the same database read by Python's sqlite3, every row of every table and view
func TestProfileLikePython(t *testing.T) {
	needSqlite(t)
	py, err := exec.LookPath("python")
	src := filepath.Join("..", "..", "Sim", "data", "robot_profile.db")
	if e := os.Getenv("JRT_PROFILE"); e != "" {
		src = e
	}
	if _, e := os.Stat(src); err != nil || e != nil {
		t.Skip("needs python and Sim/data/robot_profile.db")
	}
	dir := t.TempDir()
	file := filepath.Join(dir, "profile.db")
	in, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(file, in, 0o666); err != nil {
		t.Fatal(err)
	}
	cmd := proc.Command(py, "-I", "-c", `
import sqlite3, struct, sys
c = sqlite3.connect(sys.argv[1])
o = open(sys.argv[2], "w", encoding="utf8", newline="\n")
def v(x):
    if x is None: return "null"
    if isinstance(x, int): return "i" + str(x)
    if isinstance(x, float): return "d%016x" % struct.unpack("<Q", struct.pack("<d", x))
    return "s" + x.replace("\\", "\\\\").replace("\n", "\\n")
for (t,) in c.execute("SELECT name FROM sqlite_master WHERE type IN ('table', 'view') ORDER BY name").fetchall():
    q = c.execute('SELECT * FROM "' + t + '"')
    o.write(t + "|" + "|".join(d[0] for d in q.description) + "\n")
    for r in q: o.write("|".join(v(x) for x in r) + "\n")
`, file, filepath.Join(dir, "py.txt"))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	want, err := os.ReadFile(filepath.Join(dir, "py.txt"))
	if err != nil {
		t.Fatal(err)
	}
	c := DriverManager_getConnection("jdbc:sqlite:" + file)
	var names []string
	for rs := c.CreateStatement().ExecuteQuery("SELECT name FROM sqlite_master WHERE type IN ('table', 'view') ORDER BY name"); rs.Next(); {
		names = append(names, rs.GetString_String("name"))
	}
	var b strings.Builder
	rows := 0
	for _, n := range names {
		rs := c.CreateStatement().ExecuteQuery(`SELECT * FROM "` + n + `"`)
		b.WriteString(n)
		for i := range rs.s.cols {
			b.WriteString("|" + sqColName(rs.s.st, i))
		}
		b.WriteString("\n")
		for rs.Next() {
			rows++
			for i := int32(1); i <= rs.s.cols; i++ {
				if i > 1 {
					b.WriteString("|")
				}
				switch sqColType(rs.s.st, i-1) {
				case 1:
					fmt.Fprintf(&b, "i%d", rs.GetLong_int(i))
				case 2:
					fmt.Fprintf(&b, "d%016x", math.Float64bits(rs.GetDouble_int(i)))
				case sqText:
					b.WriteString("s" + strings.ReplaceAll(strings.ReplaceAll(rs.GetString_int(i), `\`, `\\`), "\n", `\n`))
				default:
					b.WriteString("null")
				}
			}
			b.WriteString("\n")
		}
	}
	c.Close()
	if b.String() != string(want) {
		g, w := strings.Split(b.String(), "\n"), strings.Split(string(want), "\n")
		for i := range min(len(g), len(w)) {
			if g[i] != w[i] {
				t.Fatalf("line %d\npython %s\ngo     %s", i+1, w[i], g[i])
			}
		}
		t.Fatalf("%d lines, python has %d", len(g), len(w))
	}
	if after, _ := os.ReadFile(file); string(after) != string(in) {
		t.Error("reading changed the file")
	}
	t.Logf("%d tables and views, %d rows, %d bytes the same (SQLite %s)", len(names), rows, b.Len(), sqVersion())
}

// another process has the file locked, then lets go
func TestSqlOtherProcess(t *testing.T) {
	needSqlite(t)
	py, err := exec.LookPath("python")
	if err != nil {
		t.Skip("needs python")
	}
	file := filepath.Join(t.TempDir(), "x.db")
	c := DriverManager_getConnection("jdbc:sqlite:" + file)
	defer c.Close()
	s := c.CreateStatement()
	s.Execute("CREATE TABLE a(b)")
	s.Execute("PRAGMA busy_timeout = 30")
	cmd := proc.Command(py, "-I", "-c", `
import sqlite3, sys
c = sqlite3.connect(sys.argv[1], isolation_level=None)
c.execute("BEGIN IMMEDIATE"); c.execute("INSERT INTO a VALUES (0.1)")
print("held", flush=True); sys.stdin.readline()
c.execute("COMMIT"); print("done", flush=True)
`, file)
	in, _ := cmd.StdinPipe()
	out, _ := cmd.StdoutPipe()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	line := make([]byte, 4)
	io.ReadFull(out, line)
	e := Try(func() { s.Execute("INSERT INTO a VALUES (1)") })
	io.WriteString(in, "\n")
	io.ReadAll(out)
	cmd.Wait()
	if e == nil || e.GetMessage() != "[SQLITE_BUSY] The database file is locked (database is locked)" {
		t.Error("while locked:", e)
	}
	s.Execute("INSERT INTO a VALUES (1)")
	rs := s.ExecuteQuery("SELECT count(*), min(b) FROM a")
	rs.Next()
	if rs.GetInt_int(1) != 2 || rs.GetDouble_int(2) != 0.1 {
		t.Error("rows after", rs.GetInt_int(1), rs.GetDouble_int(2))
	}
}

// opening a temp database while another connection writes to it: no wait, no change to the writer
func TestSqlOpenWhileLocked(t *testing.T) {
	needSqlite(t)
	file := filepath.Join(t.TempDir(), "x.db")
	a := DriverManager_getConnection("jdbc:sqlite:" + file)
	defer a.Close()
	s := a.CreateStatement()
	s.Execute("CREATE TABLE a(b)")
	for _, lock := range []string{"BEGIN IMMEDIATE", "BEGIN EXCLUSIVE"} {
		s.Execute(lock)
		s.Execute("INSERT INTO a VALUES (1)")
		t0 := time.Now()
		b := DriverManager_getConnection("jdbc:sqlite:" + file)
		if d := time.Since(t0); d > time.Second {
			t.Errorf("%s: open took %v", lock, d)
		}
		s.Execute("COMMIT")
		b.CreateStatement().Execute("INSERT INTO a VALUES (2)")
		b.Close()
	}
	rs := s.ExecuteQuery("SELECT sum(b) FROM a")
	rs.Next()
	if n := rs.GetInt_int(1); n != 6 {
		t.Error("sum", n)
	}
	for _, x := range []string{file + "-journal", file + "-wal"} {
		if NewFile_String(x).Exists() {
			t.Error(x, "left over")
		}
	}
}

func BenchmarkSqlInsert(b *testing.B) {
	c := DriverManager_getConnection("jdbc:sqlite::memory:")
	defer c.Close()
	c.CreateStatement().Execute("CREATE TABLE d(a REAL, s TEXT)")
	c.SetAutoCommit(false)
	for b.Loop() {
		q := c.PrepareStatement_String("INSERT INTO d(a, s) VALUES (?, ?)")
		q.SetDouble(1, 1.5)
		q.SetString(2, "hello there")
		q.ExecuteUpdate()
		q.Close()
	}
}
