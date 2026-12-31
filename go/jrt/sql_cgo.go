//go:build cgo && (!(windows && amd64) || sqlitecgo)

package jrt

/*
#cgo LDFLAGS: -lsqlite3
#include <sqlite3.h>
#include <stdlib.h>
static void jrt_fp_digits(sqlite3 *db, int op) { sqlite3_db_config(db, op, 15, (int *) 0); }
static int jrt_bind_text(sqlite3_stmt *s, int i, const char *p, int n) { return sqlite3_bind_text(s, i, n ? p : "", n, SQLITE_TRANSIENT); }
*/
import "C"

import "unsafe"

type (
	sqDb   = *C.sqlite3
	sqStmt = *C.sqlite3_stmt
)

func sqLoad() error { return nil }

func cstr(p *C.char) string {
	if p == nil {
		return NullString
	}
	return C.GoString(p)
}

func sqOpen(path string, flags int32) (sqDb, int32) {
	p := C.CString(path)
	defer C.free(unsafe.Pointer(p))
	var db sqDb
	rc := C.sqlite3_open_v2(p, &db, C.int(flags), nil)
	if db != nil {
		C.sqlite3_extended_result_codes(db, 1)
		C.jrt_fp_digits(db, sqFpDigits)
	}
	return db, int32(rc)
}

func sqPrepare(db sqDb, sql string) (sqStmt, int32) {
	p := C.CString(sql)
	defer C.free(unsafe.Pointer(p))
	var s sqStmt
	rc := C.sqlite3_prepare_v2(db, p, -1, &s, nil)
	return s, int32(rc)
}

func sqBindText(s sqStmt, i int32, v string) int32 {
	return int32(C.jrt_bind_text(s, C.int(i), (*C.char)(unsafe.Pointer(unsafe.StringData(v))), C.int(len(v))))
}

func sqColText(s sqStmt, i int32) string {
	p := C.sqlite3_column_text(s, C.int(i))
	if p == nil {
		return NullString
	}
	return C.GoStringN((*C.char)(unsafe.Pointer(p)), C.sqlite3_column_bytes(s, C.int(i)))
}

func sqClose(db sqDb) int32   { return int32(C.sqlite3_close(db)) }
func sqErrmsg(db sqDb) string { return cstr(C.sqlite3_errmsg(db)) }
func sqExtErr(db sqDb) int32  { return int32(C.sqlite3_extended_errcode(db)) }
func sqStep(s sqStmt) int32   { return int32(C.sqlite3_step(s)) }
func sqReset(s sqStmt) int32  { return int32(C.sqlite3_reset(s)) }
func sqClear(s sqStmt)        { C.sqlite3_clear_bindings(s) }
func sqFinalize(s sqStmt)     { C.sqlite3_finalize(s) }
func sqBindDouble(s sqStmt, i int32, v float64) int32 {
	return int32(C.sqlite3_bind_double(s, C.int(i), C.double(v)))
}
func sqBindInt64(s sqStmt, i int32, v int64) int32 {
	return int32(C.sqlite3_bind_int64(s, C.int(i), C.sqlite3_int64(v)))
}
func sqBindNull(s sqStmt, i int32) int32    { return int32(C.sqlite3_bind_null(s, C.int(i))) }
func sqParams(s sqStmt) int32               { return int32(C.sqlite3_bind_parameter_count(s)) }
func sqCols(s sqStmt) int32                 { return int32(C.sqlite3_column_count(s)) }
func sqColName(s sqStmt, i int32) string    { return cstr(C.sqlite3_column_name(s, C.int(i))) }
func sqColType(s sqStmt, i int32) int32     { return int32(C.sqlite3_column_type(s, C.int(i))) }
func sqColInt64(s sqStmt, i int32) int64    { return int64(C.sqlite3_column_int64(s, C.int(i))) }
func sqColDouble(s sqStmt, i int32) float64 { return float64(C.sqlite3_column_double(s, C.int(i))) }
func sqChanges(db sqDb) int32               { return int32(C.sqlite3_changes(db)) }
func sqRowid(db sqDb) int64                 { return int64(C.sqlite3_last_insert_rowid(db)) }
func sqBusyTimeout(db sqDb, ms int32)       { C.sqlite3_busy_timeout(db, C.int(ms)) }
func sqReprepares(s sqStmt) int32           { return int32(C.sqlite3_stmt_status(s, 5, 0)) }
func sqVersion() string                     { return cstr(C.sqlite3_libversion()) }
