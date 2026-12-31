package gotest

import (
	"fmt"
	"path"

	"biobuzz/internal/known"
)

// OnlyKnown: red, but every failure is one of known-failures.txt and fails as written down there
func (r *Report) OnlyKnown() bool { return r.Failed > 0 && r.Failed == r.Known && len(r.News) == 0 }

func (r *Report) Green() bool { return r.Failed == 0 && len(r.News) == 0 }

// why it's known to fail like this, "" if it isn't
func why(list []known.Failure, t *Result) string {
	for _, f := range list {
		if f.Test == t.Name && t.Bad() && f.Same(t.Message) {
			return f.Why
		}
	}
	return ""
}

// the failures everybody knows, and what isn't as known-failures.txt says any more
func (r *Report) compare(list []known.Failure, bad error) {
	if bad != nil {
		r.News = append(r.News, bad.Error())
		return
	}
	in := path.Base(known.File)
	now := map[string]*Result{}
	for _, t := range r.Tests {
		now[t.Name] = t
	}
	for _, f := range list {
		t := now[f.Test]
		switch {
		case t == nil && r.Filter != "":
		case t == nil:
			r.News = append(r.News, fmt.Sprintf("%s is in %s, and there is no such test any more", f.Test, in))
		case t.Status == Pass:
			r.News = append(r.News, fmt.Sprintf("%s passes now: take it out of %s", f.Test, in))
		case !t.Bad():
			r.News = append(r.News, fmt.Sprintf("%s is in %s and was skipped", f.Test, in))
		case why(list, t) != "":
			t.Known = f.Why
			r.Known++
		default:
			r.News = append(r.News, fmt.Sprintf("%s fails in another way than %s says, which has: %s", f.Test, in, f.Says))
		}
	}
}
