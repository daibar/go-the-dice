package scene

import (
	"math"
	"math/rand"

	"github.com/daibar/go-the-dice/internal/roll"
)

// Dice at rest can be picked up. Letting go of one rolls it again, and only it.

// spotAt is the point of the table under a place on screen.
func (s *Scene) spotAt(col, row float64) vec {
	return vec{(col - s.cx) / s.unit, (s.cy - row*s.asp) / s.unit / sinT, 0}
}

// At finds the die at a place on screen, or the nearest one about slack cells away,
// so small dice can still be caught with a finger. It returns -1 for none.
func (s *Scene) At(col, row, slack float64) int {
	if s.moving {
		return -1
	}
	best, near := -1, math.Inf(1)
	for i, d := range s.dice {
		if !d.settle {
			continue
		}
		x, y := s.project(d.pos)
		if off := math.Hypot(x-col, y-row*s.asp); off < math.Max(slack, d.r*s.unit*0.95+slack*0.5) && off < near {
			best, near = i, off
		}
	}
	return best
}

// Grab picks up the die at a place on screen and reports whether there was one.
func (s *Scene) Grab(col, row, slack float64) bool {
	i := s.At(col, row, slack)
	if i < 0 {
		return false
	}
	s.held = s.dice[i]
	s.grip = s.held.spot.sub(s.spotAt(col, row))
	return true
}

// Drag moves the die in hand, over the top of any others.
func (s *Scene) Drag(col, row float64) {
	h := s.held
	if h == nil {
		return
	}
	to := s.keepOn(h, s.spotAt(col, row).add(s.grip))
	way := to.sub(h.spot)
	h.lean = h.lean.add(way.mul(0.5))
	if l := h.lean.len(); l > 0.5 {
		h.lean = h.lean.mul(0.5 / l)
	}
	h.spot = to
}

// Toss lets go of the die in hand so that it rolls, on the way it was going.
// draw gives a number from 1 to n. It returns false if there was no die.
func (s *Scene) Toss(now float64, draw func(int) int) bool {
	d := s.held
	if d == nil {
		return false
	}
	s.held = nil
	switch d.kind {
	case tens:
		d.value = (draw(10) - 1) * 10
	default:
		d.value = draw(d.kind)
	}
	from, start := d.spot, d.m
	d.rest = pose(d.s, d.value, rand.Float64())

	// where it comes to rest: a little further on, clear of the others
	way := d.lean
	if way.len() < 0.03 {
		way = vec{rand.Float64() - 0.5, rand.Float64() - 0.5, 0}
	}
	var rest []*die
	for _, o := range s.dice {
		if o != d {
			rest = append(rest, o)
		}
	}
	far := d.r * (0.5 + 3*d.lean.len())
	d.spot = room(rest, d.r, s.bx-0.3, s.by-0.3, s.keepOn(d, from.add(way.unit().mul(far))))
	path := d.spot.sub(from)
	d.dir = vec{0, 1, 0}
	if path.len() > 1e-3 {
		d.dir = path.unit()
	}
	d.axis = vec{0, 0, 1}.cross(d.dir)
	d.theta = 6.5 + 2*rand.Float64()
	d.roam = path.len() / (d.theta * d.r)
	d.hop = d.lift / (bounces[0].high * math.Min(1.4, d.r))
	// it leaves the hand just as it was held
	d.turn, d.twist = turning(spin(d.axis, d.theta).times(start).times(d.rest.t()))
	d.start, d.t1 = now, 0.75
	d.drop, d.settle, d.hits, d.lift, d.fall, d.lean, d.rolled = false, false, 0, 0, 0, vec{}, true
	if s.Still {
		d.start, d.hits = now-d.t1-tipTime-rockTime, 99
	}
	s.moving, s.final, s.stale = true, d.end(), true
	s.total, s.omen, s.shown, s.Labels = "", 0, -1, nil
	return true
}

// turning is the axis and angle of a rotation.
func turning(m mat) (vec, float64) {
	a := math.Acos(clamp((m[0][0]+m[1][1]+m[2][2]-1)/2, -1, 1))
	k := vec{m[2][1] - m[1][2], m[0][2] - m[2][0], m[1][0] - m[0][1]}
	if k.len() > 1e-6 {
		return k.unit(), a
	}
	if a < 1 {
		return vec{0, 0, 1}, 0
	}
	// half a turn: the axis is the longest column of m + 1
	best := vec{}
	for i, c := range m.t() {
		if c[i]++; c.len() > best.len() {
			best = c
		}
	}
	return best.unit(), a
}

// rolled reports whether some of the dice, and all of them, show a result.
func (s *Scene) rolled() (some, all bool) {
	all = len(s.dice) > 0
	for _, d := range s.dice {
		some = some || d.rolled
		all = all && d.rolled
	}
	return
}

// Read gives the results on the table in the order of the pool, and whether
// every die has one.
func (s *Scene) Read() ([]roll.Die, bool) {
	var out []roll.Die
	for i := 0; i < len(s.dice); i++ {
		d := s.dice[i]
		v := roll.Die{Sides: d.sides, Value: d.value, Dark: d.dark}
		if d.kind == tens { // its ones die comes next
			i++
			v.Value += s.dice[i].value
		}
		out = append(out, v)
	}
	_, all := s.rolled()
	return out, all
}

// Expect says what the dice on the table come to, to be shown when they rest.
func (s *Scene) Expect(r roll.Result) {
	s.result, s.total = r, itoa(r.Total)
	i := 0
	for _, v := range r.Dice {
		if s.dice[i].kind == tens {
			s.dice[i].out = v.Dropped
			i++
		}
		s.dice[i].out, s.dice[i].label = v.Dropped, itoa(v.Value)
		i++
	}
}

// Drop puts the die in hand down again without rolling it.
func (s *Scene) Drop() { s.held = nil }

// Loose is true while a die is in the hand, falling from it, or changing size.
func (s *Scene) Loose() bool {
	if s.held != nil {
		return true
	}
	for _, d := range s.dice {
		if d.lift > 0 || d.settle && d.r != d.want {
			return true
		}
	}
	return false
}

func (s *Scene) keepOn(d *die, p vec) vec {
	x, y := s.bx-d.r*0.75, s.by-d.r*0.75
	return vec{clamp(p[0], -x, x), clamp(p[1], -y, y), 0}
}

// part moves dice that are too close to each other apart.
func (s *Scene) part() {
	for pass := 0; pass < 12; pass++ {
		calm := true
		for i, a := range s.dice {
			for _, b := range s.dice[:i] {
				gap := b.spot.sub(a.spot)
				l, want := gap.len(), (a.want+b.want)*0.84
				if l >= want-1e-3 {
					continue
				}
				if l < 1e-6 {
					gap, l = vec{1, 0, 0}, 1
				}
				calm = false
				push := gap.mul((want - gap.len()) / l)
				a.spot = s.keepOn(a, a.spot.sub(push.mul(0.5)))
				b.spot = s.keepOn(b, b.spot.add(push.mul(0.5)))
			}
		}
		if calm {
			return
		}
	}
}

// clear is how high to carry a die: over any other it is passing.
func (s *Scene) clear(d *die) float64 {
	for _, o := range s.dice {
		if o != d && o.spot.sub(d.spot).len() < 1.9*d.r {
			return 1.9 * d.r
		}
	}
	return 0.9 * d.r
}

// carry moves the die in the hand, and those falling from it, on by dt
// seconds. It returns how hard any of them landed.
func (s *Scene) carry(dt float64) (hits []float64) {
	if !s.Loose() {
		return nil
	}
	s.stale = true
	for _, d := range s.dice {
		if !d.settle {
			continue
		}
		if d == s.held {
			d.fall = 0
			d.lift += (s.clear(d) - d.lift) * math.Min(1, dt*14)
		} else if d.lift > 0 {
			d.fall += 30 * dt
			if d.lift -= d.fall * dt; d.lift <= 0 {
				if d.lift = 0; d.fall > 2.5 { // one small bounce
					hits = append(hits, math.Min(0.6, d.fall/12))
					d.fall, d.lift = -d.fall*0.3, 1e-3
				} else {
					d.fall = 0
				}
			}
		}
		if d.r += (d.want - d.r) * math.Min(1, dt*12); math.Abs(d.r-d.want) < 0.005 {
			d.r = d.want
		}
		// it swings behind the hand, and is flat again when it lands
		d.lean = d.lean.mul(math.Exp(-dt * 9))
		if d.lift == 0 {
			d.lean = vec{}
		}
		d.m = d.rest
		if l := d.lean.len(); l > 1e-4 {
			d.m = spin(vec{0, 0, 1}.cross(d.lean).unit(), -l*math.Min(1, d.lift/d.r*1.5)).times(d.rest)
		}
		d.pos = d.spot
		d.pos[2] = d.s.support(d.m)*d.r + d.lift
		for i, f := range d.s.faces {
			d.n[i] = d.m.apply(f.n)
		}
	}
	return hits
}
