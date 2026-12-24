package scene

import (
	"math"
	"strconv"
)

type vec [3]float64
type mat [3]vec // rows

func (a vec) add(b vec) vec     { return vec{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func (a vec) sub(b vec) vec     { return vec{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func (a vec) mul(k float64) vec { return vec{a[0] * k, a[1] * k, a[2] * k} }
func (a vec) dot(b vec) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func (a vec) len() float64      { return math.Sqrt(a.dot(a)) }
func (a vec) unit() vec         { return a.mul(1 / a.len()) }
func (a vec) cross(b vec) vec {
	return vec{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}
func (m mat) apply(v vec) vec { return vec{m[0].dot(v), m[1].dot(v), m[2].dot(v)} }
func (m mat) t() mat {
	return mat{{m[0][0], m[1][0], m[2][0]}, {m[0][1], m[1][1], m[2][1]}, {m[0][2], m[1][2], m[2][2]}}
}
func (m mat) times(b mat) mat {
	c := b.t()
	return mat{c.apply(m[0]), c.apply(m[1]), c.apply(m[2])}
}

// spin turns by a radians about a unit axis.
func spin(k vec, a float64) mat {
	s, c := math.Sincos(a)
	d := 1 - c
	return mat{
		{c + k[0]*k[0]*d, k[0]*k[1]*d - k[2]*s, k[0]*k[2]*d + k[1]*s},
		{k[1]*k[0]*d + k[2]*s, c + k[1]*k[1]*d, k[1]*k[2]*d - k[0]*s},
		{k[2]*k[0]*d - k[1]*s, k[2]*k[1]*d + k[0]*s, c + k[2]*k[2]*d},
	}
}

// decal is a number engraved on a face: where it sits, which way is up, and
// the size of one font dot.
type decal struct {
	text      string
	at        vec
	right, up vec
	dot       float64
}

type face struct {
	n      vec
	decals []decal
}

// solid is a die of circumradius 1: the space inside all its faces.
type solid struct {
	faces []face
	d     float64 // every face is this far from the centre
	verts []vec
	step  float64     // the angle between neighbouring faces: one tip of the die
	rest  map[int]mat // for each label value, the orientation that shows it
}

// The kinds of solid. Tens is the d10 marked 00 to 90.
const tens = 100

var solids = map[int]*solid{}

func init() {
	phi := (1 + math.Sqrt(5)) / 2
	var d4, d6, d8, d10, d12, d20 []vec
	d4 = []vec{{1, 1, 1}, {1, -1, -1}, {-1, 1, -1}, {-1, -1, 1}}
	// the rest list one of each opposite pair; build adds the other
	d6 = []vec{{0, 0, 1}, {0, 1, 0}, {1, 0, 0}}
	d8 = []vec{{1, 1, 1}, {-1, 1, 1}, {1, -1, 1}, {1, 1, -1}}
	for i := 0; i < 5; i++ {
		a := 2 * math.Pi * float64(i*2%5) / 5
		d10 = append(d10, vec{math.Cos(a) * 0.74, math.Sin(a) * 0.74, 0.67})
	}
	d12 = []vec{{0, 1, phi}, {phi, 0, -1}, {-1, phi, 0}, {0, 1, -phi}, {1, phi, 0}, {phi, 0, 1}}
	d20 = []vec{{1, 1, 1}, {0, 1 / phi, -phi}, {-phi, 0, 1 / phi}, {1 / phi, -phi, 0}, {1, -1, 1},
		{-1, 1, 1}, {0, 1 / phi, phi}, {1, 1, -1}, {phi, 0, 1 / phi}, {1 / phi, phi, 0}}
	solids[4] = build(4, d4)
	solids[6] = build(6, d6)
	solids[8] = build(8, d8)
	solids[10] = build(10, d10)
	solids[tens] = build(tens, d10)
	solids[12] = build(12, d12)
	solids[20] = build(20, d20)
}

func build(kind int, half []vec) *solid {
	var ns []vec
	for _, n := range half {
		ns = append(ns, n.unit())
	}
	if kind != 4 {
		for i := len(half) - 1; i >= 0; i-- {
			ns = append(ns, ns[i].mul(-1)) // so face i and its opposite add up to n+1
		}
	}
	// corners: where three faces meet and no other face cuts them off
	var verts []vec
	for i := range ns {
		for j := i + 1; j < len(ns); j++ {
			for k := j + 1; k < len(ns); k++ {
				det := ns[i].dot(ns[j].cross(ns[k]))
				if math.Abs(det) < 1e-9 {
					continue
				}
				v := ns[j].cross(ns[k]).add(ns[k].cross(ns[i])).add(ns[i].cross(ns[j])).mul(1 / det)
				ok := true
				for _, n := range ns {
					ok = ok && n.dot(v) < 1+1e-6
				}
				for _, w := range verts {
					ok = ok && v.sub(w).len() > 1e-6
				}
				if ok {
					verts = append(verts, v)
				}
			}
		}
	}
	far := 0.0
	for _, v := range verts {
		far = math.Max(far, v.len())
	}
	s := &solid{d: 1 / far, rest: map[int]mat{}}
	for _, v := range verts {
		s.verts = append(s.verts, v.mul(1/far))
	}
	best := -1.0
	for _, n := range ns[1:] {
		best = math.Max(best, n.dot(ns[0]))
	}
	s.step = math.Acos(best)

	for i, n := range ns {
		var corners []vec
		mid := vec{}
		for _, v := range s.verts {
			if n.dot(v) > s.d-1e-6 {
				corners = append(corners, v)
				mid = mid.add(v)
			}
		}
		mid = mid.mul(1 / float64(len(corners)))
		f := face{n: n}
		if kind == 4 {
			// the corner that ends up on top is the result, so each face
			// carries its three corners' numbers
			for k, v := range s.verts {
				if n.dot(v) < s.d-1e-6 {
					continue
				}
				up := v.sub(mid).unit()
				f.decals = append(f.decals, decal{strconv.Itoa(k + 1), mid.add(up.mul(0.42)), up.cross(n), up, 0.052})
			}
			s.faces = append(s.faces, f)
			continue
		}
		top := corners[0]
		for _, v := range corners {
			if kind == 10 || kind == tens {
				if math.Abs(v[2]) > math.Abs(top[2]) {
					top = v
				}
			}
		}
		up := top.sub(mid).unit()
		if kind == 6 {
			up = spin(n, math.Pi/4).apply(up)
		}
		// room for the number: the distance from the middle to the nearest edge
		room := math.Inf(1)
		for _, m := range ns {
			c := m.dot(n)
			if c < 1-1e-6 && c > -1+1e-6 {
				room = math.Min(room, (s.d-m.dot(mid))/math.Sqrt(1-c*c))
			}
		}
		value, text := i+1, strconv.Itoa(i+1)
		if kind == tens {
			value = i * 10
			text = strconv.Itoa(i) + "0"
		}
		w := float64(len(text)*6 - 1)
		fit := 1.0
		if kind == 6 {
			fit = 0.72 // a cube has room to spare
		}
		f.decals = []decal{{text, mid, up.cross(n), up, fit * 2.1 * room / math.Hypot(w, 7)}}
		s.faces = append(s.faces, f)
		s.rest[value] = mat{up.cross(n), up, n}
	}
	if kind == 4 {
		for k, v := range s.verts {
			z := v.unit()
			for _, f := range s.faces {
				if f.n.dot(v) < s.d-1e-6 {
					continue // the face underneath
				}
				y := f.n.sub(z.mul(f.n.dot(z))).unit().mul(-1) // this face looks at the viewer
				s.rest[k+1] = mat{y.cross(z), y, z}
				break
			}
		}
	}
	return s
}

// support is how high the centre must be for the lowest corner to touch the table.
func (s *solid) support(m mat) float64 {
	low := 0.0
	for _, v := range s.verts {
		low = math.Min(low, m[2].dot(v))
	}
	return -low
}

// font is a 5 by 7 dot font for the digits and the minus sign.
var font = map[byte][7]byte{
	'0': {14, 17, 17, 17, 17, 17, 14}, '1': {4, 12, 4, 4, 4, 4, 14}, '2': {14, 17, 1, 2, 4, 8, 31},
	'3': {31, 2, 4, 2, 1, 17, 14}, '4': {2, 6, 10, 18, 31, 2, 2}, '5': {31, 16, 30, 1, 1, 17, 14},
	'6': {6, 8, 16, 30, 17, 17, 14}, '7': {31, 1, 2, 4, 8, 8, 8}, '8': {14, 17, 17, 14, 17, 17, 14},
	'9': {14, 17, 17, 15, 1, 2, 12}, '-': {0, 0, 0, 14, 0, 0, 0},
}

// inked reports whether the text has a dot at (x, y), measured in dots from
// the middle of the text, y up. A lone 6 or 9 is underlined.
func inked(text string, x, y float64) bool {
	x += float64(len(text)*6-1) / 2
	row := int(math.Floor(3.5 - y))
	col := int(math.Floor(x))
	if col < 0 || col >= len(text)*6-1 || row < 0 {
		return false
	}
	if row == 8 && (text == "6" || text == "9") {
		return true
	}
	if row > 6 || col%6 == 5 {
		return false
	}
	return font[text[col/6]][row]>>(4-col%6)&1 == 1
}
