package main

import (
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gopxl/beep/v2"
	"golang.org/x/term"
)

type frame struct {
	index, total int
	name         string
	pos, length  time.Duration
	volume       float64
	paused       bool
	tap          *Tap
}

type ui struct {
	out  io.Writer
	fd   int
	sr   beep.SampleRate
	spec *Spectrum
	last []string
}

func newUI(out io.Writer, sr beep.SampleRate) *ui {
	return &ui{out: out, fd: int(os.Stdout.Fd()), sr: sr}
}

func (u *ui) begin() { fmt.Fprint(u.out, "\x1b[?1049h\x1b[?25l") }
func (u *ui) end()   { fmt.Fprint(u.out, "\x1b[?25h\x1b[?1049l") }

// Render draws one full UI frame: header, progress bar, braille spectrum and
// key hints. Unchanged lines are skipped.
func (u *ui) Render(f frame) {
	w, h, err := term.GetSize(u.fd)
	if err != nil || w < 24 || h < 8 {
		return
	}
	if u.spec == nil {
		u.spec = NewSpectrum(w, u.sr)
	} else {
		u.spec.resize(w)
	}
	levels := u.spec.Update(f.tap)

	specH := h - 3

	lines := make([]string, 0, specH+3)
	lines = append(lines, u.header(f, w), u.progress(f, w))
	lines = append(lines, u.spectrumRows(levels, specH, w)...)
	lines = append(lines, "\x1b[2m [k/space] pause  [l] next  [a/d] seek ±1s  [+/-] volume  [esc] quit\x1b[0m")
	u.draw(lines)
}

func (u *ui) header(f frame, w int) string {
	left := fmt.Sprintf(" ♪ [%d/%d] %s", f.index, f.total, f.name)
	right := fmt.Sprintf("VOL %+.1f dB", f.volume)
	if f.paused {
		right = "⏸ " + right
	}
	return joinSides(left, right, w)
}

func (u *ui) progress(f frame, w int) string {
	length := f.length
	if length <= 0 {
		length = time.Second
	}
	frac := float64(f.pos) / float64(length)
	if frac < 0 {
		frac = 0
	}
	if frac > 1 {
		frac = 1
	}
	barW := w - 20
	if barW < 8 {
		barW = 8
	}
	if barW > w-2 {
		barW = w - 2
	}
	filled := int(frac * float64(barW))
	times := fmt.Sprintf(" %s / %s ", mmss(f.pos), mmss(length))
	bar := "\x1b[32m" + strings.Repeat("█", filled) + "\x1b[0m" + strings.Repeat("░", barW-filled)
	return padLine(" "+bar+times, w)
}

func (u *ui) spectrumRows(levels []float64, specH, w int) []string {
	grid := make([][]rune, specH)
	for r := range grid {
		grid[r] = make([]rune, w)
		for c := range grid[r] {
			grid[r][c] = ' '
		}
	}
	for col := range min(w, len(levels)) {
		h := levels[col] * float64(specH)
		full := int(h)
		frac := h - float64(full)
		for r := 0; r < specH; r++ {
			fromBottom := specH - 1 - r
			switch {
			case fromBottom < full:
				grid[r][col] = '█'
			case fromBottom == full && frac > 0.1:
				grid[r][col] = brailleLevels[int(frac*7.99)]
			}
		}
	}
	rows := make([]string, specH)
	for r := range rows {
		rows[r] = spectrumColor(r, specH) + string(grid[r]) + "\x1b[0m"
	}
	return rows
}

// spectrumColor is green at the bottom, yellow mid, red at the top.
func spectrumColor(row, specH int) string {
	t := float64(row) / float64(specH-1)
	switch {
	case t >= 0.75:
		return "\x1b[32m"
	case t >= 0.45:
		return "\x1b[33m"
	default:
		return "\x1b[31m"
	}
}

func (u *ui) draw(lines []string) {
	var b strings.Builder
	full := len(lines) != len(u.last)
	if full {
		b.WriteString("\x1b[2J")
	}
	b.WriteString("\x1b[H")
	for i, l := range lines {
		if !full && l == u.last[i] {
			continue
		}
		fmt.Fprintf(&b, "\x1b[%d;1H%s\x1b[K", i+1, l)
	}
	u.last = lines
	io.WriteString(u.out, b.String())
}

func mmss(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	s := int(d.Seconds())
	return fmt.Sprintf("%02d:%02d", s/60, s%60)
}

var ansiRe = regexp.MustCompile("\x1b\\[[0-9;]*[A-Za-z]")

func visLen(s string) int {
	return utf8.RuneCountInString(ansiRe.ReplaceAllString(s, ""))
}

func padLine(s string, w int) string {
	if n := visLen(s); n < w {
		return s + strings.Repeat(" ", w-n)
	}
	return s
}

// joinSides puts left and right (plain text, no escapes) on the same line,
// truncating the left side with an ellipsis when they do not fit.
func joinSides(left, right string, w int) string {
	lr, rr := []rune(left), []rune(right)
	if gap := w - len(lr) - len(rr); gap >= 2 {
		return string(lr) + strings.Repeat(" ", gap) + string(rr)
	}
	keep := w - len(rr) - 2
	if keep < 1 {
		keep = 1
	}
	if keep < len(lr) {
		lr = append(lr[:keep-1:keep-1], '…')
	}
	pad := w - len(lr) - len(rr)
	if pad < 0 {
		pad = 0
	}
	return string(lr) + strings.Repeat(" ", pad) + string(rr)
}
