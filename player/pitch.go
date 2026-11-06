package player

import (
	"fmt"
	"math"
)

// Pitch is one note heard in a band. Note is a pitch class, 0 for C through
// 11 for B. Cents is how far Freq sits from the nearest equal-tempered note
// tuned to A4 = 440 Hz, sharp when positive.
type Pitch struct {
	Freq  float64
	Note  int
	Cents float64
	OK    bool
}

// Tones is the bass, the middle and the high note of one snapshot.
type Tones struct {
	Bass, Mid, High Pitch
}

const (
	pitchN   = 4096
	pitchHop = 2048
)

var noteNames = [12]string{"C", "C#", "D", "Eb", "E", "F", "F#", "G", "Ab", "A", "Bb", "B"}

var intervalNames = [12]string{
	"root", "min 2nd", "maj 2nd", "min 3rd", "maj 3rd", "4th",
	"b5", "5th", "min 6th", "6th", "min 7th", "maj 7th",
}

// NoteName is the spelling of a pitch class. 0 is C.
func NoteName(n int) string {
	return noteNames[mod12(n)]
}

// IntervalText is the semitone distance from root up to note, and the same
// distance down the other way, plus a short name. octave replaces "root"
// when the note is the root's pitch class in a higher octave.
func IntervalText(note, root int, octave bool) (span, name string) {
	up := mod12(note - root)
	name = intervalNames[up]
	if up == 0 && octave {
		name = "octave"
	}
	return fmt.Sprintf("%+d / %+d", up, up-12), name
}

// FormatHz prints a frequency in a stable shape. An absent one is a dash.
func FormatHz(freq float64) string {
	if freq <= 0 || math.IsNaN(freq) || math.IsInf(freq, 0) {
		return "—"
	}
	if freq >= 1000 {
		return fmt.Sprintf("%.0f Hz", freq)
	}
	return fmt.Sprintf("%.1f Hz", freq)
}

// FormatCents prints how sharp or flat a note is. Zero has no sign.
func FormatCents(cents float64) string {
	if math.IsNaN(cents) || math.IsInf(cents, 0) {
		return "—"
	}
	n := int(math.Round(cents))
	if n == 0 {
		return "0 c"
	}
	return fmt.Sprintf("%+d c", n)
}

// SameClassFloor is the lowest frequency among the tones that share note.
func SameClassFloor(t Tones, note int) float64 {
	low := 0.0
	for _, p := range []Pitch{t.Bass, t.Mid, t.High} {
		if !p.OK || p.Note != mod12(note) {
			continue
		}
		if low == 0 || p.Freq < low {
			low = p.Freq
		}
	}
	return low
}

func mod12(n int) int {
	n %= 12
	if n < 0 {
		n += 12
	}
	return n
}

func pitchFromFreq(freq float64) Pitch {
	if freq < 20 || freq > 16000 || math.IsNaN(freq) || math.IsInf(freq, 0) {
		return Pitch{}
	}
	midi := 69 + 12*math.Log2(freq/440)
	nearest := math.Round(midi)
	return Pitch{Freq: freq, Note: mod12(int(nearest)), Cents: (midi - nearest) * 100, OK: true}
}

// pushPitch keeps the last stretch of audio and, a few dozen times a second,
// names the strongest peak in the bass, the middle and the high.
func (m *meters) pushPitch(x float64) {
	y := x - m.hpX + 0.996*m.hpY
	m.hpX, m.hpY = x, y
	m.ring[m.ringAt] = y
	m.ringAt++
	if m.ringAt == pitchN {
		m.ringAt = 0
	}
	if m.heard < pitchN {
		m.heard++
	}
	m.since++
	if m.heard < pitchN || m.since < pitchHop {
		return
	}
	m.since = 0
	m.analyzePitch()
	m.snapshot()
}

func (m *meters) analyzePitch() {
	start := m.ringAt
	for i := range pitchN {
		s := m.ring[(start+i)%pitchN]
		w := 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(pitchN))
		m.pitchSpec[i] = complex(s*w, 0)
	}
	fft(m.pitchSpec[:], false)
	m.tones.Bass = m.take(m.tones.Bass, bandPeak(m.pitchSpec[:], 40, 220, true), &m.missB)
	m.tones.Mid = m.take(m.tones.Mid, bandPeak(m.pitchSpec[:], 220, 1800, false), &m.missM)
	m.tones.High = m.take(m.tones.High, bandPeak(m.pitchSpec[:], 1800, 8000, false), &m.missH)
}

// take keeps a note that blinks out for a moment, and eases a small bend so
// the cents do not flicker. A step of a semitone or more replaces it.
func (m *meters) take(prev, next Pitch, miss *int) Pitch {
	if !next.OK {
		*miss++
		if prev.OK && *miss < 5 {
			return prev
		}
		return Pitch{}
	}
	*miss = 0
	if prev.OK && prev.Freq > 0 && math.Abs(next.Freq-prev.Freq)/prev.Freq < 0.03 {
		next = pitchFromFreq(prev.Freq*0.6 + next.Freq*0.4)
	}
	return next
}

func bandPeak(spec []complex128, loHz, hiHz float64, fundamental bool) Pitch {
	n := len(spec)
	lo := int(math.Ceil(loHz * float64(n) / sampleRate))
	hi := int(math.Floor(hiHz * float64(n) / sampleRate))
	if lo < 1 {
		lo = 1
	}
	if hi > n/2-1 {
		hi = n/2 - 1
	}
	if hi <= lo {
		return Pitch{}
	}
	best, bestM := lo, 0.0
	for k := lo; k <= hi; k++ {
		if mag := magAt(spec, k); mag > bestM {
			best, bestM = k, mag
		}
	}
	if bestM/(float64(n)/4) < 0.025 {
		return Pitch{}
	}
	if fundamental {
		if half := best / 2; half >= lo && magAt(spec, half) >= bestM*0.45 {
			best = half
		}
	}
	delta := 0.0
	if best > 1 && best < n/2-1 {
		a := magAt(spec, best-1)
		b := magAt(spec, best)
		g := magAt(spec, best+1)
		denom := a - 2*b + g
		if denom != 0 {
			delta = 0.5 * (a - g) / denom
		}
		if delta > 1 {
			delta = 1
		} else if delta < -1 {
			delta = -1
		}
	}
	return pitchFromFreq((float64(best) + delta) * sampleRate / float64(n))
}

func magAt(spec []complex128, k int) float64 {
	return math.Hypot(real(spec[k]), imag(spec[k]))
}
