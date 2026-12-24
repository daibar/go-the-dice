// Package roll is the dice themselves: a pool, its notation, and fair results.
package roll

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Kinds are the dice on offer, in the order they are always listed.
var Kinds = []int{4, 6, 8, 10, 12, 20, 100}

const (
	MaxDice = 20  // a pool holds at most this many dice
	MaxMod  = 999 // and at most this much added or taken away
)

// Group is some dice of one kind and colour. Keep > 0 counts only the highest Keep of
// them, Keep < 0 only the lowest, and 0 counts them all.
type Group struct {
	Sides, N, Keep int
	Dark           bool
}

// Pool is everything thrown at once, plus a flat modifier.
type Pool struct {
	Groups []Group
	Mod    int
}

// Die is one result. Dropped dice were rolled but do not count.
type Die struct {
	Sides, Value int
	Dark         bool
	Dropped      bool
}

// Result is a finished roll.
type Result struct {
	Dice  []Die
	Mod   int
	Total int
}

func known(sides int) bool {
	for _, k := range Kinds {
		if k == sides {
			return true
		}
	}
	return false
}

// Count is the number of dice in the pool.
func (p Pool) Count() int {
	n := 0
	for _, g := range p.Groups {
		n += g.N
	}
	return n
}

// Add puts one more die in the pool and reports whether there was room.
func (p *Pool) Add(sides int, dark bool) bool {
	if !known(sides) || p.Count() >= MaxDice {
		return false
	}
	for i := range p.Groups {
		if p.Groups[i].Sides == sides && p.Groups[i].Dark == dark {
			p.Groups[i].N++
			return true
		}
	}
	p.Groups = append(p.Groups, Group{Sides: sides, N: 1, Dark: dark})
	p.sort()
	return true
}

// sort lists small dice first, and light ones before dark ones of the same kind.
func (p *Pool) sort() {
	sort.Slice(p.Groups, func(a, b int) bool {
		x, y := p.Groups[a], p.Groups[b]
		return x.Sides < y.Sides || x.Sides == y.Sides && !x.Dark && y.Dark
	})
}

// Remove takes one die of a kind and colour back out.
func (p *Pool) Remove(sides int, dark bool) bool {
	for i := range p.Groups {
		g := &p.Groups[i]
		if g.Sides != sides || g.Dark != dark {
			continue
		}
		g.N--
		if g.Keep > g.N {
			g.Keep = g.N
		}
		if g.Keep < -g.N {
			g.Keep = -g.N
		}
		if g.N == 0 {
			p.Groups = append(p.Groups[:i], p.Groups[i+1:]...)
		}
		return true
	}
	return false
}

// AddMod changes the modifier, within bounds.
func (p *Pool) AddMod(d int) {
	p.Mod = max(-MaxMod, min(MaxMod, p.Mod+d))
}

// SetKeep applies one keep rule to every group in the pool.
func (p *Pool) SetKeep(k int) {
	for i := range p.Groups {
		p.Groups[i].Keep = max(-p.Groups[i].N, min(p.Groups[i].N, k))
	}
}

// String writes the pool as dice notation; Parse reads it back.
func (p Pool) String() string {
	var b strings.Builder
	for i, g := range p.Groups {
		if i > 0 {
			b.WriteByte('+')
		}
		b.WriteString(g.String())
	}
	if p.Mod != 0 {
		if p.Mod > 0 && b.Len() > 0 {
			b.WriteByte('+')
		}
		b.WriteString(strconv.Itoa(p.Mod))
	}
	return b.String()
}

func (g Group) String() string {
	s := fmt.Sprintf("%dd%d", g.N, g.Sides)
	if g.Keep > 0 {
		s += "kh" + strconv.Itoa(g.Keep)
	} else if g.Keep < 0 {
		s += "kl" + strconv.Itoa(-g.Keep)
	}
	if g.Dark {
		s += "dark"
	}
	return s
}

// Parse reads notation such as "2d6+3", "d20", "4d6kh3", "2d20kl1-1" or "d%".
// Dice are light unless they end in "dark": "2d6+1d6dark", "2d20kh1dark".
func Parse(s string) (Pool, error) {
	var p Pool
	s = strings.ToLower(strings.Join(strings.Fields(s), ""))
	if s == "" {
		return p, errors.New("nothing to roll")
	}
	s = strings.ReplaceAll(s, "d%", "d100")
	for len(s) > 0 {
		sign := 1
		if s[0] == '+' || s[0] == '-' {
			if s[0] == '-' {
				sign = -1
			}
			s = s[1:]
		}
		end := strings.IndexAny(s, "+-")
		if end < 0 {
			end = len(s)
		}
		term := s[:end]
		s = s[end:]
		if term == "" || s == "+" || s == "-" {
			return p, errors.New("there is a + or - with nothing after it")
		}
		if err := p.term(term, sign); err != nil {
			return p, err
		}
	}
	if p.Mod > MaxMod || p.Mod < -MaxMod {
		return p, fmt.Errorf("the modifier can be at most %d", MaxMod)
	}
	return p, nil
}

func (p *Pool) term(t string, sign int) error {
	t, dark := strings.CutSuffix(t, "dark")
	if !dark {
		t = strings.TrimSuffix(t, "light")
	}
	n, rest, isDice := strings.Cut(t, "d")
	if !isDice {
		if dark {
			return errors.New("only dice can be dark")
		}
		v, err := number(t)
		if err != nil {
			return err
		}
		p.Mod += sign * v
		return nil
	}
	if sign < 0 {
		return fmt.Errorf("dice can't be taken away: -%s", t)
	}
	g := Group{N: 1, Dark: dark}
	var err error
	if n != "" {
		if g.N, err = number(n); err != nil {
			return err
		}
	}
	sides, keep, hasKeep := strings.Cut(rest, "k")
	if g.Sides, err = number(sides); err != nil {
		return err
	}
	if !known(g.Sides) {
		return fmt.Errorf("no d%d here: use d4, d6, d8, d10, d12, d20 or d100", g.Sides)
	}
	if g.N < 1 || p.Count()+g.N > MaxDice {
		return fmt.Errorf("roll between 1 and %d dice", MaxDice)
	}
	if hasKeep {
		dir := 1
		switch {
		case strings.HasPrefix(keep, "h"):
			keep = keep[1:]
		case strings.HasPrefix(keep, "l"):
			keep, dir = keep[1:], -1
		}
		k := 1
		if keep != "" {
			if k, err = number(keep); err != nil {
				return err
			}
		}
		if k < 1 || k > g.N {
			return fmt.Errorf("can't keep %d of %d dice", k, g.N)
		}
		g.Keep = dir * k
	}
	for i := range p.Groups {
		if have := &p.Groups[i]; have.Sides == g.Sides && have.Dark == g.Dark {
			if have.Keep != g.Keep {
				return fmt.Errorf("two different keep rules for d%d", g.Sides)
			}
			if g.Keep != 0 {
				return fmt.Errorf("write the d%ds as one group to use keep", g.Sides)
			}
			have.N += g.N
			return nil
		}
	}
	p.Groups = append(p.Groups, g)
	p.sort()
	return nil
}

func number(s string) (int, error) {
	if s == "" || len(s) > 4 {
		return 0, fmt.Errorf("can't read %q as a number", s)
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, fmt.Errorf("can't read %q as a number", s)
		}
	}
	return strconv.Atoi(s)
}

// fair returns 1..n with every value equally likely. The system's secure
// random source is used, and draws that would favour low numbers are thrown out.
func fair(n int) int {
	var b [4]byte
	limit := (1 << 32) / uint64(n) * uint64(n)
	for {
		if _, err := rand.Read(b[:]); err != nil {
			panic("no random source: " + err.Error())
		}
		if v := uint64(binary.LittleEndian.Uint32(b[:])); v < limit {
			return int(v%uint64(n)) + 1
		}
	}
}

// Fair draws one number from 1 to n.
func Fair(n int) int { return fair(n) }

// Roll throws the pool.
func (p Pool) Roll() Result { return p.rollWith(fair) }

func (p Pool) rollWith(draw func(int) int) Result {
	var dice []Die
	for _, g := range p.Groups {
		for i := 0; i < g.N; i++ {
			dice = append(dice, Die{Sides: g.Sides, Value: draw(g.Sides), Dark: g.Dark})
		}
	}
	return p.Score(dice)
}

// Score works out what counts and the total for dice that have been rolled,
// listed in the order of the pool's groups.
func (p Pool) Score(dice []Die) Result {
	r := Result{Dice: append([]Die(nil), dice...), Mod: p.Mod, Total: p.Mod}
	first := 0
	for _, g := range p.Groups {
		dice := r.Dice[first : first+g.N]
		first += g.N
		order := make([]int, len(dice))
		for i := range order {
			order[i] = i
			dice[i].Dropped = false
		}
		if g.Keep != 0 {
			sort.SliceStable(order, func(a, b int) bool {
				if g.Keep > 0 {
					return dice[order[a]].Value > dice[order[b]].Value
				}
				return dice[order[a]].Value < dice[order[b]].Value
			})
			for _, i := range order[max(g.Keep, -g.Keep):] {
				dice[i].Dropped = true
			}
		}
		for _, d := range dice {
			if !d.Dropped {
				r.Total += d.Value
			}
		}
	}
	return r
}

// Omen is +1 when a counted d20 shows 20, -1 when one shows 1, and 0
// otherwise (including when both happen at once).
func (r Result) Omen() int {
	hi, lo := 0, 0
	for _, d := range r.Dice {
		if d.Sides == 20 && !d.Dropped {
			if d.Value == 20 {
				hi = 1
			} else if d.Value == 1 {
				lo = 1
			}
		}
	}
	return hi - lo
}

// String spells the roll out: "d6 4, dark d6 (2), +3 = 7", dropped dice in brackets.
func (r Result) String() string {
	parts := make([]string, 0, len(r.Dice)+1)
	for _, d := range r.Dice {
		s := fmt.Sprintf("d%d %d", d.Sides, d.Value)
		if d.Dropped {
			s = fmt.Sprintf("d%d (%d)", d.Sides, d.Value)
		}
		if d.Dark {
			s = "dark " + s
		}
		parts = append(parts, s)
	}
	if r.Mod != 0 {
		parts = append(parts, fmt.Sprintf("%+d", r.Mod))
	}
	return fmt.Sprintf("%s = %d", strings.Join(parts, ", "), r.Total)
}
