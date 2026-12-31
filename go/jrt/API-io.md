# jrt: files, time, sql, junit, reflection (for the translator)

Names follow SP/jdk-go.tsv. Here is only what the table doesn't say.

**Types**
- Interfaces in Go: `jrt.InputStream`, `jrt.OutputStream`, `jrt.Reader`, `jrt.Writer`, `jrt.AutoCloseable` (`Close()`).
- Everything else is a struct pointer, nil = null, also where Java has an interface: `*jrt.Path`, `*jrt.File`, `*jrt.Charset`, `*jrt.PrintStream`, `*jrt.ByteArrayOutputStream`,
  `*jrt.FileInputStream`, `*jrt.FileOutputStream`, `*jrt.GZIPInputStream`, `*jrt.InputStreamReader`, `*jrt.FileReader`, `*jrt.BufferedReader`, `*jrt.OutputStreamWriter`,
  `*jrt.BufferedWriter`, `*jrt.ByteBuffer`, `*jrt.ByteOrder`, `*jrt.MessageDigest`, `*jrt.Instant`, `*jrt.ChronoUnit`, `*jrt.URL`, `*jrt.Connection`, `*jrt.Statement`,
  `*jrt.PreparedStatement`, `*jrt.ResultSet`, `*jrt.TemporaryFolder`, `*jrt.Properties`, `*jrt.Class`, `*jrt.Field`, `*jrt.Thread`, `*jrt.ThreadMXBean`.
- `java.lang.management.ThreadMXBean` and `com.sun.management.ThreadMXBean` are the same Go type: `raw instanceof com.sun...` = `raw != nil`, the cast is a no-op.
- `File[]` = `[]*jrt.File`, `byte[]` = `[]byte`.
- try-with-resources: every closeable has `Close()`.
- `Path`, `File` have `ToString() / Equals(any) bool / HashCode() int32 / CompareTo(...) int32`, so concat, HashMap keys and sorting work the usual way.

**Varargs** (`Files_write(p, b, opts...)`, `Paths_get(first, more...)`): Go variadics. Leave the empty Java vararg out.

**System.out** is the variable `jrt.System_out` (`*jrt.PrintStream`), buffered; `System_exit`, `RunMain` and the end of every `RunTest` flush it. A `main` that returns normally calls
`jrt.FlushOut()` last.

**Checked exceptions** panic like all others: IOException (+ NoSuchFileException, FileNotFoundException, FileSystemException, ...), SQLException (+ SQLiteException, BatchUpdateException),
NoSuchFieldException, NoSuchAlgorithmException.

**Class literals.** Only three uses need more than a name (`EnumMap` belongs to the collections):
- `TunedConstants.class.getFields()`, `Config.class.getDeclaredField(key)`: generate, once per class whose literal is used that way,
  `jrt.NewClass("org.x.TunedConstants", func() []*jrt.Field { return []*jrt.Field{ ... } })` with one entry per field in declaration order (public ones for getFields):
  `jrt.NewField("KP", "double", func(o any) any { return <boxed value> }, func(o any, v any) { <set, v is the boxed value; nil func = final> })`. Static fields ignore `o`; instance fields cast it:
  `o.(*FlywheelBursts_Config).Kp`. The boxed value is what the translator puts in an `any` for that type. The type is Java's simple name (`double`, `int`, `boolean`, `String`).
  `jrt.NewPrivateField(...)` = same, but not listed by getFields.
- `X.class.getResource("/a/b")`: `jrt.NewClass("org.x.X", nil)`. Resources are read from `Sim/src/test/resources`, then `Sim/src/main/resources`.

**JUnit** (`go/simtest`, one Go file per Java test class):
```go
func TestFeedGateTest_waitingForTheDip(t *testing.T) {
	jrt.RunTest(t, "FeedGateTest.waitingForTheDip", func(r *jrt.TestRun) {
		r.BeforeClass("DriveCodeTest", DriveCodeTest_open)   // @BeforeClass: first, before the constructor
		r.AfterClass("DriveCodeTest", DriveCodeTest_close)   // @AfterClass
		c := NewFeedGateTest()
		r.Rule(c.Temporary)                                  // @Rule TemporaryFolder
		r.Before(c.SetUp)                                    // @Before
		r.After(c.Restore)                                   // @After, runs even when the test failed
		r.Test(c.WaitingForTheDip)
	})
}
```
Only the lines the class has are needed. The closure registers (BeforeClass runs right there, once), then RunTest runs rule, Before, Test, After in JUnit's order. `*testing.T` fits `jrt.TestingT`.
- The name's part before the dot is the class. The first test of another class runs the previous one's AfterClass, as JUnit goes class by class, so keep a class's tests together (one file) and never
  use `t.Parallel()`: System.out and the Constants are package state. Several processes with `-test.run` instead.
- One `func TestMain(m *testing.M) { os.Exit(jrt.RunMain(m)) }` in package simtest: goes to the `Sim` folder (Java tests run there; `JRT_SIM=<dir>` if the binary runs outside the repo), runs the tests
  and the last AfterClass, deletes the temp folders the tests made, flushes.
- Failure = `t.Fatal("AssertionError: message")` (simple class name, `null` for no message), Assume = `t.Skip`. These are the strings of ref/out/*.status. `JRT_TRACE=1` also logs the Go stack.
- `JRT_OUT=<dir>`: also writes `<dir>/<Class.method>.out` (that test's exact stdout, BeforeClass's left out, nothing on the real stdout) and `.status` (`PASS`, `SKIP`, `FAIL Type: message`), as RefRun does.
- Beyond the table: `assertNotEquals`, `assertSame`, `assertNotSame`, `assertArrayEquals` (`_doubleArray_doubleArray_double`, `_intArray_intArray`, `_longArray_longArray`, `_byteArray_byteArray`,
  `_booleanArray_booleanArray`, `_ObjectArray_ObjectArray`), `assumeFalse`, `assumeNotNull`; those, and the ones in the table, also with a message first (`_String_...`; for arrays only double, int and Object).
- `jrt.Try(f) *Throwable` runs f and gives what it threw (nil = nothing).

**SQLite** (`sql*.go`): Windows calls `winsqlite3.dll`, other systems need cgo and libsqlite3 (a build without cgo compiles, and DriverManager_getConnection throws an SQLException saying so).
A database in the temp folder is opened with `synchronous = OFF` and the journal in memory (faster, only a power cut could tell). Everything else is as sqlite-jdbc 3.50.3.

**Tests against Java**: `testdata/IoProbe.java`, `SqlProbe.java` and what they printed on JDK 25. After changing one, run it again (`java IoProbe <empty folder> io.java.txt`, `java SqlProbe x.db > sql.java.txt`)
and change `file_java_test.go` / `sql_java_test.go` alike. `testdata/Fuzz.java` + `JRT_FUZZ`: 552000 random paths, files, texts and properties.
Use a plain JDK 25 (Temurin): Android Studio's own Java 25 sorts Files differently and lets path names end in a space.
