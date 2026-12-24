package main

import (
	"fmt"
	"math/rand"
	"regexp"
	"strings"
	"testing"
	"time"
)

var sequence = regexp.MustCompile("^\x1b\\[([0-9;]*)([A-Za-z])")

// apply plays what the painter sends onto a screen of the same layout.
func apply(t *testing.T, screen []byte, cols int, sent string) {
	r, c := 0, 0
	var on [3]byte
	for len(sent) > 0 {
		m := sequence.FindStringSubmatch(sent)
		if m == nil {
			if i := (r*cols + c) * 4; i < len(screen) {
				copy(screen[i:], []byte{sent[0], on[0], on[1], on[2]})
			}
			c, sent = c+1, sent[1:]
			continue
		}
		switch m[2] {
		case "H":
			fmt.Sscanf(m[1], "%d;%d", &r, &c)
			r, c = r-1, c-1
		case "C":
			var n int
			fmt.Sscan(m[1], &n)
			c += n
		case "J":
			for i := range screen {
				screen[i] = " \x00\x00\x00"[i%4]
			}
		case "m":
			fmt.Sscanf(m[1], "38;2;%d;%d;%d", &on[0], &on[1], &on[2])
		}
		sent = sent[len(m[0]):]
	}
}

func TestPainterShowsThePicture(t *testing.T) {
	const cols, rows = 40, 12
	rng := rand.New(rand.NewSource(1))
	cells, screen := make([]byte, cols*rows*4), make([]byte, cols*rows*4)
	var p painter
	for frame := 0; frame < 200; frame++ {
		for i := 0; i < len(cells); i += 4 {
			if frame == 0 || rng.Intn(4) == 0 {
				cells[i] = " .:/#"[rng.Intn(5)]
			}
			for k := 1; k < 4; k++ {
				cells[i+k] = byte(min(max(int(cells[i+k])+rng.Intn(31)-15, 0), 255))
			}
		}
		apply(t, screen, cols, p.paint(cells, cols, rows, true, "words"))
		for i := 0; i < len(cells); i += 4 {
			if cells[i] != screen[i] {
				t.Fatalf("frame %d cell %d shows %q, want %q", frame, i/4, screen[i], cells[i])
			}
			for k := 1; k < 4 && cells[i] != ' '; k++ {
				if d := int(cells[i+k]) - int(screen[i+k]); d > slack || d < -slack {
					t.Fatalf("frame %d cell %d is %d off in colour", frame, i/4, d)
				}
			}
		}
	}
	if s := p.paint(cells, cols, rows, true, "words"); s != "" {
		t.Errorf("nothing changed, but %d bytes were sent", len(s))
	}
	if s := p.paint(cells, cols, rows, true, "other"); !strings.Contains(s, "other") || len(s) > 60 {
		t.Errorf("only the words changed, but sent %q", s)
	}
}

func TestPauseKeepsToTheRate(t *testing.T) {
	if got := pause(lively, true, time.Millisecond); got != time.Second {
		t.Errorf("a second's worth takes %v", got)
	}
	if got := pause(10, false, time.Second); got != time.Second {
		t.Errorf("a small frame should wait the least time, not %v", got)
	}
}
