package player

import (
	"errors"
	"io"
	"math"
	"sync/atomic"
)

// Blend is the second copy of the track. Rel is how many semitones it sits
// above the pitch slider, Fade is how far the horizontal fader sits toward
// that copy (0 is only the main voice, 1 is as far right as it goes), and
// Crossfade makes the fader trade one voice for the other. With Crossfade
// off, the main voice stays at full volume and the fader only adds the
// second one.
type Blend struct {
	Rel       float64
	Fade      float64
	Crossfade bool
}

// Compressor is the limiter after the two voices, the bass and the
// equaliser. Threshold, Knee and Makeup are dB. Ratio is the amount of
// reduction above the threshold, 1 for none. Attack and Release are
// milliseconds.
type Compressor struct {
	On        bool
	Threshold float64
	Ratio     float64
	Attack    float64
	Release   float64
	Knee      float64
	Makeup    float64
}

// Level is a snapshot of the sound after the limiter: the loudest recent
// sample on each channel, from 0 to 1, 32 spectrum bands in the same range,
// and the bass, middle and high notes heard in the latest stretch.
type Level struct {
	Left, Right float32
	Bands       [spectrumBands]float32
	Tones       Tones
}

const spectrumBands = 32

// DefaultCompressor leaves a single track alone and pulls a sum back once
// it passes full scale.
func DefaultCompressor() Compressor {
	return Compressor{On: true, Threshold: 0, Ratio: 20, Attack: 5, Release: 50}
}

// The limiter's ranges. The playback panel's sliders use the same ones.
const (
	MinCompThreshold = -60.0
	MaxCompThreshold = 0.0
	MinCompRatio     = 1.0
	MaxCompRatio     = 20.0
	MinCompAttack    = 0.1
	MaxCompAttack    = 200.0
	MinCompRelease   = 5.0
	MaxCompRelease   = 2000.0
	MinCompKnee      = 0.0
	MaxCompKnee      = 24.0
	MinCompMakeup    = 0.0
	MaxCompMakeup    = 24.0
)

func normalizeBlend(b Blend) Blend {
	if math.IsNaN(b.Rel) {
		b.Rel = 12
	}
	b.Rel = min(max(b.Rel, MinPitch), MaxPitch)
	if math.IsNaN(b.Fade) || b.Fade < 0 {
		b.Fade = 0
	} else if b.Fade > 1 {
		b.Fade = 1
	}
	return b
}

func normalizeComp(c Compressor) Compressor {
	c.Threshold = clampFinite(c.Threshold, MinCompThreshold, MaxCompThreshold)
	c.Ratio = clampFinite(c.Ratio, MinCompRatio, MaxCompRatio)
	c.Attack = clampFinite(c.Attack, MinCompAttack, MaxCompAttack)
	c.Release = clampFinite(c.Release, MinCompRelease, MaxCompRelease)
	c.Knee = clampFinite(c.Knee, MinCompKnee, MaxCompKnee)
	c.Makeup = clampFinite(c.Makeup, MinCompMakeup, MaxCompMakeup)
	return c
}

func clampFinite(v, lo, hi float64) float64 {
	if math.IsNaN(v) {
		return lo
	}
	return min(max(v, lo), hi)
}

// SetBlend retunes the second voice on the streams already open. A fader
// move is a gain change, so it does not restart the decode or leave a gap.
func (p *Player) SetBlend(b Blend) {
	b = normalizeBlend(b)
	p.mu.Lock()
	defer p.mu.Unlock()
	p.blend = b
	p.publishRate()
}

// Blend returns the second voice most recently chosen.
func (p *Player) Blend() Blend {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.blend
}

// SetCompressor publishes the limiter. It takes effect on the next block.
func (p *Player) SetCompressor(c Compressor) {
	c = normalizeComp(c)
	p.mu.Lock()
	defer p.mu.Unlock()
	p.comp = c
	p.publishComp()
}

// SetAnalysis chooses whether the spectrum and level meter run, whether
// notes are read, and how long a peak is held so the meter's frame rate can
// still show it. fps is 15, 30 or 60.
func (p *Player) SetAnalysis(meters, notes bool, fps int) {
	if p.meters == nil {
		return
	}
	p.meters.show.Store(meters)
	p.meters.notes.Store(notes)
	switch fps {
	case 15, 30, 60:
	default:
		fps = 60
	}
	hold := sampleRate * 2 / fps
	if hold < levelHold {
		hold = levelHold
	}
	p.meters.holdFor.Store(int64(hold))
}

// Levels is the latest spectrum and stereo peak. The playback panel reads
// it while it draws.
func (p *Player) Levels() Level {
	if p.meters == nil {
		return Level{}
	}
	return p.meters.load()
}

// voiceGains is how loud each voice is at this fader position. Crossfade
// is equal-power, so the middle is not quieter than either end. Otherwise
// the main voice stays at 1 and the fader adds the second.
func voiceGains(fade float64, crossfade bool) (main, oct float64) {
	if fade < 0 {
		fade = 0
	} else if fade > 1 {
		fade = 1
	}
	if !crossfade {
		return 1, fade
	}
	return math.Cos(fade * math.Pi / 2), math.Sin(fade * math.Pi / 2)
}

// pcmFan lets two readers take the same bytes from one stream. Each keeps
// its own cursor. Bytes both have passed are dropped. One audio thread
// pulls both, so the fan has no lock.
type pcmFan struct {
	src     io.Reader
	buf     []byte
	base    int
	pos     [2]int
	err     error
	seen    uint64
	scratch [8192]byte
}

type fanBranch struct {
	fan *pcmFan
	id  int
}

func (f *pcmFan) branch(id int) io.Reader { return fanBranch{fan: f, id: id} }

func (b fanBranch) Read(p []byte) (int, error) { return b.fan.read(b.id, p) }

func (f *pcmFan) epoch() uint64 {
	if e, ok := f.src.(interface{ Epoch() uint64 }); ok {
		return e.Epoch()
	}
	return f.seen
}

func (f *pcmFan) resetBuf() {
	f.buf = nil
	f.base = 0
	f.pos = [2]int{}
	f.err = nil
}

func (f *pcmFan) read(id int, p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if ep := f.epoch(); ep != f.seen {
		f.resetBuf()
		f.seen = ep
		return 0, errJumped
	}
	want := f.pos[id] + len(p)
	for f.base+len(f.buf) < want && f.err == nil {
		n, err := f.src.Read(f.scratch[:])
		if errors.Is(err, errJumped) {
			f.resetBuf()
			f.seen = f.epoch()
			return 0, errJumped
		}
		if n > 0 {
			f.buf = append(f.buf, f.scratch[:n]...)
		}
		if err != nil {
			f.err = err
			break
		}
		if n == 0 {
			f.err = io.ErrNoProgress
			break
		}
	}
	have := f.base + len(f.buf)
	if f.pos[id] >= have {
		if f.err != nil {
			return 0, f.err
		}
		return 0, nil
	}
	end := want
	if end > have {
		end = have
	}
	n := copy(p, f.buf[f.pos[id]-f.base:end-f.base])
	f.pos[id] += n
	f.compact()
	if n < len(p) && f.err != nil {
		return n, f.err
	}
	return n, nil
}

func (f *pcmFan) compact() {
	low := f.pos[0]
	if f.pos[1] < low {
		low = f.pos[1]
	}
	drop := low - f.base
	if drop < len(f.scratch) {
		return
	}
	copy(f.buf, f.buf[drop:])
	f.buf = f.buf[:len(f.buf)-drop]
	f.base += drop
}

// catchUp forgets source the second voice has not read once that voice is
// silent, so the shared buffer does not keep the rest of the song.
func (f *pcmFan) catchUp() {
	if f.pos[1] < f.pos[0] {
		f.pos[1] = f.pos[0]
	}
	f.compact()
}

// voiceMix is the main pitch and the second one. Both can read one fan of
// the decoded PCM. While the second voice is silent it is not read and its
// stretcher does not run; the fan drops the source it will not use. Opening
// the fader starts that voice from the source position the main voice has
// reached. While a fade is still moving, both voices run and stay on the
// same moment of the recording.
type voiceMix struct {
	main *rateReader
	oct  *rateReader
	fan  *pcmFan
	src  io.Reader
	seen uint64
	live atomic.Pointer[blendLive]

	mainQ, octQ byteQueue
	scratch     [8192]byte
	mainG, octG float64
	ready       bool
	// octHeld is set while the second voice is fully silent and is not
	// being read. The next time it is audible, its reader starts clean.
	octHeld bool
	// onJump runs on the audio thread after a seek has discarded both
	// voices' buffers, before the samples from the new position are read.
	onJump func()
	// limit pulls the sum back under full scale before it is stored as
	// 16-bit samples. A later limiter, after the equaliser, catches a
	// boost that would clip again.
	limit compState
}

type blendLive struct {
	fade      float64
	crossfade bool
}

func newVoiceMix(src io.Reader, speed, pitch float64, stretch Stretch, blend Blend) *voiceMix {
	blend = normalizeBlend(blend)
	fan := &pcmFan{src: src}
	main := newRateReader(fan.branch(0), newRateControl(speed, pitch))
	main.set(speed, pitch, stretch)
	rel := clampVoice(pitch + blend.Rel)
	oct := newRateReader(fan.branch(1), newRateControl(speed, rel))
	oct.set(speed, rel, stretch)
	m := &voiceMix{main: main, oct: oct, fan: fan, src: src}
	m.setBlend(blend)
	return m
}

func clampVoice(semitones float64) float64 {
	if math.IsNaN(semitones) {
		return 0
	}
	return min(max(semitones, -VoicePitch), VoicePitch)
}

// tune moves both voices. The second one sits Rel above the main pitch.
// Both keep the playback speed, so each output frame is the same moment
// of the recording.
func (m *voiceMix) tune(speed, pitch float64, stretch Stretch, rel float64) {
	if m == nil {
		return
	}
	m.main.set(speed, pitch, stretch)
	m.oct.set(speed, clampVoice(pitch+rel), stretch)
}

func (m *voiceMix) storeComp(cfg Compressor) {
	if m == nil {
		return
	}
	m.limit.store(cfg)
}

func (m *voiceMix) setBlend(b Blend) {
	if m == nil {
		return
	}
	b = normalizeBlend(b)
	m.live.Store(&blendLive{fade: b.Fade, crossfade: b.Crossfade})
}

func (m *voiceMix) Read(p []byte) (int, error) {
	if len(p) < frameBytes {
		return 0, nil
	}
	n := len(p) - len(p)%frameBytes
	for range 8 {
		if e, ok := m.src.(interface{ Epoch() uint64 }); ok {
			if ep := e.Epoch(); ep != m.seen {
				m.mainQ = byteQueue{}
				m.octQ = byteQueue{}
				m.main.resetJump()
				m.oct.resetJump()
				m.octHeld = false
				m.seen = ep
				if m.onJump != nil {
					m.onJump()
				}
			}
		}
		_, wantOct := m.gains()
		// A silent second voice stays at the recording's pitch while its
		// gain is still settling. Once the gain is zero it is not read.
		silent := wantOct == 0 && m.octG < 1e-6
		m.oct.flatPitch = silent
		if silent {
			if !m.octHeld {
				m.octQ = byteQueue{}
				m.octHeld = true
			}
			errMain := m.mainQ.fill(m.main, n, m.scratch[:])
			if errors.Is(errMain, errJumped) {
				m.mainQ = byteQueue{}
				m.octQ = byteQueue{}
				m.main.resetJump()
				m.oct.resetJump()
				m.octHeld = false
				if m.onJump != nil {
					m.onJump()
				}
				continue
			}
			if m.fan != nil {
				m.fan.catchUp()
			}
			have := m.mainQ.buffered()
			have -= have % frameBytes
			if have == 0 {
				if errMain != nil {
					return 0, errMain
				}
				return 0, nil
			}
			m.mix(p[:have], m.mainQ.peek(have), nil)
			m.mainQ.drop(have)
			if have < n && errMain != nil {
				return have, errMain
			}
			return have, nil
		}
		if m.octHeld {
			m.octQ = byteQueue{}
			m.oct.resetJump()
			m.octHeld = false
		}
		errMain := m.mainQ.fill(m.main, n, m.scratch[:])
		errOct := m.octQ.fill(m.oct, n, m.scratch[:])
		if errors.Is(errMain, errJumped) || errors.Is(errOct, errJumped) {
			m.mainQ = byteQueue{}
			m.octQ = byteQueue{}
			m.main.resetJump()
			m.oct.resetJump()
			if m.onJump != nil {
				m.onJump()
			}
			continue
		}
		have := min(m.mainQ.buffered(), m.octQ.buffered())
		have -= have % frameBytes
		if have == 0 {
			if errMain != nil {
				return 0, errMain
			}
			if errOct != nil {
				return 0, errOct
			}
			return 0, nil
		}
		main := m.mainQ.peek(have)
		oct := m.octQ.peek(have)
		m.mix(p[:have], main, oct)
		m.mainQ.drop(have)
		m.octQ.drop(have)
		if have < n {
			if errMain != nil {
				return have, errMain
			}
			if errOct != nil {
				return have, errOct
			}
		}
		return have, nil
	}
	return 0, io.ErrNoProgress
}

// gains is how loud each voice should be for the fader position published
// most recently.
func (m *voiceMix) gains() (main, oct float64) {
	live := m.live.Load()
	fade, cross := 0.0, false
	if live != nil {
		fade, cross = live.fade, live.crossfade
	}
	return voiceGains(fade, cross)
}

func (m *voiceMix) mix(dst, main, oct []byte) {
	wantMain, wantOct := m.gains()
	if !m.ready {
		m.mainG, m.octG = wantMain, wantOct
		m.ready = true
	}
	frames := len(dst) / frameBytes
	for i := range frames {
		m.mainG += (wantMain - m.mainG) * pitchSlew
		m.octG += (wantOct - m.octG) * pitchSlew
		ml, mr := frameAt(main, i)
		ol, orr := 0.0, 0.0
		if oct != nil {
			ol, orr = frameAt(oct, i)
		}
		left, right := m.limit.apply(ml*m.mainG+ol*m.octG, mr*m.mainG+orr*m.octG)
		putFrame(dst[i*frameBytes:], left, right)
	}
}

// byteQueue keeps output one voice has produced and the mixer has not
// taken yet, so the voice that emits first waits for the other.
type byteQueue struct {
	buf []byte
	off int
}

func (q *byteQueue) buffered() int { return len(q.buf) - q.off }

func (q *byteQueue) fill(r io.Reader, n int, scratch []byte) error {
	q.compact()
	for q.buffered() < n {
		need := n - q.buffered()
		if need > len(scratch) {
			need = len(scratch)
		}
		got, err := r.Read(scratch[:need])
		if got > 0 {
			q.buf = append(q.buf, scratch[:got]...)
		}
		if err != nil {
			return err
		}
		if got == 0 {
			return io.ErrNoProgress
		}
	}
	return nil
}

func (q *byteQueue) peek(n int) []byte { return q.buf[q.off : q.off+n] }

func (q *byteQueue) drop(n int) { q.off += n }

func (q *byteQueue) compact() {
	if q.off < 16384 {
		return
	}
	copy(q.buf, q.buf[q.off:])
	q.buf = q.buf[:len(q.buf)-q.off]
	q.off = 0
}

func frameAt(b []byte, frame int) (left, right float64) {
	off := frame * frameBytes
	l := int16(uint16(b[off]) | uint16(b[off+1])<<8)
	r := int16(uint16(b[off+2]) | uint16(b[off+3])<<8)
	return float64(l) / 32768, float64(r) / 32768
}

// compState is a stereo-linked feedforward compressor. The envelope
// follows the louder channel.
type compState struct {
	cfg             atomic.Pointer[Compressor]
	seen            *Compressor
	attack, release float64
	makeup          float64
	env             float64
}

func (c *compState) store(cfg Compressor) {
	cfg = normalizeComp(cfg)
	c.cfg.Store(&cfg)
}

func (c *compState) apply(left, right float64) (float64, float64) {
	cfg := c.cfg.Load()
	if cfg == nil || !cfg.On {
		return left, right
	}
	if cfg != c.seen {
		c.seen = cfg
		c.attack = math.Exp(-1 / (cfg.Attack / 1000 * sampleRate))
		c.release = math.Exp(-1 / (cfg.Release / 1000 * sampleRate))
		c.makeup = math.Pow(10, cfg.Makeup/20)
	}
	det := math.Max(math.Abs(left), math.Abs(right))
	coeff := c.release
	if det > c.env {
		coeff = c.attack
	}
	c.env = det + (c.env-det)*coeff
	gain := c.makeup * math.Pow(10, -gainReduction(c.env, cfg.Threshold, cfg.Ratio, cfg.Knee)/20)
	return left * gain, right * gain
}

// compReader limits the signal after the equaliser and feeds the spectrum
// and the level meter from what it let through.
type compReader struct {
	src    io.Reader
	state  compState
	meters *meters
}

func newCompReader(src io.Reader, cfg Compressor, meters *meters) *compReader {
	c := &compReader{src: src, meters: meters}
	c.store(cfg)
	return c
}

func (c *compReader) store(cfg Compressor) { c.state.store(cfg) }

func (c *compReader) Read(p []byte) (int, error) {
	n, err := c.src.Read(p)
	if n >= frameBytes {
		c.process(p[:n-n%frameBytes])
	}
	return n, err
}

func (c *compReader) process(p []byte) {
	frames := len(p) / frameBytes
	for i := range frames {
		left, right := frameAt(p, i)
		left, right = c.state.apply(left, right)
		putFrame(p[i*frameBytes:], left, right)
		if c.meters != nil {
			c.meters.sample(left, right)
		}
	}
}

// gainReduction is how many dB to take off a level of levelDB. A hard knee
// does nothing at or below the threshold. A soft knee eases in across Knee
// dB centred on the threshold.
func gainReduction(level, threshold, ratio, knee float64) float64 {
	if level <= 0 || ratio <= 1 {
		return 0
	}
	levelDB := 20 * math.Log10(level)
	slope := 1 - 1/ratio
	if knee <= 0 {
		if levelDB <= threshold {
			return 0
		}
		return (levelDB - threshold) * slope
	}
	below := threshold - knee/2
	if levelDB <= below {
		return 0
	}
	above := threshold + knee/2
	if levelDB >= above {
		return (levelDB - threshold) * slope
	}
	x := levelDB - below
	return slope * (x * x) / (2 * knee)
}

// meters keeps two snapshots so the audio thread can fill one while the
// panel reads the other. No block allocates.
type meters struct {
	slots  [2]Level
	cur    atomic.Uint32
	buf    [fftSize]float64
	spec   [fftSize]complex128
	fill   int
	blockL float64
	blockR float64
	heldL  float64
	heldR  float64
	holdL  int
	holdR  int
	levelN int
	held   [spectrumBands]float64
	bands  [spectrumBands]float32

	ring      [pitchN]float64
	ringAt    int
	heard     int
	since     int
	hpX, hpY  float64
	pitchSpec [pitchN]complex128
	tones     Tones
	missB     int
	missM     int
	missH     int
	// show and notes let the panel turn the meters and the note reader off
	// so the audio thread skips that work. holdFor is how many samples a
	// peak stays up, long enough for the chosen frame rate to draw it.
	show    atomic.Bool
	notes   atomic.Bool
	holdFor atomic.Int64
}

const (
	fftSize = 256
	// levelHop is how often the peak meter publishes, about a millisecond.
	levelHop = 48
	// levelHold is how long a new peak stays up so a frame can show it.
	levelHold = sampleRate / 25
)

func newMeters() *meters {
	m := &meters{}
	m.show.Store(true)
	m.notes.Store(true)
	return m
}

func (m *meters) sample(left, right float64) {
	mono := (left + right) / 2
	if m.notes.Load() {
		m.pushPitch(mono)
	}
	if !m.show.Load() {
		return
	}
	m.buf[m.fill] = mono
	m.fill++
	if a := math.Abs(left); a > m.blockL {
		m.blockL = a
	}
	if a := math.Abs(right); a > m.blockR {
		m.blockR = a
	}
	m.levelN++
	if m.levelN >= levelHop {
		m.levelN = 0
		m.heldL = m.rise(m.heldL, &m.holdL, m.blockL)
		m.heldR = m.rise(m.heldR, &m.holdR, m.blockR)
		m.blockL, m.blockR = 0, 0
		m.snapshot()
	}
	if m.fill < fftSize {
		return
	}
	m.fill = 0
	m.analyzeSpectrum()
	m.snapshot()
}

// rise takes a louder peak at once, holds it, then lets it fall.
func (m *meters) rise(held float64, hold *int, next float64) float64 {
	if next >= held {
		*hold = m.peakHold()
		return next
	}
	if *hold > 0 {
		*hold -= levelHop
		return held
	}
	return held*0.90 + next*0.10
}

func (m *meters) peakHold() int {
	n := int(m.holdFor.Load())
	if n <= 0 {
		return levelHold
	}
	return n
}

func (m *meters) analyzeSpectrum() {
	for i := range m.spec {
		w := 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/fftSize)
		m.spec[i] = complex(m.buf[i]*w, 0)
	}
	fft(m.spec[:], false)
	// Bins 1 through 128, four bins to a band. A full-scale cosine lands
	// near N/2, which the division brings back to about 1.
	for band := range spectrumBands {
		var sum float64
		for k := range 4 {
			bin := 1 + band*4 + k
			re, im := real(m.spec[bin]), imag(m.spec[bin])
			sum += math.Hypot(re, im)
		}
		mag := sum / 4 / (fftSize / 2)
		if mag > m.held[band] {
			m.held[band] = mag
		} else {
			m.held[band] = m.held[band]*0.6 + mag*0.4
		}
		v := m.held[band]
		if v > 1 {
			v = 1
		}
		m.bands[band] = float32(v)
	}
}

func (m *meters) snapshot() {
	i := 1 - m.cur.Load()
	m.slots[i] = Level{Left: unit32(m.heldL), Right: unit32(m.heldR), Bands: m.bands, Tones: m.tones}
	m.cur.Store(i)
}

func (m *meters) load() Level { return m.slots[m.cur.Load()] }

func unit32(v float64) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return float32(v)
}
