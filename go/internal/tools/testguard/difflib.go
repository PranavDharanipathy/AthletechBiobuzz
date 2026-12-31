package testguard

import (
	"cmp"
	"slices"
)

type opcode struct {
	tag            string
	a1, a2, b1, b2 int
}

type block struct{ a, b, n int }

// difflib.SequenceMatcher(autojunk=False).get_opcodes()
func opcodes(a, b []string) []opcode {
	where := map[string][]int{}
	for i, s := range b {
		where[s] = append(where[s], i)
	}
	longest := func(alo, ahi, blo, bhi int) block {
		best := block{alo, blo, 0}
		run := map[int]int{}
		for i := alo; i < ahi; i++ {
			next := map[int]int{}
			for _, j := range where[a[i]] {
				if j < blo {
					continue
				}
				if j >= bhi {
					break
				}
				k := run[j-1] + 1
				next[j] = k
				if k > best.n {
					best = block{i - k + 1, j - k + 1, k}
				}
			}
			run = next
		}
		for best.a > alo && best.b > blo && a[best.a-1] == b[best.b-1] {
			best = block{best.a - 1, best.b - 1, best.n + 1}
		}
		for best.a+best.n < ahi && best.b+best.n < bhi && a[best.a+best.n] == b[best.b+best.n] {
			best.n++
		}
		return best
	}
	var blocks []block
	queue := [][4]int{{0, len(a), 0, len(b)}}
	for len(queue) > 0 {
		q := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		m := longest(q[0], q[1], q[2], q[3])
		if m.n == 0 {
			continue
		}
		blocks = append(blocks, m)
		if q[0] < m.a && q[2] < m.b {
			queue = append(queue, [4]int{q[0], m.a, q[2], m.b})
		}
		if m.a+m.n < q[1] && m.b+m.n < q[3] {
			queue = append(queue, [4]int{m.a + m.n, q[1], m.b + m.n, q[3]})
		}
	}
	slices.SortFunc(blocks, func(x, y block) int { return cmp.Or(x.a-y.a, x.b-y.b) })
	var joined []block
	for _, m := range blocks {
		if n := len(joined); n > 0 && joined[n-1].a+joined[n-1].n == m.a && joined[n-1].b+joined[n-1].n == m.b {
			joined[n-1].n += m.n
			continue
		}
		joined = append(joined, m)
	}
	joined = append(joined, block{len(a), len(b), 0})
	var out []opcode
	i, j := 0, 0
	for _, m := range joined {
		switch {
		case i < m.a && j < m.b:
			out = append(out, opcode{"replace", i, m.a, j, m.b})
		case i < m.a:
			out = append(out, opcode{"delete", i, m.a, j, m.b})
		case j < m.b:
			out = append(out, opcode{"insert", i, m.a, j, m.b})
		}
		i, j = m.a+m.n, m.b+m.n
		if m.n > 0 {
			out = append(out, opcode{"equal", m.a, i, m.b, j})
		}
	}
	return out
}
