//go:build windows

package main

import (
	gotitle "github.com/lxi1400/GoTitle"
)

func SetTitle(title string) {
	gotitle.SetTitle(title)
}
