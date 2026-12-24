package scene

import (
	"math"
	"testing"

	"github.com/daibar/go-the-dice/internal/roll"
)

func TestShapes(t *testing.T) {
	for kind, want := range map[int][2]int{4: {4, 4}, 6: {6, 8}, 8: {8, 6}, 10: {10, 12}, tens: {10, 12}, 12: {12, 20}, 20: {20, 12}} {
		s := solids[kind]
		if len(s.faces) != want[0] || len(s.verts) != want[1] {
			t.Errorf("d%d has %d faces and %d corners, want %v", kind, len(s.faces), len(s.verts), want)
		}
	}
}

// up is what a player would read off a die lying on the table.
func up(d *die) string {
	if d.kind == 4 {
		best, k := -9.0, 0
		for i, v := range d.s.verts {
			if z := d.m[2].dot(v); z > best {
				best, k = z, i
			}
		}
		return itoa(k + 1)
	}
	best, k := -9.0, 0
	for i, f := range d.s.faces {
		if z := d.m[2].dot(f.n); z > best {
			best, k = z, i
		}
	}
	if math.Abs(best-1) > 1e-6 {
		return "not flat"
	}
	return d.s.faces[k].decals[0].text
}

func TestEveryFaceLandsUp(t *testing.T) {
	for _, sides := range roll.Kinds {
		for v := 1; v <= sides; v++ {
			ds := bodies([]roll.Die{{Sides: sides, Value: v}})
			arrange(ds, 5, 4, true)
			throw(ds, 0, 0.3, 1)
			got := 0
			for _, d := range ds {
				d.place(d.end() + 1)
				if !d.settle {
					t.Fatal("still moving")
				}
				if d.pos.sub(d.spot)[0] != 0 || math.Abs(d.pos[2]-d.s.support(d.m)*d.r) > 1e-9 {
					t.Fatalf("d%d is not at rest on its spot", sides)
				}
				n := 0
				for _, c := range up(d) {
					n = n*10 + int(c-'0')
				}
				got += n
			}
			if sides == 100 && got == 0 || got != v {
				t.Errorf("d%d drew %d but shows %d", sides, v, got)
			}
		}
	}
}

func TestMotionIsSmoothAndAboveTheTable(t *testing.T) {
	for _, sides := range roll.Kinds {
		ds := bodies([]roll.Die{{Sides: sides, Value: 1}})
		arrange(ds, 5, 4, true)
		throw(ds, 0, 0, 1)
		d := ds[0]
		d.place(0)
		last := d.pos
		for x := 0.0; x < d.end()+0.1; x += 1.0 / 240 {
			d.place(x)
			if gap := d.pos.sub(last).len(); gap > 0.35 {
				t.Fatalf("d%d jumps %.2f at %.2fs", sides, gap, x)
			}
			last = d.pos
			for _, v := range d.s.verts {
				if z := d.pos[2] + d.m[2].dot(v)*d.r; z < -1e-9 {
					t.Fatalf("d%d is %.3f under the table", sides, -z)
				}
			}
		}
	}
}

func TestDiceDoNotOverlapAtRest(t *testing.T) {
	for n := 1; n <= 40; n++ {
		dice := make([]*die, n)
		for i := range dice {
			dice[i] = &die{}
		}
		arrange(dice, 4.8, 4, true)
		for i, a := range dice {
			if math.Abs(a.spot[0]) > 4.8-a.r*0.5 || math.Abs(a.spot[1]) > 4-a.r*0.5 {
				t.Errorf("%d dice: one is off the cloth", n)
			}
			for _, b := range dice[:i] {
				if a.spot.sub(b.spot).len() < 1.6*a.r {
					t.Errorf("%d dice: two overlap", n)
				}
			}
		}
	}
}
