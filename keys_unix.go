//go:build !windows

package main

import (
	"os"

	"golang.org/x/sys/unix"
)

// readKeys puts the tty in raw mode and streams decoded key events from it,
// replacing eiannone/keyboard, which cannot decode arrow keys on terminals
// outside its hardcoded terminfo table (it emits KeyEsc for them).
func readKeys(size int) (<-chan keyEvent, func(), error) {
	f, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return nil, nil, err
	}
	orig, err := unix.IoctlGetTermios(int(f.Fd()), unix.TCGETS)
	if err != nil {
		f.Close()
		return nil, nil, err
	}
	raw := *orig
	raw.Iflag &^= unix.IGNBRK | unix.BRKINT | unix.ICRNL | unix.IXON
	raw.Lflag &^= unix.ECHO | unix.ICANON | unix.IEXTEN
	raw.Cc[unix.VMIN] = 1
	raw.Cc[unix.VTIME] = 0
	if err := unix.IoctlSetTermios(int(f.Fd()), unix.TCSETS, &raw); err != nil {
		f.Close()
		return nil, nil, err
	}
	out := make(chan keyEvent, size)
	go func() {
		defer close(out)
		buf := make([]byte, 256)
		var acc []byte
		for {
			n, err := f.Read(buf)
			if err != nil {
				return
			}
			acc = append(acc, buf[:n]...)
			evs, used := decodeKeys(acc)
			for _, ev := range evs {
				out <- ev
			}
			acc = acc[used:]
		}
	}()
	return out, func() {
		unix.IoctlSetTermios(int(f.Fd()), unix.TCSETS, orig)
		f.Close()
	}, nil
}
