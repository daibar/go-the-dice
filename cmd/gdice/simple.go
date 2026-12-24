package main

import (
	"fmt"
	"strings"

	"github.com/daibar/go-the-dice/internal/roll"
)

const night = `  .        _.-----._        .
     *   .'         '.   .
        /%s\       +
  .     \             /    *
         '._       _.'
   /\  /\   '-----'   /\   /\ /\
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~
`

// lines is the simple version: one roll per line typed, no colour, no cursor
// movement. It works on any terminal at all. It gives back the dice as they
// were left, and whether to go back to the menu.
func (c *console) lines(pool roll.Pool) (roll.Pool, bool) {
	for {
		r := pool.Roll()
		total := fmt.Sprint(r.Total)
		left := (13 - len(total)) / 2
		fmt.Printf("\n"+night, strings.Repeat(" ", left)+total+strings.Repeat(" ", 13-left-len(total)))
		fmt.Printf("%s: %s\n\n", pool, r)
		for {
			fmt.Print("enter rolls again, or type dice; m menu, q leaves: ")
			text, ok := c.line("mq")
			if !ok || text == "q" {
				return pool, false
			}
			if text == "m" {
				return pool, true
			}
			if text == "" {
				break
			}
			next, err := roll.Parse(text)
			if err == nil {
				pool = next
				break
			}
			fmt.Println(err)
		}
	}
}
