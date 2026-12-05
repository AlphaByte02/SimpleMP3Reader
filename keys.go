package main

import (
	"unicode/utf8"
)

type keyEvent struct {
	Key  int
	Rune rune
}

const (
	keyEsc = iota + 1
	keyArrowUp
	keyArrowDown
	keyArrowRight
)

var seqKeys = map[string]int{
	"\x1b[A": keyArrowUp,
	"\x1b[B": keyArrowDown,
	"\x1b[C": keyArrowRight,
	"\x1bOA": keyArrowUp,
	"\x1bOB": keyArrowDown,
	"\x1bOC": keyArrowRight,
}

// decodeKeys consumes as much of buf as possible and returns the decoded
// events plus the number of bytes consumed. Leftover bytes form an incomplete
// escape sequence and are kept for the next read. Terminals write each key
// press in a single write, so a lone ESC is the ESC key, not a split sequence.
func decodeKeys(buf []byte) ([]keyEvent, int) {
	var out []keyEvent
	i := 0
	for i < len(buf) {
		if buf[i] != 0x1b {
			r, size := utf8.DecodeRune(buf[i:])
			if r == utf8.RuneError {
				i++ // invalid byte
				continue
			}
			out = append(out, keyEvent{Rune: r})
			i += size
			continue
		}
		if i+1 >= len(buf) {
			out = append(out, keyEvent{Key: keyEsc})
			i++
			continue
		}
		if buf[i+1] != '[' && buf[i+1] != 'O' {
			r, size := utf8.DecodeRune(buf[i+1:])
			if r == utf8.RuneError {
				i += 2
				continue
			}
			out = append(out, keyEvent{Key: keyEsc, Rune: r}) // Alt+letter
			i += 1 + size
			continue
		}
		matched := 0
		for seq, k := range seqKeys {
			if i+len(seq) <= len(buf) && string(buf[i:i+len(seq)]) == seq {
				out = append(out, keyEvent{Key: k})
				matched = len(seq)
				break
			}
		}
		if matched > 0 {
			i += matched
			continue
		}
		j := i + 2 // unknown CSI/SS3: skip to the final byte (0x40-0x7e)
		for j < len(buf) && (buf[j] < 0x40 || buf[j] > 0x7e) {
			j++
		}
		if j >= len(buf) {
			break // incomplete sequence: wait for the rest
		}
		i = j + 1
	}
	return out, i
}
