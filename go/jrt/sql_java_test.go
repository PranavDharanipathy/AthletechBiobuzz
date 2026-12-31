package jrt

import (
	"fmt"
	"math"
	"path/filepath"
	"strconv"
	"testing"
)

// the same calls as testdata/SqlProbe.java, against what sqlite-jdbc 3.50.3 printed (testdata/sql.java.txt)

func needSqlite(t *testing.T) {
	if err := sqLoad(); err != nil {
		t.Skip(err)
	}
}

type sqlProbe struct {
	*probe
	line string
}

func (p *sqlProbe) print(a ...any) {
	for _, x := range a {
		if v, ok := x.([]int32); ok {
			s := "["
			for i, n := range v {
				if i > 0 {
					s += ", "
				}
				s += Str_int(n)
			}
			x = s + "]"
		}
		p.line += ToString(x)
	}
}

func (p *sqlProbe) do(name string, f func()) {
	p.line = name + ": "
	if t := Try(f); t != nil {
		sql := ""
		if t.Is(SQLException_class) {
			sql = "/sql"
		}
		p.line += " !" + NewClass(t.Class.Name, nil).GetSimpleName() + sql + "|" + Str(t.Message)
	} else {
		p.line += " ok"
	}
	p.out = append(p.out, p.clean(p.line))
}

func (p *sqlProbe) dump(rs *ResultSet, n int32) {
	for rs.Next() {
		for i := int32(1); i <= n; i++ {
			s := rs.GetString_int(i)
			w := rs.WasNull()
			p.print("[", Str(s), "/", w, "/", rs.GetInt_int(i), "/", rs.GetLong_int(i), "/", strconv.FormatUint(math.Float64bits(rs.GetDouble_int(i)), 16), "/", rs.WasNull(), "]")
		}
	}
}

type closer interface{ Close() }

// try-with-resources
func with[T closer](x T, f func(T)) {
	defer x.Close()
	f(x)
}

func TestSqlLikeJdbc(t *testing.T) {
	needSqlite(t)
	if !onWindows {
		t.Skip("testdata is from Windows")
	}
	root := t.TempDir()
	db := filepath.Join(root, "probe.db")
	p := &sqlProbe{probe: &probe{t: t, root: root}}
	do, print, dump := p.do, p.print, p.dump
	open := func(path string) *Connection { return DriverManager_getConnection("jdbc:sqlite:" + path) }
	do("nofolder", func() { open(db + ".d/x/y.db") })
	do("nodriver", func() { DriverManager_getConnection("jdbc:foo:x") })
	c := openFull(db)
	s := c.CreateStatement()
	query := func(sql string, n int32) func() { return func() { dump(s.ExecuteQuery(sql), n) } }
	exec := func(sql string) func() { return func() { print(s.Execute(sql)) } }
	do("auto", func() { print(c.GetAutoCommit()) })
	do("timeout", query("PRAGMA busy_timeout", 1))
	do("fk", query("PRAGMA foreign_keys", 1))
	do("jm", query("PRAGMA journal_mode", 1))
	do("sync", query("PRAGMA synchronous", 1))
	do("setto", exec("PRAGMA busy_timeout = 5000"))
	do("setfk", exec("PRAGMA foreign_keys = ON"))
	do("fk", query("PRAGMA foreign_keys", 1))
	do("create", exec("CREATE TABLE t(id INTEGER PRIMARY KEY, r REAL, s TEXT UNIQUE, i INTEGER, n NUMERIC, b)"))
	do("create2", exec("CREATE TABLE t(id INTEGER PRIMARY KEY)"))
	do("nn", exec("CREATE TABLE u(a TEXT NOT NULL, k INTEGER CHECK (k > 0), p INTEGER REFERENCES t(id))"))
	do("multi", exec("CREATE TABLE m1(a); CREATE TABLE m2(a)"))
	do("m2", query("SELECT * FROM m2", 1))
	do("syntax", exec("SELEC 1"))
	do("notable", exec("SELECT * FROM nope"))
	do("empty", func() { print(c.CreateStatement().Execute("")) })
	do("comment", func() { print(c.CreateStatement().Execute("-- hi")) })
	do("eq ddl", func() { s.ExecuteQuery("CREATE TABLE zz(a)") })
	do("eq ddl2", func() { s.ExecuteQuery("CREATE TABLE zz(a)") })
	do("eq upd", func() { s.ExecuteQuery("UPDATE t SET r = 1") })
	a, b := 0.1, 0.2
	third := 3.0
	ds := []float64{0, negZero, 1, 0.1, a + b, 1e300, 5e-324, math.MaxFloat64, nan, inf, -inf, 1 / third, 123456789012345678.0, 12.5, 1e15, 1e16, 100, 2.5e-7, 9007199254740993.0, 9.3e18}
	with(c.PrepareStatement_String_int("INSERT INTO t(r, s, i, n, b) VALUES (?,?,?,?,?)", Statement_RETURN_GENERATED_KEYS), func(ps *PreparedStatement) {
		for k, d := range ds {
			do(fmt.Sprint("ins", k), func() {
				ps.SetDouble(1, d)
				ps.SetString(2, fmt.Sprint("s", k))
				ps.SetInt(3, int32(k)*1000003-7)
				ps.SetDouble(4, d)
				ps.SetDouble(5, d)
				print(ps.ExecuteUpdate())
				with(ps.GetGeneratedKeys(), func(g *ResultSet) {
					print(" ", g.Next(), " ")
					print(g.GetLong_int(1), " ")
					print(g.Next())
				})
			})
		}
		do("rebind", func() {
			ps.SetNull(1, Types_REAL)
			ps.SetString(2, NullString)
			ps.SetNull(3, Types_INTEGER)
			ps.SetLong(4, math.MinInt64)
			ps.SetLong(5, 1<<40)
			print(ps.ExecuteUpdate())
		})
		do("rebind2", func() { ps.SetString(2, ""); print(ps.ExecuteUpdate()) })
		do("strs", func() {
			ps.SetString(1, "1.5e3")
			ps.SetString(2, "h\u00e9llo \u2603 \U0001F600")
			ps.SetString(3, " 12abc")
			ps.SetString(4, "0x10")
			ps.SetString(5, "a\x00b")
			print(ps.ExecuteUpdate())
		})
		do("uniq", func() { ps.SetString(2, "s3"); ps.ExecuteUpdate() })
		do("idx0", func() { ps.SetString(0, "x") })
		do("idx9", func() { ps.SetString(9, "x") })
		do("q on upd", func() { ps.ExecuteQuery() })
	})
	do("all", func() {
		with(s.ExecuteQuery("SELECT id, r, s, i, n, b FROM t ORDER BY id"), func(rs *ResultSet) { dump(rs, 6) })
	})
	quiet := func(sql string) func() { return func() { s.Execute(sql) } }
	do("uniq2", quiet("INSERT INTO t(id) VALUES (1)"))
	do("notnull", quiet("INSERT INTO u(a) VALUES (NULL)"))
	do("check", quiet("INSERT INTO u(a, k) VALUES ('x', 0)"))
	do("fkerr", quiet("INSERT INTO u(a, p) VALUES ('x', 99999)"))
	prep := func(sql string, f func(q *PreparedStatement)) func() {
		return func() { with(c.PrepareStatement_String(sql), f) }
	}
	next := func(q *PreparedStatement) {
		with(q.ExecuteQuery(), func(rs *ResultSet) { print(rs.Next()) })
	}
	do("unbound", prep("SELECT id FROM t WHERE s = ? AND r = ?", func(q *PreparedStatement) { q.SetString(1, "s3"); next(q) }))
	do("unbound0", prep("SELECT id FROM t WHERE s = ? AND r = ?", next))
	do("unboundU", prep("UPDATE t SET b = ? WHERE id = ?", func(q *PreparedStatement) { q.SetInt(2, 1); print(q.ExecuteUpdate()) }))
	do("prep bad", func() { c.PrepareStatement_String("SELECT FROM") })
	do("prep q upd", prep("SELECT 1", func(q *PreparedStatement) { print(q.ExecuteUpdate()) }))
	rset := func(sql string, f func(rs *ResultSet)) func() { return func() { with(s.ExecuteQuery(sql), f) } }
	do("cols", rset("SELECT id AS Foo, r, r AS foo FROM t WHERE id = 4", func(rs *ResultSet) {
		rs.Next()
		print(rs.GetInt_String("FOO"), " ", rs.GetDouble_String("foo"), " ", rs.GetString_String("R"))
		rs.GetString_String("bar")
	}))
	do("idx rs", rset("SELECT 1", func(rs *ResultSet) { rs.Next(); rs.GetInt_int(2) }))
	do("idx rs0", rset("SELECT 1", func(rs *ResultSet) { rs.Next(); rs.GetInt_int(0) }))
	do("before next", rset("SELECT 7", func(rs *ResultSet) { print(rs.GetInt_int(1)) }))
	do("after end", rset("SELECT 7 AS q", func(rs *ResultSet) {
		print(rs.Next())
		print(rs.Next())
		print(rs.Next())
		print(rs.GetInt_int(1))
	}))
	do("after end n", rset("SELECT 7 AS q", func(rs *ResultSet) { print(rs.Next()); print(rs.Next()); print(rs.GetInt_String("q")) }))
	do("empty rs", rset("SELECT 7 AS q WHERE 0", func(rs *ResultSet) { print(rs.Next()); print(rs.GetInt_int(1)) }))
	do("closed rs", func() { rs := s.ExecuteQuery("SELECT 7 AS q"); rs.Next(); rs.Close(); print(rs.Next()) })
	do("closed rs2", func() {
		rs := s.ExecuteQuery("SELECT 7 AS q")
		rs.Next()
		rs.Close()
		rs.Close()
		print(rs.GetInt_int(1))
	})
	do("closed rs3", func() { rs := s.ExecuteQuery("SELECT 7 AS q"); rs.Next(); rs.Close(); print(rs.GetInt_String("q")) })
	do("wasnull0", func() { rs := s.ExecuteQuery("SELECT NULL AS q, 3"); rs.Next(); print(rs.WasNull()) })
	do("two rs", func() {
		r1 := s.ExecuteQuery("SELECT 1 UNION SELECT 2")
		r1.Next()
		r2 := s.ExecuteQuery("SELECT 3")
		r2.Next()
		print(r2.GetInt_int(1))
		print(r1.Next())
	})
	do("commit auto", c.Commit)
	do("rollback auto", c.Rollback)
	do("tx", func() {
		c.SetAutoCommit(false)
		print(c.GetAutoCommit())
		s.Execute("INSERT INTO m1 VALUES (1)")
		c.Rollback()
		dump(s.ExecuteQuery("SELECT count(*) FROM m1"), 1)
		s.Execute("INSERT INTO m1 VALUES (1)")
		c.Commit()
		s.Execute("INSERT INTO m1 VALUES (2)")
		c.SetAutoCommit(true)
		dump(s.ExecuteQuery("SELECT count(*) FROM m1"), 1)
	})
	do("tx begin", func() { c.SetAutoCommit(false); defer c.SetAutoCommit(true); s.Execute("BEGIN") })
	do("tx same", func() { c.SetAutoCommit(true); c.SetAutoCommit(true) })
	do("batch", func() {
		with(c.PrepareStatement_String("INSERT OR REPLACE INTO m1 VALUES (?)"), func(q *PreparedStatement) {
			print(q.ExecuteBatch())
			for i := range int32(5) {
				q.SetInt(1, i)
				q.AddBatch()
			}
			print(q.ExecuteBatch())
			print(q.ExecuteBatch())
		})
		dump(s.ExecuteQuery("SELECT count(*), total(a) FROM m1"), 2)
	})
	do("batch keep", func() {
		with(c.PrepareStatement_String("INSERT INTO t(s, i) VALUES (?, ?)"), func(q *PreparedStatement) {
			q.SetString(1, "k1")
			q.SetInt(2, 5)
			q.AddBatch()
			q.SetString(1, "k2")
			q.AddBatch()
			print(q.ExecuteBatch())
		})
		dump(s.ExecuteQuery("SELECT s, i FROM t WHERE s LIKE 'k%' ORDER BY s"), 2)
	})
	do("batch err", prep("INSERT INTO t(s) VALUES (?)", func(q *PreparedStatement) {
		for _, x := range []string{"z1", "z1", "z2"} {
			q.SetString(1, x)
			q.AddBatch()
		}
		q.ExecuteBatch()
	}))
	do("batch err after", query("SELECT s FROM t WHERE s LIKE 'z%' ORDER BY s", 1))
	do("batch q", prep("SELECT ?", func(q *PreparedStatement) { q.SetInt(1, 1); q.AddBatch(); q.ExecuteBatch() }))
	keys := func(q *PreparedStatement) {
		print(q.ExecuteUpdate())
		with(q.GetGeneratedKeys(), func(g *ResultSet) { print(g.Next()); print(g.GetLong_int(1)) })
	}
	do("keys upd", func() {
		with(c.PrepareStatement_String_int("UPDATE t SET b = 3 WHERE id = 2", Statement_RETURN_GENERATED_KEYS), keys)
	})
	do("keys no", prep("INSERT INTO t(s) VALUES ('nk')", keys))
	do("upsert", func() {
		with(c.PrepareStatement_String("INSERT INTO t(s, i) VALUES (?, ?) ON CONFLICT(s) DO UPDATE SET i = excluded.i"), func(q *PreparedStatement) {
			q.SetString(1, "s3")
			q.SetInt(2, 77)
			print(q.ExecuteUpdate())
			q.SetString(1, "s333")
			print(q.ExecuteUpdate())
		})
		dump(s.ExecuteQuery("SELECT s, i FROM t WHERE s LIKE 's33%' OR s = 's3'"), 2)
	})
	do("text aff", func() {
		s.Execute("CREATE TABLE ta(a TEXT, b REAL)")
		with(c.PrepareStatement_String("INSERT INTO ta VALUES (?, ?)"), func(q *PreparedStatement) {
			for _, d := range ds {
				q.SetDouble(1, d)
				q.SetDouble(2, d)
				q.ExecuteUpdate()
			}
			q.SetLong(1, 5)
			q.SetLong(2, 5)
			q.ExecuteUpdate()
		})
		dump(s.ExecuteQuery("SELECT a, b FROM ta ORDER BY rowid"), 2)
	})
	do("user_version", func() {
		s.Execute("PRAGMA user_version = 2")
		rs := s.ExecuteQuery("PRAGMA user_version")
		print(rs.Next())
		print(rs.GetInt_int(1))
		rs.Close()
	})
	do("getstr int", query("SELECT 9223372036854775807, -5, 4294967297, 1.0, 1e20, x'616263', '12.7xyz', 0.1+0.2, 3.0e10, 1e15, 1e14+0.5", 11))
	do("locked", func() {
		with(open(db), func(d *Connection) {
			q := d.CreateStatement()
			q.Execute("PRAGMA busy_timeout = 50")
			c.SetAutoCommit(false)
			s.Execute("INSERT INTO m1 VALUES (9)")
			dump(q.ExecuteQuery("SELECT count(*) FROM m1"), 1)
			defer c.SetAutoCommit(true)
			q.Execute("INSERT INTO m1 VALUES (10)")
		})
	})
	do("locked prep", func() {
		with(open(db), func(d *Connection) {
			d.CreateStatement().Execute("PRAGMA busy_timeout = 0")
			c.SetAutoCommit(false)
			s.Execute("INSERT INTO m1 VALUES (9)")
			defer c.SetAutoCommit(true)
			with(d.PrepareStatement_String("INSERT INTO m1 VALUES (?)"), func(q *PreparedStatement) { q.SetInt(1, 4); q.ExecuteUpdate() })
		})
	})
	do("mktables", quiet("CREATE TABLE m2(a)"))
	do("closed st", func() { q := c.CreateStatement(); q.Close(); q.Close(); q.Execute("SELECT 1") })
	do("closed ps", func() { q := c.PrepareStatement_String("SELECT 1"); q.Close(); q.ExecuteQuery() })
	do("closed ps set", func() { q := c.PrepareStatement_String("SELECT ?"); q.Close(); q.SetInt(1, 1) })
	do("closed ps upd", func() { q := c.PrepareStatement_String("DELETE FROM m2"); q.Close(); q.ExecuteUpdate() })
	do("close open st", func() { c.CreateStatement().ExecuteQuery("SELECT 1 UNION SELECT 2").Next(); c.Close() })
	do("close twice", c.Close)
	do("closed conn", func() { c.CreateStatement() })
	do("closed conn p", func() { c.PrepareStatement_String("SELECT 1") })
	do("closed conn stmt", quiet("SELECT 1"))
	do("closed conn ac", func() { print(c.GetAutoCommit()) })
	do("closed conn commit", c.Commit)
	do("closed conn sac", func() { c.SetAutoCommit(false) })
	Files_write(Paths_get(db+".bad"), []byte("this is not a database, not at all, really not one, 1234567890"))
	do("bad open", func() {
		with(open(db+".bad"), func(d *Connection) { d.CreateStatement().ExecuteQuery("PRAGMA user_version") })
	})
	do("dir open", func() {
		with(open(root), func(d *Connection) { d.CreateStatement().ExecuteQuery("PRAGMA user_version") })
	})
	do("mem", func() {
		with(open(":memory:"), func(d *Connection) {
			q := d.CreateStatement()
			q.Execute("CREATE TABLE a(b)")
			dump(q.ExecuteQuery("SELECT count(*) FROM a"), 1)
		})
	})
	do("uncommitted", func() {
		d := open(db)
		d.SetAutoCommit(false)
		d.CreateStatement().Execute("INSERT INTO m2 VALUES (1)")
		d.Close()
		with(open(db), func(e *Connection) { dump(e.CreateStatement().ExecuteQuery("SELECT count(*) FROM m2"), 1) })
	})
	p.compare("sql.java.txt")
}

// without the shortcut for databases in the temp folder
func openFull(path string) *Connection {
	noQuick = true
	defer func() { noQuick = false }()
	return DriverManager_getConnection("jdbc:sqlite:" + path)
}
