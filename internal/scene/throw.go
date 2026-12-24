package scene

import (
	"math"
	"math/rand"

	"github.com/daibar/go-the-dice/internal/roll"
)

// die is one body on the table. The result is known before it is thrown: the
// throw is worked out backwards from the final resting pose, so the die rolls
// along the cloth and tips onto exactly the face that was drawn.
type die struct {
	kind   int // key into solids
	sides  int // what it counts as (a d100 is two bodies)
	s      *solid
	r      float64
	spot   vec // resting place on the table (z = 0)
	rest   mat
	dir    vec // travel direction
	axis   vec // what it rolls about
	theta  float64
	twist  float64
	start  float64
	t1     float64
	drop   bool // appears by falling a little, not thrown
	value  int  // shown on the label
	label  string
	out    bool // does not count
	hits   int
	settle bool

	// this frame
	pos  vec
	m    mat
	inv  mat
	n    []vec     // face normals in the world
	face []float64 // how bright each face is

	view  []slope // for tracing: the faces as seen on screen
	front []bool  // and whether each looks this way
}

const (
	tipTime  = 0.24
	rockTime = 0.22
)

// bounces: when each arc of the throw ends, and how high it gets.
var bounces = []struct{ end, high float64 }{{0.34, 2.6}, {0.62, 1.1}, {0.82, 0.42}, {0.94, 0.14}}

func (d *die) end() float64 { return d.start + d.t1 + tipTime + rockTime }

// place puts the die where it is at time t and returns how hard it struck the
// table since the last call (0 for not at all).
func (d *die) place(t float64) float64 {
	t -= d.start
	left, high, hits := 0.0, 0.0, 0
	step := math.Min(d.s.step, d.theta)
	switch {
	case d.drop:
		u := math.Max(0, t) / 0.32
		if u < 1 {
			high = 2.2 * (1 - u*u)
		} else {
			hits = 1
		}
	case t < d.t1:
		u := math.Max(0, t) / d.t1
		left = step + (d.theta-step)*(1-u)*(1-u*0.55) // slows down, but is still moving at the end
		from := 0.0
		for i, b := range bounces {
			if u < b.end {
				v := (u - from) / (b.end - from)
				if i == 0 {
					high = b.high * (1 - v*v)
				} else {
					high = b.high * 4 * v * (1 - v)
				}
				break
			}
			from = b.end
			hits = i + 1
		}
	case t < d.t1+tipTime:
		u := (t - d.t1) / tipTime
		left = step * (1 - 0.55*u - 0.45*u*u*u) // over the edge, then down
		hits = len(bounces)
	default:
		hits = len(bounces) + 1
		if u := (t - d.t1 - tipTime) / rockTime; u < 1 {
			left = 0.13 * math.Abs(math.Sin(2*math.Pi*u)) * (1 - u) * (1 - u)
		}
	}
	d.settle = t >= d.end()-d.start || d.drop && t > 0.32
	twist := 0.0
	if left > step {
		twist = d.twist * (left - step) / math.Max(1e-6, d.theta-step)
	}
	d.m = spin(d.axis, -left).times(spin(vec{0, 0, 1}, twist)).times(d.rest)
	d.pos = d.spot.sub(d.dir.mul(left * d.r * 0.86))
	d.pos[2] = d.s.support(d.m)*d.r + high*math.Min(1.4, d.r)
	hard := 0.0
	if hits > d.hits {
		hard = 1 / float64(hits)
		d.hits = hits
	}
	d.n = d.n[:0]
	for _, f := range d.s.faces {
		d.n = append(d.n, d.m.apply(f.n))
	}
	return hard
}

func tint(sides int) vec {
	switch sides {
	case 4:
		return vec{0.30, 0.74, 0.62} // verdigris
	case 6:
		return vec{0.86, 0.80, 0.66} // bone
	case 8:
		return vec{0.62, 0.48, 0.90} // amethyst
	case 10:
		return vec{0.42, 0.64, 0.92} // ice
	case 12:
		return vec{0.92, 0.60, 0.26} // amber
	case 20:
		return vec{0.52, 0.86, 0.46} // green moon
	}
	return vec{0.66, 0.70, 0.78} // pewter
}

// bodies turns results into dice: one each, but two for a d100.
func bodies(dice []roll.Die) []*die {
	var out []*die
	add := func(kind, sides, face int, label string, dropped bool, rng *rand.Rand) {
		s := solids[kind]
		yaw := (rng.Float64() - 0.5) * 0.7
		out = append(out, &die{kind: kind, sides: sides, s: s, value: face, label: label, out: dropped,
			rest: spin(vec{0, 0, 1}, yaw).times(s.rest[face])})
	}
	rng := rand.New(rand.NewSource(rand.Int63()))
	for _, d := range dice {
		if d.Sides != 100 {
			add(d.Sides, d.Sides, d.Value, itoa(d.Value), d.Dropped, rng)
			continue
		}
		// the ones die reads 10 for a zero, as a d10 does
		ones := d.Value % 10
		tensFace := (d.Value - ones) % 100
		if ones == 0 {
			ones = 10
			tensFace = (d.Value - 10) % 100
		}
		add(tens, 100, tensFace, "", d.Dropped, rng)
		add(10, 100, ones, itoa(d.Value), d.Dropped, rng)
	}
	return out
}

func itoa(n int) string {
	if n < 0 {
		return "-" + itoa(-n)
	}
	if n < 10 {
		return string(rune('0' + n))
	}
	return itoa(n/10) + string(rune('0'+n%10))
}

// arrange shares the cloth out among the dice: rows of equal places, with the
// dice as large as the places allow and a little off centre. Returns the size.
func arrange(ds []*die, bx, by float64, loose bool) {
	n := len(ds)
	if n == 0 {
		return
	}
	best, rows := 0.0, 1
	for k := 1; k <= n; k++ {
		per := (n + k - 1) / k
		if size := math.Min(bx/float64(per), by/float64(k)); size > best {
			best, rows = size, k
		}
	}
	r := math.Min(best*0.86, math.Min(bx, by)*0.52)
	i := 0
	for k := 0; k < rows; k++ {
		in := n / rows
		if k < n%rows {
			in++
		}
		for j := 0; j < in; j++ {
			d := ds[i]
			i++
			d.r = r
			cw, ch := bx/float64(in), by/float64(rows)
			d.spot = vec{-bx + cw*float64(2*j+1), by - ch*float64(2*k+1), 0}
			if loose {
				d.spot[0] += (rand.Float64()*2 - 1) * math.Max(0, math.Min(cw-r, r*1.3))
				d.spot[1] += (rand.Float64()*2 - 1) * math.Max(0, math.Min(ch-r, r*0.8))
			}
		}
	}
}

// throw sends the dice across the cloth in the direction (dx, dy), y away
// from the viewer.
func throw(ds []*die, now, dx, dy float64) {
	if l := math.Hypot(dx, dy); l < 1e-6 {
		dx, dy = 0, 1
	} else {
		dx, dy = dx/l, dy/l
	}
	base := math.Atan2(dy, dx)
	for i, d := range ds {
		a := base + (rand.Float64()-0.5)*0.35
		d.dir = vec{math.Cos(a), math.Sin(a), 0}
		d.axis = vec{0, 0, 1}.cross(d.dir)
		d.theta = (11 + rand.Float64()*3) / d.r
		d.theta = math.Max(6, math.Min(15, d.theta))
		d.twist = (rand.Float64() - 0.5) * 7
		d.t1 = 1.0 + rand.Float64()*0.35
		d.start = now + float64(i)*math.Min(0.07, 0.6/float64(len(ds)))
		d.hits = 0
	}
}
