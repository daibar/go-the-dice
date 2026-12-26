# Go the Dice

Go the Dice is a text-character dice roller set at a candlelit table.
It runs in a phone browser and in a terminal, each with a rich and a simple view.

## Commands

- Run locally in a terminal with `make gdice`, then `./gdice 2d6+3`.
- Run locally in a browser with `make serve`. It builds the site and serves port 8000 with Python 3.
- Test with `make test`. It runs Go vet and the Go tests.
- Build with Go 1.22 or later. `make gdice` builds the terminal binary. `make web` builds the static site in `dist/`.
- Deploy by serving `dist/` on a static host.

## Layout

- `internal/roll/` handles notation, dice pools, fair draws, and scoring.
- `internal/scene/` handles dice shapes, throws, and drawing the scene as text cells.
- `cmd/gdice/` contains the terminal menu, simple view, and rich renderer.
- `cmd/web/main.go` connects Go to the rich browser view in `web/app.js`. `web/simple.js` implements the simple browser view.

## Gotchas

- The terminal menu needs an interactive terminal and uses `stty`. With redirected input or output, the program prints one roll and exits. Rich mode needs 24-bit colour and a large window.
- Keep high and keep low work per die kind and colour. A percentile roll uses two shapes in the scene but counts as one die in the pool.

## Rules

- House rules: `AGENTS.md` in the owner's private `agent-ops` repository. Read them first if you can.
- Keep the rich and simple browser views compatible with the shared saved state described at the top of `web/simple.js`. Change the format in both views together.
- Keep the simple browser view free of WebAssembly, canvas, and animation.
- Draw each result from the system's secure random source before animating the throw. The landing face must match the drawn result.
- Claude low: from 80% of Claude's 5-hour or weekly limit, Claude does only critical tasks and tells the owner; other work goes to an agent allowed to see it, or waits.
  On agent-box, `lowstate.py` in the dashboard repo's `usage/` shows the state; elsewhere use `/usage`.
