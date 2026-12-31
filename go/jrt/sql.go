package jrt

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const (
	Statement_RETURN_GENERATED_KEYS int32 = 1
	Types_NULL                      int32 = 0
	Types_INTEGER                   int32 = 4
	Types_REAL                      int32 = 7
	Types_DOUBLE                    int32 = 8
	Types_VARCHAR                   int32 = 12

	sqRow  = 100
	sqDone = 101
	sqText = 3
	sqNull = 5

	sqFpDigits = 1023 //SQLITE_DBCONFIG_FP_DIGITS: SQLite 3.52+ writes a REAL as text with 17 digits, the jdbc driver's 3.50 with 15. Older ones don't know it and ignore it
)

// Connection acts like sqlite-jdbc 3.50's: same defaults, messages and result set rules
type Connection struct {
	db     sqDb
	open   bool
	auto   bool
	mu     sync.Mutex
	idle   map[string]*sqCompiled
	active map[*sqCompiled]struct{}
}

// a compiled statement, kept for the next use of the same SQL
type sqCompiled struct {
	st            sqStmt
	sql           string
	params, cols  int32
	names         []string
	version       int32
	keep, stepped bool
}

func DriverManager_getConnection(url string) *Connection {
	nn(url)
	path, ok := strings.CutPrefix(url, "jdbc:sqlite:")
	if !ok {
		panic(NewSQLException_String("No suitable driver found for " + url))
	}
	if err := sqLoad(); err != nil {
		panic(NewSQLException_String("SQLite can't be loaded: " + err.Error()))
	}
	file := path != "" && path != ":memory:" && !strings.HasPrefix(path, "file:")
	if file {
		if a, err := filepath.Abs(path); err == nil {
			path = a
		}
	}
	db, rc := sqOpen(path, 0x2|0x4|0x40)
	if rc != 0 {
		if s, err := os.Stat(path); file && err == nil && s.IsDir() {
			rc = 526
		}
		m := "unable to open database file"
		if rc&0xff != 14 {
			m = sqErrmsg(db)
		}
		sqClose(db)
		panic(newThrowable(SQLiteException_class, sqMessage(rc, m), nil))
	}
	c := &Connection{db: db, open: true, auto: true, idle: map[string]*sqCompiled{}, active: map[*sqCompiled]struct{}{}}
	if file && !noQuick && inTemp(path) {
		c.quick() //before the timeout is set: never waits for a lock
	}
	sqBusyTimeout(db, 3000)
	return c
}

var noQuick bool

func inTemp(path string) bool {
	r, err := filepath.Rel(os.TempDir(), path)
	return err == nil && r != ".." && !strings.HasPrefix(r, ".."+string(filepath.Separator))
}

// a database in the temp folder needn't survive a power cut: no disk flushes, no journal file. Nothing else changes
func (c *Connection) quick() {
	for _, q := range []string{"PRAGMA synchronous = OFF", "PRAGMA journal_mode = MEMORY"} {
		if s, rc := sqPrepare(c.db, q); rc == 0 {
			sqStep(s)
			sqFinalize(s)
		}
	}
}

func sqMessage(rc int32, m string) string {
	e, ok := sqErrors[rc]
	if !ok {
		if e, ok = sqErrors[rc&0xff]; !ok {
			e = [2]string{"UNKNOWN_ERROR", "unknown error"}
		}
	}
	return "[" + e[0] + "] " + e[1] + " (" + m + ")"
}

func (c *Connection) fail(rc int32) *Throwable {
	if x := sqExtErr(c.db); x != 0 && x&0xff == rc&0xff {
		rc = x
	}
	return newThrowable(SQLiteException_class, sqMessage(rc, sqErrmsg(c.db)), nil)
}

func (c *Connection) check() {
	if !c.open {
		panic(NewSQLException_String("database connection closed"))
	}
}

func reusable(sql string) bool {
	s := strings.TrimLeft(sql, " \t\r\n")
	if i := strings.IndexAny(s, " \t\r\n("); i > 0 {
		switch strings.ToUpper(s[:i]) {
		case "SELECT", "INSERT", "UPDATE", "DELETE", "REPLACE", "WITH":
			return true
		}
	}
	return false
}

func (c *Connection) compile(sql string) *sqCompiled {
	nn(sql)
	c.mu.Lock()
	defer c.mu.Unlock()
	if s := c.idle[sql]; s != nil {
		delete(c.idle, sql)
		c.active[s] = struct{}{}
		return s
	}
	st, rc := sqPrepare(c.db, sql)
	if rc != 0 {
		panic(c.fail(rc))
	}
	var none sqStmt
	if st == none {
		panic(NewSQLException_String("The prepared statement has been finalized"))
	}
	s := &sqCompiled{st: st, sql: sql, params: sqParams(st), cols: sqCols(st), keep: reusable(sql)}
	c.active[s] = struct{}{}
	return s
}

func (c *Connection) release(s *sqCompiled) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.active[s]; !ok {
		return
	}
	delete(c.active, s)
	if s.keep && c.idle[s.sql] == nil {
		s.reset()
		sqClear(s.st)
		c.idle[s.sql] = s
		return
	}
	sqFinalize(s.st)
}

func (s *sqCompiled) reset() {
	if s.stepped {
		sqReset(s.st)
		s.stepped = false
	}
}

// first step of an execution: true = there's a row
func (c *Connection) start(s *sqCompiled) bool {
	s.stepped = true
	rc := sqStep(s.st)
	if v := sqReprepares(s.st); v != s.version { //the schema changed under it
		s.version, s.names, s.cols = v, nil, sqCols(s.st)
	}
	switch rc {
	case sqRow:
		return true
	case sqDone:
		return false
	}
	e := c.fail(rc)
	s.reset()
	panic(e)
}

func (c *Connection) run(sql string) {
	s := c.compile(sql)
	defer c.release(s)
	c.start(s)
}

func (c *Connection) GetAutoCommit() bool { c.check(); return c.auto }

func (c *Connection) SetAutoCommit(on bool) {
	c.check()
	if on == c.auto {
		return
	}
	c.auto = on
	if on {
		c.run("commit;")
	} else {
		c.run("begin;")
	}
}

func (c *Connection) endTx(how string) {
	c.check()
	if c.auto {
		panic(NewSQLException_String("database in auto-commit mode"))
	}
	c.run(how)
	c.run("begin;")
}

func (c *Connection) Commit()        { c.endTx("commit;") }
func (c *Connection) Rollback()      { c.endTx("rollback;") }
func (c *Connection) IsClosed() bool { return !c.open }

func (c *Connection) Close() {
	if !c.open {
		return
	}
	c.open = false
	for s := range c.active {
		sqFinalize(s.st)
	}
	for _, s := range c.idle {
		sqFinalize(s.st)
	}
	c.active, c.idle = nil, nil
	if rc := sqClose(c.db); rc != 0 {
		panic(c.fail(rc))
	}
}

func (c *Connection) CreateStatement() *Statement { c.check(); return &Statement{c: c} }

func (c *Connection) PrepareStatement_String(sql string) *PreparedStatement {
	c.check()
	s := c.compile(sql)
	return &PreparedStatement{Statement: Statement{c: c, s: s}, vals: make([]sqVal, s.params)}
}

func (c *Connection) PrepareStatement_String_int(sql string, keys int32) *PreparedStatement {
	return c.PrepareStatement_String(sql)
}

type Statement struct {
	c  *Connection
	s  *sqCompiled
	rs *ResultSet
}

func (t *Statement) Close() {
	if t.s == nil {
		return
	}
	if t.rs != nil {
		t.rs.Close()
	}
	if t.c.open {
		t.c.release(t.s)
	}
	t.s = nil
}

func (t *Statement) exec(sql string) bool {
	if !t.c.open {
		panic(NewSQLException_String("The database has been closed"))
	}
	t.Close()
	t.s = t.c.compile(sql)
	return t.c.start(t.s)
}

func (t *Statement) result(row bool) *ResultSet {
	t.rs = &ResultSet{t: t, s: t.s, open: true, row: row}
	return t.rs
}

func (t *Statement) Execute(sql string) bool {
	row := t.exec(sql)
	if t.s.cols == 0 {
		t.s.reset()
		return false
	}
	t.result(row)
	return true
}

func (t *Statement) ExecuteQuery(sql string) *ResultSet {
	row := t.exec(sql)
	if t.s.cols == 0 {
		t.s.reset()
		panic(NewSQLException_String("query does not return ResultSet"))
	}
	return t.result(row)
}

func (t *Statement) GetResultSet() *ResultSet { return t.rs }

func (t *Statement) GetGeneratedKeys() *ResultSet {
	q := "SELECT last_insert_rowid()"
	if t.s == nil || !insertion(t.s.sql) {
		q += " WHERE 0"
	}
	k := &Statement{c: t.c}
	rs := k.ExecuteQuery(q)
	rs.own = true
	return rs
}

func insertion(sql string) bool {
	s := strings.ToUpper(strings.TrimLeft(sql, " \t\r\n"))
	return strings.HasPrefix(s, "INSERT") || strings.HasPrefix(s, "REPLACE") || strings.HasPrefix(s, "WITH") && strings.Contains(s, "INSERT")
}

type sqVal struct {
	kind byte
	i    int64
	d    float64
	s    string
}

type PreparedStatement struct {
	Statement
	vals  []sqVal
	batch []sqVal
	rows  int
}

func (p *PreparedStatement) set(i int32, v sqVal) {
	p.live()
	*Idx(p.vals, i-1) = v
}

func (p *PreparedStatement) live() {
	if p.s == nil || !p.c.open {
		panic(NewSQLException_String("statement is not executing"))
	}
}

func (p *PreparedStatement) SetNull(i, sqlType int32)     { p.set(i, sqVal{}) }
func (p *PreparedStatement) SetInt(i, v int32)            { p.set(i, sqVal{kind: 'i', i: int64(v)}) }
func (p *PreparedStatement) SetLong(i int32, v int64)     { p.set(i, sqVal{kind: 'i', i: v}) }
func (p *PreparedStatement) SetDouble(i int32, v float64) { p.set(i, sqVal{kind: 'd', d: v}) }
func (p *PreparedStatement) SetString(i int32, v string) {
	if v == NullString {
		p.set(i, sqVal{})
		return
	}
	if hasSurrogate(v) {
		v = string(String_getBytes(v, StandardCharsets_UTF_8))
	}
	p.set(i, sqVal{kind: 's', s: v})
}

func (p *PreparedStatement) begin(vals []sqVal) bool {
	if p.rs != nil {
		p.rs.Close()
	}
	p.s.reset()
	for k := range vals {
		v, i, rc := &vals[k], int32(k+1), int32(0)
		switch v.kind {
		case 'i':
			rc = sqBindInt64(p.s.st, i, v.i)
		case 'd':
			rc = sqBindDouble(p.s.st, i, v.d)
		case 's':
			rc = sqBindText(p.s.st, i, v.s)
		default:
			rc = sqBindNull(p.s.st, i)
		}
		if rc != 0 {
			panic(p.c.fail(rc))
		}
	}
	return p.c.start(p.s)
}

func (p *PreparedStatement) ExecuteQuery() *ResultSet {
	p.live()
	if p.s.cols == 0 {
		panic(NewSQLException_String("Query does not return results"))
	}
	return p.result(p.begin(p.vals))
}

func (p *PreparedStatement) ExecuteUpdate() int32 {
	p.live()
	if p.s.cols != 0 {
		panic(NewSQLException_String("Query returns results"))
	}
	p.begin(p.vals)
	n := sqChanges(p.c.db)
	p.s.reset()
	return n
}

func (p *PreparedStatement) AddBatch() {
	p.live()
	p.batch = append(p.batch, p.vals...)
	p.rows++
}

func (p *PreparedStatement) ExecuteBatch() []int32 {
	p.live()
	n, w := p.rows, len(p.vals)
	out := make([]int32, n)
	all := p.batch
	p.rows, p.batch = 0, p.batch[:0]
	for k := range out {
		if p.begin(all[k*w : (k+1)*w]) {
			p.s.reset()
			panic(NewBatchUpdateException_String(fmt.Sprintf("batch entry %d: query returns results", k)))
		}
		out[k] = sqChanges(p.c.db)
		p.s.reset()
	}
	return out
}

func (p *PreparedStatement) ClearBatch() { p.rows, p.batch = 0, p.batch[:0] }

type ResultSet struct {
	t    *Statement
	s    *sqCompiled
	open bool
	own  bool
	row  bool //the step already made has a row
	at   int  //0 = before the first
	last int32
}

func (r *ResultSet) Next() bool {
	if !r.open || !r.row {
		return false
	}
	if r.at++; r.at == 1 {
		return true
	}
	switch rc := sqStep(r.s.st); rc {
	case sqRow:
		return true
	case sqDone:
		r.row = false
		return false
	default:
		panic(r.t.c.fail(rc))
	}
}

func (r *ResultSet) Close() {
	if !r.open {
		return
	}
	r.open = false
	if r.t.c.open {
		r.s.reset()
		if r.own {
			r.t.Close()
		}
	}
}

func (r *ResultSet) IsClosed() bool { return !r.open }

func (r *ResultSet) col(i int32) int32 {
	if !r.open {
		panic(NewSQLException_String("SQLite JDBC: inconsistent internal state"))
	}
	if i < 1 || i > r.s.cols {
		panic(NewSQLException_String(fmt.Sprintf("column %d out of bounds [1,%d]", i, r.s.cols)))
	}
	r.last = i
	return i - 1
}

func (r *ResultSet) FindColumn(name string) int32 {
	if !r.open {
		panic(NewSQLException_String("ResultSet closed"))
	}
	if r.s.names == nil {
		r.s.names = make([]string, r.s.cols)
		for i := range r.s.names {
			r.s.names[i] = sqColName(r.s.st, int32(i))
		}
	}
	for i, n := range r.s.names {
		if n == name || len(n) == len(name) && strings.EqualFold(n, name) {
			return int32(i + 1)
		}
	}
	panic(NewSQLException_String("no such column: '" + name + "'"))
}

func (r *ResultSet) GetInt_int(i int32) int32  { return int32(sqColInt64(r.s.st, r.col(i))) }
func (r *ResultSet) GetLong_int(i int32) int64 { return sqColInt64(r.s.st, r.col(i)) }
func (r *ResultSet) GetDouble_int(i int32) float64 {
	c := r.col(i)
	v := sqColDouble(r.s.st, c)
	if v == 0 && sqColType(r.s.st, c) == sqText && strings.HasPrefix(strings.TrimLeft(sqColText(r.s.st, c), " \t\n\v\f\r"), "-") {
		return math.Copysign(0, -1) //3.50 reads "-x" as -0.0, later ones as 0
	}
	return v
}
func (r *ResultSet) GetString_int(i int32) string  { return sqColText(r.s.st, r.col(i)) }
func (r *ResultSet) GetInt_String(n string) int32  { return r.GetInt_int(r.FindColumn(n)) }
func (r *ResultSet) GetLong_String(n string) int64 { return r.GetLong_int(r.FindColumn(n)) }
func (r *ResultSet) GetString_String(n string) string {
	return r.GetString_int(r.FindColumn(n))
}
func (r *ResultSet) GetDouble_String(n string) float64 { return r.GetDouble_int(r.FindColumn(n)) }

func (r *ResultSet) WasNull() bool {
	i := r.last
	if i == 0 {
		i = -1
	}
	return sqColType(r.s.st, r.col(i)) == sqNull
}
