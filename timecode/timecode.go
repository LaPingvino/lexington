// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

// Package timecode reads, writes and counts with the times of a film's
// picture and sound: SMPTE timecodes (HH:MM:SS:FF, a frame number at a
// frame rate, drop-frame ones HH:MM:SS;FF) and the clock times subtitle
// files have (HH:MM:SS,mmm in SRT, HH:MM:SS.mmm in WebVTT).
//
// A Rate is a frame rate as a fraction (24000/1001 for 23.976), never a
// float, so a frame's time is exact; a Timecode is a frame number at a
// rate. Drop-frame (29.97 DF, 59.94 DF) leaves out frame numbers, not
// frames: 00:00:00;00 to 00:00:59;29, then 00:01:00;02 (two numbers
// skipped each minute, four at 59.94, but not in the minutes 0, 10, 20,
// …), so that the label keeps up with the clock. A non-drop-frame rate
// of 29.97 counts 30 labels a second and so runs 3.6 seconds an hour
// behind the clock: 01:00:00:00 there is 3603.6 seconds.
package timecode

import (
	"errors"
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"time"
)

// Rate is a frame rate: Num/Den frames a second, labelled Base frames a
// second (30 for 29.97), with drop-frame labels or not.
type Rate struct {
	Num, Den int64
	Base     int64
	Drop     bool
}

// The rates.
var (
	R23976   = Rate{24000, 1001, 24, false}
	R24      = Rate{24, 1, 24, false}
	R25      = Rate{25, 1, 25, false}
	R2997DF  = Rate{30000, 1001, 30, true}
	R2997NDF = Rate{30000, 1001, 30, false}
	R30      = Rate{30, 1, 30, false}
	R50      = Rate{50, 1, 50, false}
	R5994DF  = Rate{60000, 1001, 60, true}
	R5994NDF = Rate{60000, 1001, 60, false}
)

// Rates are the rates by the names ParseRate reads, in the order they
// are offered.
var Rates = []struct {
	Name string
	Rate Rate
}{
	{"23.976", R23976}, {"24", R24}, {"25", R25}, {"29.97df", R2997DF}, {"29.97", R2997NDF},
	{"30", R30}, {"50", R50}, {"59.94df", R5994DF}, {"59.94", R5994NDF},
}

// RateNames are the names of Rates, for a list of choices.
func RateNames() []string {
	var out []string
	for _, r := range Rates {
		out = append(out, r.Name)
	}
	return out
}

// ParseRate reads a frame rate: 23.976 (or 23.98), 24, 25, 29.97 (non
// drop-frame) or 29.97df (29.97 DF, 29.97-df), 30, 50, 59.94 or 59.94df;
// 30df and 60df are the drop-frame ones too, ndf the others.
func ParseRate(s string) (Rate, error) {
	k := strings.ToLower(strings.Join(strings.Fields(s), ""))
	k = strings.TrimSuffix(strings.NewReplacer("-", "", "_", "", "fps", "").Replace(k), "ndf")
	if a, ok := rateAliases[k]; ok {
		k = a
	}
	for _, r := range Rates {
		if r.Name == k {
			return r.Rate, nil
		}
	}
	return Rate{}, fmt.Errorf("no frame rate %q: choose from %s", s, strings.Join(RateNames(), ", "))
}

// rateAliases are other names of Rates.
var rateAliases = map[string]string{"23.98": "23.976", "30df": "29.97df", "60df": "59.94df"}

// String is the rate's name as ParseRate reads it.
func (r Rate) String() string {
	for _, n := range Rates {
		if n.Rate == r {
			return n.Name
		}
	}
	return fmt.Sprintf("%d/%d", r.Num, r.Den)
}

// FPS is the rate as a number, to show.
func (r Rate) FPS() float64 { return float64(r.Num) / float64(r.Den) }

// dropped is how many frame numbers a drop-frame rate leaves out a
// minute (2 at 29.97, 4 at 59.94).
func (r Rate) dropped() int64 { return r.Base / 15 }

// Frames is the frame showing at a clock time d (from 0): the last one
// to start at or before it, give or take a millisecond's rounding (a
// subtitle's 00:00:01,001 at 23.976 is frame 24).
func (r Rate) Frames(d time.Duration) int64 {
	// frames = d * Num / (Den * 1e9), rounded down, with a nanosecond of
	// slack so a millisecond-rounded time of a frame lands on it
	if d < 0 {
		return -r.Frames(-d)
	}
	n := new(big.Int).Mul(big.NewInt(int64(d)+int64(time.Millisecond)/2), big.NewInt(r.Num))
	n.Quo(n, new(big.Int).Mul(big.NewInt(r.Den), big.NewInt(int64(time.Second))))
	return n.Int64()
}

// Duration is the clock time frame n starts at.
func (r Rate) Duration(n int64) time.Duration {
	t := new(big.Int).Mul(big.NewInt(n), big.NewInt(r.Den*int64(time.Second)))
	q, m := new(big.Int).QuoRem(t, big.NewInt(r.Num), new(big.Int))
	if m.Sign() != 0 && 2*m.Int64() >= r.Num { // to the nearest nanosecond
		q.Add(q, big.NewInt(1))
	}
	return time.Duration(q.Int64())
}

// Timecode is a frame, numbered from 0, at a rate.
type Timecode struct {
	Frame int64
	Rate  Rate
}

// At is the timecode of the frame showing at clock time d.
func At(d time.Duration, r Rate) Timecode { return Timecode{r.Frames(d), r} }

// Duration is the clock time the timecode's frame starts at.
func (t Timecode) Duration() time.Duration { return t.Rate.Duration(t.Frame) }

// Add is the timecode n frames on (back for a negative n).
func (t Timecode) Add(n int64) Timecode { return Timecode{t.Frame + n, t.Rate} }

// Sub is how many frames t is after u (at t's rate; u converted to it).
func (t Timecode) Sub(u Timecode) int64 { return t.Frame - u.To(t.Rate).Frame }

// To is the timecode at another rate of the frame showing at the same
// clock time.
func (t Timecode) To(r Rate) Timecode {
	if r == t.Rate {
		return t
	}
	return At(t.Duration(), r)
}

// Fields are the label's hours, minutes, seconds and frames: drop-frame
// numbering for a drop-frame rate. A negative frame has a negative hour.
func (t Timecode) Fields() (h, m, s, f int64) {
	n := t.Frame
	neg := n < 0
	if neg {
		n = -n
	}
	b := t.Rate.Base
	if t.Rate.Drop {
		d := t.Rate.dropped()
		perMin := b*60 - d   // a minute that drops: 1798 frames at 29.97
		per10 := b*600 - 9*d // ten minutes: 17982
		tens, rest := n/per10, n%per10
		n += 9 * d * tens
		if rest > d {
			n += d * ((rest - d) / perMin)
		}
	}
	f = n % b
	s = n / b % 60
	m = n / (b * 60) % 60
	h = n / (b * 3600)
	if neg {
		h = -h
	}
	return h, m, s, f
}

// String is the SMPTE label: HH:MM:SS:FF, HH:MM:SS;FF for drop-frame.
func (t Timecode) String() string {
	h, m, s, f := t.Fields()
	sep := ":"
	if t.Rate.Drop {
		sep = ";"
	}
	sign := ""
	if t.Frame < 0 {
		sign = "-"
		if h < 0 {
			h = -h
		}
	}
	return fmt.Sprintf("%s%02d:%02d:%02d%s%02d", sign, h, m, s, sep, f)
}

// FromFields is the frame a label names at rate r: an error for a field
// out of its range, or a frame number drop-frame leaves out.
func FromFields(h, m, s, f int64, r Rate) (Timecode, error) {
	if m < 0 || m > 59 || s < 0 || s > 59 || f < 0 || f >= r.Base || h < 0 {
		return Timecode{}, fmt.Errorf("%02d:%02d:%02d:%02d is no timecode at %s", h, m, s, f, r)
	}
	n := ((h*60+m)*60+s)*r.Base + f
	if r.Drop {
		d := r.dropped()
		if s == 0 && f < d && m%10 != 0 {
			return Timecode{}, fmt.Errorf("%02d:%02d:%02d;%02d is a frame number %s drop-frame leaves out", h, m, s, f, r)
		}
		mins := h*60 + m
		n -= d * (mins - mins/10)
	}
	return Timecode{n, r}, nil
}

// ErrSyntax is the error of a time that is not written as one.
var ErrSyntax = errors.New("not a time")

// Parse reads a SMPTE timecode at rate r: HH:MM:SS:FF, with ; (or . or ,)
// before the frames as well (a drop-frame label is read as one at a
// drop-frame rate, as written at the others).
func Parse(s string, r Rate) (Timecode, error) {
	s = strings.TrimSpace(s)
	if len(s) < 4 {
		return Timecode{}, fmt.Errorf("%q: %w", s, ErrSyntax)
	}
	i := strings.LastIndexAny(s, ":;.,")
	if i < 0 {
		return Timecode{}, fmt.Errorf("%q: %w", s, ErrSyntax)
	}
	parts := strings.Split(s[:i], ":")
	if len(parts) != 3 {
		return Timecode{}, fmt.Errorf("%q: %w", s, ErrSyntax)
	}
	var v [4]int64
	for k, p := range append(parts, s[i+1:]) {
		n, err := strconv.ParseInt(p, 10, 64)
		if err != nil || p == "" || p[0] == '-' || p[0] == '+' {
			return Timecode{}, fmt.Errorf("%q: %w", s, ErrSyntax)
		}
		v[k] = n
	}
	return FromFields(v[0], v[1], v[2], v[3], r)
}

// ParseClock reads a clock time: HH:MM:SS,mmm (SRT), HH:MM:SS.mmm or
// MM:SS.mmm (WebVTT), fewer or more digits of the fraction too; or
// seconds alone, 12.5 (an Audacity label's).
func ParseClock(s string) (time.Duration, error) {
	t := strings.TrimSpace(s)
	neg := strings.HasPrefix(t, "-")
	whole, frac, hasFrac := strings.Cut(strings.Replace(strings.TrimPrefix(t, "-"), ",", ".", 1), ".")
	d, ok := clockFields(whole)
	if hasFrac {
		f, fok := fraction(frac)
		d, ok = d+f, ok && fok
	}
	if !ok {
		return 0, fmt.Errorf("%q: %w", s, ErrSyntax)
	}
	if neg {
		d = -d
	}
	return d, nil
}

// digits reads a number of digits only.
func digits(p string) (int64, bool) {
	if p == "" || p[0] < '0' || p[0] > '9' {
		return 0, false
	}
	n, err := strconv.ParseInt(p, 10, 64)
	return n, err == nil
}

// clockFields reads [[HH:]MM:]SS: the minutes and seconds under 60.
func clockFields(whole string) (time.Duration, bool) {
	parts := strings.Split(whole, ":")
	if len(parts) > 3 {
		return 0, false
	}
	var d time.Duration
	for k, p := range parts {
		n, ok := digits(p)
		if !ok || k > 0 && n > 59 {
			return 0, false
		}
		d = d*60 + time.Duration(n)*time.Second
	}
	return d, true
}

// fraction reads a second's fraction's digits (to the nanosecond).
func fraction(frac string) (time.Duration, bool) {
	n, ok := digits(frac)
	if !ok || len(frac) > 9 {
		return 0, false
	}
	for range 9 - len(frac) {
		n *= 10
	}
	return time.Duration(n), true
}

// ParseAny reads a time as either: a SMPTE timecode at rate r (four
// fields: 01:00:02:12, or ; before the frames) or a clock time
// (ParseClock), as the clock time it is.
func ParseAny(s string, r Rate) (time.Duration, error) {
	t := strings.TrimSpace(s)
	if strings.Count(t, ":") == 3 || strings.Count(t, ":") == 2 && strings.Contains(t, ";") {
		tc, err := Parse(t, r)
		if err != nil {
			return 0, err
		}
		return tc.Duration(), nil
	}
	return ParseClock(t)
}

// Clock writes a clock time as HH:MM:SS followed by sep and the
// milliseconds (rounded): sep ',' for SRT, '.' for WebVTT.
func Clock(d time.Duration, sep byte) string {
	sign := ""
	if d < 0 {
		sign, d = "-", -d
	}
	ms := (d + time.Millisecond/2) / time.Millisecond
	return fmt.Sprintf("%s%02d:%02d:%02d%c%03d", sign, ms/3600000, ms/60000%60, ms/1000%60, sep, ms%1000)
}
