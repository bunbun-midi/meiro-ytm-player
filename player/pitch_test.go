package player

import (
	"math"
	"testing"
)

func TestIntervalTextNamesTheDistanceFromTheRoot(t *testing.T) {
	span, name := IntervalText(7, 0, false)
	if span != "+7 / -5" || name != "5th" {
		t.Fatalf("a fifth = %s %s", span, name)
	}
	span, name = IntervalText(4, 0, false)
	if span != "+4 / -8" || name != "maj 3rd" {
		t.Fatalf("a major third = %s %s", span, name)
	}
	span, name = IntervalText(3, 0, false)
	if span != "+3 / -9" || name != "min 3rd" {
		t.Fatalf("a minor third = %s %s", span, name)
	}
	span, name = IntervalText(10, 0, false)
	if span != "+10 / -2" || name != "min 7th" {
		t.Fatalf("a minor seventh = %s %s", span, name)
	}
	span, name = IntervalText(11, 0, false)
	if span != "+11 / -1" || name != "maj 7th" {
		t.Fatalf("a major seventh = %s %s", span, name)
	}
	span, name = IntervalText(0, 0, false)
	if span != "+0 / -12" || name != "root" {
		t.Fatalf("the root = %s %s", span, name)
	}
	_, name = IntervalText(0, 0, true)
	if name != "octave" {
		t.Fatalf("a higher root = %s", name)
	}
	if NoteName(0) != "C" || NoteName(1) != "C#" || NoteName(3) != "Eb" || NoteName(-1) != "B" {
		t.Fatalf("names %s %s %s %s", NoteName(0), NoteName(1), NoteName(3), NoteName(-1))
	}
	if FormatHz(82.4) != "82.4 Hz" || FormatHz(1760) != "1760 Hz" || FormatHz(0) != "—" {
		t.Fatalf("Hz %s %s %s", FormatHz(82.4), FormatHz(1760), FormatHz(0))
	}
	if FormatCents(0.2) != "0 c" || FormatCents(12.4) != "+12 c" || FormatCents(-8.2) != "-8 c" {
		t.Fatalf("cents %s %s %s", FormatCents(0.2), FormatCents(12.4), FormatCents(-8.2))
	}
}

func TestPitchFromFreqUsesA440(t *testing.T) {
	a := pitchFromFreq(440)
	if !a.OK || a.Note != 9 || math.Abs(a.Cents) > 0.01 {
		t.Fatalf("440 Hz = %+v", a)
	}
	c := pitchFromFreq(440 * math.Pow(2, 3.0/12))
	if !c.OK || c.Note != 0 || math.Abs(c.Cents) > 0.01 {
		t.Fatalf("C above A = %+v", c)
	}
	sharp := pitchFromFreq(445)
	if sharp.Note != 9 || sharp.Cents < 15 || sharp.Cents > 25 {
		t.Fatalf("445 Hz = %+v", sharp)
	}
}

func TestLevelMeterRisesWithinAMillisecondAndHolds(t *testing.T) {
	m := newMeters()
	for range levelHop {
		m.sample(1, 0.5)
	}
	got := m.load()
	if got.Left < 0.99 || got.Right < 0.49 {
		t.Fatalf("peak after one millisecond = %v %v", got.Left, got.Right)
	}
	for range levelHop {
		m.sample(0, 0)
	}
	held := m.load()
	if held.Left < 0.99 {
		t.Fatalf("the peak fell during its hold to %v", held.Left)
	}
}

func TestSilenceHasNoNote(t *testing.T) {
	m := newMeters()
	for range pitchN + pitchHop {
		m.sample(0, 0)
	}
	got := m.load().Tones
	if got.Bass.OK || got.Mid.OK || got.High.OK {
		t.Fatalf("silence named %+v", got)
	}
}

func TestDetectsBassMidAndHigh(t *testing.T) {
	m := newMeters()
	const bass, mid, high = 110.0, 440.0, 3520.0
	for i := range sampleRate {
		th := float64(i) / sampleRate
		s := 0.45*math.Sin(2*math.Pi*bass*th) + 0.35*math.Sin(2*math.Pi*mid*th) + 0.28*math.Sin(2*math.Pi*high*th)
		m.sample(s, s)
	}
	got := m.load().Tones
	if !nearHz(got.Bass, bass) || got.Bass.Note != 9 {
		t.Fatalf("bass %+v", got.Bass)
	}
	if !nearHz(got.Mid, mid) || got.Mid.Note != 9 || math.Abs(got.Mid.Cents) > 15 {
		t.Fatalf("mid %+v", got.Mid)
	}
	if !nearHz(got.High, high) || got.High.Note != 9 {
		t.Fatalf("high %+v", got.High)
	}
}

func nearHz(p Pitch, want float64) bool {
	return p.OK && math.Abs(p.Freq-want) < 4
}
