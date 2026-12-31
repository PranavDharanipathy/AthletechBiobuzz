package testguard

import (
	"errors"
	"os"

	"biobuzz/internal/known"
	"biobuzz/internal/tools/testguard/ngit"
	"biobuzz/internal/tools/testguard/pytext"
)

// a failure written into known-failures.txt no longer counts as new, so it's a weakened test: every line that wasn't there before
func knownFindings(r *ngit.Repo, was map[string]ngit.OID, index map[string]ngit.OID, staged bool, findings map[string][]string) error {
	var old, now []byte
	var err error
	if oid, ok := was[known.File]; ok {
		if old, err = r.Blob(oid); err != nil {
			return err
		}
	}
	if staged {
		oid, ok := index[known.File]
		if !ok {
			return nil
		}
		now, err = r.Blob(oid)
	} else if now, err = r.ReadFile(known.File); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	list, err := known.Parse(pytext.Universal(now))
	if err != nil {
		findings[known.File] = []string{"doesn't parse: " + err.Error()}
		return nil
	}
	//one that doesn't parse excused nothing
	before, _ := known.Parse(pytext.Universal(old))
	there := map[string]bool{}
	for _, f := range before {
		there[f.Key()] = true
	}
	for _, f := range list {
		if !there[f.Key()] {
			findings[f.Key()] = []string{"a failing test counts as known: " + f.Says}
		}
	}
	return nil
}
