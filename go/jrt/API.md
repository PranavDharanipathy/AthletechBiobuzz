# jrt: basic types, text, math (for the translator and the other jrt files)

Names follow SP/jdk-go.tsv; `recv.X` on a String is the function `jrt.String_x(s, ...)` with the table's suffix (`String_charAt`, `String_split_String`, `String_replace_char_char`,
`String_substring_int_int`, `String_toLowerCase(s, locale)`, `String_toUpperCase(s)`). Other docs: COLLECTIONS.md, API-io.md.

**Defined in these files (don't define again):** Box and its aliases, Object, Enum, Locale, Charset + StandardCharsets_*, PrintStream, System_*, FlushOut, CaptureOut, StringBuilder, Throwable and
all exception classes, Pattern, Matcher, BigDecimal, MathContext, Random, SplittableRandom, Objects_*, Math_*, FastMath_*, Double_/Integer_/Long_/Boolean_/Character_*.

## null, Object, boxes (box.go)
- `NullString` = null String. `Box[T]{V T; Ok bool}`: zero value = null. `BoxOf(v)`, `b.Unbox()` (null panics NPE), `b.IsNull()`, `b.Raw() any`, `Box_doubleValue(b)`, `Box_isNaN(b)`.
  Aliases `Double Float Integer Long Short Byte Character Boolean`; `Boolean_TRUE/FALSE`. `Double_valueOf(x)`, `Integer_valueOf(x)`... give boxes. `b == c` on Boxes is value equality.
- An Object (`any`) holds: nil for null, bare `float64 int32 int64 bool uint16 float32 int16 int8 string`, or a pointer. `Obj(x)` normalises anything to that (null Box / NullString / typed nil -> nil, Box -> bare).
  All functions below also accept un-normalised values, but use `Obj(x)` when converting a Box, String or pointer to Object, so `o == nil` and Go type switches are right.
- `ToString(any) string`, `Equals(a, b any) bool` (null-safe; doubles by bits), `HashCode(any) int32`, `Compare(a, b any) int32` (Comparable), `Same(a, b any) bool` (`==` on references),
  `IdentityHash(any)`, `ClassName(any)`. A class takes part by having `ToString() string`, `Equals(any) bool`, `HashCode() int32`, `CompareTo(...) int32`, `JavaClass() string` (binary name, optional).
- `IsNull(any)`, `NotNull(p) p` (NPE), `Is[T](any) bool` (instanceof Double = `Is[float64]`), `CastBox[T](any) Box[T]`, `CastString(any) string`, `IsNumber(any)`, `Number_doubleValue(any)`, `_intValue`, `_longValue`.
- `NewObject() *Object`. Enum: embed `jrt.Enum`, `Enum: jrt.NewEnum("NAME", ordinal)`; gives Name(), Ordinal(), ToString(), HashCode(), Compare works.
- Arrays: `NewArray[T](n int32)`, `Array_clone(a)`, `*Idx(a, i)` = element with Java's exact exception text. Plain Go indexing is right too: `Caught` turns Go's panic into the same exception (only a negative index loses "for length n").

## Casts and int ops (casts.go), all inline
`D2I D2L D2C D2S D2B F2I F2L F2C`, `Mod_double(a, b)` (% on doubles), `Mod_float`, `Shl_int Shr_int Ushr_int Shl_long Shr_long Ushr_long`. int + - * / % are Go's own (wrap, `/ by zero` through Caught).
**Macs (arm64):** Go fuses `a*b + c` into one rounding there, also across statements (`t := a*b; r := t + c`) and through inlined calls. So every float product that isn't itself inside a `*` or `/` must be written
`float64(a*b)` (float32: `float32(a*b)`); free on amd64. Check: `GOOS=darwin GOARCH=arm64 go build -gcflags=-S <pkg>` shows no FMADD/FMSUB/FNMADD/FNMSUB (`TestNoFusedMultiplyAdd` does it for jrt).

## Exceptions (throwable.go)
- One struct `Throwable{Class *ThrowableClass; Message string; Cause *Throwable; Self any}`. `IOException`, `IllegalArgumentException`, ... are aliases of it, their identity is `jrt.IOException_class`.
- throw: `jrt.Throw(e)` (panics with `*jrt.Throwable`). `jrt.ThrowNew(class, msg)`.
- catch: `t := jrt.Caught(recover())` -> nil, or a *Throwable (Go's own panics converted). `t.Is(jrt.IOException_class)`; nothing matches: `panic(t)`.
- our own class: `type X struct { jrt.Throwable; ... }`, `var X_class = jrt.NewThrowableClass("org.x.A$X", jrt.RuntimeException_class)`; `super(msg)` = `x.Throwable.Init(x, X_class, msg, nil)`;
  in a catch `x := t.Self.(*X)`. `jrt.Throw(x)` works (embedding gives AsThrowable).
- Constructors for every class: `NewX_String(m)`, `NewX_String_Throwable(m, cause)`, `NewX_Throwable(cause)`, `NewX()`; and the table's plain `NewIOException(m)`, `NewIllegalArgumentException(m)`,
  `NewRuntimeException(m)`, `NewAssertionError(detail any)`. Methods: GetMessage, GetCause, ToString, PrintStackTrace(out), StackTrace() string, GetStackTrace.
- It is a Go `error` too (`errors.Is(err, jrt.IOException_class)` works).

## Text
- concat: `Str(s)` (null -> "null"), `Str_double Str_float Str_int Str_long Str_char Str_boolean`, `Str_Object(any)` = `ToString`. Go's `+` joins them.
- `String_format_String_Array(f, args...)`, `String_format_Locale_String_Array(l, f, args...)`, `String_join_CharSequence_Iterable(sep, listOrSet)`, `NewString(bytes, charset)`, `String_getBytes(s, charset)`.
- charAt, length and substring in a loop over a long string are O(1) each (string_index.go remembers long strings by address): never hand a string that aliases a buffer you still change to a `String_` function.
- Regex: own backtracking engine with Java's node order. Not ported (throws UnsupportedOperationException, never a wrong match): `\X`, `\b{g}`, `\N{..}`, `(?U)`, `(?c)`, `\p{In..}`, `\p{x=y}`. `%t` dates in format neither.
- `StringBuilder`: table names. `AppendDouble([]byte, float64) []byte` = Double.toString without a string.
- `System_out` (`*PrintStream`) is buffered: `FlushOut()`; `System_exit` flushes. A PrintStream writes to anything with `Write(b []byte, off, n int32)`, `NewPrintStream_Writer(io.Writer)` to a Go writer.
  `CaptureOut(w io.Writer, f)`: what f and the goroutines it starts print goes to w (others don't, so parallel tests don't mix).

## Math
`Math_*` = StrictMath bit for bit; `FastMath_atan2`, `FastMath_sqrt` = commons-math3 3.6.1; `Random`, `SplittableRandom` = the JDK's streams (not locked: one per goroutine). No allocation.
Proof: `math_java_test.go` + `testdata/MathProbe.java` (how to make a longer run or see a mismatch is in their first lines).
