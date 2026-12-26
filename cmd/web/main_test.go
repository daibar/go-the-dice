//go:build js && wasm

package main

import (
	"reflect"
	"testing"

	"github.com/daibar/go-the-dice/internal/roll"
)

func TestOutcome(t *testing.T) {
	for _, tc := range []struct {
		name   string
		result roll.Result
		text   string
		omen   int
	}{
		{name: "zero"},
		{name: "modifier only", result: roll.Result{Mod: -7, Total: -7}, text: "-7"},
		{
			name: "dark die and discarded low omen",
			result: roll.Result{
				Dice: []roll.Die{
					{Sides: 20, Value: 1, Dark: true, Dropped: true},
					{Sides: 20, Value: 20, Dark: true},
				},
				Mod: 3, Total: 23,
			},
			text: "dark d20 (1), dark d20 20, +3",
			omen: 1,
		},
		{
			name:   "low omen with zero total",
			result: roll.Result{Dice: []roll.Die{{Sides: 20, Value: 1}}, Mod: -1},
			text:   "d20 1, -1",
			omen:   -1,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want := map[string]any{"text": tc.text, "total": tc.result.Total, "omen": tc.omen}
			if got := outcome(tc.result); !reflect.DeepEqual(got, want) {
				t.Errorf("outcome = %#v, want %#v", got, want)
			}
		})
	}
}
