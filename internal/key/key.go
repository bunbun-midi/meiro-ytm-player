// Package key names the key of a passage of music.
//
// The estimate is the Krumhansl–Schmuckler algorithm: a pitch-class profile
// of the audio is correlated with the probe-tone ratings published by
// Krumhansl and Kessler in 1982, once for each major and minor tonic. The
// ratings are the numbers from that paper. The rest of the method is
// implemented here.
package key

import "math"

// Result is the tonic of a passage. Note is a pitch class, 0 for C through
// 11 for B. Minor is set when the minor profile won.
type Result struct {
	Note  int
	Minor bool
}

// Name is the tonic and its mode, as in "A minor" or "C major".
func Name(note int, minor bool) string {
	mode := "major"
	if minor {
		mode = "minor"
	}
	return noteName(note) + " " + mode
}

var noteNames = [12]string{"C", "C#", "D", "Eb", "E", "F", "F#", "G", "Ab", "A", "Bb", "B"}

func noteName(n int) string {
	n %= 12
	if n < 0 {
		n += 12
	}
	return noteNames[n]
}

// Krumhansl–Kessler probe-tone ratings, C at index 0.
var (
	majorProfile = [12]float64{6.35, 2.23, 3.48, 2.33, 4.38, 4.09, 2.52, 5.19, 2.39, 3.66, 2.29, 2.88}
	minorProfile = [12]float64{6.33, 2.68, 3.52, 5.38, 2.60, 3.53, 2.54, 4.75, 3.98, 2.69, 3.34, 3.17}
)

const fftN = 4096

// Detect reads mono signed-16 PCM and reports a key when one profile fits
// clearly better than the rest. A short clip, or one with no pitched sound,
// reports false.
func Detect(pcm []int16, sampleRate int) (Result, bool) {
	if sampleRate < 8000 || len(pcm) < fftN*2 {
		return Result{}, false
	}
	var chroma [12]float64
	spec := make([]complex128, fftN)
	hop := fftN / 2
	frames := 0
	for start := 0; start+fftN <= len(pcm); start += hop {
		var max float64
		for i := range fftN {
			w := 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(fftN))
			spec[i] = complex(float64(pcm[start+i])/32768*w, 0)
		}
		fft(spec)
		mags := make([]float64, fftN/2)
		for k := 1; k < fftN/2; k++ {
			mags[k] = math.Hypot(real(spec[k]), imag(spec[k]))
			if mags[k] > max {
				max = mags[k]
			}
		}
		if max < 1e-4 {
			continue
		}
		floor := max * 0.02
		for k := 2; k < fftN/2-1; k++ {
			if mags[k] < floor || mags[k] < mags[k-1] || mags[k] < mags[k+1] {
				continue
			}
			freq := float64(k) * float64(sampleRate) / fftN
			addChroma(&chroma, freq, mags[k])
		}
		frames++
	}
	if frames < 4 {
		return Result{}, false
	}
	return bestKey(chroma)
}

func addChroma(chroma *[12]float64, freq, mag float64) {
	if freq < 55 || freq > 5000 || mag <= 0 {
		return
	}
	pc := math.Mod(69+12*math.Log2(freq/440), 12)
	if pc < 0 {
		pc += 12
	}
	i := int(math.Floor(pc))
	frac := pc - float64(i)
	chroma[i%12] += mag * (1 - frac)
	chroma[(i+1)%12] += mag * frac
}

// bestKey keeps a tonic only when its correlation leads the next best by a
// clear margin, so noise does not invent a key.
func bestKey(chroma [12]float64) (Result, bool) {
	best, second := -2.0, -2.0
	var won Result
	for tonic := range 12 {
		if s := pearson(chroma, rotate(majorProfile, tonic)); s > best {
			second = best
			best = s
			won = Result{Note: tonic}
		} else if s > second {
			second = s
		}
		if s := pearson(chroma, rotate(minorProfile, tonic)); s > best {
			second = best
			best = s
			won = Result{Note: tonic, Minor: true}
		} else if s > second {
			second = s
		}
	}
	if best < 0.5 || best-second < 0.04 {
		return Result{}, false
	}
	return won, true
}

func rotate(profile [12]float64, tonic int) [12]float64 {
	var out [12]float64
	for i := range 12 {
		out[i] = profile[(i-tonic+12)%12]
	}
	return out
}

func pearson(a, b [12]float64) float64 {
	var ma, mb float64
	for i := range 12 {
		ma += a[i]
		mb += b[i]
	}
	ma /= 12
	mb /= 12
	var num, da, db float64
	for i := range 12 {
		x, y := a[i]-ma, b[i]-mb
		num += x * y
		da += x * x
		db += y * y
	}
	if da == 0 || db == 0 {
		return 0
	}
	return num / math.Sqrt(da*db)
}

func fft(a []complex128) {
	n := len(a)
	for i, j := 1, 0; i < n; i++ {
		bit := n >> 1
		for j&bit != 0 {
			j &^= bit
			bit >>= 1
		}
		j |= bit
		if i < j {
			a[i], a[j] = a[j], a[i]
		}
	}
	for length := 2; length <= n; length <<= 1 {
		ang := 2 * math.Pi / float64(length)
		wlen := complex(math.Cos(ang), math.Sin(ang))
		for i := 0; i < n; i += length {
			w := 1 + 0i
			half := length / 2
			for j := 0; j < half; j++ {
				u := a[i+j]
				v := a[i+j+half] * w
				a[i+j] = u + v
				a[i+j+half] = u - v
				w *= wlen
			}
		}
	}
}
