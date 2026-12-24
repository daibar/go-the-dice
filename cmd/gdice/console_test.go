package main

import (
	"strings"
	"testing"

	"github.com/daibar/go-the-dice/internal/roll"
)

func typed(s string) *console {
	c := &console{keys: make(chan byte, len(s))}
	for i := range len(s) {
		c.keys <- s[i]
	}
	close(c.keys)
	return c
}

func TestStartMenuKeys(t *testing.T) {
	for in, want := range map[string]byte{
		"\n": 's', "s": 's', "r": 'r', "q": 'q', "": 'q',
		"j\n": 'r', "\x1b[B\r": 'r', "\x1b[B\x1b[B\x1b[A\r": 'r', "jj\n": 'q', "k\n": 'q', "jjj\n": 's', "x\n": 's',
	} {
		if got := typed(in).menu(); got != want {
			t.Errorf("menu after %q = %c, want %c", in, got, want)
		}
	}
}

func TestStartMenuFits(t *testing.T) {
	wide := startMenu("Go the Dice", "about", 0, 80, 24)
	if !strings.Contains(wide, "\x1b[7;1m > Simple") || strings.Contains(wide, "bigger window") {
		t.Errorf("Simple should be highlighted, with room for Rich: %q", wide)
	}
	if !strings.Contains(startMenu("x", "", 0, 40, 12), "bigger window") {
		t.Error("a small window should say Rich needs a bigger one")
	}
	startMenu("a name", "wider than the window", 2, 1, 1) // must not panic
}

func TestSimpleKeepsTheDiceForTheMenu(t *testing.T) {
	pool, _ := roll.Parse("d20")
	got, again := typed("2d6+3\nm").lines(pool)
	if !again || got.String() != "2d6+3" {
		t.Errorf("m gave back %s, again=%v", got, again)
	}
	if _, again := typed("q").lines(pool); again {
		t.Error("q should leave")
	}
	if got, _ := typed("3d8\x7f6\nq").lines(pool); got.String() != "3d6" {
		t.Errorf("backspace: got %s, want 3d6", got)
	}
}
