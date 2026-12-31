package temporallog

import (
	"bufio"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
)

func summary(w *bufio.Writer, session string, keys *Keys, rows []Record) error {
	if len(rows) == 0 {
		return errors.New("empty")
	}
	type tally struct {
		id     int32
		kind   string
		n      int
		isIO   bool
		ioSum  int64
		isLoop bool
	}
	byID := &byKey[tally]{}
	var order []*tally // by first appearance
	var loops []float64
	for _, r := range rows {
		t := byID.get(r.Key)
		if t == nil {
			kind := keys.kind(r.Key)
			t = &tally{id: r.Key, kind: kind, isIO: kind == "read" || kind == "write", isLoop: kind == "loop"}
			byID.put(r.Key, t)
			order = append(order, t)
		}
		t.n++
		if t.isLoop && r.Value == r.Value && r.Aux > 0 {
			loops = append(loops, r.Value)
		}
		if t.isIO {
			t.ioSum += int64(r.Aux & (flagBit - 1))
		}
	}
	fmt.Fprintln(w, "session  ", session)
	fmt.Fprintf(w, "records   %d over %.1f s (%d keys)\n", len(rows), rows[len(rows)-1].T-rows[0].T, len(keys.Order))
	if len(loops) > 0 {
		slices.Sort(loops)
		q := func(p float64) float64 { return loops[min(len(loops)-1, int(p*float64(len(loops))))] * 1000 }
		fmt.Fprintf(w, "loops     %d loop ms: median %.1f  p95 %.1f  p99 %.1f  max %.1f\n", len(loops)+1, q(0.5), q(0.95), q(0.99), loops[len(loops)-1]*1000)
	}
	var kinds []*count
	kindAt := map[string]*count{}
	for _, t := range order {
		c := kindAt[t.kind]
		if c == nil {
			c = &count{name: t.kind}
			kindAt[t.kind] = c
			kinds = append(kinds, c)
		}
		c.n += t.n
	}
	sort.SliceStable(kinds, func(i, j int) bool { return kinds[i].n > kinds[j].n })
	parts := make([]string, len(kinds))
	for i, c := range kinds {
		parts[i] = fmt.Sprintf("%s %d", c.name, c.n)
	}
	fmt.Fprintln(w, "by kind  ", strings.Join(parts, ", "))
	fmt.Fprintln(w, "\nslowest hardware calls (mean us, count):")
	type slow struct {
		mean float64
		n    int
		name string
	}
	var slows []slow
	for _, t := range order {
		if k := keys.ByID[int(t.id)]; t.isIO && k != nil {
			slows = append(slows, slow{float64(t.ioSum) / float64(t.n), t.n, k.Name})
		}
	}
	sort.SliceStable(slows, func(i, j int) bool {
		a, b := slows[i], slows[j]
		if a.mean != b.mean {
			return a.mean > b.mean
		}
		if a.n != b.n {
			return a.n > b.n
		}
		return a.name > b.name
	})
	for _, s := range slows[:min(15, len(slows))] {
		fmt.Fprintf(w, "  %8.0f  %7d  %s\n", s.mean, s.n, s.name)
	}
	fmt.Fprintln(w, "\nbusiest keys:")
	busy := slices.Clone(order)
	sort.SliceStable(busy, func(i, j int) bool { return busy[i].n > busy[j].n })
	for _, t := range busy[:min(20, len(busy))] {
		fmt.Fprintf(w, "  %8d  %s\n", t.n, keys.name(t.id))
	}
	for _, k := range keys.Order {
		if (k.Name == "temporal.dropped_records" || k.Name == "blaze.dropped_samples") && int(int32(k.ID)) == k.ID && byID.get(int32(k.ID)) != nil {
			fmt.Fprintln(w, "\nWARNING:", k.Name, "was logged: some records were lost")
		}
	}
	return nil
}
