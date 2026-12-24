# Go the Dice

A dice roller at night. The dice tumble over a plain grey table by candlelight, and the
moon shows the total. Everything in the scene is a text character.

It runs in a phone browser and in a terminal, from the same Go code.

## Roll

Tap dice to put them on the table, then **ROLL**, tap the table, or swipe to throw them that way.

- `d4` `d6` `d8` `d10` `d12` `d20` `d%`: add a die, light from the top row or dark from the bottom one,
  up to 20 in any mix. Tap a group such as `2d6 ×` to take one back.
- `−` / `+`: a modifier.
- `keep all` / `keep high` / `keep low`: count every die, or only the highest or lowest of each kind
  and colour (`2d20` with `keep high` is advantage).
- Drag a die and let go to reroll just that one, the way you flick it. The others keep their places and
  numbers. You can also roll dice one by one: the total comes once every die has been rolled.
  (Rich view only.)
- `past rolls`: the last 50, kept in this browser only.

A 20 on a d20 turns the moon gold. A 1 turns it to blood.

Rolls come from the system's secure random source, with every face equally likely. The result is
drawn first; the throw is then worked out backwards from the die lying on that face.

## Rich and simple

Both the page and the terminal program come in two versions. The rich one is the full scene. The
simple one is for slow or old devices: small text drawings, no WebAssembly, no canvas and no animation.

In the browser, `simple view` and `rich view` switch between them. They share one saved state (the
dice, light and dark, the modifier, keep rule and past rolls), so you can change over at any time. The page opens in the
version you used last, and falls back to the simple one if the rich one can't run. The format is
described at the top of `web/simple.js`; change it in both or not at all.

## In a terminal

```
make gdice
./gdice 2d6+3           # asks: Simple, Rich or Quit
./gdice --simple 2d6+3  # straight to the simple version (or -s)
./gdice --rich 2d6+3    # straight to the table; needs 24-bit colour and a big window
./gdice 2d6+1d6dark     # two light dice and a dark one
./gdice -p 4d6kh3       # 4d6kh3: d6 1, d6 6, d6 (1), d6 5 = 12
```

Simple is highlighted at the start, so Enter picks it; `s`, `r` and `q` pick too. `m` goes back to that
menu from either version, with the same dice. Go the Tarot and Sols Interactive start the same way.

`./gdice -h` lists the keys and the notation. `make install` puts it in `~/.local/bin`.

## Build

Needs Go 1.22 or later and nothing else.

```
make test
make web      # dist/: static files for any web host
make serve    # the same, at http://localhost:8000
```

| Where | What |
|---|---|
| `internal/roll` | dice pools, notation, fair results |
| `internal/scene` | the picture: solids and throws, lights and shadows, a character for every cell |
| `cmd/web`, `web/` | WebAssembly entry point, and the page: buttons, sound, glyph drawing |
| `cmd/gdice` | the terminal version |

The dice are true solids, traced cell by cell against their faces. They cast shadows from the moon and
from each candle. Edges become `/ - \ |`, surfaces keep a texture of their own, and light decides how
dense and how bright the characters are.
