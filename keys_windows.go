//go:build windows

package main

import "github.com/eiannone/keyboard"

func readKeys(size int) (<-chan keyEvent, func(), error) {
	in, err := keyboard.GetKeys(size)
	if err != nil {
		return nil, nil, err
	}
	out := make(chan keyEvent, size)
	go func() {
		defer close(out)
		for ev := range in {
			switch ev.Key {
			case keyboard.KeyEsc:
				out <- keyEvent{Key: keyEsc}
			case keyboard.KeyArrowUp:
				out <- keyEvent{Key: keyArrowUp}
			case keyboard.KeyArrowDown:
				out <- keyEvent{Key: keyArrowDown}
			case keyboard.KeyArrowRight:
				out <- keyEvent{Key: keyArrowRight}
			default:
				out <- keyEvent{Rune: ev.Rune}
			}
		}
	}()
	return out, func() { keyboard.Close() }, nil
}
