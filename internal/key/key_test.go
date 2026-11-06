package key

import (
	"math"
	"testing"
)

func TestMajorAndMinorTriadsNameTheirTonic(t *testing.T) {
	// C E G, two octaves, is C major.
	c := chord(22050, 3, 261.63, 329.63, 392.00, 523.25)
	got, ok := Detect(c, 22050)
	if !ok || got.Note != 0 || got.Minor || Name(got.Note, got.Minor) != "C major" {
		t.Fatalf("C major = %+v ok=%v", got, ok)
	}
	// A C E is A minor.
	a := chord(22050, 3, 220.00, 261.63, 329.63, 440.00)
	got, ok = Detect(a, 22050)
	if !ok || got.Note != 9 || !got.Minor || Name(got.Note, got.Minor) != "A minor" {
		t.Fatalf("A minor = %+v ok=%v", got, ok)
	}
	// D F# A is D major.
	d := chord(22050, 3, 293.66, 369.99, 440.00, 587.33)
	got, ok = Detect(d, 22050)
	if !ok || got.Note != 2 || got.Minor || Name(got.Note, got.Minor) != "D major" {
		t.Fatalf("D major = %+v ok=%v", got, ok)
	}
}

func TestSilenceHasNoKey(t *testing.T) {
	if _, ok := Detect(make([]int16, 22050*2), 22050); ok {
		t.Fatal("silence produced a key")
	}
	if _, ok := Detect(make([]int16, 100), 22050); ok {
		t.Fatal("a short clip produced a key")
	}
}

func chord(rate int, seconds float64, freqs ...float64) []int16 {
	n := int(float64(rate) * seconds)
	out := make([]int16, n)
	for i := range n {
		var s float64
		for _, f := range freqs {
			s += math.Sin(2 * math.Pi * f * float64(i) / float64(rate))
		}
		s /= float64(len(freqs))
		out[i] = int16(s * 20000)
	}
	return out
}
