package testguard

import (
	"bufio"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"os"

	"biobuzz/internal/cli"
	"biobuzz/internal/repo"
	"biobuzz/internal/tools/testguard/ngit"
	"biobuzz/internal/tools/testguard/pytext"
)

func init() {
	cli.Register("guard", "test integrity: every weakened or removed test needs a TEST_LEDGER.md entry", Run)
}

const help = `Finds every way a test change could make a test easier to pass, against a base commit, and demands a TEST_LEDGER.md entry for
each one (TESTING.md). Java: Sim/src/test, TeamCode/src/test. Go: every _test.go and testdata folder under go/, all of go/simtest,
and jrt's JUnit (junit.go, junit_assert.go).

  bb guard                 check the working tree against HEAD (exit 1 if any finding has no ledger entry)
  bb guard --staged        check what is staged (the pre-commit hook)
  bb guard --base REV      check against another commit
  bb guard install-hook    install the git pre-commit hook

Findings (key -> what it means):
  PATH                         test file deleted, test data changed, a whole class ignored, a Go file's build tag or an import
                               pointed elsewhere, or it doesn't parse
  PATH::METHOD                 test removed, fewer asserts, an assert changed or removed (in Go with the ifs and loops around it), numbers
                               changed, a skip/catch/recover/early return added, or a field of the code under test set in an existing test
  PATH::helper:NAME            a shared helper/field of the test class changed (it moves every test that uses it), or something
                               that runs before every test was added (@Before, static block, init, TestMain), new files too
  go/simtest/known-failures.txt::TEST@HASH   a failing test was written down as known, or as failing with another message
A ledger entry "## KEY" with "approved: pending" is a warning (tell the user); no entry is an error. Only the user approves.
`

func Run(args []string) int {
	base, staged := "HEAD", false
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "install-hook" && i == 0:
			if err := installHook(); err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
			return 0
		case a == "-h" || a == "--help":
			fmt.Print(help)
			return 0
		case a == "--staged":
			staged = true
		case a == "--base" && i+1 < len(args):
			i++
			base = args[i]
		default:
			fmt.Fprintf(os.Stderr, "bb guard: what is %q? (--staged, --base REV, install-hook)\n", a)
			return 2
		}
	}
	errs, warns, err := judged(repo.Root(), base, staged)
	if err != nil { // a guard that couldn't look is not a pass
		fmt.Fprintf(os.Stderr, "test guard couldn't check: %v\n", err)
		return 1
	}
	out := bufio.NewWriter(os.Stdout)
	defer out.Flush()
	for _, w := range warns {
		fmt.Fprintln(out, "warn  "+w)
	}
	for _, e := range errs {
		fmt.Fprintln(out, "ERROR "+e)
	}
	fmt.Fprintf(out, "test guard: %d errors, %d warnings (TESTING.md)\n", len(errs), len(warns))
	if len(errs) > 0 {
		return 1
	}
	return 0
}

func judged(root, base string, staged bool) (errs, warns []string, err error) {
	r, err := ngit.Open(root)
	if err != nil {
		return nil, nil, err
	}
	defer r.Close()
	findings, err := Check(r, base, staged)
	if err != nil {
		return nil, nil, err
	}
	return Judge(r.Root, findings)
}

//go:embed pre-commit
var hook string

// the hook that ran tools/test_guard.py: replaced without asking
const pythonHook = "cf51ba4a4e7faa7e2bdc6d8196b9dfb02d17b5fd6cb861bde25baf362303d8cc"

func installHook() error {
	r, err := ngit.Open(repo.Root())
	if err != nil {
		return err
	}
	dir, err := r.HooksDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	dst := dir + "/pre-commit"
	mine := pytext.Universal([]byte(hook))
	there, err := pytext.Read(dst)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if h := sha256.Sum256([]byte(there)); err == nil && there != mine && hex.EncodeToString(h[:]) != pythonHook {
		return fmt.Errorf("%s exists and differs: merge it with go/internal/tools/testguard/pre-commit by hand", dst)
	}
	if err := os.WriteFile(dst, []byte(mine), 0o755); err != nil {
		return err
	}
	if err := os.Chmod(dst, 0o755); err != nil { // WriteFile keeps an old file's mode
		return err
	}
	fmt.Println("installed " + dst)
	return nil
}
