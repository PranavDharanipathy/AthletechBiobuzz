// Package limelight is bb limelight: the Limelight 3A over its REST API.
package limelight

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"time"

	"biobuzz/internal/cli"
	. "biobuzz/internal/tools/matchreview/pyfmt"
)

//go:embed help/*.help
var helpFiles embed.FS

var hosts = []string{"192.168.43.1", "limelight.local", "172.29.0.1", "172.28.0.1"}

// a var only so the tests can put a fake camera on a free port
var restPort = 5807

const probeTimeout = 1500 * time.Millisecond

type env struct {
	out, err io.Writer
	in       io.Reader
	root     string
	stop     context.Context
}

func init() {
	cli.Register("limelight", "talk to the Limelight 3A (find, status, results, watch, get, set, sweep, record, pull, push)", func(args []string) int {
		stop, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
		defer cancel()
		return run(env{out: os.Stdout, err: os.Stderr, in: os.Stdin, stop: stop}, args)
	})
}

func (e env) ctx() context.Context {
	if e.stop != nil {
		return e.stop
	}
	return context.Background()
}

type camera struct {
	host      string
	ctx       context.Context
	ask, tell *http.Client
}

// patient waits as long as asked for each step of a transfer, not for all of it, so a big upload isn't cut off
type patient struct {
	net.Conn
	wait time.Duration
}

func (p patient) Read(b []byte) (int, error) {
	p.SetReadDeadline(time.Now().Add(p.wait))
	return p.Conn.Read(b)
}

func (p patient) Write(b []byte) (int, error) {
	// the read of the answer is already waiting while this sends
	p.SetDeadline(time.Now().Add(p.wait))
	return p.Conn.Write(b)
}

func newCamera(ctx context.Context, host string, timeout float64) *camera {
	wait := time.Duration(timeout * float64(time.Second))
	dialer := net.Dialer{Timeout: wait}
	client := func(reuse bool) *http.Client {
		return &http.Client{Transport: &http.Transport{
			Proxy: http.ProxyFromEnvironment, DisableCompression: true, DisableKeepAlives: !reuse, IdleConnTimeout: wait / 2,
			DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				c, err := dialer.DialContext(ctx, network, addr)
				if err != nil {
					return nil, err
				}
				return patient{c, wait}, nil
			},
		}}
	}
	// a change goes on a connection of its own: on a kept one that just died it would be lost, not sent again
	return &camera{host, ctx, client(true), client(false)}
}

func (c *camera) address(path string) string {
	return "http://" + net.JoinHostPort(c.host, strconv.Itoa(restPort)) + path
}

type httpError struct {
	code int
	url  string
}

func (e httpError) Error() string { return fmt.Sprintf("HTTP %d from %s", e.code, e.url) }

// request gives nil, parsed JSON, or the text as it came
func (c *camera) request(method, path string, body []byte, contentType string) (any, error) {
	var r io.Reader
	if body != nil {
		r = strings.NewReader(string(body))
	}
	req, err := http.NewRequestWithContext(c.ctx, method, c.address(path), r)
	if err != nil {
		return nil, fmt.Errorf("could not reach the Limelight: %w", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", contentType)
	}
	client := c.ask
	if method != "GET" {
		client = c.tell
	}
	res, err := client.Do(req)
	if err != nil {
		if u := (*url.Error)(nil); errors.As(err, &u) {
			err = u.Err
		}
		return nil, fmt.Errorf("could not reach the Limelight: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return nil, httpError{res.StatusCode, res.Request.URL.String()}
	}
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, fmt.Errorf("could not reach the Limelight: %w", err)
	}
	text := strings.TrimSpace(strings.ToValidUTF8(string(raw), "\ufffd"))
	if text == "" {
		return nil, nil
	}
	v, err := Loads(text)
	if err != nil {
		return text, nil
	}
	return v, nil
}

func (c *camera) get(path string) (any, error) { return c.request("GET", path, nil, "") }

func (c *camera) post(path string, body []byte, contentType string) error {
	if body == nil {
		body = []byte{}
	}
	if contentType == "" {
		contentType = "application/json"
	}
	_, err := c.request("POST", path, body, contentType)
	return err
}

func (c *camera) status() (any, error) { return c.get("/status") }

func (c *camera) results() (*Obj, error) {
	v, err := c.get("/results")
	if err != nil {
		return nil, err
	}
	o, ok := v.(*Obj)
	if !ok {
		return NewObj(), nil
	}
	if inner, ok := o.Get("Results").(*Obj); ok {
		return inner, nil
	}
	return o, nil
}

func toInt(v any) (int, error) {
	f, ok := Num(v)
	if !ok || f != f || f > 1e9 || f < -1e9 {
		return 0, fmt.Errorf("not an int: %s", Repr(v))
	}
	return int(f), nil
}

func (c *camera) currentIndex() (int, error) {
	s, err := c.status()
	if err != nil {
		return 0, err
	}
	if o, ok := s.(*Obj); ok && o.Has("pipelineIndex") {
		return toInt(o.Get("pipelineIndex"))
	}
	r, err := c.results()
	if err != nil || !r.Has("pID") {
		return 0, err
	}
	return toInt(r.Get("pID"))
}

func (c *camera) pipeline(index int) (any, error) {
	return c.get("/pipeline-atindex?index=" + strconv.Itoa(index))
}

func (c *camera) update(settings *Obj, save bool) error {
	path := "/update-pipeline"
	if save {
		path += "?flush=1"
	}
	return c.post(path, []byte(Dumps(settings, -1, false)), "")
}

func answers(ctx context.Context, host string) bool {
	// limelight.local can take seconds the first time; after that the system remembers it
	look, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if _, err := net.DefaultResolver.LookupHost(look, host); err != nil {
		return false
	}
	s, err := newCamera(ctx, host, probeTimeout.Seconds()).status()
	_, ok := s.(*Obj)
	return err == nil && ok
}

// probe asks every host at once; each channel answers in the list's order
func probe(ctx context.Context, list []string) []chan bool {
	out := make([]chan bool, len(list))
	for i, h := range list {
		out[i] = make(chan bool, 1)
		go func() { out[i] <- answers(ctx, h) }()
	}
	return out
}

func connect(e env, a Values) (*camera, error) {
	list := hosts
	if h := a.Str("host"); h != "" {
		list = []string{h}
	} else if h := os.Getenv("LIMELIGHT_HOST"); h != "" {
		list = []string{h}
	}
	for i, ok := range probe(e.ctx(), list) {
		if <-ok {
			return newCamera(e.ctx(), list[i], a.Float("timeout")), nil
		}
	}
	if err := e.ctx().Err(); err != nil {
		return nil, err
	}
	return nil, fmt.Errorf("No Limelight answered on %s (port %d). USB: plug it into the laptop. Robot: join its Wi-Fi and run "+
		"the \"Limelight Lab\" OpMode.", strings.Join(list, ", "), restPort)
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
		return &Parser{Name: name, Prog: "bb limelight " + name, Help: help(name), Args: args}
	}
	return &Parser{Name: "limelight", Prog: "bb limelight", Help: help("root"),
		Args: []Arg{{Name: "--host", Kind: 's'}, {Name: "--timeout", Kind: 'f', Default: 3.0}},
		Subs: []*Parser{
			sub("find"), sub("status"),
			sub("results", Arg{Name: "--raw", Kind: 'b'}),
			sub("watch", Arg{Name: "--hz", Kind: 'f', Default: 10.0}),
			sub("switch", Arg{Name: "index", Kind: 'i'}),
			sub("get", Arg{Name: "filter", Kind: 's', Nargs: '?'}, Arg{Name: "--index", Kind: 'i'}),
			sub("set", Arg{Name: "pairs", Kind: 's', Nargs: '+'}, Arg{Name: "--save", Kind: 'b'}),
			sub("sweep", Arg{Name: "key", Kind: 's'}, Arg{Name: "start", Kind: 'f'}, Arg{Name: "stop", Kind: 'f'}, Arg{Name: "step", Kind: 'f'},
				Arg{Name: "--settle", Kind: 'f', Default: 0.6}, Arg{Name: "--samples", Kind: 'i', Default: 15}),
			sub("record", Arg{Name: "seconds", Kind: 'f'}, Arg{Name: "--hz", Kind: 'f', Default: 20.0}, Arg{Name: "--out", Kind: 's'}),
			sub("inputs", Arg{Name: "values", Kind: 'f', Nargs: '+'}),
			sub("pull", Arg{Name: "index", Kind: 's'}),
			sub("push", Arg{Name: "files", Kind: 's', Nargs: '*'}, Arg{Name: "--yes", Kind: 'b'}),
			sub("snap", Arg{Name: "name", Kind: 's'}),
			sub("snaps"), sub("urls"),
		}}
}

var commands = map[string]func(env, Values) error{
	"find": cmdFind, "status": cmdStatus, "results": cmdResults, "watch": cmdWatch, "switch": cmdSwitch, "get": cmdGet,
	"set": cmdSet, "sweep": cmdSweep, "record": cmdRecord, "inputs": cmdInputs, "pull": cmdPull, "push": cmdPush,
	"snap": cmdSnap, "snaps": cmdSnaps, "urls": cmdUrls,
}

func run(e env, args []string) int {
	cmd, a, code := parser().Parse(args, e.out, e.err)
	if code >= 0 {
		return code
	}
	if cmd == "sweep" && a.Float("step") == 0 {
		fmt.Fprintln(e.err, "step must not be 0")
		return 1
	}
	err := commands[cmd](e, a)
	if errors.Is(err, context.Canceled) {
		return 130
	}
	if err != nil {
		fmt.Fprintln(e.err, err)
		return 1
	}
	return 0
}
