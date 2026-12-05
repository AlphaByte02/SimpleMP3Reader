package main

import (
	"os"
	"time"

	"github.com/gopxl/beep/v2"
	"github.com/gopxl/beep/v2/effects"
	"github.com/gopxl/beep/v2/mp3"
)

type Song struct {
	name string

	length    time.Duration
	streamer  beep.StreamSeekCloser
	resampled *beep.Resampler
	ctrl      *beep.Ctrl
	volume    *effects.Volume
	format    *beep.Format
}

func NewSong(songName string, sampleRate beep.SampleRate) (*Song, error) {
	f, err := os.Open(songName)
	if err != nil {
		return nil, err
	}

	streamer, format, err := mp3.Decode(f)
	if err != nil {
		return nil, err
	}

	length := format.SampleRate.D(streamer.Len()).Round(time.Second)
	ctrl := &beep.Ctrl{Streamer: streamer, Paused: false}
	resampled := beep.Resample(4, format.SampleRate, sampleRate, ctrl)
	volume := &effects.Volume{Streamer: resampled, Base: 10}
	s := &Song{songName, length, streamer, resampled, ctrl, volume, &format}

	return s, nil
}

func (s *Song) GetPosition() time.Duration {
	return s.format.SampleRate.D(s.streamer.Position())
}

func (s *Song) Pause(value bool) {
	s.ctrl.Paused = value
}

func (s *Song) Volume(db float64) {
	// Base 10 means the exponent is dB/10, per beep docs.
	s.volume.Volume = db / 10
}

func (s *Song) Len() int {
	return s.streamer.Len()
}

func (s *Song) Add(p time.Duration) error {
	newPos := s.streamer.Position() + s.format.SampleRate.N(p)

	if newPos < 0 {
		newPos = 0
	}
	if newPos >= s.streamer.Len() {
		newPos = s.streamer.Len() - 1
	}

	return s.streamer.Seek(newPos)
}
