package timecode

import (
	"testing"
	"time"
)

func TestDropFrameLabels(t *testing.T) {
	for _, c := range []struct {
		r     Rate
		frame int64
		label string
	}{
		{R2997DF, 0, "00:00:00;00"},
		{R2997DF, 1799, "00:00:59;29"},
		{R2997DF, 1800, "00:01:00;02"},
		{R2997DF, 17981, "00:09:59;29"},
		{R2997DF, 17982, "00:10:00;00"},
		{R2997DF, 17982 + 1800, "00:11:00;02"},
		{R2997DF, 107892, "01:00:00;00"},
		{R5994DF, 3599, "00:00:59;59"},
		{R5994DF, 3600, "00:01:00;04"},
		{R5994DF, 215784, "01:00:00;00"},
		{R2997NDF, 108000, "01:00:00:00"},
		{R25, 25*3600 + 25*62 + 3, "01:01:02:03"},
		{R23976, 24, "00:00:01:00"},
	} {
		tc := Timecode{c.frame, c.r}
		if got := tc.String(); got != c.label {
			t.Errorf("%s frame %d: %s, want %s", c.r, c.frame, got, c.label)
		}
		back, err := Parse(c.label, c.r)
		if err != nil || back.Frame != c.frame {
			t.Errorf("%s %s: frame %d (%v), want %d", c.r, c.label, back.Frame, err, c.frame)
		}
	}
	// every frame of the first 11 minutes and around an hour, both ways
	for _, r := range []Rate{R2997DF, R5994DF} {
		for _, from := range []int64{0, r.Base * 3600 * 2} {
			for n := from; n < from+r.Base*60*11; n++ {
				tc := Timecode{n, r}
				back, err := Parse(tc.String(), r)
				if err != nil || back.Frame != n {
					t.Fatalf("%s frame %d is %s, read back as %d (%v)", r, n, tc, back.Frame, err)
				}
			}
		}
	}
	if _, err := Parse("00:01:00;01", R2997DF); err == nil {
		t.Error("00:01:00;01 is left out at 29.97 DF")
	}
	if _, err := Parse("00:10:00;01", R2997DF); err != nil {
		t.Errorf("00:10:00;01 is kept at 29.97 DF: %v", err)
	}
	if _, err := Parse("00:00:00:25", R25); err == nil {
		t.Error("frame 25 is no frame at 25 fps")
	}
}

func TestClockTime(t *testing.T) {
	// a 29.97 non-drop hour is 3603.6 s of clock; a drop-frame one 3600 s (to 3.6 ms)
	if d := (Timecode{108000, R2997NDF}).Duration(); d != 3603600*time.Millisecond {
		t.Errorf("NDF hour: %v", d)
	}
	if d := (Timecode{107892, R2997DF}).Duration(); d < 3599990*time.Millisecond || d > 3600000*time.Millisecond {
		t.Errorf("DF hour: %v", d)
	}
	for _, r := range []Rate{R23976, R24, R25, R2997DF, R2997NDF, R30, R50, R5994DF, R5994NDF} {
		for n := int64(0); n < 5000; n += 7 {
			// a frame's start, written to the millisecond, is that frame
			ms, err := ParseClock(Clock(r.Duration(n), ','))
			if err != nil {
				t.Fatal(err)
			}
			if got := r.Frames(ms); got != n {
				t.Fatalf("%s frame %d: %s is frame %d", r, n, Clock(r.Duration(n), ','), got)
			}
		}
	}
	tc := At(90*time.Second, R25)
	if tc.String() != "00:01:30:00" || tc.Add(30).String() != "00:01:31:05" || tc.Add(30).Sub(tc) != 30 {
		t.Errorf("arithmetic: %s %s", tc, tc.Add(30))
	}
	if got := tc.To(R2997DF).String(); got != "00:01:29;29" && got != "00:01:30;00" {
		t.Errorf("converted: %s", got)
	}
	if got := (Timecode{-25, R25}).String(); got != "-00:00:01:00" {
		t.Errorf("negative: %s", got)
	}
}

func TestParseClock(t *testing.T) {
	for in, want := range map[string]time.Duration{
		"00:00:01,500": 1500 * time.Millisecond,
		"01:02:03.004": time.Hour + 2*time.Minute + 3*time.Second + 4*time.Millisecond,
		"02:03.5":      2*time.Minute + 3500*time.Millisecond,
		"12.345678":    12345678 * time.Microsecond,
		"7":            7 * time.Second,
	} {
		got, err := ParseClock(in)
		if err != nil || got != want {
			t.Errorf("%s: %v (%v), want %v", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "a", "00:61:00", "1:2:3:4", "1.", "00:00:01,-5"} {
		if _, err := ParseClock(bad); err == nil {
			t.Errorf("%q read", bad)
		}
	}
	if d, err := ParseAny("00:00:02:12", R24); err != nil || d != 2500*time.Millisecond {
		t.Errorf("ParseAny SMPTE: %v %v", d, err)
	}
	if d, err := ParseAny("00:00:02,500", R24); err != nil || d != 2500*time.Millisecond {
		t.Errorf("ParseAny clock: %v %v", d, err)
	}
	if Clock(3723004*time.Millisecond, ',') != "01:02:03,004" {
		t.Error(Clock(3723004*time.Millisecond, ','))
	}
}

func TestParseRate(t *testing.T) {
	for in, want := range map[string]Rate{
		"23.976": R23976, "23.98": R23976, "30df": R2997DF, "60 DF": R5994DF, "24": R24, "25fps": R25,
		"29.97 DF": R2997DF, "29.97df": R2997DF,
		"29.97": R2997NDF, "29.97 NDF": R2997NDF, "30": R30, "50": R50, "59.94DF": R5994DF, "59.94": R5994NDF,
	} {
		got, err := ParseRate(in)
		if err != nil || got != want {
			t.Errorf("%s: %v %v", in, got, err)
		}
	}
	if _, err := ParseRate("48"); err == nil {
		t.Error("48 read")
	}
	if R2997DF.String() != "29.97df" {
		t.Error(R2997DF.String())
	}
}
