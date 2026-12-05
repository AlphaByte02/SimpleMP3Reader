//go:build !windows

package main

import (
	"fmt"
	"os"
)

// SetTitle sets the terminal window title with an OSC 0 escape; terminals
// that do not understand it ignore it.
func SetTitle(title string) {
	fmt.Fprintf(os.Stdout, "\x1b]0;%s\x07", title)
}
