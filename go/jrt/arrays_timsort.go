package jrt

import "slices"

// java.util.TimSort, comparison for comparison: comparators that aren't consistent (NaN, "a < b ? -1 : 1") give Java's order too.
// It sorts the places, not the elements, so it is compiled once and not for every element type

const (
	minMerge  = 32
	minGallop = 7
)

type byPlace func(i, j int32) int32

func sortObjects[T any](a []T, c func(a, b T) int32) {
	if c == nil {
		c = cmpFor[T]()
	}
	if len(a) < 2 {
		return
	}
	p := places(len(a))
	//Java has moved part of them already when a comparator throws
	defer func() { arrange(a, p) }()
	timsort(p, func(i, j int32) int32 { return c(a[i], a[j]) })
}

func places(n int) []int32 {
	p := make([]int32, n)
	for i := range p {
		p[i] = int32(i)
	}
	return p
}

func arrange[T any](a []T, p []int32) {
	i := 0
	for i < len(p) && p[i] == int32(i) {
		i++
	}
	if i == len(p) {
		return
	}
	old := slices.Clone(a)
	for ; i < len(p); i++ {
		a[i] = old[p[i]]
	}
}

func timsort(a []int32, c byPlace) {
	n := len(a)
	if n < minMerge {
		binarySort(a, runLength(a, c), c)
		return
	}
	s := timSort{a: a, c: c, gallop: minGallop}
	minRun := n
	for r := 0; ; {
		if minRun < minMerge {
			minRun += r
			break
		}
		r |= minRun & 1
		minRun >>= 1
	}
	for lo := 0; lo < n; {
		run := runLength(a[lo:], c)
		if run < minRun {
			force := min(n-lo, minRun)
			binarySort(a[lo:lo+force], run, c)
			run = force
		}
		s.base = append(s.base, lo)
		s.len = append(s.len, run)
		s.collapse()
		lo += run
	}
	for len(s.len) > 1 {
		i := len(s.len) - 2
		if i > 0 && s.len[i-1] < s.len[i+1] {
			i--
		}
		s.mergeAt(i)
	}
}

func runLength(a []int32, c byPlace) int {
	if len(a) == 1 {
		return 1
	}
	i := 2
	if c(a[1], a[0]) < 0 {
		for i < len(a) && c(a[i], a[i-1]) < 0 {
			i++
		}
		reverse(a[:i])
		return i
	}
	for i < len(a) && c(a[i], a[i-1]) >= 0 {
		i++
	}
	return i
}

func reverse(a []int32) {
	for i, j := 0, len(a)-1; i < j; i, j = i+1, j-1 {
		a[i], a[j] = a[j], a[i]
	}
}

func binarySort(a []int32, start int, c byPlace) {
	for ; start < len(a); start++ {
		x := a[start]
		l, r := 0, start
		for l < r {
			m := int(uint(l+r) >> 1)
			if c(x, a[m]) < 0 {
				r = m
			} else {
				l = m + 1
			}
		}
		copy(a[l+1:start+1], a[l:start])
		a[l] = x
	}
}

type timSort struct {
	a         []int32
	c         byPlace
	gallop    int
	tmp       []int32
	base, len []int
}

func (s *timSort) collapse() {
	for len(s.len) > 1 {
		i := len(s.len) - 2
		l := s.len
		if i > 0 && l[i-1] <= l[i]+l[i+1] || i > 1 && l[i-2] <= l[i]+l[i-1] {
			if l[i-1] < l[i+1] {
				i--
			}
		} else if l[i] > l[i+1] {
			return
		}
		s.mergeAt(i)
	}
}

func (s *timSort) mergeAt(i int) {
	b1, l1, b2, l2 := s.base[i], s.len[i], s.base[i+1], s.len[i+1]
	s.len[i] = l1 + l2
	n := len(s.len)
	if i == n-3 {
		s.base[i+1], s.len[i+1] = s.base[i+2], s.len[i+2]
	}
	s.base, s.len = s.base[:n-1], s.len[:n-1]
	k := gallopRight(s.a[b2], s.a[b1:b1+l1], 0, s.c)
	b1 += k
	l1 -= k
	if l1 == 0 {
		return
	}
	l2 = gallopLeft(s.a[b1+l1-1], s.a[b2:b2+l2], l2-1, s.c)
	if l2 == 0 {
		return
	}
	if l1 <= l2 {
		s.mergeLo(b1, l1, b2, l2)
	} else {
		s.mergeHi(b1, l1, b2, l2)
	}
}

func gallopLeft(key int32, a []int32, hint int, c byPlace) int {
	last, ofs, n := 0, 1, len(a)
	if c(key, a[hint]) > 0 {
		most := n - hint
		for ofs < most && c(key, a[hint+ofs]) > 0 {
			last = ofs
			ofs = ofs<<1 + 1
		}
		ofs = min(ofs, most)
		last += hint
		ofs += hint
	} else {
		most := hint + 1
		for ofs < most && c(key, a[hint-ofs]) <= 0 {
			last = ofs
			ofs = ofs<<1 + 1
		}
		ofs = min(ofs, most)
		last, ofs = hint-ofs, hint-last
	}
	for last++; last < ofs; {
		m := last + (ofs-last)>>1
		if c(key, a[m]) > 0 {
			last = m + 1
		} else {
			ofs = m
		}
	}
	return ofs
}

func gallopRight(key int32, a []int32, hint int, c byPlace) int {
	last, ofs, n := 0, 1, len(a)
	if c(key, a[hint]) < 0 {
		most := hint + 1
		for ofs < most && c(key, a[hint-ofs]) < 0 {
			last = ofs
			ofs = ofs<<1 + 1
		}
		ofs = min(ofs, most)
		last, ofs = hint-ofs, hint-last
	} else {
		most := n - hint
		for ofs < most && c(key, a[hint+ofs]) >= 0 {
			last = ofs
			ofs = ofs<<1 + 1
		}
		ofs = min(ofs, most)
		last += hint
		ofs += hint
	}
	for last++; last < ofs; {
		m := last + (ofs-last)>>1
		if c(key, a[m]) < 0 {
			ofs = m
		} else {
			last = m + 1
		}
	}
	return ofs
}

func badComparator() {
	ThrowNew(IllegalArgumentException_class, "Comparison method violates its general contract!")
}

func (s *timSort) mergeLo(b1, l1, b2, l2 int) {
	a, c := s.a, s.c
	s.tmp = append(s.tmp[:0], a[b1:b1+l1]...)
	t := s.tmp
	i, j, d := 0, b2, b1
	a[d] = a[j]
	d++
	j++
	l2--
	if l2 == 0 {
		copy(a[d:], t[i:i+l1])
		return
	}
	if l1 == 1 {
		copy(a[d:], a[j:j+l2])
		a[d+l2] = t[i]
		return
	}
	g := s.gallop
outer:
	for {
		n1, n2 := 0, 0
		for {
			if c(a[j], t[i]) < 0 {
				a[d] = a[j]
				d++
				j++
				n2++
				n1 = 0
				if l2--; l2 == 0 {
					break outer
				}
			} else {
				a[d] = t[i]
				d++
				i++
				n1++
				n2 = 0
				if l1--; l1 == 1 {
					break outer
				}
			}
			if n1|n2 >= g {
				break
			}
		}
		for {
			n1 = gallopRight(a[j], t[i:i+l1], 0, c)
			if n1 != 0 {
				copy(a[d:], t[i:i+n1])
				d += n1
				i += n1
				l1 -= n1
				if l1 <= 1 {
					break outer
				}
			}
			a[d] = a[j]
			d++
			j++
			if l2--; l2 == 0 {
				break outer
			}
			n2 = gallopLeft(t[i], a[j:j+l2], 0, c)
			if n2 != 0 {
				copy(a[d:], a[j:j+n2])
				d += n2
				j += n2
				l2 -= n2
				if l2 == 0 {
					break outer
				}
			}
			a[d] = t[i]
			d++
			i++
			if l1--; l1 == 1 {
				break outer
			}
			g--
			if n1 < minGallop && n2 < minGallop {
				break
			}
		}
		g = max(g, 0) + 2
	}
	s.gallop = max(g, 1)
	switch l1 {
	case 1:
		copy(a[d:], a[j:j+l2])
		a[d+l2] = t[i]
	case 0:
		badComparator()
	default:
		copy(a[d:], t[i:i+l1])
	}
}

func (s *timSort) mergeHi(b1, l1, b2, l2 int) {
	a, c := s.a, s.c
	s.tmp = append(s.tmp[:0], a[b2:b2+l2]...)
	t := s.tmp
	i, j, d := b1+l1-1, l2-1, b2+l2-1
	a[d] = a[i]
	d--
	i--
	l1--
	if l1 == 0 {
		copy(a[d-(l2-1):], t[:l2])
		return
	}
	if l2 == 1 {
		d -= l1
		i -= l1
		copy(a[d+1:], a[i+1:i+1+l1])
		a[d] = t[j]
		return
	}
	g := s.gallop
outer:
	for {
		n1, n2 := 0, 0
		for {
			if c(t[j], a[i]) < 0 {
				a[d] = a[i]
				d--
				i--
				n1++
				n2 = 0
				if l1--; l1 == 0 {
					break outer
				}
			} else {
				a[d] = t[j]
				d--
				j--
				n2++
				n1 = 0
				if l2--; l2 == 1 {
					break outer
				}
			}
			if n1|n2 >= g {
				break
			}
		}
		for {
			n1 = l1 - gallopRight(t[j], a[b1:b1+l1], l1-1, c)
			if n1 != 0 {
				d -= n1
				i -= n1
				l1 -= n1
				copy(a[d+1:], a[i+1:i+1+n1])
				if l1 == 0 {
					break outer
				}
			}
			a[d] = t[j]
			d--
			j--
			if l2--; l2 == 1 {
				break outer
			}
			n2 = l2 - gallopLeft(a[i], t[:l2], l2-1, c)
			if n2 != 0 {
				d -= n2
				j -= n2
				l2 -= n2
				copy(a[d+1:], t[j+1:j+1+n2])
				if l2 <= 1 {
					break outer
				}
			}
			a[d] = a[i]
			d--
			i--
			if l1--; l1 == 0 {
				break outer
			}
			g--
			if n1 < minGallop && n2 < minGallop {
				break
			}
		}
		g = max(g, 0) + 2
	}
	s.gallop = max(g, 1)
	switch l2 {
	case 1:
		d -= l1
		i -= l1
		copy(a[d+1:], a[i+1:i+1+l1])
		a[d] = t[j]
	case 0:
		badComparator()
	default:
		copy(a[d-(l2-1):], t[:l2])
	}
}
