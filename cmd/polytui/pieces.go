package main

import (
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/wallberg/sandbox-go/taocp"
)

func itoa(i int) string { return strconv.Itoa(i) }

// pieceRow is one row of the Pieces screen: a set header (piece == nil) or a
// piece
type pieceRow struct {
	set   string
	piece *pieceInfo
}

func (m *model) pieceRows() []pieceRow {
	var rows []pieceRow
	for _, set := range m.cat.sets {
		rows = append(rows, pieceRow{set: set})
		for _, p := range m.cat.pieces {
			if p.set == set {
				rows = append(rows, pieceRow{set: set, piece: p})
			}
		}
	}
	return rows
}

// setPieces returns the pieces in a set
func (m *model) setPieces(set string) []*pieceInfo {
	var pieces []*pieceInfo
	for _, p := range m.cat.pieces {
		if p.set == set {
			pieces = append(pieces, p)
		}
	}
	return pieces
}

// selectPiece selects or deselects a piece; deselecting drops its fixed
// placement
func (m *model) selectPiece(name string, on bool) {
	if on {
		m.selected[name] = true
	} else {
		delete(m.selected, name)
		delete(m.fixed, name)
		delete(m.counts, name)
	}
}

// maxCount is the maximum multiplicity of a piece
const maxCount = 99

// adjustCount changes the multiplicity {u, v} of a piece by du and dv,
// keeping 0 <= u <= v and 1 <= v <= maxCount: raising u past v raises v, and
// lowering v below u lowers u. The piece is selected first.
func (m *model) adjustCount(name string, du, dv int) {
	m.selectPiece(name, true)
	c := m.count(name)
	if dv != 0 {
		c[1] = min(maxCount, max(1, c[1]+dv))
		c[0] = min(c[0], c[1])
	}
	if du != 0 {
		c[0] = min(maxCount, max(0, c[0]+du))
		c[1] = max(c[1], c[0], 1)
	}
	if c == [2]int{1, 1} {
		delete(m.counts, name)
	} else {
		m.counts[name] = c
	}
}

// countString describes a multiplicity, e.g. "×2" or "×0..1"; empty for {1, 1}
func countString(c [2]int) string {
	switch {
	case c == [2]int{1, 1}:
		return ""
	case c[0] == c[1]:
		return "×" + itoa(c[0])
	default:
		return "×" + itoa(c[0]) + ".." + itoa(c[1])
	}
}

func (m *model) updatePieces(key string) tea.Cmd {
	rows := m.pieceRows()

	switch key {
	case "up", "k":
		if m.pcursor > 0 {
			m.pcursor--
		}
	case "down", "j":
		if m.pcursor < len(rows)-1 {
			m.pcursor++
		}
	case "home", "g":
		m.pcursor = 0
	case "end", "G":
		m.pcursor = len(rows) - 1
	case " ", "enter", "x":
		row := rows[m.pcursor]
		if row.piece != nil {
			m.selectPiece(row.piece.name, !m.selected[row.piece.name])
		} else {
			// Toggle the whole set: select all unless all are already selected
			pieces := m.setPieces(row.set)
			all := true
			for _, p := range pieces {
				all = all && m.selected[p.name]
			}
			for _, p := range pieces {
				m.selectPiece(p.name, !all)
			}
		}
	case "+", "=", "-", "_", ">", ".", "<", ",":
		du, dv := 0, 0
		switch key {
		case "+", "=":
			dv = 1
		case "-", "_":
			dv = -1
		case ">", ".":
			du = 1
		case "<", ",":
			du = -1
		}
		row := rows[m.pcursor]
		if row.piece != nil {
			m.adjustCount(row.piece.name, du, dv)
		} else {
			// The selected pieces of the set, or all of them if none are
			var names []string
			for _, p := range m.setPieces(row.set) {
				if m.selected[p.name] {
					names = append(names, p.name)
				}
			}
			if len(names) == 0 {
				for _, p := range m.setPieces(row.set) {
					names = append(names, p.name)
				}
			}
			for _, name := range names {
				m.adjustCount(name, du, dv)
			}
		}
	case "a":
		for _, p := range m.cat.pieces {
			m.selectPiece(p.name, true)
		}
	case "c":
		prompt := "Deselect all " + itoa(len(m.selected)) + " pieces"
		if n := len(m.fixed); n > 0 {
			prompt += " and drop " + itoa(n) + " fixed placements"
		}
		return m.guard(len(m.selected) > 0, prompt+"?", func() tea.Cmd {
			for _, p := range m.cat.pieces {
				m.selectPiece(p.name, false)
			}
			return nil
		})
	}
	return nil
}

func (m *model) viewPieces() (string, string) {
	rows := m.pieceRows()

	// Window the list to the available height
	visible := len(rows)
	if m.height > 0 {
		visible = max(5, m.height-8)
	}
	start := 0
	if m.pcursor >= visible {
		start = m.pcursor - visible + 1
	}
	end := min(len(rows), start+visible)

	var list strings.Builder
	for i := start; i < end; i++ {
		row := rows[i]
		cursor := "  "
		if i == m.pcursor {
			cursor = "▸ "
		}

		var line string
		if row.piece == nil {
			pieces := m.setPieces(row.set)
			n := 0
			for _, p := range pieces {
				if m.selected[p.name] {
					n++
				}
			}
			line = boldStyle.Render(check(n == len(pieces), n > 0)+" set "+row.set) +
				dimStyle.Render("  "+itoa(n)+"/"+itoa(len(pieces))+" selected")
		} else {
			p := row.piece
			label := lipgloss.NewStyle().Background(p.color).Foreground(lipgloss.Color("0")).Render(" " + string(p.label) + " ")
			line = "  " + check(m.selected[p.name], false) + " " + label + " " + p.name
			if c := countString(m.count(p.name)); c != "" {
				line += " " + warnStyle.Render(c)
			}
			line +=
				dimStyle.Render("  " + itoa(p.size) + " cells, " + itoa(len(p.placements)) + " orientations")
			if _, ok := m.fixed[p.name]; ok {
				line += warnStyle.Render("  fixed")
			}
		}
		if i == m.pcursor {
			line = lipgloss.NewStyle().Bold(true).Render(line)
		}
		list.WriteString(cursor + line + "\n")
	}

	// Preview the piece (or set) under the cursor
	var preview string
	if row := rows[m.pcursor]; row.piece != nil {
		preview = renderShape(row.piece, row.piece.placements[0])
	} else {
		// Lay out the set's shapes in rows that fit beside the list
		width := 60
		if m.width > 0 {
			width = max(20, m.width-56)
		}
		var lines, shapes []string
		lineWidth := 0
		for _, p := range m.setPieces(row.set) {
			shape := renderShape(p, p.placements[0])
			if w := lipgloss.Width(shape); lineWidth > 0 && lineWidth+2+w > width {
				lines = append(lines, lipgloss.JoinHorizontal(lipgloss.Top, intersperse(shapes, "  ")...))
				shapes, lineWidth = nil, 0
			}
			shapes = append(shapes, shape)
			lineWidth += lipgloss.Width(shape) + 2
		}
		lines = append(lines, lipgloss.JoinHorizontal(lipgloss.Top, intersperse(shapes, "  ")...))
		preview = strings.Join(lines, "\n\n")
	}

	body := lipgloss.JoinHorizontal(lipgloss.Top,
		list.String(), "    ",
		lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Padding(0, 1).Render(preview))

	return body, "↑/↓ move • space toggle piece/set • a all • c clear • +/- max count • >/< min count"
}

func check(on, partial bool) string {
	switch {
	case on:
		return "[x]"
	case partial:
		return "[-]"
	default:
		return "[ ]"
	}
}

func intersperse(items []string, sep string) []string {
	var out []string
	for i, item := range items {
		if i > 0 {
			out = append(out, sep)
		}
		out = append(out, item)
	}
	return out
}

// renderShape draws a placement as colored blocks
func renderShape(p *pieceInfo, placement taocp.Polyomino) string {
	_, _, xMax, yMax := placement.Bounds()
	set := placement.ToPointset()
	block := lipgloss.NewStyle().Background(p.color).Foreground(lipgloss.Color("0"))

	var b strings.Builder
	for x := 0; x <= xMax; x++ {
		if x > 0 {
			b.WriteString("\n")
		}
		for y := 0; y <= yMax; y++ {
			if set[taocp.Point{X: x, Y: y}] {
				b.WriteString(block.Render(string(p.label) + " "))
			} else {
				b.WriteString("  ")
			}
		}
	}
	return b.String()
}
