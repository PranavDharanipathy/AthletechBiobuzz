package jrt

import (
	"bufio"
	"bytes"
	"fmt"
	"math"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"

	"biobuzz/internal/proc"
)

// the same cases as testdata/MathProbe.java, compared by hash with what JDK 25 gave (testdata/math.java.txt).
// JRT_MATHPROBE=<classpath with MathProbe and commons-math3>: a mismatch prints the first bad cases next to Java's.
// JRT_MATHREF=<file>: compare with another hash file (a longer run).

type probeRand struct{ s uint64 }

func (p *probeRand) r() uint64      { p.s += goldenGamma; return mix64(p.s) }
func (p *probeRand) pick(n int) int { return int((p.r() >> 1) % uint64(n)) }
func (p *probeRand) unit() float64  { return float64(p.r()>>11) * (1.0 / (1 << 53)) }

func seedProbe(suite string, i int64) *probeRand {
	return &probeRand{mix64(uint64(i)*goldenGamma + uint64(int64(String_hashCode(suite))))}
}

func p2(e int) float64 { return math.Ldexp(1, e) }

var probeEdges = []float64{0, math.Copysign(0, -1), 1, -1, 0.5, -0.5, 2, 3, math.Pi, math.Pi / 2, math.Pi / 4, 2.356194490192345, -math.Pi, 4.9e-324, Double_MIN_NORMAL, math.MaxFloat64,
	math.Inf(1), math.Inf(-1), math.NaN(), 1e-8, p2(-27), p2(-28), p2(-29), p2(-54), p2(-55), 0.6931471805599453, 0.34657359027997264, 1.0397207708399179, 22, 709.782712893384,
	745.1332191019411, -745.1332191019411, -708.3964185322641, 38.816242111356935, p2(52), p2(53), p2(63), p2(31), p2(32), 1e16, 1e22, 1e23, 1.4142135623730951, 0.4375, 0.6875, 1.1875, 2.4375, 0.41421356237309503,
	-0.2928932188134524, 1e300, 1e-300, p2(500), p2(-500), p2(-1000), p2(1000), 0.67434, 0.975, 0.3, 0.78125, 647099.3291652855, 1.1102230246251565e-16, p2(66), p2(-1022), 90, 180, 360, 9.5, 2.5, 0.05, 4.35}

func (p *probeRand) num() float64 {
	switch p.pick(10) {
	case 0:
		return math.Float64frombits(p.r())
	case 1:
		return p.unit()*20 - 10
	case 2:
		return p.unit()*2000 - 1000
	case 3:
		return p.unit()*2 - 1
	case 4:
		q := math.Pi / 4
		return p.near(float64(p.pick(4001)-2000) * q)
	case 5:
		return p.near(probeEdges[p.pick(len(probeEdges))])
	case 6:
		b := p.r() & 0x800fffffffffffff
		return math.Float64frombits(b | uint64(1023-30+p.pick(61))<<52)
	case 7:
		return float64(p.pick(2000001)-1000000) / 100.0
	case 8:
		return float64(p.pick(20001)-10000) / 8.0
	}
	a := float64(p.pick(2000001) - 1000000)
	return a * []float64{1e-6, 1e-5, 1e-4, 1e-3, 1e-2, 1e-1, 1, 10, 100}[p.pick(9)]
}

func (p *probeRand) near(x float64) float64 {
	d := p.pick(7) - 3
	if x == 0 || x != x || math.IsInf(x, 0) {
		return x
	}
	return math.Float64frombits(math.Float64bits(x) + uint64(int64(d)))
}

func probeBits(f func(float64) float64) func(float64) int64 {
	return func(x float64) int64 { return Double_doubleToLongBits(f(x)) }
}

func floatBits(x float32) int64 {
	if x != x {
		return 0x7fc00000
	}
	return int64(int32(math.Float32bits(x)))
}

var probeUnary = map[string]func(float64) int64{
	"sin": probeBits(Math_sin), "cos": probeBits(Math_cos), "tan": probeBits(Math_tan), "asin": probeBits(Math_asin), "acos": probeBits(Math_acos), "atan": probeBits(Math_atan),
	"exp": probeBits(Math_exp), "expm1": probeBits(Math_expm1), "log": probeBits(Math_log), "log1p": probeBits(Math_log1p), "log10": probeBits(Math_log10),
	"sinh": probeBits(Math_sinh), "cosh": probeBits(Math_cosh), "tanh": probeBits(Math_tanh), "cbrt": probeBits(Math_cbrt), "sqrt": probeBits(Math_sqrt), "rint": probeBits(Math_rint),
	"floor": probeBits(Math_floor), "ceil": probeBits(Math_ceil), "round": Math_round, "signum": probeBits(Math_signum), "abs": probeBits(Math_abs_double),
	"toRadians": probeBits(Math_toRadians), "toDegrees": probeBits(Math_toDegrees), "ulp": probeBits(Math_ulp),
	"d2i": func(x float64) int64 { return int64(D2I(x)) }, "d2l": D2L, "d2c": func(x float64) int64 { return int64(D2C(x)) }, "d2s": func(x float64) int64 { return int64(D2S(x)) },
	"d2b": func(x float64) int64 { return int64(int8(D2B(x))) }, "d2f": func(x float64) int64 { return floatBits(float32(x)) }, "f2i": func(x float64) int64 { return int64(F2I(float32(x))) },
	"roundf": func(x float64) int64 { return int64(Math_round_float(float32(x))) }, "hash": func(x float64) int64 { return int64(Double_hashCode(x)) }, "bits": Double_doubleToLongBits,
	"fsqrt": probeBits(FastMath_sqrt),
}

func probeBits2(f func(a, b float64) float64) func(a, b float64) int64 {
	return func(a, b float64) int64 { return Double_doubleToLongBits(f(a, b)) }
}

var probeBinary = map[string]func(a, b float64) int64{
	"atan2": probeBits2(Math_atan2), "pow": probeBits2(Math_pow), "hypot": probeBits2(Math_hypot), "rem": probeBits2(Math_IEEEremainder), "mod": probeBits2(Mod_double),
	"max": probeBits2(Math_max_double_double), "min": probeBits2(Math_min_double_double), "copySign": probeBits2(copySignStrict), "fatan2": probeBits2(FastMath_atan2),
	"scalb":   func(a, b float64) int64 { return Double_doubleToLongBits(Math_scalb(a, D2I(b)%2200)) },
	"compare": func(a, b float64) int64 { return int64(Double_compare(a, b)) },
	"modf":    func(a, b float64) int64 { return floatBits(Mod_float(float32(a), float32(b))) },
}

// StrictMath.copySign takes a NaN sign as positive; Math.copySign (ours) takes its bit, which nothing can see but this
func copySignStrict(a, b float64) float64 {
	if b != b {
		b = 1
	}
	return Math_copySign(a, b)
}

func probeCase(suite string) func(i int64) int64 {
	if f := probeUnary[suite]; f != nil {
		return func(i int64) int64 { return f(seedProbe(suite, i).num()) }
	}
	f := probeBinary[suite]
	return func(i int64) int64 {
		p := seedProbe(suite, i)
		x := p.num()
		var y float64
		switch p.pick(6) {
		case 0:
			y = float64(p.pick(41) - 20)
		case 1:
			y = p.near(x)
		case 2:
			y = float64(p.pick(41)-20) / 2.0
		case 3:
			u := p.unit()*4 - 2
			y = x * u
		default:
			y = p.num()
		}
		return f(x, y)
	}
}

type hashLine struct {
	suite    string
	chunk, n int64
	hash     string
}

func readHashes(t *testing.T) (out [][]hashLine) {
	name := "testdata/math.java.txt"
	if f := os.Getenv("JRT_MATHREF"); f != "" {
		name = f
	}
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	for s := bufio.NewScanner(bytes.NewReader(b)); s.Scan(); {
		f := strings.Fields(s.Text())
		c, _ := strconv.ParseInt(f[1], 10, 64)
		n, _ := strconv.ParseInt(f[2], 10, 64)
		h := hashLine{f[0], c, n, f[3]}
		if k := len(out); k == 0 || out[k-1][0].suite != h.suite {
			out = append(out, nil)
		}
		out[len(out)-1] = append(out[len(out)-1], h)
	}
	return out
}

func probeText(suite string, i int64) (r string) {
	defer func() {
		if t := Caught(recover()); t != nil {
			r = t.ToString()
		}
	}()
	return textSuites[suite](seedProbe(suite, i))
}

func TestAgainstJava(t *testing.T) {
	for _, suite := range readHashes(t) {
		name := suite[0].suite
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var number func(int64) int64
			if textSuites[name] == nil {
				number = probeCase(name)
			}
			for _, l := range suite {
				h := uint64(0)
				for i := l.chunk * l.n; i < (l.chunk+1)*l.n; i++ {
					if number != nil {
						h = (h^uint64(number(i)))*0x100000001b3 + h>>29
						continue
					}
					for _, c := range toUTF16(probeText(name, i)) {
						h = (h^uint64(c))*0x100000001b3 + h>>29
					}
					h = (h ^ 0xffff) * 0x100000001b3
				}
				if g := strconv.FormatUint(h, 16); g != l.hash {
					t.Errorf("cases %d..%d differ from Java\n%s", l.chunk*l.n, (l.chunk+1)*l.n, probeDiff(name, l.chunk*l.n, (l.chunk+1)*l.n))
					return
				}
			}
		})
	}
}

func visible(s string) string {
	b := ""
	for _, c := range toUTF16(s) {
		if c >= 32 && c < 127 && c != '\\' {
			b += string(rune(c))
		} else {
			b += fmt.Sprintf(`\u%04x`, c)
		}
	}
	return b
}

func probeDiff(name string, from, to int64) string {
	cp := os.Getenv("JRT_MATHPROBE")
	if cp == "" {
		return "set JRT_MATHPROBE to see which"
	}
	c := proc.Command("java", "-cp", cp, "MathProbe", "dump", name, fmt.Sprint(from), fmt.Sprint(to))
	b, err := c.Output()
	if err != nil {
		if e, ok := err.(*exec.ExitError); ok {
			return string(e.Stderr)
		}
		return err.Error()
	}
	out, bad := "", 0
	for k, want := range strings.Split(strings.TrimSuffix(string(b), "\n"), "\n") {
		i := from + int64(k)
		var got string
		if textSuites[name] != nil {
			got = visible(probeText(name, i))
		} else {
			got = strconv.FormatUint(uint64(probeCase(name)(i)), 16)
		}
		if got != want {
			if bad++; bad <= 12 {
				out += fmt.Sprintf("  %d\n    java %s\n    go   %s\n", i, want, got)
				if textSuites[name] == nil {
					out += fmt.Sprintf("    x = %v\n", seedProbe(name, i).num())
				}
			}
		}
	}
	return fmt.Sprintf("%d differ\n%s", bad, out)
}
