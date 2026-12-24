package scene

import (
	"testing"

	"github.com/daibar/go-the-dice/internal/roll"
)

func TestFramesAtEverySize(t *testing.T) {
	for _, z := range [][5]int{{98, 142, 0, 40, 0}, {211, 65, 80, 0, 0}, {80, 23, 0, 0, 1}, {1, 1, 0, 0, 1}, {400, 30, 0, 0, 1}, {30, 300, 0, 100, 0}} {
		asp := 1.5
		if z[4] == 1 {
			asp = 2
		}
		s := &Scene{}
		s.Resize(z[0], z[1], asp, z[2], z[3])
		pool, _ := roll.Parse("d4+d6+d6dark+d8+d10+d12dark+d20+d100+d100dark-3")
		s.Lay(pool, 0)
		s.Frame(0.1)
		r := pool.Roll()
		s.Throw(r, 1, 1, -1)
		hits, ends := 0, 0
		for x := 1.0; x < 5; x += 0.04 {
			h, done := s.Frame(x)
			hits += len(h)
			ends += b2i(done)
			for i := 0; i < len(s.Cells); i += 4 {
				if s.Cells[i] < ' ' || s.Cells[i] > '~' {
					t.Fatalf("%v: cell %d holds %d", z, i/4, s.Cells[i])
				}
			}
		}
		if ends != 1 || s.Moving() || hits < 10 {
			t.Errorf("%v: %d ends, %d hits", z, ends, hits)
		}
		if len(s.Labels) != pool.Count()+b2i(s.dot() == 0) {
			t.Errorf("%v: %d labels for %d dice", z, len(s.Labels), pool.Count())
		}
		s.Resize(z[1], z[0], asp, 0, 0) // the phone is turned
		s.Frame(5.1)
		s.Lay(roll.Pool{}, 6)
		s.Frame(6)
	}
}

func TestStillSettlesAtOnce(t *testing.T) {
	s := &Scene{Still: true}
	s.Resize(98, 142, 1.5, 0, 40)
	pool, _ := roll.Parse("3d6")
	s.Throw(pool.Roll(), 1, 0, -1)
	if hits, done := s.Frame(1.01); !done || len(hits) != 0 {
		t.Errorf("done %v, hits %v", done, hits)
	}
}

func BenchmarkFrameTwentyDice(b *testing.B) {
	s := &Scene{}
	s.Resize(98, 142, 1.5, 0, 40)
	pool, _ := roll.Parse("20d20")
	s.Throw(pool.Roll(), 0, 0, -1)
	for i := 0; i < b.N; i++ {
		s.Frame(1 + float64(i%30)/60)
	}
}

func BenchmarkQuietTable(b *testing.B) {
	s := &Scene{}
	s.Resize(98, 142, 1.5, 0, 40)
	pool, _ := roll.Parse("d20")
	s.Lay(pool, 0)
	for i := 0; i < b.N; i++ {
		s.Frame(1 + float64(i)/25)
	}
}
