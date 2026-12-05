package main

import "testing"

func TestDecodeKeys(t *testing.T) {
	cases := []struct {
		in   string
		want []keyEvent
		used int
	}{
		{"\x1b[C", []keyEvent{{Key: keyArrowRight}}, 3},
		{"\x1bOA", []keyEvent{{Key: keyArrowUp}}, 3},
		{"\x1bOB", []keyEvent{{Key: keyArrowDown}}, 3},
		{"k", []keyEvent{{Rune: 'k'}}, 1},
		{" \x1b", []keyEvent{{Rune: ' '}, {Key: keyEsc}}, 2},
		{"\x1bx", []keyEvent{{Key: keyEsc, Rune: 'x'}}, 2},
		{"\x1b[15~", nil, 5},
		{"\x1b", []keyEvent{{Key: keyEsc}}, 1},
	}
	for _, c := range cases {
		got, used := decodeKeys([]byte(c.in))
		if len(got) != len(c.want) || used != c.used {
			t.Errorf("decodeKeys(%q) = %v, %d; want %v, %d", c.in, got, used, c.want, c.used)
			continue
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("decodeKeys(%q)[%d] = %v; want %v", c.in, i, got[i], c.want[i])
			}
		}
	}
}

func TestDecodeKeysSplitReads(t *testing.T) {
	// A CSI sequence split across reads: the incomplete tail is kept.
	evs, used := decodeKeys([]byte("a\x1b["))
	if used != 1 || len(evs) != 1 || evs[0].Rune != 'a' {
		t.Errorf("partial CSI: got %v, %d", evs, used)
	}
	// Two full sequences in one read.
	evs, used = decodeKeys([]byte("\x1b[Ak\x1b[C"))
	if used != 7 || len(evs) != 3 ||
		evs[0].Key != keyArrowUp || evs[1].Rune != 'k' || evs[2].Key != keyArrowRight {
		t.Errorf("batch: got %v, %d", evs, used)
	}
}
