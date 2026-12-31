# Java -> Go translator

`J2G` reads Java through javac's own trees (types, overloads and constants are the compiler's) and writes Go that calls `biobuzz/jrt` for the JDK.
The robot's classes go through it on every cycle, so the Go tests always run the robot's real code. `Sim` and its tests went through it once; the Go is their source now.

```
java J2G --cp <jars> --out <dir> --pkg <package> --src <files, folders, lists.txt> [--import <go package>=<manifest.json>] [--readable] [--tests] [--no-gofmt] [--gofmt <exe>] [--jdk <jdk-go.tsv>]
```

| File | Does |
|---|---|
| `J2G` | arguments, javac, files, manifest (only changed files are written, stale ones go) |
| `Model` | Go types and names, JDK names from `jdk-go.tsv` |
| `Fx` | what an expression or method reads and writes, for the order of evaluation |
| `Nulls` | what can never be null |
| `Ex` | one translated expression, constants the way Go's compiler folds them |
| `Exprs`, `Fn` | expressions, statements |
| `Family` | classes that extend each other, abstract and local ones: what is overridden, what a local class takes along |
| `Unit`, `Tests`, `Helpers` | classes and comments, JUnit classes, small Go helpers + `robot.Vars` |
| `robot-files.txt` | the robot classes to translate |

- A robot class the sims need: add it to `robot-files.txt`. It can't call hardware beyond the stand-ins in `stubs`.
- "can't translate ..." names the Java line. Not supported: extending a JDK class (exceptions can), type parameters on a class that is abstract, local or extended, an override
  that returns another type, `return` out of `finally`, a `break` out of a labelled block, `->` cases. `synchronized` is dropped with a warning.
- `class B extends A`: B holds an A as `Super`, `Its` points at the whole object. A method somebody overrides is `Foo` (goes through `Its`) and `Own_Foo` (the class's own body).
  `NewB` makes one, `Init_` is the constructor, in Java's order: fields still 0 when A's constructor calls B's method. A pointer to the A part: `b.As_A()`, back: `B_of(a)`.
- A static JDK method, class or constructor jrt doesn't have stops the translation at its Java line, a method on an object is a Go compile error: add it to `go/jrt` under the name asked for. On a List, Map, Set, Entry, Optional, box
  or Stream that's a function (`l.sort(c)` = `jrt.List_sort(l, c)`); the few that are methods are in `Model.METHODS` (why: `go/jrt/COLLECTIONS.md`).
- Without `--readable`: no comments, so a comment edit changes no Go. With it: comments and blank lines are kept.
- Go runs calls left to right but plain reads whenever it likes. Where a later operand changes what an earlier one read, the earlier one gets a temporary (`v`, `v2`).
- Constants: Go folds exactly, Java rounds every step. Every constant expression is checked both ways and written as the rounded number when they differ.
- A null array and an empty one look the same in Go: indexing null gives ArrayIndexOutOfBounds instead of NullPointerException, `.length` gives 0.
- Static blocks: the fields they fill come out of one function. If the block reads files it runs at the class's first use, as in Java.
- `robot.Shared` (`vars.go`): the statics the robot's own methods change or hand on. Tests that run things at once go one by one when a new name shows up there.
- Go on arm64 (Macs) fuses `a*b + c` into one rounding. bb builds there with `-gcflags=all=-d=fmahash=qn` (`internal/cycle/build/golang.go`); a go command by hand needs it too, or the last bits differ.
- `testdata/`: Java written to break it. After changing the translator: `go test ./translate` runs it in both, same bytes or it fails.
