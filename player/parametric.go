package player

import (
	"io"
	"math"
	"sync/atomic"
)

// ParamBands is how many peaks a parametric equaliser holds.
const ParamBands = 8

// EQPoint is one peak: its frequency in hertz, its gain in dB, and its Q.
type EQPoint struct {
	FreqHz float64
	GainDB float64
	Q      float64
}

// paramConfig is one published curve. after is whether it follows the bass
// boost. bypass is a curve that changes nothing, so the reader copies.
type paramConfig struct {
	bands  [ParamBands]biquad
	gain   float64
	used   int
	after  bool
	bypass bool
}

// parametric is the curve the audio thread reads. The control thread
// publishes a new config; the readers own their filter state.
type parametric struct {
	target atomic.Pointer[paramConfig]
}

func newParametric(points []EQPoint, after bool) *parametric {
	p := &parametric{}
	p.Set(points, after)
	return p
}

// ResponseDB is how many dB the curve adds at freq, before the makeup gain
// that keeps a boost from clipping. A point sits on this curve.
func ResponseDB(points []EQPoint, freq float64) float64 {
	if freq <= 0 {
		return 0
	}
	w := 2 * math.Pi * freq / sampleRate
	cw, sw := math.Cos(w), math.Sin(w)
	db := 0.0
	for _, point := range points {
		if point.GainDB == 0 || point.Q <= 0 {
			continue
		}
		mag := biquadMag(peakingAt(point.FreqHz, point.GainDB, point.Q), cw, sw)
		if mag > 0 {
			db += 20 * math.Log10(mag)
		}
	}
	return db
}

func biquadMag(b biquad, cw, sw float64) float64 {
	c2 := cw*cw - sw*sw
	s2 := 2 * cw * sw
	nr := b.b0 + b.b1*cw + b.b2*c2
	ni := -b.b1*sw - b.b2*s2
	dr := 1 + b.a1*cw + b.a2*c2
	di := -b.a1*sw - b.a2*s2
	den := math.Hypot(dr, di)
	if den == 0 {
		return 0
	}
	return math.Hypot(nr, ni) / den
}

// Set publishes points. A point with no gain is left out of the filter, and
// a curve of those is not run at all.
func (p *parametric) Set(points []EQPoint, after bool) {
	config := &paramConfig{gain: 1, after: after, bypass: true}
	for i := range config.bands {
		config.bands[i] = biquad{b0: 1}
	}
	boost := 0.0
	for _, point := range points {
		if config.used >= ParamBands {
			break
		}
		if point.GainDB == 0 || math.IsNaN(point.GainDB) || math.IsNaN(point.FreqHz) {
			continue
		}
		freq := min(max(point.FreqHz, 20), 20000)
		q := point.Q
		if q <= 0 || math.IsNaN(q) {
			q = 1
		}
		config.bands[config.used] = peakingAt(freq, point.GainDB, q)
		config.used++
		boost = max(boost, math.Abs(point.GainDB))
		config.bypass = false
	}
	if boost > 0 {
		config.gain = math.Pow(10, -boost/20)
	}
	p.target.Store(config)
}

// paramReader is one seat in the chain, either before the bass boost or
// after it. The seat the published curve does not name copies samples
// straight through, so the order can change without rebuilding the chain.
type paramReader struct {
	reader io.Reader
	eq     *parametric
	before bool

	config    *paramConfig
	coeffs    [ParamBands]biquad
	steps     [ParamBands]biquad
	gain      float64
	gainStep  float64
	remaining int
	states    [ParamBands]filterState

	pending []byte
	ready   []byte
	scratch [32 * 1024]byte
	readErr error
}

func newParamReader(reader io.Reader, eq *parametric, before bool) *paramReader {
	config := eq.target.Load()
	r := &paramReader{reader: reader, eq: eq, before: before, config: config, gain: 1}
	if config != nil {
		r.coeffs = config.bands
		r.gain = config.gain
	}
	return r
}

func (r *paramReader) Read(out []byte) (int, error) {
	if len(out) == 0 {
		return 0, nil
	}
	if len(r.ready) > 0 {
		return r.readReady(out)
	}
	config := r.eq.target.Load()
	if config == nil || config.after == r.before || config.bypass {
		return r.reader.Read(out)
	}
	wanted := min(max(len(out)-len(out)%4, 4), len(r.scratch))
	for len(r.pending) < wanted && r.readErr == nil {
		need := min(wanted-len(r.pending)+3, len(r.scratch))
		n, err := r.reader.Read(r.scratch[:need])
		r.pending = append(r.pending, r.scratch[:n]...)
		if err != nil {
			r.readErr = err
		}
		if n == 0 && err == nil {
			return 0, nil
		}
	}
	n := min(len(r.pending), wanted)
	n -= n % 4
	if n > 0 {
		r.refresh(config)
		r.process(r.pending[:n], config.used)
	} else if r.readErr != nil {
		n = min(len(r.pending), len(out))
	}
	r.ready = r.pending[:n]
	r.pending = r.pending[n:]
	return r.readReady(out)
}

func (r *paramReader) readReady(out []byte) (int, error) {
	n := copy(out, r.ready)
	r.ready = r.ready[n:]
	if n == 0 {
		if r.readErr != nil {
			return 0, r.readErr
		}
		return 0, nil
	}
	return n, nil
}

func (r *paramReader) refresh(target *paramConfig) {
	if target == r.config {
		return
	}
	r.config = target
	r.remaining = eqTransitionFrames
	r.gainStep = (target.gain - r.gain) / float64(eqTransitionFrames)
	for i, next := range target.bands {
		current := r.coeffs[i]
		r.steps[i] = biquad{
			b0: (next.b0 - current.b0) / float64(eqTransitionFrames),
			b1: (next.b1 - current.b1) / float64(eqTransitionFrames),
			b2: (next.b2 - current.b2) / float64(eqTransitionFrames),
			a1: (next.a1 - current.a1) / float64(eqTransitionFrames),
			a2: (next.a2 - current.a2) / float64(eqTransitionFrames),
		}
	}
}

func (r *paramReader) process(pcm []byte, used int) {
	for frame := 0; frame < len(pcm)/4; {
		frames := min(eqBlockFrames, len(pcm)/4-frame)
		if r.remaining > 0 {
			frames = min(frames, r.remaining)
			for i := range r.coeffs {
				r.coeffs[i].b0 += r.steps[i].b0 * float64(frames)
				r.coeffs[i].b1 += r.steps[i].b1 * float64(frames)
				r.coeffs[i].b2 += r.steps[i].b2 * float64(frames)
				r.coeffs[i].a1 += r.steps[i].a1 * float64(frames)
				r.coeffs[i].a2 += r.steps[i].a2 * float64(frames)
			}
			r.gain += r.gainStep * float64(frames)
		}
		for i := range frames {
			for channel := range channelCount {
				offset := (frame+i)*4 + channel*2
				sample := int16(uint16(pcm[offset]) | uint16(pcm[offset+1])<<8)
				value := float64(sample) / 32768
				for band := range used {
					coeff := r.coeffs[band]
					state := &r.states[band]
					output := coeff.b0*value + state.z1[channel]
					state.z1[channel] = coeff.b1*value - coeff.a1*output + state.z2[channel]
					state.z2[channel] = coeff.b2*value - coeff.a2*output
					value = output
				}
				value *= r.gain
				scaled := int(math.Round(value * 32768))
				scaled = min(max(scaled, math.MinInt16), math.MaxInt16)
				pcm[offset], pcm[offset+1] = byte(scaled), byte(scaled>>8)
			}
		}
		frame += frames
		if r.remaining > 0 {
			r.remaining -= frames
			if r.remaining == 0 {
				r.coeffs = r.config.bands
				r.gain = r.config.gain
			}
		}
	}
}
