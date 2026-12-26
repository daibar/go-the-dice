package roll

import "testing"

func TestNotationRoundTrip(t *testing.T) {
	for in, want := range map[string]string{
		"d20": "1d20", "2d6+3": "2d6+3", " 4D6 kh3 ": "4d6kh3", "2d20kl1-1": "2d20kl1-1", "2d20k": "2d20kh1",
		"d%": "1d100", "d20+2d4": "2d4+1d20", "d6+d6": "2d6", "3+d8-5": "1d8-2", "7": "7",
		"d6 dark + 2d6": "2d6+1d6dark", "2d20kh1dark+d20light-1": "1d20+2d20kh1dark-1", "d%dark": "1d100dark",
	} {
		p, err := Parse(in)
		if err != nil || p.String() != want {
			t.Errorf("Parse(%q) = %q, %v; want %q", in, p, err, want)
			continue
		}
		if again, err := Parse(p.String()); err != nil || again.String() != want {
			t.Errorf("%q does not read back: %q, %v", want, again, err)
		}
	}
}

func TestBadNotation(t *testing.T) {
	for _, in := range []string{"", "d", "d7", "0d6", "21d6", "-d6", "2d6+", "+", "--3", "4d6kh5", "4d6kh0", "x", "d6+x",
		"99999", "999+999", "2d6kh1+d6", "2d6kh1+2d6kh1", "3dark", "dark"} {
		if p, err := Parse(in); err == nil {
			t.Errorf("Parse(%q) = %q, want an error", in, p)
		}
	}
}

func fixed(vals ...int) func(int) int {
	i := -1
	return func(int) int { i++; return vals[i] }
}

func TestTotalsAndKeep(t *testing.T) {
	for _, c := range []struct {
		pool  string
		draws []int
		total int
	}{
		{"2d6+3", []int{4, 2}, 9}, {"4d6kh3", []int{1, 6, 1, 5}, 12}, {"2d20kl1", []int{20, 3}, 3},
		{"2d20kh1-2", []int{20, 20}, 18}, {"1d100", []int{100}, 100},
	} {
		p, _ := Parse(c.pool)
		if r := p.rollWith(fixed(c.draws...)); r.Total != c.total {
			t.Errorf("%s with %v = %d, want %d", c.pool, c.draws, r.Total, c.total)
		}
	}
}

func TestOmenIgnoresDropped(t *testing.T) {
	p, _ := Parse("2d20kh1")
	if o := p.rollWith(fixed(1, 20)).Omen(); o != 1 {
		t.Errorf("omen %d, want 1", o)
	}
	if o := p.rollWith(fixed(1, 9)).Omen(); o != 0 {
		t.Errorf("a dropped 1 gave omen %d", o)
	}
}

func TestPoolLimits(t *testing.T) {
	var p Pool
	for i := 0; i < MaxDice; i++ {
		if !p.Add(6, i%2 == 0) {
			t.Fatal("no room too early")
		}
	}
	if p.Add(20, false) || p.Add(7, true) {
		t.Error("added a die that should be refused")
	}
	p.SetKeep(-1)
	for p.Remove(6, true) || p.Remove(6, false) {
	}
	if len(p.Groups) != 0 {
		t.Error("groups left over")
	}
	p.AddMod(5000)
	if p.Mod != MaxMod {
		t.Error("modifier not bounded")
	}
}

func TestColoursKeepApart(t *testing.T) {
	p, _ := Parse("2d6kh1+2d6kh1dark")
	r := p.rollWith(fixed(6, 5, 2, 3))
	if want := "d6 6, d6 (5), dark d6 (2), dark d6 3 = 9"; r.String() != want {
		t.Errorf("%q, want %q", r, want)
	}
}

// Chi-squared against a fair die. The bound is far out (about 1 in 10 million).
func TestFair(t *testing.T) {
	for _, n := range Kinds {
		const per = 2000
		count := make([]int, n+1)
		for i := 0; i < per*n; i++ {
			count[fair(n)]++
		}
		if count[0] != 0 {
			t.Fatal("rolled a zero")
		}
		x := 0.0
		for _, c := range count[1:] {
			d := float64(c - per)
			x += d * d / per
		}
		df := float64(n - 1)
		if limit := df + 7.5*sqrt(2*df) + 20; x > limit {
			t.Errorf("d%d looks loaded: chi2 %.1f > %.1f", n, x, limit)
		}
	}
}

func sqrt(v float64) float64 {
	x := v
	for i := 0; i < 40; i++ {
		x = (x + v/x) / 2
	}
	return x
}

func TestParseUnusualTerms(t *testing.T) {
	for _, in := range []string{
		"\t\n", "d6++2", "d6−2", "２d6", "twod6", "d6khigh",
		"9999d6", "9999999999999999999999d6", "20d6+1d6dark",
		"0d6+1d20", "d6-999-1", "9999999999999999999999",
	} {
		t.Run(in, func(t *testing.T) {
			if p, err := Parse(in); err == nil {
				t.Errorf("Parse(%q) = %q, want an error", in, p)
			}
		})
	}
}

func TestModifierBoundaries(t *testing.T) {
	for _, tc := range []struct {
		input, notation, result string
		draws                   []int
	}{
		{"0", "", " = 0", nil},
		{"+999", "999", "+999 = 999", nil},
		{"-999", "-999", "-999 = -999", nil},
		{"d4+1000-1000", "1d4", "d4 4 = 4", []int{4}},
		{"d4-4", "1d4-4", "d4 4, -4 = 0", []int{4}},
	} {
		t.Run(tc.input, func(t *testing.T) {
			p, err := Parse(tc.input)
			if err != nil {
				t.Fatal(err)
			}
			if got := p.String(); got != tc.notation {
				t.Errorf("notation = %q, want %q", got, tc.notation)
			}
			if got := p.rollWith(fixed(tc.draws...)).String(); got != tc.result {
				t.Errorf("result = %q, want %q", got, tc.result)
			}
		})
	}
	p := Pool{Mod: -999}
	p.AddMod(-1)
	if p.Mod != -999 {
		t.Errorf("modifier = %d, want -999", p.Mod)
	}
}
