// Package matchreview is bb match-review (MATCH_REVIEW.md).
package matchreview

import (
	"embed"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"biobuzz/internal/cli"
	"biobuzz/internal/logdirs"
	. "biobuzz/internal/tools/matchreview/pyfmt"
)

//go:embed help/*.help
var helpFiles embed.FS

type env struct {
	out, err io.Writer
	root     string // "" = the repo
}

type errText string

func (e errText) Error() string { return string(e) }

func init() {
	cli.Register("match-review", "match video review: overlay OCR, match split, our logs on the video, FTCScout", func(args []string) int {
		return run(env{out: os.Stdout, err: os.Stderr}, args)
	})
}

func parser() *Parser {
	help := func(name string) string {
		b, err := helpFiles.ReadFile("help/" + name + ".help")
		if err != nil {
			panic(err)
		}
		return string(b)
	}
	sub := func(name string, args ...Arg) *Parser {
		return &Parser{Name: name, Prog: "bb match-review " + name, Help: help(name), Args: args}
	}
	name, k := Arg{Name: "name", Kind: 's'}, Arg{Name: "k", Kind: 'i'}
	t := Arg{Name: "t", Kind: 'f'}
	videoArg := Arg{Name: "--video", Kind: 'i', Default: 0}
	str := func(n string, required bool) Arg { return Arg{Name: n, Kind: 's', Required: required} }
	float := func(n string, def any) Arg { return Arg{Name: n, Kind: 'f', Default: def} }
	return &Parser{Name: "match_review", Prog: "bb match-review", Help: help("root"), Subs: []*Parser{
		sub("new", name, Arg{Name: "videos", Kind: 's', Nargs: '+'}, Arg{Name: "--team", Kind: 'i'}),
		sub("sheet", name, Arg{Name: "t0", Kind: 'f'}, Arg{Name: "t1", Kind: 'f'}, float("--every", 5.0), videoArg, str("--roi", false)),
		sub("audio", name, videoArg),
		sub("overlay", name, str("--timer", true), str("--red", true), str("--blue", true)),
		sub("glyphs", name, t, videoArg),
		sub("teach", name, t, Arg{Name: "labels", Kind: 's', Nargs: '+'}, videoArg),
		sub("read", name, float("--fps", 1.0), videoArg),
		sub("matches", name, videoArg, Arg{Name: "--auto", Kind: 'i', Default: 30}, Arg{Name: "--teleop", Kind: 'i', Default: 120}, float("--min-conf", 0.5)),
		sub("match", name, k, Arg{Name: "--video", Kind: 'i'}, float("--auto-start", nil), float("--teleop-start", nil), float("--end", nil),
			str("--auto-run", false), str("--teleop-run", false), str("--alliance", false), str("--label", false), float("--auto-lag", nil), float("--teleop-lag", nil)),
		sub("field", name, k, str("--corners", true)),
		sub("track", name, k, float("--every", 3.0)),
		sub("follow", name, k, t, str("--box", true), float("--to", nil), float("--fps", 5.0), Arg{Name: "--label", Kind: 's', Default: "robot"}),
		sub("timeline", name, k),
		sub("scout", name, Arg{Name: "event", Kind: 's'}, Arg{Name: "--season", Kind: 'i', Default: 2026}),
	}}
}

var commands = map[string]func(env, Values) error{
	"new": cmdNew, "sheet": cmdSheet, "audio": cmdAudio, "overlay": cmdOverlay, "glyphs": cmdGlyphs, "teach": cmdTeach, "read": cmdRead,
	"matches": cmdMatches, "match": cmdMatch, "field": cmdField, "track": cmdTrack, "follow": cmdFollow, "timeline": cmdTimeline, "scout": cmdScout,
}

func run(e env, args []string) int {
	cmd, a, code := parser().Parse(args, e.out, e.err)
	if code >= 0 {
		return code
	}
	if err := commands[cmd](e, a); err != nil {
		var said errText
		if errors.As(err, &said) {
			fmt.Fprintln(e.err, said)
		} else {
			fmt.Fprintln(e.err, "error:", err)
		}
		return 1
	}
	return 0
}

func (e env) folder(name string) string {
	root := filepath.FromSlash(e.root)
	if root == "" {
		root = logdirs.Root()
	}
	return filepath.Join(root, "tuning-data", "match-reviews", name)
}

type review struct {
	dir string
	o   *Obj
}

func (r *review) file(name string) string { return filepath.Join(r.dir, name) }

func writeFile(path, data string) error { return os.WriteFile(path, []byte(data), 0o644) }

func (e env) load(name string) (*review, error) {
	dir := e.folder(name)
	path := filepath.Join(dir, "review.json")
	if !logdirs.IsFile(path) {
		return nil, errText(fmt.Sprintf("no review %s: run new first", ReprString(name)))
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	v, err := Loads(string(data))
	o, ok := v.(*Obj)
	if err == nil && !ok {
		err = errText("it holds no review")
	}
	if err != nil {
		return nil, errText(fmt.Sprintf("%s is broken: %v", path, err))
	}
	return &review{dir, o}, nil
}

func (r *review) save() error {
	if err := os.MkdirAll(r.dir, 0o755); err != nil {
		return err
	}
	tmp := r.file("review.json.tmp")
	if err := WriteText(tmp, Dumps(r.o, 2, false)); err != nil {
		return err
	}
	return os.Rename(tmp, r.file("review.json"))
}

func box(text string) ([]float64, error) {
	parts := strings.Split(text, ",")
	var v []float64
	for _, p := range parts {
		f, ok := Num(p)
		if !ok || math.IsNaN(f) || math.IsInf(f, 0) {
			return nil, errText("box needs x,y,w,h")
		}
		v = append(v, f)
	}
	if len(v) != 4 {
		return nil, errText("box needs x,y,w,h")
	}
	return v, nil
}

func (r *review) video(k int) (video, error) {
	all, _ := r.o.Get("videos").([]any)
	if k < 0 || k >= len(all) {
		return video{}, errText("no video " + strconv.Itoa(k))
	}
	o, _ := all[k].(*Obj)
	return videoOf(o)
}

func (r *review) matches() *Obj {
	m, ok := r.o.Get("matches").(*Obj)
	if !ok {
		m = NewObj()
		r.o.Set("matches", m)
	}
	return m
}

func (r *review) match(k int) (*Obj, error) {
	m, ok := r.matches().Get(strconv.Itoa(k)).(*Obj)
	if !ok {
		return nil, errText(fmt.Sprintf("no match %d (matches / match)", k))
	}
	return m, nil
}

func need(m *Obj, key string) (float64, error) {
	f, ok := Num(m.Get(key))
	if !ok {
		return 0, errText("match has no " + key)
	}
	return f, nil
}

func opt(m *Obj, key string, def float64) float64 {
	if f, ok := Num(m.Get(key)); ok {
		return f
	}
	return def
}

func cmdNew(e env, a Values) error {
	paths := a.Strs("videos")
	videos := make([]any, len(paths))
	if err := parallel(len(paths), func(i int) error {
		v, err := probe(paths[i])
		videos[i] = v
		return err
	}); err != nil {
		return err
	}
	var team any
	if n, ok := a["team"].(int); ok {
		team = n
	}
	r := &review{e.folder(a.Str("name")), NewObj("team", team, "videos", videos, "overlay", NewObj(), "matches", NewObj())}
	if n, ok := team.(int); ok {
		r.o.Set("team", int64(n))
	}
	if err := r.save(); err != nil {
		return err
	}
	for k, x := range videos {
		v := x.(*Obj)
		fps, _ := Num(v.Get("fps"))
		duration, _ := Num(v.Get("duration"))
		fmt.Fprintf(e.out, "video %d: %sx%s %s fps %s s audio=%s\n", k, Str(v.Get("width")), Str(v.Get("height")), F("%.1f", fps), F("%.0f", duration), Str(v.Get("audio")))
	}
	return nil
}

// arange is numpy's: start + i * ((start+step)-start)
func arange(start, stop, step float64, most int) ([]float64, error) {
	n := math.Ceil((stop - start) / step)
	if step == 0 || math.IsNaN(n) {
		return nil, errText("the step must not be 0")
	}
	if n > 1e6 && most <= 0 {
		return nil, errText("too many steps")
	}
	count := int(math.Min(math.Max(n, 0), 1e6))
	if most > 0 {
		count = min(count, most)
	}
	delta := (start + step) - start
	out := make([]float64, count)
	for i := range out {
		if i == 0 {
			out[i] = start
		} else {
			out[i] = start + float64(float64(i)*delta)
		}
	}
	if count > 1 {
		out[1] = start + step
	}
	return out, nil
}

func cmdSheet(e env, a Values) error {
	r, err := e.load(a.Str("name"))
	if err != nil {
		return err
	}
	k, t0 := a.Int("video"), a.Float("t0")
	v, err := r.video(k)
	if err != nil {
		return err
	}
	times, err := arange(t0, a.Float("t1")+1e-6, a.Float("every"), 48)
	if err != nil {
		return err
	}
	if len(times) == 0 {
		return errText("no times between t0 and t1")
	}
	var roi []float64
	if a.Str("roi") != "" {
		if roi, err = box(a.Str("roi")); err != nil {
			return err
		}
	}
	ims, err := v.framesAt(times)
	if err != nil {
		return err
	}
	labels := make([]string, len(times))
	for i, t := range times {
		labels[i] = fmt.Sprintf("v%d %ss", k, F("%.1f", t))
		if roi != nil && ims[i] != nil {
			ims[i] = crop(ims[i], roi)
		}
	}
	path, err := tile(ims, labels, 4, r.file(fmt.Sprintf("sheet-%d-%s.png", k, F("%.0f", t0))), 480)
	if err != nil {
		return err
	}
	fmt.Fprintln(e.out, path)
	return nil
}
