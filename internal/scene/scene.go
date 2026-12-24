// Package scene paints the table at night as a grid of coloured characters.
//
// The still parts (hills, pines, grass, the table) are worked out once
// per size. Every frame then lights them, traces the dice through them, and
// picks a character for each cell: strokes along edges, a texture for each
// surface, and denser marks where there is more light.
package scene

import (
	"math"

	"github.com/daibar/go-the-dice/internal/roll"
)

const (
	tilt     = 0.98 // how far the view looks down, in radians
	tableH   = 1.3  // height of the table
	clothRim = 0.32
)

var (
	sinT, cosT = math.Sincos(tilt)
	toEye      = vec{0, -cosT, sinT}
	upScr      = vec{0, sinT, cosT}
	moonDir    = vec{-0.42, 0.50, 0.92}.unit()
	moonCol    = vec{0.70, 0.80, 0.77}
	fireCol    = vec{0.95, 0.76, 0.54}
)

// what a cell is made of
const (
	mSky = iota
	mFar // hills and pines, dark against the sky
	mGrass
	mStone
	mBrick
	mCloth
	mTrim
	mWax
)

type ground struct {
	m    uint8
	ch   byte // a fixed character, or 0 to choose one by light
	p, n vec
	c    vec
	h    float64 // noise that belongs to this cell

	// how much light arrives when nothing is in the way, and which lights are
	// cut off by a die: bit 0 for the moon, then one for each candle
	moon float64
	fire [4]float64
	dark uint8
}

type candle struct {
	at   vec // the flame
	c, r int // and its cell
	lit  float64
}

// Label is a result written over a die once it has settled.
type Label struct {
	Col, Row float64
	Text     string
	Dropped  bool
	Best     bool // the highest number its die has
	Total    bool // the sum, when the moon is too small to have it cut in
}

// Scene is one table under one moon.
type Scene struct {
	Cols, Rows int
	Cells      []byte // character, red, green, blue for each cell
	Labels     []Label

	asp        float64 // cell height over width
	right, low int     // cells covered by controls
	unit       float64 // cells across for one unit of the table
	cx, cy     float64 // the middle of the cloth on screen
	bx, by     float64 // half the cloth
	hor        int
	mx, my, mr float64 // moon, in cells across
	grid       []ground
	fires      []candle
	flies      [14][4]float64

	dice   []*die
	depth  []float64
	total  string
	omen   int
	shown  float64 // when the total appeared, or -1
	final  float64
	result roll.Result
	moving bool
	held   *die // in the hand
	grip   vec  // from the finger to the middle of it
	stale  bool // the dice moved, so the shadows did too
	now    float64
	Still  bool // no tumbling: for people who asked for less motion
}

func hash(x, y int) float64 {
	h := uint32(x)*374761393 + uint32(y)*668265263
	h = (h ^ h>>13) * 1274126177
	return float64((h^h>>16)&0xffff) / 65535
}

func noise(x, y float64) float64 {
	fx, fy := math.Floor(x), math.Floor(y)
	i, j := int(fx), int(fy)
	x, y = x-fx, y-fy
	x, y = x*x*(3-2*x), y*y*(3-2*y)
	a, b := hash(i, j), hash(i+1, j)
	c, d := hash(i, j+1), hash(i+1, j+1)
	return a + (b-a)*x + (c-a)*y + (a-b-c+d)*x*y
}

func clamp(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }

// Resize lays the scene out for a grid of cells. The rightmost and lowest
// cells may be under controls: the scene carries on there, but nothing that
// matters is put behind them.
func (s *Scene) Resize(cols, rows int, aspect float64, right, low int) {
	cols, rows = max(cols, 24), max(rows, 14)
	right, low = min(right, cols/2), min(low, rows/2)
	oldX, oldY := s.bx, s.by
	s.Cols, s.Rows, s.asp, s.right, s.low = cols, rows, aspect, right, low
	s.Cells = make([]byte, cols*rows*4)
	s.depth = make([]float64, cols*rows)
	w, h := float64(cols-right), float64(rows-low)*aspect // the open part

	// The cloth is as wide as the screen allows, and leaves about a third of
	// the height to the sky.
	sky := 0.34 * h
	table := h - sky
	halfW := w/2 - 3
	s.by = 4.4
	s.bx = 4.9
	s.unit = halfW / (s.bx + 1.0)
	need := func() float64 { return s.unit * ((s.by+1.15)*2*sinT + tableH*cosT) }
	if need() > table {
		s.by = math.Max(2.7, (table/s.unit-tableH*cosT)/(2*sinT)-1.15)
		if need() > table {
			s.unit *= table / need()
			s.bx = clamp(halfW/s.unit-1.0, 4.9, 7.5)
		}
	}
	s.cx = w / 2
	s.cy = h - (table-need())*0.35 - s.unit*(tableH*cosT+(s.by+1.0)*sinT)
	top := s.cy - s.unit*(s.by+1.0)*sinT
	s.hor = int(top/aspect - math.Max(3, 0.05*float64(rows)))
	s.mr = math.Min(w*0.24, float64(s.hor)*aspect*0.43)
	s.mx, s.my = s.cx, math.Max(s.mr+aspect, float64(s.hor)*aspect*0.47)
	s.paint()
	if len(s.dice) > 0 {
		s.refit(oldX, oldY)
	}
}

func (s *Scene) cell(c, r int) *ground { return &s.grid[r*s.Cols+c] }

// project gives the place on screen, in cells across from the left and top.
func (s *Scene) project(p vec) (float64, float64) {
	return s.cx + p[0]*s.unit, s.cy - p.dot(upScr)*s.unit
}

func (s *Scene) paint() {
	s.grid = make([]ground, s.Cols*s.Rows)
	bx, by := s.bx, s.by
	ax, ay := bx+1.0, by+1.0 // the table
	thin := 0.55 / s.unit    // half a cell on the table
	for r := 0; r < s.Rows; r++ {
		for c := 0; c < s.Cols; c++ {
			g := s.cell(c, r)
			g.h = hash(c, r)
			px, py := float64(c)+0.5, (float64(r)+0.5)*s.asp
			if r < s.hor {
				g.m = mSky
				continue
			}
			x := (px - s.cx) / s.unit
			v := (s.cy - py) / s.unit
			y := v / sinT
			ty := s.asp * thin * 1.0 / sinT
			g.p, g.n = vec{x, y, 0}, vec{0, 0, 1}
			fx, fy := math.Abs(x), math.Abs(y)
			switch {
			case fx < bx && fy < by:
				g.m, g.c = mCloth, vec{0.33, 0.335, 0.35}
				ex, ey := bx-fx, by-fy
				if ex < clothRim && ex > clothRim-2.2*thin || ey < clothRim && ey > clothRim-2.2*ty {
					g.m, g.c = mTrim, vec{0.44, 0.43, 0.40}
					g.ch = '='
					if ex < clothRim {
						g.ch = '|'
					}
				}
				n := noise(x*1.1+9, y*1.4)
				g.c = g.c.mul(0.7 + 0.6*n) // the nap of the felt
			case fx < ax && fy < ay:
				g.m = mStone
				n := noise(x*2.3, y*2.3)
				g.c = vec{0.36, 0.38, 0.42}.mul(0.65 + 0.7*n)
				// flagstones round the cloth
				if fy < by {
					if math.Abs(math.Mod(y+50, 1.7)-0.85) < ty {
						g.ch = '_'
					}
				} else if math.Abs(math.Mod(x+50, 1.9)-0.95) < thin {
					g.ch = '|'
				}
				if ay-fy < 2*ty && y < 0 {
					g.ch = '='
				}
				if g.ch == 0 && hash(c/3+7, r) > 0.93 {
					g.ch = "~/\\,"[int(g.h*3.99)] // cracks
				}
			case fx < ax && y < 0 && v > -ay*sinT-tableH*cosT:
				z := (v + ay*sinT) / cosT
				g.m = mBrick
				g.p, g.n = vec{x, -ay, z}, vec{0, -1, 0}
				g.c = vec{0.30, 0.31, 0.36}.mul(0.7 + 0.6*noise(x*3, z*5))
				row := int(-z / 0.43)
				off := float64(row%2) * 0.7
				if math.Mod(-z, 0.43)*cosT*s.unit < s.asp {
					g.ch = '_'
				} else if math.Mod(x+50+off, 1.4) < 2*thin {
					g.ch = '|'
				}
			default:
				g.m = mGrass
				g.p = vec{x, (v + tableH*cosT) / sinT, -tableH}
				n := noise(x*0.7+3, y*0.9)
				g.c = vec{0.20, 0.25, 0.20}.mul(0.45 + 0.9*n)
				if n > 0.7 {
					g.c = vec{0.29, 0.30, 0.23}.mul(n)
				}
				// the table keeps the moon off the grass right beside it
				if d := math.Max(fx-ax, -ay-g.p[1]); d < 0.5 && y < ay {
					g.c = g.c.mul(0.35 + 1.3*d)
				}
			}
		}
	}
	s.skyline()
	s.candles(bx, by)
	s.expose()
}

// skyline cuts hills and pines out of the bottom of the sky.
func (s *Scene) skyline() {
	w := float64(s.Cols)
	base := float64(s.hor) * s.asp
	big := clamp(base*0.55, 8, 40) // height of the tallest pines
	for r := 0; r < s.hor; r++ {
		for c := 0; c < s.Cols; c++ {
			x, h := float64(c)+0.5, base-(float64(r)+0.5)*s.asp
			g := s.cell(c, r)
			set := func(ch byte, col vec) { g.m, g.ch, g.c = mFar, ch, col }
			// far hills
			if h < big*(0.16+0.16*noise(x*0.05, 4)) {
				set(".:,"[int(g.h*2.99)], vec{0.07, 0.09, 0.10})
			}
			// pines in front, thick at the sides and low in the middle
			for k := 0; k < 2; k++ {
				gap := 7.5 - 2.5*float64(k)
				i := math.Floor(x / gap)
				for j := i - 1; j <= i+1; j++ {
					q := hash(int(j)+100, k+20)
					tx := (j + 0.2 + 0.6*q) * gap
					edge := math.Abs(tx-w/2) / (w / 2)
					th := big * (0.2 + 0.45*edge*edge + 0.25*q) * (1 - 0.35*float64(k))
					if h > th {
						continue
					}
					tier := math.Mod(th-h, 4.2) / 4.2
					half := (th-h)*0.22 + tier*1.5
					if dx := x - tx; math.Abs(dx) < half {
						col := vec{0.09, 0.13, 0.125}.mul(0.8 + 0.5*q + 0.3*float64(k))
						ch := "^:;"[int(g.h*2.99)]
						if math.Abs(dx) > half-1 {
							ch = "/\\"[b2i(dx > 0)]
							col = col.mul(1.6)
						}
						set(ch, col)
					}
				}
			}
		}
	}
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (s *Scene) candles(bx, by float64) {
	s.fires = s.fires[:0]
	for i, k := range [][3]float64{{-1, 1, 1.5}, {1, 1, 1.15}, {-1, -1, 0.75}, {1, -1, 1.0}} {
		foot := vec{k[0] * (bx + 0.5), k[1] * (by + 0.48), 0}
		x, y0 := s.project(foot)
		_, y1 := s.project(foot.add(vec{0, 0, k[2]}))
		half := math.Max(1, s.unit*0.17)
		for r := int(y1 / s.asp); r <= int(y0/s.asp); r++ {
			for c := int(x - half); c <= int(x+half); c++ {
				if r < 0 || r >= s.Rows || c < 0 || c >= s.Cols {
					continue
				}
				g := s.cell(c, r)
				u := (float64(c) + 0.5 - x) / half
				g.m, g.n, g.p = mWax, vec{u, -1, 0.2}.unit(), foot
				melt := clamp(1-(float64(r)*s.asp-y1)/(y0-y1+1), 0, 1)
				g.c = vec{0.80, 0.68, 0.48}.mul(0.35 + 0.65*melt)
				g.ch = "|:;"[int(hash(c, r+i)*2.99)]
				if r == int(y0/s.asp) {
					g.ch = '_'
				}
			}
		}
		s.fires = append(s.fires, candle{at: foot.add(vec{0, 0, k[2] + 0.35}), c: int(x), r: int(y1/s.asp) - 1})
	}
}
