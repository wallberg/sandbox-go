package main

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/wallberg/sandbox-go/taocp"
)

// Rows of the board are X values and columns are Y values, matching
// taocp.PolyominoSolutionString.

var (
	onCellStyle   = lipgloss.NewStyle().Background(lipgloss.Color("238")).Foreground(lipgloss.Color("245"))
	optCellStyle  = lipgloss.NewStyle().Background(lipgloss.Color("236")).Foreground(lipgloss.Color("243"))
	rectCellStyle = lipgloss.NewStyle().Background(lipgloss.Color("24")).Foreground(lipgloss.Color("252"))
	badCellStyle  = lipgloss.NewStyle().Background(lipgloss.Color("160")).Foreground(lipgloss.Color("231")).Bold(true)
	axisStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("240"))

	// Cursors for editing the board and for placing a piece; the backgrounds
	// must stay distinct from the cell styles above and the piece palette
	boardCursorStyle = lipgloss.NewStyle().Background(lipgloss.Color("226")).Foreground(lipgloss.Color("16")).Bold(true)
	placeCursorStyle = lipgloss.NewStyle().Background(lipgloss.Color("231")).Foreground(lipgloss.Color("16")).Bold(true)
)

// cursorMark fills the second column of the cell under the cursor
const cursorMark = "◂"

// renderGrid draws the board grid with coordinate axes; cell returns the
// rendered two-column text for each position
func (m *model) renderGrid(cell func(p taocp.Point) string) string {
	var b strings.Builder

	b.WriteString("  ")
	for y := 0; y < m.ncols; y++ {
		b.WriteString(axisStyle.Render(string(coords[y]) + " "))
	}
	for x := 0; x < m.nrows; x++ {
		b.WriteString("\n" + axisStyle.Render(string(coords[x])+" "))
		for y := 0; y < m.ncols; y++ {
			b.WriteString(cell(taocp.Point{X: x, Y: y}))
		}
	}
	return b.String()
}

// pieceCell renders a cell covered by a piece
func pieceCell(p *pieceInfo) lipgloss.Style {
	return lipgloss.NewStyle().Background(p.color).Foreground(lipgloss.Color("0"))
}

// fixedOwner maps each fixed cell to its piece
func (m *model) fixedOwner() map[taocp.Point]*pieceInfo {
	owner := make(map[taocp.Point]*pieceInfo)
	for name, cells := range m.fixed {
		for _, point := range cells {
			owner[point] = m.cat.byName[name]
		}
	}
	return owner
}

func (m *model) inBounds(p taocp.Point) bool {
	return p.X >= 0 && p.X < m.nrows && p.Y >= 0 && p.Y < m.ncols
}

// moveCursor handles cursor movement keys, returning true if key was one
func (m *model) moveCursor(key string) bool {
	switch key {
	case "up", "k":
		m.cur.X = max(0, m.cur.X-1)
	case "down", "j":
		m.cur.X = min(m.nrows-1, m.cur.X+1)
	case "left", "h":
		m.cur.Y = max(0, m.cur.Y-1)
	case "right", "l":
		m.cur.Y = min(m.ncols-1, m.cur.Y+1)
	case "home", "0":
		m.cur.Y = 0
	case "end", "$":
		m.cur.Y = m.ncols - 1
	default:
		return false
	}
	return true
}

// unfixAt removes any fixed piece covering p
func (m *model) unfixAt(p taocp.Point) {
	if owner := m.fixedOwner()[p]; owner != nil {
		delete(m.fixed, owner.name)
	}
}

// setCell turns a board cell on (as a required cell) or off; turning it off
// drops any fixed piece covering it
func (m *model) setCell(p taocp.Point, on bool) {
	delete(m.optional, p)
	if on {
		m.cells[p] = true
	} else {
		delete(m.cells, p)
		m.unfixAt(p)
	}
}

// setOptional adds a cell to the board as optional (may be left uncovered),
// or makes an optional cell required
func (m *model) setOptional(p taocp.Point, on bool) {
	if on {
		m.cells[p] = true
		m.optional[p] = true
	} else {
		delete(m.optional, p)
	}
}

// resize changes the board dimensions, dropping cells and fixed pieces which
// no longer fit
func (m *model) resize(nrows, ncols int) {
	m.nrows = min(maxSize, max(1, nrows))
	m.ncols = min(maxSize, max(1, ncols))
	for p := range m.cells {
		if !m.inBounds(p) {
			m.setCell(p, false)
		}
	}
	for name, cells := range m.fixed {
		for _, p := range cells {
			if !m.inBounds(p) {
				delete(m.fixed, name)
				break
			}
		}
	}
	m.cur.X = min(m.cur.X, m.nrows-1)
	m.cur.Y = min(m.cur.Y, m.ncols-1)
}

// loadNamedBoard replaces the board with a named board from
// taocp.PolyominoSets
func (m *model) loadNamedBoard(i int) {
	n := len(m.cat.boardNames)
	m.boardIdx = ((i % n) + n) % n
	name := m.cat.boardNames[m.boardIdx]
	points := taocp.PolyominoSets.Boards[name].Placements[0]

	_, _, xMax, yMax := points.Bounds()
	if xMax >= maxSize || yMax >= maxSize {
		m.setError(fmt.Errorf("board %s is too large", name))
		return
	}

	m.cells = make(taocp.Pointset)
	m.optional = make(taocp.Pointset)
	m.fixed = make(map[string]taocp.Polyomino)
	m.resize(xMax+1, yMax+1)
	for _, p := range points {
		m.cells[p] = true
	}
	m.setStatus("loaded board " + name)
}

// boardIsNamed reports whether the board is exactly the named board last
// loaded, so replacing it loses nothing
func (m *model) boardIsNamed() bool {
	if m.boardIdx < 0 || len(m.optional) > 0 {
		return false
	}
	points := taocp.PolyominoSets.Boards[m.cat.boardNames[m.boardIdx]].Placements[0]
	if len(points) != len(m.cells) {
		return false
	}
	for _, p := range points {
		if !m.cells[p] {
			return false
		}
	}
	return true
}

func (m *model) updateBoard(key string) tea.Cmd {
	if m.moveCursor(key) {
		return nil
	}

	switch key {
	case " ", "x":
		m.setCell(m.cur, !m.cells[m.cur])
	case "o":
		m.setOptional(m.cur, !m.optional[m.cur])
	case "v":
		m.visual, m.anchor = true, m.cur
	case "a":
		for x := 0; x < m.nrows; x++ {
			for y := 0; y < m.ncols; y++ {
				m.cells[taocp.Point{X: x, Y: y}] = true
			}
		}
	case "c":
		return m.guard(len(m.cells) > 0 || len(m.fixed) > 0, "Clear the board and all fixed pieces?", func() tea.Cmd {
			m.cells = make(taocp.Pointset)
			m.optional = make(taocp.Pointset)
			m.fixed = make(map[string]taocp.Polyomino)
			return nil
		})
	case "i":
		// Invert
		for x := 0; x < m.nrows; x++ {
			for y := 0; y < m.ncols; y++ {
				p := taocp.Point{X: x, Y: y}
				m.setCell(p, !m.cells[p])
			}
		}
	case "n", "N":
		next := m.boardIdx + 1
		if key == "N" {
			next = m.boardIdx - 1
		}
		n := len(m.cat.boardNames)
		name := m.cat.boardNames[((next%n)+n)%n]
		lossy := len(m.fixed) > 0 || (len(m.cells) > 0 && !m.boardIsNamed())
		return m.guard(lossy, "Replace the board with "+name+"?", func() tea.Cmd {
			m.loadNamedBoard(next)
			return nil
		})
	case "+", "=":
		m.resize(m.nrows+1, m.ncols)
	case "-", "_":
		m.resize(m.nrows-1, m.ncols)
	case ">", ".":
		m.resize(m.nrows, m.ncols+1)
	case "<", ",":
		m.resize(m.nrows, m.ncols-1)
	case "p":
		m.startPlace()
	case "u":
		m.unfixAt(m.cur)
	case "U":
		return m.guard(len(m.fixed) > 0, "Unfix all "+itoa(len(m.fixed))+" pieces?", func() tea.Cmd {
			m.fixed = make(map[string]taocp.Polyomino)
			return nil
		})
	}
	return nil
}

// rect returns the corners of the visual selection rectangle
func (m *model) rect() (taocp.Point, taocp.Point) {
	return taocp.Point{X: min(m.anchor.X, m.cur.X), Y: min(m.anchor.Y, m.cur.Y)},
		taocp.Point{X: max(m.anchor.X, m.cur.X), Y: max(m.anchor.Y, m.cur.Y)}
}

func (m *model) inRect(p taocp.Point) bool {
	lo, hi := m.rect()
	return p.X >= lo.X && p.X <= hi.X && p.Y >= lo.Y && p.Y <= hi.Y
}

func (m *model) updateVisual(key string) tea.Cmd {
	if m.moveCursor(key) {
		return nil
	}

	switch key {
	case "f", " ", "enter":
		m.fillRect(true)
		m.visual = false
	case "x", "d":
		m.fillRect(false)
		m.visual = false
	case "o":
		lo, hi := m.rect()
		for x := lo.X; x <= hi.X; x++ {
			for y := lo.Y; y <= hi.Y; y++ {
				m.setOptional(taocp.Point{X: x, Y: y}, true)
			}
		}
		m.visual = false
	case "esc", "v", "q":
		m.visual = false
	}
	return nil
}

func (m *model) fillRect(on bool) {
	lo, hi := m.rect()
	for x := lo.X; x <= hi.X; x++ {
		for y := lo.Y; y <= hi.Y; y++ {
			m.setCell(taocp.Point{X: x, Y: y}, on)
		}
	}
}

// placeable is the list of pieces which can be pre-placed
func (m *model) placeable() []*pieceInfo { return m.selectedPieces() }

func (m *model) startPlace() {
	pieces := m.placeable()
	if len(pieces) == 0 {
		m.setError(fmt.Errorf("select pieces on the Pieces screen before placing them"))
		return
	}

	// Start with the first piece not yet fixed
	m.placeIdx = 0
	for i, p := range pieces {
		if _, ok := m.fixed[p.name]; !ok {
			m.placeIdx = i
			break
		}
	}
	m.orient = 0
	m.placing = true
	m.setStatus("")
}

// ghost returns the piece being placed and its cells at the cursor, and
// whether the placement is valid
func (m *model) ghost() (*pieceInfo, taocp.Polyomino, bool) {
	pieces := m.placeable()
	if len(pieces) == 0 {
		return nil, nil, false
	}
	m.placeIdx %= len(pieces)
	p := pieces[m.placeIdx]
	m.orient %= len(p.placements)

	owner := m.fixedOwner()
	valid := true
	cells := make(taocp.Polyomino, 0, p.size)
	for _, point := range p.placements[m.orient] {
		point = taocp.Point{X: point.X + m.cur.X, Y: point.Y + m.cur.Y}
		cells = append(cells, point)
		if !m.cells[point] {
			valid = false
		}
		if o := owner[point]; o != nil && o != p {
			valid = false
		}
	}
	return p, cells, valid
}

func (m *model) updatePlace(key string) tea.Cmd {
	if m.moveCursor(key) {
		return nil
	}

	pieces := m.placeable()
	if len(pieces) == 0 {
		m.placing = false
		return nil
	}

	switch key {
	case "o", "r":
		m.orient++
	case "O", "R":
		m.orient += len(pieces[m.placeIdx%len(pieces)].placements) - 1
	case "]", "tab":
		m.placeIdx, m.orient = (m.placeIdx+1)%len(pieces), 0
	case "[", "shift+tab":
		m.placeIdx, m.orient = (m.placeIdx+len(pieces)-1)%len(pieces), 0
	case "u", "d":
		delete(m.fixed, pieces[m.placeIdx%len(pieces)].name)
	case "enter", " ":
		p, cells, valid := m.ghost()
		if !valid {
			m.setError(fmt.Errorf("%s does not fit there", p.name))
			return nil
		}
		m.fixed[p.name] = cells
		m.setStatus("fixed " + p.name)

		// Advance to the next piece not yet fixed, or leave placement mode
		m.placing = false
		for i := 1; i < len(pieces); i++ {
			j := (m.placeIdx + i) % len(pieces)
			if _, ok := m.fixed[pieces[j].name]; !ok {
				m.placeIdx, m.orient, m.placing = j, 0, true
				break
			}
		}
	case "esc", "q", "p":
		m.placing = false
	}
	return nil
}

func (m *model) viewBoard() (string, string) {
	owner := m.fixedOwner()

	var ghostPiece *pieceInfo
	var ghostCells taocp.Pointset
	ghostValid := false
	if m.placing {
		var cells taocp.Polyomino
		ghostPiece, cells, ghostValid = m.ghost()
		ghostCells = cells.ToPointset()
	}

	grid := m.renderGrid(func(p taocp.Point) string {
		text, style := "  ", lipgloss.NewStyle()

		switch {
		case ghostCells[p]:
			text = string(ghostPiece.label) + " "
			if ghostValid {
				style = pieceCell(ghostPiece).Bold(true).Underline(true)
			} else {
				style = badCellStyle
			}
		case m.visual && m.inRect(p):
			style = rectCellStyle
			if m.optional[p] {
				text = "∘ "
			} else if m.cells[p] {
				text = "· "
			}
		case owner[p] != nil:
			text, style = string(owner[p].label)+" ", pieceCell(owner[p])
		case m.optional[p]:
			text, style = "∘ ", optCellStyle
		case m.cells[p]:
			text, style = "· ", onCellStyle
		}

		if p == m.cur {
			text = strings.TrimSuffix(text, " ") + cursorMark
			switch {
			case !m.placing:
				style = boardCursorStyle
			case ghostValid:
				style = placeCursorStyle
			default:
				style = placeCursorStyle.Foreground(badCellStyle.GetBackground())
			}
		}
		return style.Render(text)
	})

	var info, help string
	switch {
	case m.placing:
		if ghostPiece == nil {
			return grid, ""
		}
		state := okStyle.Render("fits")
		if !ghostValid {
			state = errStyle.Render("does not fit")
		}
		info = "placing " + boldStyle.Render(ghostPiece.name) +
			" orientation " + itoa(m.orient+1) + "/" + itoa(len(ghostPiece.placements)) + "  " + state
		help = "arrows move • o/O rotate • [/] piece • enter fix • u unfix piece • esc done"
	case m.visual:
		lo, hi := m.rect()
		info = fmt.Sprintf("selecting %c%c–%c%c", coords[lo.X], coords[lo.Y], coords[hi.X], coords[hi.Y])
		help = "arrows extend • f fill • x erase • o optional • esc cancel"
	default:
		name := ""
		if m.boardIdx >= 0 {
			name = "  (from " + m.cat.boardNames[m.boardIdx] + ")"
		}
		info = fmt.Sprintf("cursor %c%c", coords[m.cur.X], coords[m.cur.Y]) + dimStyle.Render(name)
		help = "arrows move • space toggle • o optional • v rectangle • a all • c clear • i invert • n/N named board • +/- rows • >/< cols • p place • u unfix"
	}

	return grid + "\n\n" + info, help
}
