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

// Adding, removing and turning the phone leave the dice on the table where
// they are, showing what they showed.
func TestDiceStayPut(t *testing.T) {
	s := &Scene{}
	s.Resize(98, 142, 1.5, 0, 48)
	pool, _ := roll.Parse("2d6+1d20dark")
	s.Throw(pool.Roll(), 0, 0, -1)
	s.Frame(5)
	s.Grab(s.cx, s.cy/s.asp, 500)
	s.Drag(20, 60)
	s.Frame(5.02)
	s.Drop()
	now := 6.0
	for ; now < 7; now += 0.03 {
		s.Frame(now)
	}
	add := []struct {
		sides int
		dark  bool
	}{{6, false}, {20, false}, {100, true}, {4, true}, {6, false}, {8, false}}
	for _, a := range add {
		type mark struct {
			spot vec
			face string
		}
		was := map[*die]mark{}
		for _, d := range s.dice {
			was[d] = mark{d.spot, up(d)}
		}
		pool.Add(a.sides, a.dark)
		s.Lay(pool, now)
		for x := 0; x < 60; x++ {
			now += 0.03
			s.Frame(now)
		}
		kept := 0
		for _, d := range s.dice {
			if m, ok := was[d]; ok {
				kept++
				if d.spot.sub(m.spot).len() > 0.45*d.r || up(d) != m.face {
					t.Errorf("adding a d%d moved a d%d by %.2f (size %.2f), %s to %s", a.sides, d.sides, d.spot.sub(m.spot).len(), d.r, m.face, up(d))
				}
			}
			if d.r != d.want || d.r != s.dice[0].r {
				t.Errorf("sizes differ: %v %v %v", d.r, d.want, s.dice[0].r)
			}
			for _, e := range s.dice {
				if e != d && e.spot.sub(d.spot).len() < 1.55*d.r {
					t.Errorf("after a d%d two dice overlap: %.2f apart, size %.2f", a.sides, e.spot.sub(d.spot).len(), d.r)
				}
			}
		}
		if kept != len(was) {
			t.Errorf("%d of %d dice kept", kept, len(was))
		}
	}
	var spots []vec
	for _, d := range s.dice {
		spots = append(spots, d.spot)
	}
	pool.AddMod(2)
	s.Lay(pool, now)
	for i, d := range s.dice {
		if d.spot != spots[i] {
			t.Error("a modifier moved the dice")
		}
	}
	n := len(s.dice)
	pool.Remove(100, true)
	s.Lay(pool, now)
	if len(s.dice) != n-2 {
		t.Errorf("%d dice, want %d", len(s.dice), n-2)
	}
	s.Resize(220, 70, 1.5, 90, 0)
	s.Frame(now + 1)
	for _, d := range s.dice {
		if math.Abs(d.spot[0]) > s.bx || math.Abs(d.spot[1]) > s.by {
			t.Error("a die is off the table after turning the phone")
		}
	}
}

func TestFillingTheTable(t *testing.T) {
	s := &Scene{}
	s.Resize(98, 142, 1.5, 0, 48)
	var pool roll.Pool
	for pool.Add(20, pool.Count()%2 == 0) {
		s.Lay(pool, float64(pool.Count()))
		s.Frame(float64(pool.Count()) + 0.9)
	}
	for i, a := range s.dice {
		for _, b := range s.dice[:i] {
			if a.spot.sub(b.spot).len() < 1.4*a.want {
				t.Errorf("overlap: %.2f apart, size %.2f", a.spot.sub(b.spot).len(), a.want)
			}
		}
	}
}
