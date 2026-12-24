package main

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"github.com/daibar/go-the-dice/internal/roll"
)

const night = `  .        _.-----._        .
     *   .'         '.   .
        /%s\       +
 /\     \             /   /\
/  \ _|_ '._       _.'   /  \ _
|[]|  |  __ '-----'  _|_ |[]|| |
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~
`

// lines is the simple version: one roll per line typed, no colour, no cursor
// movement. It works on any terminal at all.
func lines(pool roll.Pool) {
	in := bufio.NewScanner(os.Stdin)
	for {
		r := pool.Roll()
		total := fmt.Sprint(r.Total)
		left := (13 - len(total)) / 2
		fmt.Printf("\n"+night, strings.Repeat(" ", left)+total+strings.Repeat(" ", 13-left-len(total)))
		fmt.Printf("%s: %s\n\n", pool, r)
		for {
			fmt.Print("enter rolls again, or type dice, or q: ")
			if !in.Scan() {
				fmt.Println()
				return
			}
			text := strings.TrimSpace(in.Text())
			if text == "q" {
				return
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
