# Simple MP3 Reader

Terminal MP3 player with a live braille spectrum visualizer, written in Go on
top of [gopxl/beep](https://github.com/gopxl/beep).

## Features

- Plays `.mp3` files given as arguments (files or folders, folders scanned
  non-recursively), or prompts for a path on stdin when run without arguments.
- Live frequency spectrum under a status bar: 1024-point FFT mapped onto
  log-spaced bands, drawn with braille sub-cell levels, per-octave tilt to keep
  bass from pinning to the ceiling, and peak-hold with exponential decay.
- Status bar with track title, position in the queue and current volume in dB.
- Window title set on Windows (console API) and on Unix terminals (OSC 0).

## Keys

| Key          | Action            |
| ------------ | ----------------- |
| `q` / `Esc`  | quit              |
| `→` / `l`    | next track        |
| `d` / `a`    | seek +1s / -1s    |
| `k` / Space  | pause / resume    |
| `+` / `↑`    | volume +2 dB      |
| `-` / `↓`    | volume -2 dB      |

Volume ranges from -60 to +12 dB.

## Usage

```
go build
./SimpleMP3Reader [file.mp3 | folder] [...]
```

Without arguments the program asks for a path on stdin.

## Build

Go 1.27 or newer. No cgo is required on any platform: the audio backend
([ebitengine/oto](https://github.com/ebitengine/oto) v3.5) is pure Go. On
Unix-like systems keys are read from `/dev/tty` in raw mode, so the program
expects a real terminal; the visualizer needs a UTF-8 terminal with braille
support (any modern one).

## Tests

```
go test ./...
```