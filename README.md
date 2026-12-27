# Fun with Programming

My playground for programming using [Go](https://golang.org), mostly to implement algorithms and solve problems from [TAOCP](https://en.wikipedia.org/wiki/The_Art_of_Computer_Programming).

## Programs

The programs under [`cmd/`](cmd) are front ends to the algorithms in the [`taocp`](taocp) package.
Install the two main ones with `task install` (or `go install ./cmd/taocp ./cmd/polytui`); run the
experiments with `go run`.

### taocp

A command line interface to the `taocp` library. Each subcommand reads a YAML problem from stdin (or
`-i FILE`) and writes YAML results to stdout (or `-o FILE`), so they compose in pipelines.

| Command | Description |
| --- | --- |
| `xcc` | Exact Cover with Colors, Algorithm C (§7.2.2.1). `-l N` stop after N solutions, `-c` compact output, `-m`/`-s` minimax solutions, `-y`/`-Y` draw polyomino solutions as a 2D board |
| `mcc` | Exact Cover with Multiplicities and Colors, Algorithm M (§7.2.2.1) |
| `po shapes` | Generate polyomino shapes of size `-n`, optionally `-c` convex only, bounded by `-x`/`-y`, `-p` with all base placements |
| `po xc` | Generate XCC input for piece sets `-p` on a named board `-b`; `-l` lists the available piece sets and boards |
| `wc encode` / `wc decode` | Encode a WordCross puzzle (words on stdin) as XCC, and decode XCC solutions back to word grids |
| `ws kernels` | Generate XCC input for word stair kernels, Exercise 7.2.2.1-91 (words on stdin; `-r` for a right stair) |
| `wr` | Generate `-m` × `-n` word rectangles, optionally split across `-t` threads |

Examples:

```sh
taocp po xc -l                                     # list piece sets and boards
taocp po xc -p 5 -b 6x10 | taocp xcc -y -l 1       # one pentomino packing of a 6x10 board
taocp xcc -c -i samples/7.2.2.2-sat-as-covering.yaml
```

Run `taocp <command> --help` for all options.

### polytui

An interactive terminal UI for designing polyomino packing problems and solving them with `xcc`, or
`mcc` when pieces have counts.

```sh
polytui [design.yaml]    # default design file: polytui.yaml
```

- **Pieces**: select piece sets, or individual pieces, from
  [`taocp/assets/polyominoes.yaml`](taocp/assets/polyominoes.yaml), with a preview of each shape.
  By default each piece is used exactly once; `+`/`-` and `>`/`<` set a count range u..v instead,
  e.g. `×4` or `×0..1` (on a set header, for the whole set).
- **Board**: draw the board cell by cell or by rectangle, or start from a named board. `o` marks
  cells optional (`∘`), so they may be left uncovered: packing instead of exact covering. Press `p`
  to pre-place pieces: arrows move, `o` rotates, `[`/`]` changes piece, `enter` fixes it in place.
- **Solve**: run the search in the background with live progress, cancel it, and step through the
  coverings found. A board whose area can't match the pieces' area is reported without searching.
  The solver is XCC (Algorithm C), with optional cells as secondary items, unless a piece count
  isn't 1, in which case it's MCC (Algorithm M).

The title bar shows `[modified]` when the design has unsaved changes. Quitting, reloading and the
clearing keys (`c`, `n`/`N`, `U`) ask for confirmation when they would discard work.

| Key | Action |
| --- | --- |
| `tab` / `shift+tab` | switch screens |
| `space` | toggle a piece, set or board cell |
| `+` `-` / `>` `<` | Pieces screen: raise / lower a piece's (or set's) max / min count |
| `o` | Board screen: toggle a cell (or, after `v`, a rectangle) optional |
| `v`, then `f` / `x` | fill / erase a rectangle of board cells |
| `n` / `N` | load the next / previous named board |
| `+` `-` / `>` `<` | Board screen: add / remove board rows / columns |
| `p`, `u` | pre-place a piece, unfix the piece under the cursor |
| `s` | solve; `esc` cancels, `←`/`→` steps through solutions, `L` changes the solution limit, `o` toggles the outline view |
| `ctrl+s` / `ctrl+o` | save (with the solution being viewed) / reload the design file |
| `ctrl+e` | export the problem as `taocp xcc` input (`design.xcc.yaml`), or `taocp mcc` input (`design.mcc.yaml`) when pieces have counts |
| `ctrl+g` | export the board or solution as displayed, in regular or outline view, as an SVG drawing (`design.svg`, `design.outline.svg`, `design.solution-1.svg`, `design.solution-1.outline.svg`) |
| `q` | quit |

Designs are saved as YAML. The board, optional cells and fixed pieces use the same placement-pair
notation as `polyominoes.yaml`, so a board can be copied into its `boards:` section. Piece counts
other than 1 are saved as `counts`, e.g. `{s1pA: '0..3', s3pC: '2'}`. `ctrl+s` also saves the
solution being viewed, as long as the design hasn't changed since it was found, as a `solution:`
with each piece's `placements` and the `outline` drawing; reopening the design shows it on the
Solve screen.

```yaml
rows: 5
cols: 19
board: 0[1-8] [1-4][0-8] [0-4][a-i]
pieces: [s1pA, s2pB, s3pC, s3pD, s4pE, s4pF, s4pG, s4pH, s4pI, s5pO, s5pP, s5pQ, s5pR,
  s5pS, s5pT, s5pU, s5pV, s5pW, s5pX, s5pY, s5pZ]
fixed:
  s5pX: '[13]1 2[0-2]'
```

### YAML Samples

* [§7.2.2.2 Formula 3, 4 - Satisfiability as a covering problem](./samples/7.2.2.2-sat-as-covering.yaml)
* [Blokus Storage Box](./samples/box.yaml)
* [Blokus Christmas Pattern](./samples/christmas.yaml)

### Experiments

Standalone programs, not part of the Task build:

- [`cmd/sat_rand`](cmd/sat_rand): runs SAT Algorithm D on random k-SAT instances of increasing
  size and reports whether each is satisfiable.
- [`cmd/actor_rpc`](cmd/actor_rpc): an actor-model example using `net/rpc` (source article linked
  in the code).
- [`cmd/test`](cmd/test): a scratch program for trying out Go language snippets.

## Build & test

Uses [Task](https://taskfile.dev): `task build`, `task test`, and `task test:long` for the
long-running searches (can take hours).

## License

[CC0 1.0 Universal License](LICENSE.md)
