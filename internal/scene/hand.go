package scene

import "math"

// Dice at rest can be picked up and moved about. It is only play: a die keeps
// the face it landed on, and the total stays as it is.

// spotAt is the point of the table under a place on screen.
func (s *Scene) spotAt(col, row float64) vec {
	return vec{(col - s.cx) / s.unit, (s.cy - row*s.asp) / s.unit / sinT, 0}
}

// At finds the die at a place on screen, or the nearest within slack cells,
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
		if off := math.Hypot(x-col, y-row*s.asp); off < math.Max(slack, d.r*s.unit*0.95) && off < near {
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

// Drag moves the die in hand. Dice in its way are pushed aside.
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
	s.part()
}

// Drop lets go.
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

// part moves dice that are too close to each other apart. The one in the hand
// stays where the hand is.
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
				switch s.held {
				case a:
					b.spot = s.keepOn(b, b.spot.add(push))
				case b:
					a.spot = s.keepOn(a, a.spot.sub(push))
				default:
					a.spot = s.keepOn(a, a.spot.sub(push.mul(0.5)))
					b.spot = s.keepOn(b, b.spot.add(push.mul(0.5)))
				}
			}
		}
		if calm {
			return
		}
	}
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
			d.lift += (0.9*d.r - d.lift) * math.Min(1, dt*14)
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
