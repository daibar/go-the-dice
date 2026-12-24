package scene

import (
	"math"
	"testing"

	"github.com/daibar/go-the-dice/internal/roll"
)

func TestDragging(t *testing.T) {
	for _, text := range []string{"d20", "2d6+1d6dark", "20d8", "3d100"} {
		s := &Scene{}
		s.Resize(98, 142, 1.5, 0, 48)
		pool, _ := roll.Parse(text)
		s.Throw(pool.Roll(), 0, 0, -1)
		s.Frame(0.5)
		if s.Grab(s.cx, s.cy/s.asp, 500) {
			t.Fatal("caught a die in flight")
		}
		s.Frame(5)
		shown, total := []string{}, s.total
		for _, d := range s.dice {
			shown = append(shown, up(d))
		}
		x, y := s.project(s.dice[0].pos)
		if !s.Grab(x, y/s.asp, 3) || s.held != s.dice[0] {
			t.Fatalf("%s: missed the die", text)
		}
		now, landed := 5.0, 0
		step := func() {
			now += 0.025
			hits, done := s.Frame(now)
			landed += len(hits)
			if done {
				t.Fatal("moving a die ended the roll again")
			}
			for _, d := range s.dice {
				if math.Abs(d.pos[0]) > s.bx || math.Abs(d.pos[1]) > s.by {
					t.Fatalf("%s: a die left the table", text)
				}
				for _, v := range d.s.verts {
					if d.pos[2]+d.m[2].dot(v)*d.r < -1e-9 {
						t.Fatalf("%s: a die is under the table", text)
					}
				}
			}
		}
		for i := 0; i < 60; i++ { // right round the table, and far off it
			a := float64(i) / 8
			s.Drag(s.cx+60*math.Cos(a), s.cy/s.asp+50*math.Sin(a))
			step()
		}
		if s.held.lift < 0.5*s.held.r {
			t.Errorf("%s: not lifted", text)
		}
		s.Drop()
		for i := 0; i < 60; i++ {
			step()
		}
		if s.Loose() || landed == 0 || s.total != total {
			t.Errorf("%s: loose %v, landed %d, total %s then %s", text, s.Loose(), landed, total, s.total)
		}
		for i, d := range s.dice {
			if up(d) != shown[i] {
				t.Errorf("%s: a die changed from %s to %s", text, shown[i], up(d))
			}
		}
	}
}
