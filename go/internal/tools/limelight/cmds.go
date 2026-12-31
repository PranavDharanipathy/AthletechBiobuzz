package limelight

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
	"strings"
	"time"

	. "biobuzz/internal/tools/matchreview/pyfmt"
)

const maxSweep = 100000

func sleep(ctx context.Context, seconds float64) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(time.Duration(max(seconds, 0) * float64(time.Second))):
		return nil
	}
}

func num(v any, digits int) string {
	f, ok := Num(v)
	if !ok {
		return "-"
	}
	return F("%."+strconv.Itoa(digits)+"f", f)
}

func isOne(v any) bool {
	if _, text := v.(string); text {
		return false
	}
	f, ok := Num(v)
	return ok && f == 1
}

func length(v any) (int, error) {
	switch x := v.(type) {
	case nil:
		return 0, nil
	case []any:
		return len(x), nil
	case *Obj:
		return len(x.Keys), nil
	case string:
		return len([]rune(x)), nil
	}
	if !Truthy(v) {
		return 0, nil
	}
	return 0, fmt.Errorf("the Limelight sent %s where a list belongs", Repr(v))
}

// latency is (cl or 0) + (tl or 0), int if both are
func latency(r *Obj) (any, error) {
	whole, sum, isInt := int64(0), 0.0, true
	for _, k := range []string{"cl", "tl"} {
		v := r.Get(k)
		if !Truthy(v) {
			continue
		}
		f, ok := Num(v)
		if _, text := v.(string); text || !ok {
			return nil, fmt.Errorf("the Limelight sent %s as %s", Repr(v), k)
		}
		switch x := v.(type) {
		case int64:
			whole += x
		case bool:
			whole++
		default:
			isInt = false
		}
		sum += f
	}
	if isInt {
		return whole, nil
	}
	return sum, nil
}

func python(r *Obj, digits, most int) (string, error) {
	v := r.Get("PythonOut")
	if !Truthy(v) {
		return "", nil
	}
	a, ok := v.([]any)
	if !ok {
		return "", fmt.Errorf("the Limelight sent %s as PythonOut", Repr(v))
	}
	if most > 0 && len(a) > most {
		a = a[:most]
	}
	p := make([]string, len(a))
	for i, x := range a {
		p[i] = num(x, digits)
	}
	return strings.Join(p, " "), nil
}

func or(o *Obj, k, def string) string {
	if !o.Has(k) {
		return def
	}
	return Str(o.Get(k))
}

func summary(r *Obj, s any) (string, error) {
	lat, err := latency(r)
	if err != nil {
		return "", err
	}
	valid := "none "
	if isOne(r.Get("v")) {
		valid = "valid"
	}
	parts := []string{
		"p" + or(r, "pID", "?"),
		valid,
		fmt.Sprintf("tx %7s", num(r.Get("tx"), 2)),
		fmt.Sprintf("ty %7s", num(r.Get("ty"), 2)),
		fmt.Sprintf("ta %6s", num(r.Get("ta"), 3)),
		fmt.Sprintf("lat %5s ms", num(lat, 1)),
	}
	for _, k := range [][2]string{{"Retro", "color"}, {"Fiducial", "tags"}, {"Detector", "det"}} {
		if v := r.Get(k[0]); Truthy(v) {
			n, err := length(v)
			if err != nil {
				return "", err
			}
			parts = append(parts, fmt.Sprintf("%s %d", k[1], n))
		}
	}
	if v := r.Get("Detector"); Truthy(v) {
		det, ok := v.([]any)
		var best *Obj
		top := 0.0
		for _, x := range det {
			d, isObj := x.(*Obj)
			c, isNum := 0.0, true
			if d.Has("conf") {
				c, isNum = Num(d.Get("conf"))
			}
			if !isObj || !isNum {
				ok = false
				break
			}
			if best == nil || c > top {
				best, top = d, c
			}
		}
		if !ok || best == nil {
			return "", fmt.Errorf("the Limelight sent a Detector list this can't read")
		}
		parts = append(parts, or(best, "class", "?")+" "+F("%.2f", top))
	}
	if o, ok := s.(*Obj); ok && len(o.Keys) > 0 {
		parts = append(parts, num(o.Get("fps"), 0)+" fps", num(o.Get("temp"), 0)+" C")
	}
	py, err := python(r, 2, 8)
	if err != nil {
		return "", err
	}
	if Truthy(r.Get("PythonOut")) {
		parts = append(parts, "py "+py)
	}
	return strings.Join(parts, "  "), nil
}

// fit is s[:n].ljust(n)
func fit(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s + strings.Repeat(" ", n-len(r))
}

func dumps(e env, v any) { fmt.Fprintln(e.out, Dumps(v, 1, false)) }

func cmdFind(e env, a Values) error {
	list := hosts
	if h := a.Str("host"); h != "" {
		list = []string{h}
	}
	found := ""
	for i, c := range probe(e.ctx(), list) {
		ok := <-c
		state := "-"
		if ok {
			state = "answers"
			if found == "" {
				found = list[i]
			}
		}
		fmt.Fprintf(e.out, "%-16s %s\n", list[i], state)
	}
	if found == "" {
		return nil
	}
	s, err := newCamera(e.ctx(), found, 3).status()
	if err != nil {
		return err
	}
	dumps(e, s)
	return nil
}

func show(path string) func(env, Values) error {
	return func(e env, a Values) error {
		ll, err := connect(e, a)
		if err != nil {
			return err
		}
		v, err := ll.get(path)
		if err != nil {
			return err
		}
		dumps(e, v)
		return nil
	}
}

var (
	cmdStatus = show("/status")
	cmdSnaps  = show("/snapshotmanifest")
)

func cmdResults(e env, a Values) error {
	ll, err := connect(e, a)
	if err != nil {
		return err
	}
	r, err := ll.results()
	if err != nil {
		return err
	}
	if a.Bool("raw") {
		dumps(e, r)
		return nil
	}
	s, err := ll.status()
	if err != nil {
		return err
	}
	line, err := summary(r, s)
	if err != nil {
		return err
	}
	fmt.Fprintln(e.out, line)
	return nil
}

func cmdWatch(e env, a Values) error {
	ll, err := connect(e, a)
	if err != nil {
		return err
	}
	period := 1.0 / max(a.Float("hz"), 0.5)
	var status any
	var last time.Time
	defer fmt.Fprintln(e.out)
	for {
		now := time.Now()
		if now.Sub(last) > time.Second {
			if status, err = ll.status(); err != nil {
				return stopped(err)
			}
			last = now
		}
		r, err := ll.results()
		if err != nil {
			return stopped(err)
		}
		line, err := summary(r, status)
		if err != nil {
			return err
		}
		io.WriteString(e.out, "\r"+fit(line, 180))
		if err := sleep(e.ctx(), period-time.Since(now).Seconds()); err != nil {
			return stopped(err)
		}
	}
}

// stopped: Ctrl-C is how watch ends, not an error
func stopped(err error) error {
	if errors.Is(err, context.Canceled) {
		return nil
	}
	return err
}

func cmdSwitch(e env, a Values) error {
	ll, err := connect(e, a)
	if err != nil {
		return err
	}
	want := a.Int("index")
	if err := ll.post("/pipeline-switch?index="+strconv.Itoa(want), nil, ""); err != nil {
		return err
	}
	for range 20 {
		i, err := ll.currentIndex()
		if err != nil {
			return err
		}
		if i == want {
			fmt.Fprintf(e.out, "on pipeline %d\n", want)
			return nil
		}
		if err := sleep(e.ctx(), 0.1); err != nil {
			return err
		}
	}
	i, err := ll.currentIndex()
	if err != nil {
		return err
	}
	fmt.Fprintf(e.out, "switch sent, camera still reports pipeline %d\n", i)
	return nil
}

func cmdGet(e env, a Values) error {
	ll, err := connect(e, a)
	if err != nil {
		return err
	}
	index, given := a["index"].(int)
	if !given {
		if index, err = ll.currentIndex(); err != nil {
			return err
		}
	}
	v, err := ll.pipeline(index)
	if err != nil {
		return err
	}
	p, ok := v.(*Obj)
	if !ok {
		fmt.Fprintln(e.out, Str(v))
		return nil
	}
	fmt.Fprintf(e.out, "pipeline %d\n", index)
	filter := strings.ToLower(a.Str("filter"))
	for _, k := range sorted(p.Keys) {
		if !strings.Contains(strings.ToLower(k), filter) {
			continue
		}
		text := Dumps(p.M[k], -1, false)
		if len(text) >= 100 {
			text = text[:97] + "..."
		}
		fmt.Fprintf(e.out, "  %-32s %s\n", k, text)
	}
	return nil
}

func cmdSet(e env, a Values) error {
	ll, err := connect(e, a)
	if err != nil {
		return err
	}
	settings := NewObj()
	for _, pair := range a.Strs("pairs") {
		k, v, ok := strings.Cut(pair, "=")
		if !ok {
			return fmt.Errorf("expected key=value, got %s", pair)
		}
		x, err := Loads(v)
		if err != nil {
			x = v
		}
		settings.Set(k, x)
	}
	save := a.Bool("save")
	if err := ll.update(settings, save); err != nil {
		return err
	}
	how := "live (not saved) "
	if save {
		how = "saved "
	}
	fmt.Fprintln(e.out, how+Dumps(settings, -1, false))
	return nil
}

func sample(ctx context.Context, ll *camera, n int) ([]*Obj, error) {
	var rows []*Obj
	for range n {
		r, err := ll.results()
		if err != nil {
			return nil, err
		}
		rows = append(rows, r)
		if err := sleep(ctx, 0.05); err != nil {
			return nil, err
		}
	}
	return rows, nil
}

func stats(rows []*Obj) (*Obj, error) {
	var valid []*Obj
	for _, r := range rows {
		if isOne(r.Get("v")) {
			valid = append(valid, r)
		}
	}
	out := NewObj("valid", float64(len(valid))/float64(max(len(rows), 1)))
	for _, key := range []string{"tx", "ty", "ta"} {
		var vals []float64
		for _, r := range valid {
			f, ok := 0.0, true
			if r.Has(key) {
				f, ok = Num(r.Get(key))
			}
			if !ok {
				return nil, fmt.Errorf("the Limelight sent %s as %s", Repr(r.Get(key)), key)
			}
			vals = append(vals, f)
		}
		if len(vals) == 0 {
			continue
		}
		mean := 0.0
		for _, v := range vals {
			mean += v
		}
		mean /= float64(len(vals))
		sq := 0.0
		for _, v := range vals {
			sq += float64((v - mean) * (v - mean))
		}
		out.Set(key, mean)
		out.Set(key+"_sd", math.Sqrt(sq/float64(len(vals))))
	}
	return out, nil
}

func cmdSweep(e env, a Values) (err error) {
	ll, err := connect(e, a)
	if err != nil {
		return err
	}
	index, err := ll.currentIndex()
	if err != nil {
		return err
	}
	before, err := ll.pipeline(index)
	if err != nil {
		return err
	}
	key := a.Str("key")
	p, _ := before.(*Obj)
	original := p.Get(key)
	if original == nil {
		fmt.Fprintf(e.out, "warning: %s not in pipeline %d settings (run `get`), sweeping anyway\n", key, index)
	}
	start, stop, step := a.Float("start"), a.Float("stop"), a.Float("step")
	var values []float64
	for v := start; step > 0 && v <= stop+1e-9 || step < 0 && v >= stop-1e-9; v += step {
		r, _ := strconv.ParseFloat(strconv.FormatFloat(v, 'f', 6, 64), 64)
		values = append(values, r)
		if len(values) > maxSweep {
			return fmt.Errorf("more than %d sweep values", maxSweep)
		}
	}
	fmt.Fprintf(e.out, "%-10s %6s %8s %7s %8s %7s %8s\n", key, "valid", "tx", "tx_sd", "ty", "ty_sd", "ta")
	ctx := e.ctx()
	if original != nil {
		defer func() {
			// also after Ctrl-C
			back := newCamera(context.Background(), ll.host, a.Float("timeout"))
			if failed := back.update(NewObj(key, original), false); failed != nil {
				err = errors.Join(err, fmt.Errorf("NOT restored %s = %s: %w", key, Dumps(original, -1, false), failed))
				return
			}
			fmt.Fprintf(e.out, "restored %s = %s (live, not saved)\n", key, Dumps(original, -1, false))
		}()
	}
	for _, v := range values {
		var x any = v
		if v == math.Trunc(v) && math.Abs(v) < 1e18 {
			x = int64(v)
		}
		if err := ll.update(NewObj(key, x), false); err != nil {
			return err
		}
		if err := sleep(ctx, a.Float("settle")); err != nil {
			return err
		}
		rows, err := sample(ctx, ll, a.Int("samples"))
		if err != nil {
			return err
		}
		s, err := stats(rows)
		if err != nil {
			return err
		}
		valid, _ := Num(s.Get("valid"))
		fmt.Fprintf(e.out, "%-10s %5.0f%% %8s %7s %8s %7s %8s\n", F("%.6g", v), 100*valid, num(s.Get("tx"), 2), num(s.Get("tx_sd"), 2),
			num(s.Get("ty"), 2), num(s.Get("ty_sd"), 2), num(s.Get("ta"), 3))
	}
	return nil
}

func cell(v any) string {
	if v == nil {
		return ""
	}
	return Str(v)
}

func cmdRecord(e env, a Values) error {
	seconds, hz := a.Float("seconds"), a.Float("hz")
	if !(hz > 0) {
		return fmt.Errorf("--hz must be above 0")
	}
	ll, err := connect(e, a)
	if err != nil {
		return err
	}
	out := e.outDir()
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	path := a.Str("out")
	if path == "" {
		path = join(out, "limelight_record_"+stamp()+".csv")
	}
	fmt.Fprintf(e.out, "recording %s s, move the target around now\n", F("%.0f", seconds))
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	w := bufio.NewWriter(f)
	defer w.Flush()
	line := func(fields ...string) {
		var b strings.Builder
		CSVRow(&b, fields...)
		w.WriteString(b.String())
	}
	line("t", "pipeline", "valid", "tx", "ty", "ta", "latency_ms", "blobs", "tags", "detections", "python")
	ctx := e.ctx()
	var rows []*Obj
	for t0 := time.Now(); time.Since(t0).Seconds() < seconds; {
		r, err := ll.results()
		if err != nil {
			return err
		}
		rows = append(rows, r)
		lat, err := latency(r)
		if err != nil {
			return err
		}
		var counts [3]int
		for i, k := range []string{"Retro", "Fiducial", "Detector"} {
			if counts[i], err = length(r.Get(k)); err != nil {
				return err
			}
		}
		py, err := python(r, 3, 0)
		if err != nil {
			return err
		}
		line(F("%.3f", time.Since(t0).Seconds()), cell(r.Get("pID")), cell(r.Get("v")), cell(r.Get("tx")), cell(r.Get("ty")), cell(r.Get("ta")),
			cell(lat), strconv.Itoa(counts[0]), strconv.Itoa(counts[1]), strconv.Itoa(counts[2]), py)
		s, err := summary(r, nil)
		if err != nil {
			return err
		}
		io.WriteString(e.out, "\r"+fit(s, 150))
		if err := sleep(ctx, 1/hz); err != nil {
			return err
		}
	}
	if err := errors.Join(w.Flush(), f.Close()); err != nil {
		return err
	}
	fmt.Fprintln(e.out)
	s, err := stats(rows)
	if err != nil {
		return err
	}
	valid, _ := Num(s.Get("valid"))
	fmt.Fprintf(e.out, "%d samples -> %s\n", len(rows), path)
	fmt.Fprintf(e.out, "valid %.0f%%  tx %s (sd %s)  ty %s (sd %s)  ta %s\n", 100*valid, num(s.Get("tx"), 2), num(s.Get("tx_sd"), 2),
		num(s.Get("ty"), 2), num(s.Get("ty_sd"), 2), num(s.Get("ta"), 3))
	drops, run := 0, 0
	for _, r := range rows {
		if isOne(r.Get("v")) {
			run = 0
			continue
		}
		if run++; run == 1 {
			drops++
		}
	}
	fmt.Fprintf(e.out, "target lost %d time(s)\n", drops)
	return nil
}

func cmdInputs(e env, a Values) error {
	ll, err := connect(e, a)
	if err != nil {
		return err
	}
	values, _ := a["values"].([]any)
	if err := ll.post("/update-pythoninputs", []byte(Dumps(values, -1, false)), ""); err != nil {
		return err
	}
	fmt.Fprintf(e.out, "llrobot = %s\n", Repr(values))
	return nil
}

// quote is urllib.request.quote: unreserved and / stay
func quote(s string) string {
	var b strings.Builder
	for _, c := range []byte(s) {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte("_.-~/", c) >= 0 {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

func cmdSnap(e env, a Values) error {
	ll, err := connect(e, a)
	if err != nil {
		return err
	}
	if err := ll.post("/capture-snapshot?snapname="+quote(a.Str("name")), nil, ""); err != nil {
		return err
	}
	fmt.Fprintln(e.out, "snapshot "+a.Str("name"))
	return nil
}

func cmdUrls(e env, a Values) error {
	ll, err := connect(e, a)
	if err != nil {
		return err
	}
	fmt.Fprintf(e.out, "web UI   http://%s:5801\n", ll.host)
	fmt.Fprintf(e.out, "stream   http://%s:5800\n", ll.host)
	fmt.Fprintf(e.out, "REST     http://%s:%d/results\n", ll.host, restPort)
	return nil
}
