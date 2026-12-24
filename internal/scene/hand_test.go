package scene

import (
	"math"
	"testing"

	"github.com/daibar/go-the-dice/internal/roll"
)

func TestTossingOne(t *testing.T) {
	for _, text := range []string{"d20", "2d6+1d6dark", "8d8kh1", "2d100", "d4+d10"} {
		s := &Scene{}
		s.Resize(98, 142, 1.5, 0, 48)
		pool, _ := roll.Parse(text)
		s.Throw(pool.Roll(), 0, 0, -1)
		s.move(0.5)
		if s.Grab(s.cx, s.cy/s.asp, 500) {
			t.Fatal("caught a die in flight")
		}
		now := 5.0
		s.move(now)
		for n := 0; n < 24; n++ {
			h := s.dice[n%len(s.dice)]
			x, y := s.project(h.pos)
			s.Grab(x, y/s.asp, 3)
			h = s.held
			type mark struct {
				spot vec
				face string
			}
			was := map[*die]mark{}
			for _, d := range s.dice {
				was[d] = mark{d.spot, up(d)}
			}
			for i := 0; i < 12; i++ {
				a := float64(i+n) / 4
				s.Drag(s.cx+45*math.Cos(a), s.cy/s.asp+30*math.Sin(a))
				now += 0.025
				s.move(now)
			}
			before, m := h.pos, h.m
			want := 0
			if !s.Toss(now, func(k int) int { want = n%k + 1; return want }) {
				t.Fatal("nothing in the hand")
			}
			if h.kind == tens {
				want = (want - 1) * 10
			}
			dice, all := s.Read()
			if !all {
				t.Fatal("not all rolled")
			}
			r := pool.Score(dice)
			s.Expect(r)
			s.move(now)
			if jump := h.pos.sub(before).len(); jump > 0.3 || h.m[2].sub(m[2]).len() > 0.05 {
				t.Fatalf("%s: jumps by %.2f, turns by %.2f on leaving the hand", text, jump, h.m[2].sub(m[2]).len())
			}
			ends, landed := 0, 0
			for i := 0; i < 70; i++ {
				now += 0.025
				hits, done := s.move(now)
				landed += len(hits)
				ends += b2i(done)
				for _, v := range h.s.verts {
					if h.pos[2]+h.m[2].dot(v)*h.r < -1e-9 {
						t.Fatalf("%s: under the table", text)
					}
				}
			}
			if ends != 1 || landed == 0 || s.Moving() || s.total != itoa(r.Total) || s.shown < 0 {
				t.Fatalf("%s: %d ends, %d hits, total %s, want %d", text, ends, landed, s.total, r.Total)
			}
			got := up(h)
			if h.kind == tens && got == "00" {
				got = "0"
			}
			if got != itoa(want) {
				t.Errorf("%s: shows %s, want %d", text, got, want)
			}
			for _, d := range s.dice {
				if d != h && (d.spot != was[d].spot || up(d) != was[d].face) {
					t.Errorf("%s: another die changed", text)
				}
				if d != h && d.spot.sub(h.spot).len() < 1.4*h.r {
					t.Errorf("%s: landed on another die, %.2f apart, size %.2f", text, d.spot.sub(h.spot).len(), h.r)
				}
				if math.Abs(d.spot[0]) > s.bx || math.Abs(d.spot[1]) > s.by {
					t.Errorf("%s: off the table", text)
				}
			}
		}
	}
}

func TestRollingOneByOne(t *testing.T) {
	s := &Scene{}
	s.Resize(98, 142, 1.5, 0, 48)
	pool, _ := roll.Parse("2d6")
	s.Lay(pool, 0)
	now := 1.0
	s.move(now)
	for i, d := range s.dice {
		x, y := s.project(d.pos)
		if !s.Grab(x, y/s.asp, 2) || !s.Toss(now, roll.Fair) {
			t.Fatal("not tossed")
		}
		dice, all := s.Read()
		if all != (i == 1) {
			t.Fatal("wrong about which are rolled")
		}
		if all {
			s.Expect(pool.Score(dice))
		}
		now += 3
		s.move(now)
		if (s.shown >= 0) != all {
			t.Fatal("the total should come with the last die")
		}
	}
	s.Grab(s.cx, s.cy/s.asp, 500)
	s.Drop() // put down, not rolled
	if s.shown < 0 || s.Toss(now, roll.Fair) {
		t.Error("a cancelled drag changed something")
	}
}

// Adding, removing and turning the phone leave the dice on the table where
// they are, showing what they showed.
func TestDiceStayPut(t *testing.T) {
	s := &Scene{}
	s.Resize(98, 142, 1.5, 0, 48)
	pool, _ := roll.Parse("2d6+1d20dark")
	s.Throw(pool.Roll(), 0, 0, -1)
	s.move(5)
	s.Grab(s.cx, s.cy/s.asp, 500)
	s.Drag(20, 60)
	s.move(5.02)
	s.Drop()
	now := 6.0
	for ; now < 7; now += 0.03 {
		s.move(now)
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
			s.move(now)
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
	s.move(now + 1)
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
		s.move(float64(pool.Count()) + 0.9)
	}
	for i, a := range s.dice {
		for _, b := range s.dice[:i] {
			if a.spot.sub(b.spot).len() < 1.4*a.want {
				t.Errorf("overlap: %.2f apart, size %.2f", a.spot.sub(b.spot).len(), a.want)
			}
		}
	}
}
