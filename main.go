package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gopxl/beep/v2"
	"github.com/gopxl/beep/v2/speaker"
)

func main() {
	os.Exit(run())
}

func run() int {
	SetTitle("Simple MP3 Reader")

	songListPath := os.Args[1:]
	if len(os.Args) < 2 {
		scanner := bufio.NewScanner(os.Stdin)

		var path string
		for len(path) == 0 {
			fmt.Print("Path to the MP3 or Dir: ")
			scanner.Scan()
			path = scanner.Text()
		}
		path = strings.Trim(path, " \"")

		if !OsExists(path) {
			fmt.Printf("MP3 or Dir '%s' does not exist.\n", path)
			return 1
		}

		songListPath = append(songListPath, path)
	}

	songpaths, err := GetSongPathList(songListPath)
	if err != nil {
		fmt.Println(err)
		return 1
	}
	if len(songpaths) == 0 {
		fmt.Println("No songs found.")
		return 1
	}

	keysEvents, closeKeys, err := readKeys(16)
	if err != nil {
		fmt.Println(err)
		return 1
	}
	defer closeKeys()

	sr := beep.SampleRate(44100)
	if err := speaker.Init(sr, sr.N(time.Second/10)); err != nil {
		fmt.Println("Audio output failed:", err)
		return 1
	}
	defer speaker.Close()

	var queue Queue
	// Buffered so the completion callback never blocks the audio thread.
	next := make(chan bool, 1)
	speaker.Play(&queue)

	songList := make([]*Song, 0, len(songpaths))
	for i, songpath := range songpaths {
		fmt.Printf("\rReading (%d/%d): %s", i+1, len(songpaths), filepath.Base(songpath))
		song, err := NewSong(songpath, sr)
		if err != nil {
			fmt.Printf(" -> skipped (%v)\n", err)
			continue
		}
		songList = append(songList, song)
	}
	fmt.Println()

	if len(songList) == 0 {
		fmt.Println("No playable songs.")
		return 1
	}

	u := newUI(os.Stdout, sr)
	u.begin()
	defer u.end()

	renderTick := time.Tick(time.Second / 30)

	currentVolume := 0.0
	const volumeStep = 2.0

	done := false
	for i, song := range songList {
		tap := &Tap{Inner: song.volume}

		select { // drop a stale completion signal from a previous song
		case <-next:
		default:
		}

		speaker.Lock()
		song.Volume(currentVolume)
		queue.Add(tap, beep.Callback(func() { next <- true }))
		speaker.Unlock()

	commandloop:
		for {
			select {
			case <-next:
				break commandloop
			case event := <-keysEvents:
				switch {
				case event.Key == keyEsc || event.Rune == 'q':
					done = true
					break commandloop
				case event.Key == keyArrowRight || event.Rune == 'l':
					break commandloop

				case event.Rune == 'd':
					speaker.Lock()
					song.Add(time.Second)
					speaker.Unlock()
				case event.Rune == 'a':
					speaker.Lock()
					song.Add(-time.Second)
					speaker.Unlock()
				case event.Rune == 'k' || event.Rune == ' ':
					speaker.Lock()
					song.Pause(!song.ctrl.Paused)
					speaker.Unlock()
				case event.Rune == '+' || event.Key == keyArrowUp:
					currentVolume = clampVolume(currentVolume + volumeStep)
					speaker.Lock()
					song.Volume(currentVolume)
					speaker.Unlock()
				case event.Rune == '-' || event.Key == keyArrowDown:
					currentVolume = clampVolume(currentVolume - volumeStep)
					speaker.Lock()
					song.Volume(currentVolume)
					speaker.Unlock()
				}
			case <-renderTick:
				speaker.Lock()
				u.Render(frame{
					index:  i + 1,
					total:  len(songList),
					name:   filepath.Base(song.name),
					pos:    song.GetPosition(),
					length: song.length,
					volume: currentVolume,
					paused: song.ctrl.Paused,
					tap:    tap,
				})
				speaker.Unlock()
			}
		}

		// The song is over, skipped or quit on: drop anything left of it in
		// the queue (under the speaker lock, so it cannot be streamed) and
		// close the file.
		speaker.Lock()
		queue.Clear()
		speaker.Unlock()
		song.streamer.Close()

		if done {
			break
		}
	}

	u.end()
	fmt.Println("END")
	return 0
}

func clampVolume(v float64) float64 {
	if v < -60 {
		return -60
	}
	if v > 12 {
		return 12
	}
	return v
}
