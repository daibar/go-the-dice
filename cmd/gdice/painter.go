package main

import (
	"fmt"
	"strings"
	"time"
)

// painter sends a picture to the terminal a cell at a time, and only the cells
// that look different from what is already there. The scenes shimmer all the
// time, so sending everything takes tens of megabits a second in a big window:
// more than a browser terminal on ordinary Wi-Fi keeps up with.
type painter struct {
	cols, rows int
	sent       []byte // what the terminal shows: a character and its colour for every cell
	line       string // the words under the picture
}

const (
	// slack is how far a colour may drift, out of 255, before it is sent again.
	slack = 20
	// restful and lively are the most to send, in bytes a second, while
	// nothing moves and while something does.
	restful = 100_000
	lively  = 350_000
)

func far(a, b byte) bool { return int(a)-int(b) > slack || int(b)-int(a) > slack }

func differs(a, b []byte) bool { return far(a[0], b[0]) || far(a[1], b[1]) || far(a[2], b[2]) }

// paint returns what to send to turn the screen into this picture, with line
// under it. cells holds a character, red, green and blue for every cell.
func (p *painter) paint(cells []byte, cols, rows int, colour bool, line string) string {
	var sb strings.Builder
	if p.cols != cols || p.rows != rows || p.sent == nil {
		*p = painter{cols: cols, rows: rows, sent: make([]byte, cols*rows*4)}
		sb.WriteString("\x1b[0m\x1b[2J") // so every cell starts out as a space
		for i := 0; i < len(p.sent); i += 4 {
			p.sent[i] = ' '
		}
	}
	var on [3]byte
	inked := false
	for r := 0; r < rows; r++ {
		at := -1 // the column the cursor is in, if it is in this row
		for c := 0; c < cols; c++ {
			i := (r*cols + c) * 4
			g, was := cells[i:i+4], p.sent[i:i+4]
			if g[0] == was[0] && (g[0] == ' ' || !colour || !differs(g[1:], was[1:])) {
				continue
			}
			switch {
			case at < 0:
				fmt.Fprintf(&sb, "\x1b[%d;%dH", r+1, c+1)
			case at < c:
				fmt.Fprintf(&sb, "\x1b[%dC", c-at)
			}
			if g[0] != ' ' && colour && (!inked || differs(g[1:], on[:])) {
				on, inked = [3]byte{g[1], g[2], g[3]}, true
				fmt.Fprintf(&sb, "\x1b[38;2;%d;%d;%dm", on[0], on[1], on[2])
			}
			sb.WriteByte(g[0])
			was[0], was[1], was[2], was[3] = g[0], on[0], on[1], on[2]
			at = c + 1
		}
	}
	if line != p.line || sb.Len() > 0 && p.line == "" {
		p.line = line
		fmt.Fprintf(&sb, "\x1b[%d;1H\x1b[38;2;169;230;187m%s\x1b[K", rows+1, line)
	}
	return sb.String()
}

// pause is how long to leave a frame of n bytes before the next one: at least
// least, and longer when it was a lot to send.
func pause(n int, moving bool, least time.Duration) time.Duration {
	rate := restful
	if moving {
		rate = lively
	}
	return max(least, time.Duration(n)*time.Second/time.Duration(rate))
}
