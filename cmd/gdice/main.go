// Command gdice rolls dice in a terminal: on the table, or as one plain line.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/daibar/go-the-dice/internal/roll"
	"github.com/daibar/go-the-dice/internal/scene"
)

const usage = `gdice: dice at night, in text.

  gdice [dice]        open the table, with these dice on it (default d20)
  gdice -s [dice]     the simple version: plain text, no colour or animation
  gdice -p [dice]     just print a roll

Dice: 2d6+3, 4d6kh3 (keep the highest 3), 2d20kl1 (keep the lowest), d%.
Dice are light; add dark for dark ones: 2d6+1d6dark.

On the table:
  space, enter   roll               1-7   add d4 d6 d8 d10 d12 d20 d%
  + -            modifier           k     keep all, highest, lowest
  backspace      take a die away    c     clear
  d              whether 1-7 add light or dark dice
  q              leave
`

func main() {
	plain := flag.Bool("p", false, "print one roll and leave")
	simple := flag.Bool("s", false, "plain text, for slow or old terminals")
	flag.Usage = func() { fmt.Fprint(os.Stderr, usage) }
	flag.Parse()
	text := strings.Join(flag.Args(), " ")
	if text == "" {
		text = "d20"
	}
	pool, err := roll.Parse(text)
	if err != nil {
		fmt.Fprintln(os.Stderr, "gdice:", err)
		os.Exit(2)
	}
	if *plain || !tty(os.Stdin) || !tty(os.Stdout) {
		fmt.Printf("%s: %s\n", pool, pool.Roll())
		return
	}
	if *simple {
		lines(pool)
		return
	}
	if err := table(pool); err != nil {
		fmt.Fprintln(os.Stderr, "gdice:", err)
		os.Exit(1)
	}
}

func tty(f *os.File) bool {
	i, err := f.Stat()
	return err == nil && i.Mode()&os.ModeCharDevice != 0
}

func stty(args ...string) (string, error) {
	c := exec.Command("stty", args...)
	c.Stdin = os.Stdin
	out, err := c.Output()
	return strings.TrimSpace(string(out)), err
}

func size() (cols, rows int) {
	out, err := stty("size")
	if n, _ := fmt.Sscan(out, &rows, &cols); err != nil || n != 2 || rows < 1 || cols < 1 {
		return 80, 24
	}
	return cols, rows
}

func table(pool roll.Pool) error {
	saved, err := stty("-g")
	if err != nil {
		return fmt.Errorf("can't set up the terminal: %w", err)
	}
	if _, err := stty("-icanon", "-echo", "min", "1"); err != nil {
		return fmt.Errorf("can't set up the terminal: %w", err)
	}
	out := bufio.NewWriterSize(os.Stdout, 1<<18)
	out.WriteString("\x1b[?1049h\x1b[?25l")
	defer func() {
		out.WriteString("\x1b[0m\x1b[?25h\x1b[?1049l")
		out.Flush()
		stty(saved)
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	resized := make(chan os.Signal, 1)
	signal.Notify(resized, syscall.SIGWINCH)
	keys := make(chan byte, 16)
	go func() {
		b := make([]byte, 1)
		for {
			if _, err := os.Stdin.Read(b); err != nil {
				close(keys)
				return
			}
			keys <- b[0]
		}
	}()

	begin := time.Now()
	now := func() float64 { return time.Since(begin).Seconds() }
	s := &scene.Scene{}
	fit := func() {
		c, r := size()
		s.Resize(c, r-1, 2, 0, 0) // the last line is for words
		out.WriteString("\x1b[0m\x1b[2J")
	}
	fit()
	s.Lay(pool, 0)
	keep, last, said := 0, 0, ""
	dark, lastDark := false, false
	beat := time.NewTicker(time.Second / 25)
	defer beat.Stop()
	for {
		change := true
		select {
		case <-stop:
			return nil
		case <-resized:
			fit()
			continue
		case k, ok := <-keys:
			if !ok || k == 'q' || k == 4 {
				return nil
			}
			if s.Moving() {
				continue
			}
			switch {
			case k == ' ' || k == '\n' || k == '\r':
				if len(pool.Groups) > 0 {
					r := pool.Roll()
					said = r.String()
					s.Throw(r, now(), 0, -1)
				}
				change = false
			case k >= '1' && k <= '7':
				last, lastDark = roll.Kinds[k-'1'], dark
				pool.Add(last, dark)
				pool.SetKeep(keep)
			case k == '+' || k == '=':
				pool.AddMod(1)
			case k == '-':
				pool.AddMod(-1)
			case k == 'k':
				keep = map[int]int{0: 1, 1: -1, -1: 0}[keep]
				pool.SetKeep(keep)
			case k == 'd':
				dark = !dark
				change = false
			case k == 'c':
				pool = roll.Pool{}
			case k == 127 || k == 8:
				if !pool.Remove(last, lastDark) && len(pool.Groups) > 0 {
					g := pool.Groups[len(pool.Groups)-1]
					pool.Remove(g.Sides, g.Dark)
				}
			default:
				change = false
			}
			if change {
				said = ""
				s.Lay(pool, now())
			}
			continue
		case <-beat.C:
		}
		s.Frame(now())
		line := said
		if s.Moving() {
			line = "the dice are cast..."
		} else if line == "" {
			line = "space rolls, 1-7 add light dice (d: dark), + - k c change them, q leaves"
			if dark {
				line = "space rolls, 1-7 add dark dice (d: light), + - k c change them, q leaves"
			}
		}
		draw(out, s, pool.String(), line)
		if err := out.Flush(); err != nil {
			return err
		}
	}
}

func draw(out *bufio.Writer, s *scene.Scene, pool, line string) {
	grid := s.Cells
	for _, l := range s.Labels { // written straight into the picture
		c, r := int(l.Col)-len(l.Text)/2, int(l.Row)
		col := [3]byte{244, 237, 221}
		if l.Dropped {
			col = [3]byte{119, 115, 127}
		} else if l.Best {
			col = [3]byte{255, 215, 114}
		}
		for i := 0; i < len(l.Text); i++ {
			if x := c + i; x >= 0 && x < s.Cols && r >= 0 && r < s.Rows {
				copy(grid[(r*s.Cols+x)*4:], []byte{l.Text[i], col[0], col[1], col[2]})
			}
		}
	}
	out.WriteString("\x1b[H")
	var on [3]byte
	first := true
	for r := 0; r < s.Rows; r++ {
		for c := 0; c < s.Cols; c++ {
			g := grid[(r*s.Cols+c)*4:]
			if g[0] != ' ' {
				// nearby shades count as the same, to send less
				k := [3]byte{g[1] &^ 7, g[2] &^ 7, g[3] &^ 7}
				if first || k != on {
					fmt.Fprintf(out, "\x1b[38;2;%d;%d;%dm", k[0], k[1], k[2])
					on, first = k, false
				}
			}
			out.WriteByte(g[0])
		}
		out.WriteString("\r\n")
	}
	line = " " + pool + "   " + line
	if len(line) > s.Cols-1 {
		line = line[:s.Cols-1]
	}
	fmt.Fprintf(out, "\x1b[38;2;169;230;187m%s\x1b[K", line)
}
