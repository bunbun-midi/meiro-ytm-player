package player

import (
	"bytes"
	"math"
	"testing"
	"time"
)

func TestParametricEQBoostsItsFrequency(t *testing.T) {
	low := sinePCM(80, 300*time.Millisecond)
	tone := sinePCM(1000, 300*time.Millisecond)
	points := []EQPoint{{FreqHz: 1000, GainDB: 8, Q: 2}}
	lowOut := filteredParam(t, low, points)
	toneOut := filteredParam(t, tone, points)
	if parametricRMS(toneOut) <= parametricRMS(lowOut)*1.5 {
		t.Fatalf("1 kHz rms %v, 80 Hz rms %v", parametricRMS(toneOut), parametricRMS(lowOut))
	}
}

func TestFlatParametricLeavesTheSamples(t *testing.T) {
	in := sinePCM(440, 100*time.Millisecond)
	out := filteredParam(t, in, []EQPoint{{FreqHz: 1000, GainDB: 0, Q: 1}})
	if !bytes.Equal(in, out) {
		t.Fatal("a curve with no gain changed the samples")
	}
}

func TestParametricOrderPicksOneSeat(t *testing.T) {
	eq := newParametric([]EQPoint{{FreqHz: 1000, GainDB: 6, Q: 1}}, true)
	config := eq.target.Load()
	if config == nil || !config.after || config.bypass {
		t.Fatalf("after config %+v", config)
	}
	eq.Set(nil, false)
	config = eq.target.Load()
	if config.after || !config.bypass {
		t.Fatalf("cleared config %+v", config)
	}
}

func filteredParam(t *testing.T, input []byte, points []EQPoint) []byte {
	t.Helper()
	eq := newParametric(points, true)
	reader := newParamReader(bytes.NewReader(input), eq, false)
	return readAll(t, reader)
}

func parametricRMS(pcm []byte) float64 {
	start := sampleRate / 10 * channelCount * bytesPerSample
	var sum float64
	n := 0
	for offset := start; offset+1 < len(pcm); offset += bytesPerSample {
		sample := int16(uint16(pcm[offset]) | uint16(pcm[offset+1])<<8)
		value := float64(sample) / 32768
		sum += value * value
		n++
	}
	if n == 0 {
		return 0
	}
	return math.Sqrt(sum / float64(n))
}
