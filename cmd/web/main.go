//go:build js && wasm

// Command web is the dice table for the browser. The page (web/) owns the
// buttons, the sound and the drawing of glyphs; everything else is here.
package main

import (
	"strings"
	"syscall/js"

	"github.com/daibar/go-the-dice/internal/roll"
	"github.com/daibar/go-the-dice/internal/scene"
)

// outcome is a result as the page keeps it.
func outcome(r roll.Result) map[string]any {
	text := r.String()
	return map[string]any{"total": r.Total, "omen": r.Omen(), "text": text[:strings.LastIndex(text, " = ")]}
}

func main() {
	s := &scene.Scene{}
	var pool roll.Pool
	var cells js.Value
	num := func(a []js.Value, i int) float64 { return a[i].Float() }

	fns := map[string]func(a []js.Value) any{
		// resize(cols, rows, aspect, coveredRight, coveredLow)
		"resize": func(a []js.Value) any {
			s.Resize(a[0].Int(), a[1].Int(), num(a, 2), a[3].Int(), a[4].Int())
			cells = js.Global().Get("Uint8Array").New(len(s.Cells))
			return cells
		},
		// frame(t) fills the array resize returned
		"frame": func(a []js.Value) any {
			hits, done := s.Frame(num(a, 0))
			js.CopyBytesToJS(cells, s.Cells)
			hs := make([]any, len(hits))
			for i, h := range hits {
				hs[i] = h
			}
			return map[string]any{"hits": hs, "done": done, "moving": s.Moving(), "loose": s.Loose()}
		},
		"labels": func([]js.Value) any {
			out := make([]any, len(s.Labels))
			for i, l := range s.Labels {
				out[i] = map[string]any{"c": l.Col, "r": l.Row, "text": l.Text, "out": l.Dropped, "best": l.Best, "total": l.Total}
			}
			return out
		},
		// moving one die by hand: places are in cells, slack is how near is near enough
		"at":   func(a []js.Value) any { return s.At(num(a, 0), num(a, 1), num(a, 2)) >= 0 },
		"grab": func(a []js.Value) any { return s.Grab(num(a, 0), num(a, 1), num(a, 2)) },
		"drag": func(a []js.Value) any { s.Drag(num(a, 0), num(a, 1)); return nil },
		"drop": func([]js.Value) any { s.Drop(); return nil },
		// toss(t) lets go of the die in hand and rolls it: false if there was none,
		// true if other dice are still to be rolled, or else what they all come to
		"toss": func(a []js.Value) any {
			if !s.Toss(num(a, 0), roll.Fair) {
				return false
			}
			dice, all := s.Read()
			if !all {
				return true
			}
			r := pool.Score(dice)
			s.Expect(r)
			return outcome(r)
		},
		"still": func(a []js.Value) any { s.Still = a[0].Bool(); return nil },
		// set(notation) replaces the pool; false if it can't be read
		"set": func(a []js.Value) any {
			p, err := roll.Parse(a[0].String())
			if err != nil {
				return false
			}
			pool = p
			return true
		},
		"add":    func(a []js.Value) any { return pool.Add(a[0].Int(), a[1].Bool()) },
		"remove": func(a []js.Value) any { return pool.Remove(a[0].Int(), a[1].Bool()) },
		"mod":    func(a []js.Value) any { pool.AddMod(a[0].Int()); return nil },
		"keep":   func(a []js.Value) any { pool.SetKeep(a[0].Int()); return nil },
		"clear":  func([]js.Value) any { pool = roll.Pool{}; return nil },
		"lay":    func(a []js.Value) any { s.Lay(pool, num(a, 0)); return nil },
		"pool": func([]js.Value) any {
			gs := make([]any, len(pool.Groups))
			for i, g := range pool.Groups {
				gs[i] = map[string]any{"sides": g.Sides, "n": g.N, "dark": g.Dark, "text": g.String()}
			}
			return map[string]any{"text": pool.String(), "mod": pool.Mod, "groups": gs}
		},
		// roll(t, dx, dy) throws the pool and returns what it came to
		"roll": func(a []js.Value) any {
			r := pool.Roll()
			s.Throw(r, num(a, 0), num(a, 1), num(a, 2))
			return outcome(r)
		},
	}
	api := js.Global().Get("Object").New()
	for name, f := range fns {
		api.Set(name, js.FuncOf(func(_ js.Value, a []js.Value) any { return f(a) }))
	}
	js.Global().Get("diceReady").Invoke(api)
	select {}
}
