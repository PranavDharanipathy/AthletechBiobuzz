package jrt

import (
	"fmt"
	"time"
)

type ChronoUnit struct {
	name string
	d    time.Duration
}

func (u *ChronoUnit) ToString() string { return u.name }

var (
	ChronoUnit_NANOS   = &ChronoUnit{"Nanos", 1}
	ChronoUnit_MICROS  = &ChronoUnit{"Micros", time.Microsecond}
	ChronoUnit_MILLIS  = &ChronoUnit{"Millis", time.Millisecond}
	ChronoUnit_SECONDS = &ChronoUnit{"Seconds", time.Second}
	ChronoUnit_MINUTES = &ChronoUnit{"Minutes", time.Minute}
	ChronoUnit_HOURS   = &ChronoUnit{"Hours", time.Hour}
	ChronoUnit_DAYS    = &ChronoUnit{"Days", 24 * time.Hour}
)

type Instant struct {
	sec  int64
	nano int64
}

func Instant_now() *Instant {
	t := time.Now()
	return &Instant{t.Unix(), int64(t.Nanosecond())}
}

func Instant_ofEpochSecond(sec, nano int64) *Instant {
	return &Instant{sec + floorDiv(nano, 1e9), floorMod(nano, 1e9)}
}

func Instant_ofEpochMilli(ms int64) *Instant {
	return &Instant{floorDiv(ms, 1000), floorMod(ms, 1000) * 1e6}
}

func floorMod(a, b int64) int64 { return ((a % b) + b) % b }
func floorDiv(a, b int64) int64 { return (a - floorMod(a, b)) / b }

func (i *Instant) TruncatedTo(u *ChronoUnit) *Instant {
	if u.d <= time.Second {
		return &Instant{i.sec, i.nano - i.nano%int64(u.d)}
	}
	return &Instant{i.sec - floorMod(i.sec, int64(u.d/time.Second)), 0}
}

func (i *Instant) GetEpochSecond() int64 { return i.sec }
func (i *Instant) GetNano() int32        { return int32(i.nano) }
func (i *Instant) ToEpochMilli() int64   { return i.sec*1000 + i.nano/1e6 }

// ISO-8601 as Java: 0, 3, 6 or 9 decimals
func (i *Instant) ToString() string {
	s := time.Unix(i.sec, 0).UTC().Format("2006-01-02T15:04:05")
	if len(s) > 19 && s[0] != '-' {
		s = "+" + s
	}
	switch {
	case i.nano == 0:
	case i.nano%1e6 == 0:
		s += fmt.Sprintf(".%03d", i.nano/1e6)
	case i.nano%1e3 == 0:
		s += fmt.Sprintf(".%06d", i.nano/1e3)
	default:
		s += fmt.Sprintf(".%09d", i.nano)
	}
	return s + "Z"
}

func (i *Instant) CompareTo(o *Instant) int32 {
	if c := cmpOrdered(i.sec, o.sec); c != 0 {
		return c
	}
	return cmpOrdered(i.nano, o.nano)
}

func (i *Instant) Equals(o any) bool {
	x, ok := o.(*Instant)
	return ok && x != nil && *x == *i
}

func (i *Instant) HashCode() int32 { return int32(i.sec^int64(uint64(i.sec)>>32)) + 51*int32(i.nano) }
