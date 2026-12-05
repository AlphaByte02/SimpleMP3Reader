package main

import (
	"math"
	"sync"

	"github.com/gopxl/beep/v2"
)

const fftSize = 1024

// specRangeDB is the dynamic range (in dB) mapped onto the full spectrum height.
const specRangeDB = 45.0

// tiltDBPerOct compensates the natural fall-off of a music spectrum: bass
// peaks sit well above mids, so without a tilt the bass columns would sit
// at the ceiling for the whole track.
const tiltDBPerOct = 2.0

// brailleLevels are the 8-step vertical-fill braille patterns (U+2801 family).
var brailleLevels = []rune{'▁', '▂', '▃', '▄', '▅', '▆', '▇', '█'}

// Tap streams through Inner while copying a mono mix of the samples into a
// ring buffer that the spectrum renderer samples from.
type Tap struct {
	Inner beep.Streamer

	mu     sync.Mutex
	ring   [fftSize]float64
	pos    int
	filled int
}

func (t *Tap) Stream(samples [][2]float64) (n int, ok bool) {
	n, ok = t.Inner.Stream(samples)
	if n > 0 {
		t.mu.Lock()
		for _, s := range samples[:n] {
			t.ring[t.pos] = (s[0] + s[1]) / 2
			t.pos++
			if t.pos == fftSize {
				t.pos = 0
			}
		}
		t.filled += n
		if t.filled > fftSize {
			t.filled = fftSize
		}
		t.mu.Unlock()
	}
	return n, ok
}

func (t *Tap) Err() error { return t.Inner.Err() }

// snapshot copies the fftSize most recent samples into dst, oldest first.
// The head of dst is zeroed when less than fftSize samples were seen so far.
// It returns the number of samples actually streamed.
func (t *Tap) snapshot(dst []float64) int {
	t.mu.Lock()
	defer t.mu.Unlock()
	n := t.filled
	if n == 0 {
		return 0
	}
	if n < fftSize {
		copy(dst[fftSize-n:], t.ring[(t.pos-n+fftSize)%fftSize:])
		return n
	}
	copy(dst, t.ring[t.pos:])
	copy(dst[fftSize-t.pos:], t.ring[:t.pos])
	return fftSize
}

// fftInPlace computes a radix-2 Cooley-Tukey FFT of len(re) (a power of two),
// in place.
func fftInPlace(re, im []float64) {
	n := len(re)
	for i, j := 1, 0; i < n; i++ {
		bit := n >> 1
		for ; j&bit != 0; bit >>= 1 {
			j ^= bit
		}
		j ^= bit
		if i < j {
			re[i], re[j] = re[j], re[i]
			im[i], im[j] = im[j], im[i]
		}
	}
	for size := 2; size <= n; size <<= 1 {
		half := size >> 1
		ang := -2 * math.Pi / float64(size)
		wRe, wIm := math.Cos(ang), math.Sin(ang)
		for i := 0; i < n; i += size {
			curRe, curIm := 1.0, 0.0
			for j := i; j < i+half; j++ {
				v := j + half
				vRe := re[v]*curRe - im[v]*curIm
				vIm := re[v]*curIm + im[v]*curRe
				re[v] = re[j] - vRe
				im[v] = im[j] - vIm
				re[j] += vRe
				im[j] += vIm
				curRe, curIm = curRe*wRe-curIm*wIm, curRe*wIm+curIm*wRe
			}
		}
	}
}

// Spectrum maps the latest audio samples onto per-column fill levels in
// [0,1], one column per terminal character cell.
type Spectrum struct {
	rate   beep.SampleRate
	buf    [fftSize]float64
	re     [fftSize]float64
	im     [fftSize]float64
	hann   [fftSize]float64
	edges  [][2]float64
	vals   []float64
	levels []float64
	dec    []float64 // per-column peak-hold release speed
	tilt   []float64 // per-column spectral tilt compensation (dB)
	sm     []float64 // spatially-smoothed, tilted dB per column
}

func NewSpectrum(width int, sr beep.SampleRate) *Spectrum {
	s := &Spectrum{rate: sr}
	for i := range s.hann {
		s.hann[i] = 0.5 * (1 - math.Cos(2*math.Pi*float64(i)/fftSize))
	}
	s.resize(width)
	return s
}

// resize rebuilds the log-spaced band edges (40 Hz .. 16 kHz) for a new width.
func (s *Spectrum) resize(width int) {
	if width <= 0 || (len(s.levels) == width && len(s.edges) == width) {
		return
	}
	s.levels = make([]float64, width)
	s.vals = make([]float64, width)
	s.dec = make([]float64, width)
	s.sm = make([]float64, width)
	const fMin = 40.0
	fMax := math.Min(16000.0, float64(s.rate)/2)
	ratio := math.Log(fMax / fMin)
	s.edges = make([][2]float64, width)
	for i := range s.edges {
		s.edges[i][0] = fMin * math.Exp(ratio*float64(i)/float64(width))
		s.edges[i][1] = fMin * math.Exp(ratio*float64(i+1)/float64(width))
	}
	s.tilt = make([]float64, width)
	for i := range s.edges {
		f := math.Sqrt(s.edges[i][0] * s.edges[i][1])
		s.tilt[i] = tiltDBPerOct * math.Log2(f/1000)
	}
}

// Update pulls the latest samples from tap, runs the FFT and returns the
// smoothed per-column levels.
func (s *Spectrum) Update(tap *Tap) []float64 {
	n := tap.snapshot(s.buf[:])
	frameMax := -1e9
	if n > 0 {
		if n < fftSize {
			for i := range s.buf[:fftSize-n] {
				s.buf[i] = 0
			}
		}
		for i := range fftSize {
			s.re[i] = s.buf[i] * s.hann[i]
			s.im[i] = 0
		}
		fftInPlace(s.re[:], s.im[:])

		binW := float64(s.rate) / fftSize
		maxBin := fftSize / 2
		for i := range s.vals {
			b0 := int(s.edges[i][0] / binW)
			b1 := int(s.edges[i][1] / binW)
			if b0 < 1 {
				b0 = 1
			}
			if b1 <= b0 {
				b1 = b0 + 1
			}
			if b1 > maxBin {
				b1 = maxBin
			}
			// Peak bin, not summed band energy: log bands differ wildly in
			// bin count, and summing pins the widest band at the ceiling.
			peak := 0.0
			for b := b0; b < b1; b++ {
				m := math.Hypot(s.re[b], s.im[b]) / fftSize
				if m > peak {
					peak = m
				}
			}
			s.vals[i] = 10 * math.Log10(peak*peak+1e-12)
		}
	}

	// Spatial smoothing: blend each band with its neighbors ([1,2,1] kernel)
	// so adjacent columns step gently instead of jumping. Silent neighbors
	// are masked out, so an isolated peak is never diluted by empty bands.
	// The tilt only lifts bands with real energy, so an empty high band
	// never gets amplified into fake bars.
	frameMax = -1e9
	for i := range s.vals {
		if s.vals[i] < -70 {
			s.sm[i] = -1e9
			continue
		}
		sum := 2 * (s.vals[i] + s.tilt[i])
		wsum := 2.0
		for j := i - 1; j <= i+1; j += 2 {
			if j < 0 || j >= len(s.vals) || s.vals[j] < -70 {
				continue
			}
			sum += s.vals[j] + s.tilt[j]
			wsum++
		}
		s.sm[i] = sum / wsum
		if s.sm[i] > frameMax {
			frameMax = s.sm[i]
		}
	}

	// Per-frame auto-gain: the loudest band sets the ceiling, so quiet
	// passages and sound attacks stay visible. Frames without energy are
	// treated as silence (a noise floor never gets amplified).
	silent := n == 0 || frameMax < -70
	floor := frameMax - specRangeDB
	for i := range s.levels {
		lv := 0.0
		if !silent {
			lv = (s.sm[i] - floor) / specRangeDB
			if lv < 0 {
				lv = 0
			} else if lv > 1 {
				lv = 1
			}
		}
		// Peak-hold ballistics: instant attack, accelerating release, so
		// columns glide down after a transient instead of snapping.
		if lv > s.levels[i] {
			s.levels[i] = lv
			s.dec[i] = 0.004
		} else {
			s.dec[i] *= 1.1
			if s.dec[i] > 0.05 {
				s.dec[i] = 0.05
			}
			if s.levels[i] -= s.dec[i]; s.levels[i] < lv {
				s.levels[i] = lv
			}
		}
	}
	return s.levels
}
