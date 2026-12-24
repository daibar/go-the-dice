package scene

import (
	"math"

	"github.com/daibar/go-the-dice/internal/roll"
)

// ramp runs from the faintest mark to the heaviest.
const ramp = " .`':,;~-+=*ox%#&@"

func (s *Scene) kinds(p roll.Pool) []*die {
	var dice []roll.Die
	for _, g := range p.Groups {
		for i := 0; i < g.N; i++ {
			dice = append(dice, roll.Die{Sides: g.Sides, Value: g.Sides, Dark: g.Dark})
		}
	}
	return bodies(dice)
}

// Lay sets the pool out on the table, ready to be thrown; no result is shown.
// Dice that are there already stay where they are. Only new ones are put
// down, wherever there is most room.
func (s *Scene) Lay(p roll.Pool, now float64) {
	type like struct {
		kind, sides int
		dark        bool
	}
	have := map[like][]*die{}
	for _, d := range s.dice {
		k := like{d.kind, d.sides, d.dark}
		have[k] = append(have[k], d)
	}
	var next, fresh []*die
	for _, d := range s.kinds(p) {
		k := like{d.kind, d.sides, d.dark}
		if old := have[k]; len(old) > 0 {
			next, have[k] = append(next, old[0]), old[1:]
		} else {
			next, fresh = append(next, d), append(fresh, d)
		}
	}
	bx, by := s.bx-0.45, s.by-0.45
	if len(fresh) == len(next) {
		arrange(next, bx, by, false)
	} else {
		size, _ := share(len(next), bx, by)
		for _, d := range next {
			if d.want == 0 {
				continue
			}
			size = math.Min(size, d.want) // never grow: that would shove the others
		}
		var down []*die
		for _, d := range next {
			if d.want > 0 {
				d.want = size
				down = append(down, d)
			}
		}
		for _, d := range fresh {
			d.r, d.want = size, size
			d.spot = room(down, size, bx, by, vec{})
			down = append(down, d)
		}
	}
	for i, d := range fresh {
		d.drop, d.start = true, now+float64(i)*0.02
		d.axis, d.dir = vec{1, 0, 0}, vec{}
	}
	s.dice, s.stale, s.held = next, true, nil
	if len(fresh) > 0 {
		s.part()
	}
	s.total, s.omen, s.shown, s.final, s.moving = "", 0, -1, now, false
	s.Labels = nil
}

// room finds a free place for one more die: as near a place as it can be
// without crowding the others, or else the widest gap there is.
func room(down []*die, r, bx, by float64, near vec) vec {
	best, at := math.Inf(-1), vec{}
	x, y := math.Max(0, bx-r), math.Max(0, by-r)
	for i := -16; i <= 16; i++ {
		for j := -16; j <= 16; j++ {
			p := vec{x * float64(i) / 16, y * float64(j) / 16, 0}
			gap := 2.1 * r
			for _, d := range down {
				gap = math.Min(gap, d.spot.sub(p).len())
			}
			if v := gap - 0.01*r*p.sub(near).len(); v > best {
				best, at = v, p
			}
		}
	}
	return at
}

// Throw plays a result out on the table. (dx, dy) is the direction of the
// throw on screen, y down.
func (s *Scene) Throw(r roll.Result, now, dx, dy float64) {
	s.result = r
	s.dice, s.stale, s.held = bodies(r.Dice), true, nil
	arrange(s.dice, s.bx-0.45, s.by-0.45, true)
	throw(s.dice, now, dx, -dy/sinT)
	s.total, s.omen, s.shown, s.moving = itoa(r.Total), 0, -1, true
	s.Labels = nil
	s.final = now
	for _, d := range s.dice {
		if s.Still {
			d.start = now - d.t1 - tipTime - rockTime
			d.hits = 99
		}
		s.final = math.Max(s.final, d.end())
	}
}

// refit keeps the dice in their places after the table changed shape.
func (s *Scene) refit(bx, by float64) {
	s.held = nil
	size, _ := share(len(s.dice), s.bx-0.45, s.by-0.45)
	for _, d := range s.dice {
		d.want = math.Min(size, d.want*math.Min(s.bx/bx, s.by/by))
		d.r = d.want
		d.spot = s.keepOn(d, vec{d.spot[0] * s.bx / bx, d.spot[1] * s.by / by, 0})
		d.settle, d.lift = false, 0 // so it is placed again
	}
	s.part()
}

// Moving is true from the throw until the total is shown.
func (s *Scene) Moving() bool { return s.moving }

// Frame paints the moment t (seconds). It returns how hard each die that
// struck the table in this frame hit it, and whether the total just appeared.
func (s *Scene) Frame(t float64) (hits []float64, done bool) {
	hits, done = s.move(t)
	if s.stale {
		s.shadows()
		s.stale = false
	}
	s.backdrop(t)
	s.drawDice()
	s.drawFire(t)
	s.label()
	return hits, done
}

// move brings everything on to the moment t, without painting it.
func (s *Scene) move(t float64) (hits []float64, done bool) {
	dt := clamp(t-s.now, 0, 0.05)
	s.now = t
	for _, d := range s.dice {
		if d.settle {
			continue
		}
		s.stale = true
		if h := d.place(t); h > 0 {
			hits = append(hits, h)
		}
	}
	hits = append(hits, s.carry(dt)...)
	if s.moving && t >= s.final {
		s.moving, done = false, true
		if s.total != "" {
			s.shown, s.omen = t, s.result.Omen()
		}
	}
	return hits, done
}

// put stores a cell. The colour is lifted, since a thin stroke covers little
// of its cell.
func (s *Scene) put(c, r int, ch byte, col vec) {
	i := (r*s.Cols + c) * 4
	s.Cells[i] = ch
	for k := 0; k < 3; k++ {
		v := col[k] * 1.55
		v = v / (1 + 0.35*v) // bright parts roll off instead of clipping
		s.Cells[i+1+k] = byte(clamp(v*255+6, 0, 255))
	}
}

func lum(c vec) float64 { return 0.3*c[0] + 0.55*c[1] + 0.15*c[2] }

func (s *Scene) moonColour() vec {
	if s.shown >= 0 && s.omen != 0 {
		k := clamp((s.now-s.shown)/0.7, 0, 1)
		to := vec{1.0, 0.80, 0.30}
		if s.omen < 0 {
			to = vec{0.95, 0.16, 0.14}
		}
		return moonCol.mul(1 - k).add(to.mul(k))
	}
	return moonCol
}

// reach is how strongly a candle at f lights a surface at p that faces n. It
// fades to nothing, so far candles cost no work.
func reach(f, p, n vec) float64 {
	to := f.sub(p)
	d2 := to.dot(to)
	k := n.dot(to) / math.Sqrt(d2)
	if k <= 0 || d2 > 81 {
		return 0
	}
	edge := 1 - d2/81
	return (0.25 + 0.75*k) * 2.2 / (1 + 0.42*d2) * edge
}

var dusk = vec{0.045, 0.060, 0.075} // light from nowhere in particular

// expose works out the light on every still surface, once per size.
func (s *Scene) expose() {
	for i := range s.grid {
		g := &s.grid[i]
		if g.m < mGrass {
			continue
		}
		g.moon = math.Max(0, g.n.dot(moonDir)) * 0.62
		for k, f := range s.fires {
			g.fire[k] = reach(f.at, g.p, g.n)
		}
	}
	s.stale = true
}

// shadows marks the lights each cell of the table has lost behind a die.
func (s *Scene) shadows() {
	for i := range s.grid {
		g := &s.grid[i]
		if g.m < mStone {
			continue
		}
		g.dark = 0
		if g.moon > 0 && s.blocked(g.p, moonDir) {
			g.dark = 1
		}
		for k := range g.fire {
			if g.fire[k] > 0.012 && s.blocked(g.p, s.fires[k].at.sub(g.p)) {
				g.dark |= 2 << k
			}
		}
	}
}

// blocked reports whether a die stands between p and p + dir, or anywhere
// along dir for the moon.
func (s *Scene) blocked(p, dir vec) bool {
	far := 1.0
	if dir == moonDir {
		far = 1e9
	}
	dd := 1 / dir.dot(dir)
	for _, d := range s.dice {
		o := vec{d.pos[0] - p[0], d.pos[1] - p[1], d.pos[2] - p[2]}
		b := o[0]*dir[0] + o[1]*dir[1] + o[2]*dir[2]
		if b <= 0 || o[0]*o[0]+o[1]*o[1]+o[2]*o[2]-b*b*dd > d.r*d.r {
			continue
		}
		near, end := 0.0, far
		in := d.s.d * d.r
		for i := range d.n {
			n := &d.n[i]
			a := n[0]*dir[0] + n[1]*dir[1] + n[2]*dir[2]
			h := in + n[0]*o[0] + n[1]*o[1] + n[2]*o[2] // inside while a*t < h
			if a > 1e-9 {
				if h < end*a {
					end = h / a
				}
			} else if a < -1e-9 {
				if h < near*a {
					near = h / a
				}
			} else if h < 0 {
				end = -1
			}
			if near >= end {
				break
			}
		}
		if near < end {
			return true
		}
	}
	return false
}

func (s *Scene) backdrop(t float64) {
	for i := range s.fires {
		q := float64(i)*7.3 + 1
		s.fires[i].lit = 0.86 + 0.22*(noise(t*5.5+q, q)-0.5) + 0.12*(noise(t*14, q+3)-0.5)
	}
	moon := s.moonColour()
	veil := 0.82 + 0.3*noise(t*0.12, 40) // clouds passing over the moon
	light := moon.mul(veil)
	for r := 0; r < s.Rows; r++ {
		for c := 0; c < s.Cols; c++ {
			g := s.cell(c, r)
			switch g.m {
			case mSky:
				s.sky(c, r, g, t, moon)
				continue
			case mFar:
				x, y := float64(c)-s.mx, float64(r)*s.asp-s.my
				k := 1 + 1.6*math.Exp(-math.Hypot(x, y)/s.mr*0.9)
				s.put(c, r, g.ch, g.c.mul(k))
				continue
			}
			col := vec{}
			in := dusk
			if g.dark&1 == 0 {
				in = in.add(light.mul(g.moon))
			}
			for k := range g.fire {
				if g.fire[k] > 0 && g.dark>>(k+1)&1 == 0 {
					in = in.add(fireCol.mul(g.fire[k] * s.fires[k].lit))
				}
			}
			if g.m == mBrick { // turned from the moon: only what the grass throws back
				in = in.add(moon.mul(0.42)).add(fireCol.mul(0.30 * s.fires[2].lit))
			}
			for k := range col {
				col[k] = g.c[k] * in[k]
			}
			b := lum(col)
			ch := g.ch
			switch {
			case g.m == mGrass:
				wind := noise(float64(c)*0.05-t*0.5, float64(r)*0.09) - 0.5 + (g.h-0.5)*0.9
				switch {
				case g.h > 0.86 || b < 0.012:
					ch = " .,"[int(hash(r, c)*2.99)]
				case wind > 0.17:
					ch = '/'
				case wind < -0.2:
					ch = '\\'
				default:
					ch = "|',|"[int(hash(r, c)*3.99)]
				}
				col = col.mul(1.5)
			case g.m == mCloth:
				// woven threads, closer together where there is more light
				v := clamp(b*6.5, 0, 1)*0.75 + g.h*0.25
				if (c+r)&1 == 0 {
					ch = " .:;=*"[int(clamp(v*5.99, 0, 5))]
				} else {
					ch = " `.:~+"[int(clamp(v*5.99, 0, 5))]
				}
				col = col.mul(1.9)
			case ch == 0:
				v := clamp(math.Sqrt(b)*1.25+(g.h-0.5)*0.2, 0, 1)
				ch = ramp[int(v*float64(len(ramp)-1)*0.8)]
				col = col.mul(1.25)
			default:
				if g.m == mStone || g.m == mBrick {
					col = col.mul(0.6)
				} else {
					col = col.mul(1.4)
				}
			}
			if lum(col) < 0.008 {
				ch = ' '
			}
			s.put(c, r, ch, col)
		}
	}
}

// dot is the size of one dot of the total on the moon, in cells across, or 0
// if the moon is too small for every dot to get a row of its own.
func (s *Scene) dot() float64 {
	d := math.Floor(s.mr * math.Min(1.62/float64(len(s.total)*6-1), 0.17))
	if d < s.asp {
		return 0
	}
	return d
}

func (s *Scene) sky(c, r int, g *ground, t float64, moon vec) {
	x, y := float64(c)+0.5, (float64(r)+0.5)*s.asp
	dx, dy := (x-s.mx)/s.mr, (y-s.my)/s.mr
	d := math.Hypot(dx, dy)
	cloud := noise(x*0.035-t*0.10, y*0.085+3)*0.62 + noise(x*0.10-t*0.19, y*0.2)*0.38
	cloud = clamp((cloud-0.50)*3.2, 0, 1)
	if d < 1 {
		// the total is cut into the face of the moon
		n := len(s.total)
		if s.shown >= 0 && n > 0 {
			dot := s.dot() / s.mr
			age := s.now - s.shown
			if dot > 0 && inked(s.total, dx/dot, -dy/dot) {
				if g.h < age*2.5 || s.Still {
					hot := moon.mul(0.5).add(vec{0.75, 0.75, 0.62})
					s.put(c, r, "@#%&"[int(g.h*3.99)], hot.mul(1.1+0.7*math.Exp(-age*3)))
					return
				}
			}
		}
		z := math.Sqrt(1 - d*d)
		// seas and craters
		sea := noise(dx*2.1+7, dy*2.1+z)*0.6 + noise(dx*5+1, dy*5)*0.4
		v := 0.62 + 0.45*z - 0.50*clamp((sea-0.45)*2.6, 0, 1)
		for i := 0; i < 7; i++ {
			a := float64(i) * 2.4
			q := 0.25 + 0.6*hash(i, 9)
			k := math.Hypot(dx-q*math.Cos(a), dy-q*math.Sin(a)) / (0.07 + 0.11*hash(i, 8))
			if k < 1 {
				v -= 0.16
			} else if k < 1.35 {
				v += 0.13
			}
		}
		if s.total != "" && s.shown >= 0 {
			v *= 0.55 // step back behind the number
		}
		v *= 1 - 0.45*cloud
		v = clamp(v, 0.06, 1)
		s.put(c, r, ramp[2+int(clamp(v+(g.h-0.5)*0.1, 0, 1)*float64(len(ramp)-3))], moon.mul(0.22+1.05*v))
		return
	}
	glow := math.Exp(-(d-1)*2.1) * 0.42
	col := vec{0.020, 0.036, 0.050}.add(moon.mul(glow * 0.5))
	if cloud > 0.04 {
		col = col.add(vec{0.08, 0.13, 0.14}.mul(cloud * (0.35 + 3*glow)))
		v := clamp(cloud*0.55+glow*0.5+(g.h-0.5)*0.22, 0, 1)
		s.put(c, r, " .-~=+*"[int(v*6.99)], col)
		return
	}
	if g.h > 0.985 {
		tw := 0.35 + 0.65*noise(t*1.7+g.h*4000, 2)
		s.put(c, r, ".+*'"[int(hash(r, c)*3.99)], vec{0.62, 0.76, 0.74}.mul(tw))
		return
	}
	if v := glow + (g.h-0.5)*0.22; v > 0.05 {
		s.put(c, r, " .`:;"[int(clamp(v*9, 0, 4))], col)
		return
	}
	s.put(c, r, ' ', col)
}

type hit struct {
	f int // the face, or -1 for a miss
	z float64
}

// slope is one face as the screen sees it: its depth is a plane, at + dx*x + dy*y.
type slope struct{ at, dx, dy float64 }

func (s *Scene) slopes(d *die) {
	d.view = d.view[:0]
	origin := vec{-s.cx / s.unit, 0, 0}.add(upScr.mul(s.cy / s.unit)).sub(d.pos)
	for _, n := range d.n {
		a := n.dot(toEye)
		if math.Abs(a) < 1e-6 {
			a = 1e-6
		}
		d.view = append(d.view, slope{(d.s.d*d.r - n.dot(origin)) / a, -n[0] / s.unit / a, n.dot(upScr) / s.unit / a})
	}
}

// trace finds the face of a die under a point of the screen.
func (s *Scene) trace(d *die, x, y float64) hit {
	near, far, f := math.Inf(-1), math.Inf(1), -1
	for i := range d.view {
		v := &d.view[i]
		z := v.at + v.dx*x + v.dy*y
		if d.front[i] {
			if z < far {
				far, f = z, i
			}
		} else if z > near {
			near = z
		}
		if near >= far {
			return hit{f: -1}
		}
	}
	return hit{f: f, z: far}
}

// ink reports whether the number on the face covers this point of it.
func (s *Scene) ink(d *die, h hit, x, y float64) bool {
	o := vec{(x - s.cx) / s.unit, 0, 0}.add(upScr.mul((s.cy - y) / s.unit)).sub(d.pos)
	q := d.inv.apply(o.add(toEye.mul(h.z))).mul(1 / d.r)
	for i := range d.s.faces[h.f].decals {
		k := &d.s.faces[h.f].decals[i]
		e := q.sub(k.at)
		if inked(k.text, e.dot(k.right)/k.dot, e.dot(k.up)/k.dot) {
			return true
		}
	}
	return false
}

func stroke(x, y float64) byte { // the character for a line that runs along (x, y), y up
	if math.Abs(y) < math.Abs(x)*0.42 {
		return '-'
	}
	if math.Abs(x) < math.Abs(y)*0.42 {
		return '|'
	}
	if (x > 0) == (y > 0) {
		return '/'
	}
	return '\\'
}

func (s *Scene) drawDice() {
	if len(s.dice) == 0 {
		return
	}
	for i := range s.depth {
		s.depth[i] = math.Inf(-1)
	}
	moon := s.moonColour().mul(0.95)
	some, all := s.rolled()
	waiting := some && !all // dice still to be rolled stand back
	for _, d := range s.dice {
		x, y := s.project(d.pos)
		R := d.r*s.unit + 1
		s.slopes(d)
		d.inv = d.m.t()
		d.front = d.front[:0]
		for _, n := range d.n {
			d.front = append(d.front, n.dot(toEye) > -1e-9)
		}
		// light on each face, once
		d.face = d.face[:0]
		shade := make([]vec, len(d.n))
		base := vec{1.25, 1.21, 1.12}
		edge := vec{0.03, 0.03, 0.03}
		if d.dark {
			edge = vec{0.46, 0.48, 0.54} // a pale rim, or it would sink into the table
			base = vec{0.20, 0.22, 0.29}
		}
		faded := d.out && !s.moving && s.shown >= 0 || waiting && !d.rolled
		if faded {
			base = base.mul(0.42)
		}
		for i, n := range d.n {
			in := dusk.add(moon.mul(math.Max(0, n.dot(moonDir)) * 0.62))
			for _, f := range s.fires {
				in = in.add(fireCol.mul(reach(f.at, d.pos.add(n.mul(d.s.d*d.r)), n) * f.lit))
			}
			in = in.add(vec{0.17, 0.18, 0.20}.mul(0.5 + 0.8*math.Max(0, n.dot(toEye))))
			for k := range in {
				shade[i][k] = base[k] * in[k]
			}
			d.face = append(d.face, lum(shade[i]))
		}
		for r := max(0, int((y-R)/s.asp)); r <= min(s.Rows-1, int((y+R)/s.asp)); r++ {
			for c := max(0, int(x-R)); c <= min(s.Cols-1, int(x+R)); c++ {
				var hs [6]hit
				n, ink := 0, 0
				gx, gy, z := 0.0, 0.0, 0.0
				for k := range hs {
					u, v := float64(k%2), float64(k/2)
					px, py := float64(c)+0.25+0.5*u, (float64(r)+(v+0.5)/3)*s.asp
					h := s.trace(d, px, py)
					hs[k] = h
					if h.f >= 0 {
						n++
						z += h.z
						ink += b2i(s.ink(d, h, px, py))
						gx += u*2 - 1
						gy += 1 - v
					}
				}
				if n < 2 {
					continue
				}
				z /= float64(n)
				if i := r*s.Cols + c; z < s.depth[i] {
					continue
				} else {
					s.depth[i] = z
				}
				if n < 5 { // the outline
					m := vec{}
					for _, h := range hs {
						if h.f >= 0 {
							m = m.add(shade[h.f])
						}
					}
					s.put(c, r, stroke(-gy, gx), m.mul(1.5/float64(n)).add(edge))
					continue
				}
				// the face most of the cell belongs to, and any other in it
				f, g := -1, -1
				for _, h := range hs {
					if h.f < 0 {
						continue
					}
					if f < 0 {
						f = h.f
					} else if h.f != f {
						g = h.f
					}
				}
				if ink*2 >= n {
					// only the number on top is bright, so it is the one that is read
					top := d.n[f][2] > 0.97 || d.kind == 4
					switch {
					case !d.dark && top: // cut dark into a light die
						s.put(c, r, ' ', vec{})
					case !d.dark:
						s.put(c, r, '.', shade[f].mul(0.4))
					case top:
						s.put(c, r, "@#"[(c+r)&1], vec{0.95, 0.94, 0.88}.mul(1-0.5*float64(b2i(faded))))
					default:
						s.put(c, r, "@#"[(c+r)&1], shade[f].mul(2.2))
					}
					continue
				}
				if g >= 0 {
					e := d.n[f].cross(d.n[g])
					s.put(c, r, stroke(e[0], e.dot(upScr)), shade[f].add(shade[g]).mul(1.05).add(edge))
					continue
				}
				v := clamp(math.Sqrt(d.face[f])*1.0+(hash(c-int(x), r-int(y/s.asp))-0.5)*0.10, 0.08, 0.99)
				if d.dark {
					s.put(c, r, " .:;-=+*ox"[int(v*9.99)], shade[f].mul(0.8))
				} else {
					s.put(c, r, "-=+*ox%%#&"[int(v*9.99)], shade[f].mul(0.8)) // solid enough for the numbers to show
				}
			}
		}
	}
}

// drawFire adds what burns: candle flames and fireflies.
func (s *Scene) drawFire(t float64) {
	set := func(c, r int, ch byte, col vec) {
		if c >= 0 && c < s.Cols && r >= 0 && r < s.Rows {
			s.put(c, r, ch, col)
		}
	}
	tall := max(2, int(s.unit*0.5/s.asp))
	for i, f := range s.fires {
		for k := 0; k <= tall; k++ {
			sway := (noise(t*4+float64(i)*9, 5) - 0.5) * 2.4 * float64(k) / float64(tall)
			ch := byte('(')
			col := vec{1, 0.86, 0.45}
			switch {
			case k == tall:
				ch, col = '\'', vec{1, 0.45, 0.12}
			case k == 0:
				ch, col = 'V', vec{0.6, 0.5, 0.9}
			case k == tall-1:
				ch, col = '^', vec{1, 0.66, 0.22}
			default:
				set(f.c+int(math.Round(sway))+1, f.r-k, ')', col.mul(f.lit))
			}
			set(f.c+int(math.Round(sway)), f.r-k, ch, col.mul(f.lit*1.2))
		}
		// motes of light round the flame
		for k := 0; k < 14; k++ {
			a, q := float64(k)*2.4, 1.6+3.2*hash(k, i+30)
			c, r := f.c+int(q*math.Cos(a)), f.r-tall/2+int(q*math.Sin(a)/s.asp)
			if c >= 0 && c < s.Cols && r >= 0 && r < s.Rows && s.Cells[(r*s.Cols+c)*4] == ' ' {
				s.put(c, r, '.', fireCol.mul(0.30*f.lit))
			}
		}
	}
	for i := range s.flies {
		q := float64(i)
		x := noise(t*0.06+q*3.1, q)*1.3 - 0.15
		y := noise(q, t*0.08+q*5.7)
		glow := noise(t*0.9+q*11, 6)*2.4 - 1
		if glow <= 0 {
			continue
		}
		lo := float64(s.hor) * 0.75
		c, r := int(x*float64(s.Cols)), int(lo+y*(float64(s.Rows)-lo))
		if c < 0 || c >= s.Cols || r < 0 || r >= s.Rows || s.cell(c, r).m >= mStone && i%4 != 0 {
			continue
		}
		set(c, r, "*+.o"[i%4], vec{0.80, 0.95, 0.35}.mul(glow))
	}
}

func (s *Scene) label() {
	s.Labels = s.Labels[:0]
	if s.shown >= 0 && s.dot() == 0 {
		s.Labels = append(s.Labels, Label{Col: s.mx, Row: s.my / s.asp, Text: s.total, Total: true})
	}
	if s.shown < 0 || len(s.dice) == 1 && s.result.Mod == 0 {
		return // one die says it all, and so does the moon
	}
	for _, d := range s.dice {
		if d.label == "" {
			continue
		}
		x, _ := s.project(d.pos)
		_, top := s.project(d.pos.add(vec{0, 0, d.r * 0.55}))
		s.Labels = append(s.Labels, Label{Col: x, Row: (top - d.r*s.unit*0.62) / s.asp, Text: d.label, Dropped: d.out,
			Best: !d.out && d.label == itoa(d.sides)})
	}
}
