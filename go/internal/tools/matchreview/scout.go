package matchreview

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"

	. "biobuzz/internal/tools/matchreview/pyfmt"
)

// a var only so the tests can put a fake FTCScout there
var scoutBase = "https://api.ftcscout.org/rest/v1/events/"

func fetch(address string) (any, error) {
	req, err := http.NewRequest("GET", address, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "ftc-match-review")
	res, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		return nil, fmt.Errorf("could not reach FTCScout: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return nil, errText(fmt.Sprintf("HTTP %d from %s", res.StatusCode, address))
	}
	data, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", address, err)
	}
	v, err := Loads(string(data))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", address, err)
	}
	return v, nil
}

func same(a, b any) bool {
	x, ok1 := Num(a)
	y, ok2 := Num(b)
	if _, text := a.(string); text {
		ok1 = false
	}
	return a == nil && b == nil || ok1 && ok2 && x == y
}

func cmdScout(e env, a Values) error {
	r, err := e.load(a.Str("name"))
	if err != nil {
		return err
	}
	season, event := a.Int("season"), a.Str("event")
	base := scoutBase + strconv.Itoa(season) + "/" + url.PathEscape(event)
	var got [2]any
	var errs [2]error
	var wg sync.WaitGroup
	for i, part := range []string{"/matches", "/teams"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got[i], errs[i] = fetch(base + part)
		}()
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	matches, ok1 := got[0].([]any)
	teams, ok2 := got[1].([]any)
	if !ok1 || !ok2 {
		return errText("FTCScout did not answer with lists for " + event)
	}
	for i, name := range []string{"scout-matches.json", "scout-teams.json"} {
		if err := WriteText(r.file(name), Dumps(got[i], 1, false)); err != nil {
			return err
		}
	}
	r.o.Set("event", NewObj("season", int64(season), "code", event))
	if err := r.save(); err != nil {
		return err
	}
	team := r.o.Get("team")
	type ours struct {
		m    *Obj
		side string
	}
	var mine []ours
	for _, x := range matches {
		m, _ := x.(*Obj)
		list, _ := m.Get("teams").([]any)
		for _, y := range list {
			t, _ := y.(*Obj)
			if t != nil && same(t.Get("teamNumber"), team) {
				side := "?"
				if t.Has("alliance") {
					side = Str(t.Get("alliance"))
				}
				mine = append(mine, ours{m, side})
				break
			}
		}
	}
	fmt.Fprintf(e.out, "%d matches, %d teams saved; ours (team %s): %d\n", len(matches), len(teams), Str(team), len(mine))
	for _, o := range mine {
		fmt.Fprintf(e.out, "  %s %s  %s  start %s\n", Str(o.m.Get("tournamentLevel")), Str(o.m.Get("matchNum")), o.side, Str(o.m.Get("actualStartTime")))
	}
	return nil
}
