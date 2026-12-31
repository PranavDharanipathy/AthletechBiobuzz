//go:build windows && amd64 && !sqlitecgo

package jrt

import (
	"math"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"unsafe"
)

// winsqlite3.dll ships with Windows 10+. SyscallN puts the first 4 arguments in xmm0-3 too and gives xmm0 back in r2, so doubles pass bit for bit
var sqFn struct {
	open, close, errmsg, exterr, extcodes, prepare, step, reset, clear, finalize                                   uintptr
	bindDouble, bindInt64, bindText, bindNull, params                                                              uintptr
	cols, colName, colType, colInt64, colDouble, colText, colBytes, changes, rowid, timeout, stmtStatus, config, v uintptr
}

var sqLoad = sync.OnceValue(func() error {
	win := os.Getenv("SystemRoot")
	if win == "" {
		win = `C:\Windows`
	}
	dll := syscall.NewLazyDLL(filepath.Join(win, "System32", "winsqlite3.dll"))
	if err := dll.Load(); err != nil {
		return err
	}
	for _, f := range []struct {
		p    *uintptr
		name string
	}{
		{&sqFn.open, "open_v2"}, {&sqFn.close, "close"}, {&sqFn.errmsg, "errmsg"}, {&sqFn.exterr, "extended_errcode"}, {&sqFn.extcodes, "extended_result_codes"},
		{&sqFn.prepare, "prepare_v2"}, {&sqFn.step, "step"}, {&sqFn.reset, "reset"}, {&sqFn.clear, "clear_bindings"}, {&sqFn.finalize, "finalize"},
		{&sqFn.bindDouble, "bind_double"}, {&sqFn.bindInt64, "bind_int64"}, {&sqFn.bindText, "bind_text"}, {&sqFn.bindNull, "bind_null"}, {&sqFn.params, "bind_parameter_count"},
		{&sqFn.cols, "column_count"}, {&sqFn.colName, "column_name"}, {&sqFn.colType, "column_type"}, {&sqFn.colInt64, "column_int64"}, {&sqFn.colDouble, "column_double"},
		{&sqFn.colText, "column_text"}, {&sqFn.colBytes, "column_bytes"}, {&sqFn.changes, "changes"}, {&sqFn.rowid, "last_insert_rowid"}, {&sqFn.timeout, "busy_timeout"},
		{&sqFn.stmtStatus, "stmt_status"}, {&sqFn.config, "db_config"}, {&sqFn.v, "libversion"},
	} {
		p := dll.NewProc("sqlite3_" + f.name)
		if err := p.Find(); err != nil {
			return err
		}
		*f.p = p.Addr()
	}
	return nil
})

type (
	sqDb   uintptr
	sqStmt uintptr
)

func cptr(p uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&p)) }

func cstr(p uintptr) string {
	if p == 0 {
		return NullString
	}
	n := 0
	for *(*byte)(unsafe.Add(cptr(p), n)) != 0 {
		n++
	}
	return string(unsafe.Slice((*byte)(cptr(p)), n))
}

func sqOpen(path string, flags int32) (sqDb, int32) {
	b := append([]byte(path), 0)
	var db uintptr
	r, _, _ := syscall.SyscallN(sqFn.open, uintptr(unsafe.Pointer(&b[0])), uintptr(unsafe.Pointer(&db)), uintptr(flags), 0)
	if db != 0 {
		syscall.SyscallN(sqFn.extcodes, db, 1)
		syscall.SyscallN(sqFn.config, db, sqFpDigits, 15, 0)
	}
	return sqDb(db), int32(r)
}

func sqClose(db sqDb) int32 {
	r, _, _ := syscall.SyscallN(sqFn.close, uintptr(db))
	return int32(r)
}

func sqErrmsg(db sqDb) string {
	r, _, _ := syscall.SyscallN(sqFn.errmsg, uintptr(db))
	return cstr(r)
}

func sqExtErr(db sqDb) int32 {
	r, _, _ := syscall.SyscallN(sqFn.exterr, uintptr(db))
	return int32(r)
}

func sqPrepare(db sqDb, sql string) (sqStmt, int32) {
	b := append([]byte(sql), 0)
	var st uintptr
	r, _, _ := syscall.SyscallN(sqFn.prepare, uintptr(db), uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)), uintptr(unsafe.Pointer(&st)), 0)
	return sqStmt(st), int32(r)
}

func sqStep(s sqStmt) int32 {
	r, _, _ := syscall.SyscallN(sqFn.step, uintptr(s))
	return int32(r)
}

func sqReset(s sqStmt) int32 {
	r, _, _ := syscall.SyscallN(sqFn.reset, uintptr(s))
	return int32(r)
}

func sqClear(s sqStmt)    { syscall.SyscallN(sqFn.clear, uintptr(s)) }
func sqFinalize(s sqStmt) { syscall.SyscallN(sqFn.finalize, uintptr(s)) }

func sqBindDouble(s sqStmt, i int32, v float64) int32 {
	r, _, _ := syscall.SyscallN(sqFn.bindDouble, uintptr(s), uintptr(i), uintptr(math.Float64bits(v)))
	return int32(r)
}

func sqBindInt64(s sqStmt, i int32, v int64) int32 {
	r, _, _ := syscall.SyscallN(sqFn.bindInt64, uintptr(s), uintptr(i), uintptr(v))
	return int32(r)
}

func sqBindNull(s sqStmt, i int32) int32 {
	r, _, _ := syscall.SyscallN(sqFn.bindNull, uintptr(s), uintptr(i))
	return int32(r)
}

var emptyText = []byte{0}

func sqBindText(s sqStmt, i int32, v string) int32 {
	p := unsafe.StringData(v)
	if len(v) == 0 {
		p = &emptyText[0]
	}
	r, _, _ := syscall.SyscallN(sqFn.bindText, uintptr(s), uintptr(i), uintptr(unsafe.Pointer(p)), uintptr(len(v)), ^uintptr(0))
	return int32(r)
}

func sqParams(s sqStmt) int32 {
	r, _, _ := syscall.SyscallN(sqFn.params, uintptr(s))
	return int32(r)
}

func sqCols(s sqStmt) int32 {
	r, _, _ := syscall.SyscallN(sqFn.cols, uintptr(s))
	return int32(r)
}

func sqColName(s sqStmt, i int32) string {
	r, _, _ := syscall.SyscallN(sqFn.colName, uintptr(s), uintptr(i))
	return cstr(r)
}

func sqColType(s sqStmt, i int32) int32 {
	r, _, _ := syscall.SyscallN(sqFn.colType, uintptr(s), uintptr(i))
	return int32(r)
}

func sqColInt64(s sqStmt, i int32) int64 {
	r, _, _ := syscall.SyscallN(sqFn.colInt64, uintptr(s), uintptr(i))
	return int64(r)
}

func sqColDouble(s sqStmt, i int32) float64 {
	_, x, _ := syscall.SyscallN(sqFn.colDouble, uintptr(s), uintptr(i))
	return math.Float64frombits(uint64(x))
}

func sqColText(s sqStmt, i int32) string {
	p, _, _ := syscall.SyscallN(sqFn.colText, uintptr(s), uintptr(i))
	if p == 0 {
		return NullString
	}
	n, _, _ := syscall.SyscallN(sqFn.colBytes, uintptr(s), uintptr(i))
	return string(unsafe.Slice((*byte)(cptr(p)), int(int32(n))))
}

func sqChanges(db sqDb) int32 {
	r, _, _ := syscall.SyscallN(sqFn.changes, uintptr(db))
	return int32(r)
}

func sqRowid(db sqDb) int64 {
	r, _, _ := syscall.SyscallN(sqFn.rowid, uintptr(db))
	return int64(r)
}

func sqBusyTimeout(db sqDb, ms int32) { syscall.SyscallN(sqFn.timeout, uintptr(db), uintptr(ms)) }

func sqReprepares(s sqStmt) int32 {
	r, _, _ := syscall.SyscallN(sqFn.stmtStatus, uintptr(s), 5, 0)
	return int32(r)
}

func sqVersion() string {
	r, _, _ := syscall.SyscallN(sqFn.v)
	return cstr(r)
}
