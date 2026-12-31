//go:build !cgo && !(windows && amd64)

package jrt

import "errors"

// a Mac or Linux build without a C compiler: everything works but SQLite, which says so
type (
	sqDb   uintptr
	sqStmt uintptr
)

func sqLoad() error {
	return errors.New("this build has no SQLite: build with cgo (a C compiler: xcode-select --install, or gcc + libsqlite3-dev)")
}

func noSqlite() { panic(NewSQLException_String(sqLoad().Error())) }

func sqOpen(string, int32) (sqDb, int32)        { noSqlite(); return 0, 0 }
func sqPrepare(sqDb, string) (sqStmt, int32)    { noSqlite(); return 0, 0 }
func sqBindText(sqStmt, int32, string) int32    { noSqlite(); return 0 }
func sqColText(sqStmt, int32) string            { noSqlite(); return "" }
func sqClose(sqDb) int32                        { noSqlite(); return 0 }
func sqErrmsg(sqDb) string                      { noSqlite(); return "" }
func sqExtErr(sqDb) int32                       { noSqlite(); return 0 }
func sqStep(sqStmt) int32                       { noSqlite(); return 0 }
func sqReset(sqStmt) int32                      { noSqlite(); return 0 }
func sqClear(sqStmt)                            { noSqlite() }
func sqFinalize(sqStmt)                         { noSqlite() }
func sqBindDouble(sqStmt, int32, float64) int32 { noSqlite(); return 0 }
func sqBindInt64(sqStmt, int32, int64) int32    { noSqlite(); return 0 }
func sqBindNull(sqStmt, int32) int32            { noSqlite(); return 0 }
func sqParams(sqStmt) int32                     { noSqlite(); return 0 }
func sqCols(sqStmt) int32                       { noSqlite(); return 0 }
func sqColName(sqStmt, int32) string            { noSqlite(); return "" }
func sqColType(sqStmt, int32) int32             { noSqlite(); return 0 }
func sqColInt64(sqStmt, int32) int64            { noSqlite(); return 0 }
func sqColDouble(sqStmt, int32) float64         { noSqlite(); return 0 }
func sqChanges(sqDb) int32                      { noSqlite(); return 0 }
func sqRowid(sqDb) int64                        { noSqlite(); return 0 }
func sqBusyTimeout(sqDb, int32)                 { noSqlite() }
func sqReprepares(sqStmt) int32                 { noSqlite(); return 0 }
func sqVersion() string                         { noSqlite(); return "" }
