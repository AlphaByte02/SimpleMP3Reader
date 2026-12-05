package main

import (
	"math"
	"strings"
	"testing"

	"github.com/gopxl/beep/v2"
)

func TestFFTSinePeak(t *testing.T) {
	const k = 7
	re := make([]float64, fftSize)
	im := make([]float64, fftSize)
	for i := range re {
		re[i] = math.Sin(2 * math.Pi * k * float64(i) / fftSize)
	}
	fftInPlace(re, im)
	best := 0
	for i := 1; i < fftSize/2; i++ {
		if math.Hypot(re[i], im[i]) > math.Hypot(re[best], im[best]) {
			best = i
		}
	}
	if best != k {
		t.Fatalf("peak at bin %d, want %d", best, k)
	}
}

func TestTapSnapshotMonoMix(t *testing.T) {
	const n = 10
	samples := make([][2]float64, n)
	for i := range samples {
		samples[i][0] = float64(i)
		samples[i][1] = -float64(i)
	}
	tap := &Tap{Inner: beep.StreamerFunc(func(s [][2]float64) (int, bool) {
		copy(s, samples)
		return len(s), true
	})}
	tap.Stream(samples)

	buf := make([]float64, fftSize)
	if got := tap.snapshot(buf); got != n {
		t.Fatalf("snapshot got %d samples, want %d", got, n)
	}
	for i := range buf[:fftSize-n] {
		if buf[i] != 0 {
			t.Fatalf("head not zeroed at %d: %v", i, buf[i])
		}
	}
	for i := range buf[fftSize-n:] {
		if buf[fftSize-n+i] != 0 {
			t.Fatalf("mix at %d: got %v, want 0 (i + -i)/2", i, buf[fftSize-n+i])
		}
	}
}

func TestSpectrumLowBandLouder(t *testing.T) {
	sr := beep.SampleRate(44100)
	samples := make([][2]float64, fftSize)
	for i := range samples {
		v := 0.5 * math.Sin(2*math.Pi*120*float64(i)/float64(sr))
		samples[i][0], samples[i][1] = v, v
	}
	tap := &Tap{Inner: beep.StreamerFunc(func(s [][2]float64) (int, bool) {
		copy(s, samples)
		return len(s), true
	})}
	tap.Stream(samples)

	s := NewSpectrum(16, sr)
	levels := s.Update(tap)
	low := 0.0
	for _, lv := range levels[:4] {
		if lv > low {
			low = lv
		}
	}
	if low <= levels[15] {
		t.Fatalf("low-band level %v not above high-band %v", low, levels[15])
	}
	if low <= 0.5 {
		t.Fatalf("expected a strong low-band level, got %v", low)
	}
}

func TestQuietSoundVisible(t *testing.T) {
	sr := beep.SampleRate(44100)
	samples := make([][2]float64, fftSize)
	for i := range samples {
		v := 0.005 * math.Sin(2*math.Pi*120*float64(i)/float64(sr)) // ~ -46 dBFS
		samples[i][0], samples[i][1] = v, v
	}
	tap := &Tap{Inner: beep.StreamerFunc(func(s [][2]float64) (int, bool) {
		copy(s, samples)
		return len(s), true
	})}
	tap.Stream(samples)

	s := NewSpectrum(16, sr)
	levels := s.Update(tap)
	max := 0.0
	for _, lv := range levels {
		if lv > max {
			max = lv
		}
	}
	if max < 0.5 {
		t.Fatalf("quiet sound not visible: max level %v", max)
	}
}

func TestSilenceNotAmplified(t *testing.T) {
	sr := beep.SampleRate(44100)
	samples := make([][2]float64, fftSize) // all zeros: digital silence
	tap := &Tap{Inner: beep.StreamerFunc(func(s [][2]float64) (int, bool) {
		copy(s, samples)
		return len(s), true
	})}
	tap.Stream(samples)

	s := NewSpectrum(16, sr)
	levels := s.Update(tap)
	for i, lv := range levels {
		if lv != 0 {
			t.Fatalf("silence frame amplified column %d to %v", i, lv)
		}
	}
}

func TestBandBalance(t *testing.T) {
	// Two equal-amplitude tones far apart: the low band covers ~1 FFT bin,
	// the high band ~90, so summed energy would pin the high one at the
	// ceiling and leave the low one far below.
	sr := beep.SampleRate(44100)
	samples := make([][2]float64, fftSize)
	for i := range samples {
		tm := float64(i) / float64(sr)
		v := 0.3 * (math.Sin(2*math.Pi*200*tm) + math.Sin(2*math.Pi*12000*tm))
		samples[i][0], samples[i][1] = v, v
	}
	tap := &Tap{Inner: beep.StreamerFunc(func(s [][2]float64) (int, bool) {
		copy(s, samples)
		return len(s), true
	})}
	tap.Stream(samples)

	s := NewSpectrum(16, sr)
	levels := s.Update(tap)
	low, high := levels[4], levels[15]
	// Spatial smoothing trades a little height on isolated single-column
	// peaks, so the bar is below 1.0 but still clearly visible.
	if low < 0.4 || high < 0.5 {
		t.Fatalf("tones not visible: low %v high %v", low, high)
	}
	if high <= low {
		t.Fatalf("expected tilt to lift the high tone: low %v high %v", low, high)
	}
}

func TestSpectrumRowsShape(t *testing.T) {
	u := &ui{}
	rows := u.spectrumRows([]float64{0, 0.5, 1}, 4, 3)
	if len(rows) != 4 {
		t.Fatalf("got %d rows, want 4", len(rows))
	}
	for _, r := range rows {
		if visLen(r) != 3 {
			t.Fatalf("row %q visible width %d, want 3", r, visLen(r))
		}
	}
	if got := visLen(rows[3]); got != 3 || !strings.Contains(stripEscapes(rows[3]), " ██") {
		t.Fatalf("bottom row %q: want spaces then two blocks", rows[3])
	}
}

func stripEscapes(s string) string {
	return ansiRe.ReplaceAllString(s, "")
}

func TestJoinSides(t *testing.T) {
	got := joinSides("abc", "XYZ", 10)
	if visLen(got) != 10 || !strings.HasPrefix(got, "abc") || !strings.HasSuffix(got, "XYZ") {
		t.Fatalf("got %q", got)
	}
	got = joinSides("aaaaaaaaaa", "XYZ", 10)
	if visLen(got) != 10 || !strings.Contains(got, "…") {
		t.Fatalf("got %q", got)
	}
}
