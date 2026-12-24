package main

import (
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

// console is the terminal, one key at a time, for the menu and both versions.
type console struct {
	saved   string // stty settings to put back
	keys    chan byte
	stop    chan os.Signal
	resized chan os.Signal
}

func open() (*console, error) {
	saved, err := stty("-g")
	if err == nil {
		_, err = stty("-icanon", "-echo", "min", "1")
	}
	if err != nil {
		return nil, fmt.Errorf("can't set up the terminal: %w", err)
	}
	c := &console{saved, make(chan byte, 16), make(chan os.Signal, 1), make(chan os.Signal, 1)}
	signal.Notify(c.stop, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	signal.Notify(c.resized, syscall.SIGWINCH)
	go func() {
		b := make([]byte, 1)
		for {
			if n, err := os.Stdin.Read(b); err != nil || n == 0 {
				close(c.keys)
				return
			}
			c.keys <- b[0]
		}
	}()
	return c, nil
}

func (c *console) close() { stty(c.saved) }

// key waits for a key; false means the end of input, or being told to stop.
func (c *console) key() (byte, bool) {
	select {
	case k, ok := <-c.keys:
		return k, ok && k != 4
	case <-c.stop:
		return 0, false
	}
}

// line reads a line of plain text. The keys in at answer at once when they
// come first, without Enter.
func (c *console) line(at string) (string, bool) {
	var text []byte
	for {
		k, ok := c.key()
		switch {
		case !ok:
			fmt.Println()
			return "", false
		case k == '\n' || k == '\r':
			fmt.Println()
			return strings.TrimSpace(string(text)), true
		case k == 127 || k == 8:
			if len(text) > 0 {
				text = text[:len(text)-1]
				fmt.Print("\b \b")
			}
		case k == 0x1b:
			c.escape()
		case len(text) == 0 && strings.IndexByte(at, k) >= 0:
			fmt.Printf("%c\n", k)
			return string(k), true
		case k >= ' ' && k < 127:
			text = append(text, k)
			fmt.Printf("%c", k)
		}
	}
}

// escape reads what follows an Escape byte: 'A' to 'D' for an arrow, 0 for
// Escape alone.
func (c *console) escape() byte {
	next := func() byte {
		select {
		case k := <-c.keys:
			return k
		case <-time.After(50 * time.Millisecond):
			return 0
		}
	}
	if k := next(); k != '[' && k != 'O' {
		return k
	}
	for {
		if k := next(); k == 0 || k >= '@' {
			return k
		}
	}
}

// startMenu is the start menu, ready to print. Go the Tarot and Sols Interactive draw the
// same one: the same words, look and keys.
func startMenu(name, about string, pick, cols, rows int) string {
	top, left := max(1, rows/2-5), max(2, cols/2-12)
	var sb strings.Builder
	sb.WriteString("\x1b[0m\x1b[2J")
	at := func(row, col int, style, text string) {
		text = text[:min(len(text), max(cols-col, 0))]
		fmt.Fprintf(&sb, "\x1b[%d;%dH%s%s\x1b[0m", row, col, style, text)
	}
	at(top, left, "\x1b[1;38;5;255m", strings.ToUpper(name))
	at(top+1, left, "\x1b[38;5;245m", about)
	for i, item := range []string{"Simple   s ", "Rich     r ", "Quit     q "} {
		if i == pick {
			at(top+3+i, left, "\x1b[7;1m", " > "+item)
		} else {
			at(top+3+i, left, "", "   "+item)
		}
	}
	at(top+7, left, "\x1b[38;5;240m", "up/down + enter, or s / r / q")
	if cols < 60 || rows < 20 {
		at(top+9, left, "\x1b[38;5;180m", "Rich needs a bigger window")
	}
	return sb.String()
}

// menu asks which version to open: 's', 'r', or 'q' to leave.
func (c *console) menu() byte {
	fmt.Print("\x1b[?1049h\x1b[?25l")
	defer fmt.Print("\x1b[0m\x1b[?25h\x1b[?1049l")
	const picks = "srq"
	at := 0
	for {
		cols, rows := size()
		fmt.Print(startMenu("Go the Dice", "dice at night, in text", at, cols, rows))
		var k byte
		var ok bool
		select {
		case <-c.resized:
			continue
		case <-c.stop:
			return 'q'
		case k, ok = <-c.keys:
		}
		if !ok || k == 4 {
			return 'q'
		}
		if k == 0x1b {
			switch c.escape() {
			case 'A':
				k = 'k'
			case 'B':
				k = 'j'
			case 0:
				return 'q'
			}
		}
		switch k {
		case 's', 'r', 'q':
			return k
		case '\n', '\r', ' ':
			return picks[at]
		case 'j':
			at = (at + 1) % 3
		case 'k':
			at = (at + 2) % 3
		}
	}
}
