package main

import (
	"errors"
	"fmt"
	"html"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/wallberg/sandbox-go/taocp"
)

// Dimensions of exported SVG drawings, in pixels
const (
	svgCell   = 24 // side of a board cell
	svgMargin = 4  // space around an outline drawing
)

// exportSVG writes the board as currently displayed (without the cursor) to an
// SVG file next to the design file: <design>[.solution-N][.outline].svg. It
// returns the path written.
func (m *model) exportSVG() (string, error) {
	if m.screen == screenPieces {
		return "", errors.New("switch to the Board or Solve screen to export an SVG")
	}

	var solution [][]string
	path := m.basePath()
	if m.screen == screenSolve {
		if solution = m.viewedSolution(); solution != nil {
			path += ".solution-" + itoa(m.solve.idx+1)
		}
	}
	if solution == nil && len(m.cells) == 0 {
		return "", errors.New("the board is empty")
	}

	var svg string
	if m.screen == screenSolve && m.solve.outline {
		path += ".outline"
		var err error
		if svg, err = m.outlineSVG(m.outlineProblem()); err != nil {
			return "", err
		}
	} else {
		svg = m.boardSVG(solution)
	}

	path += ".svg"
	return path, os.WriteFile(path, []byte(svg), 0o644)
}

// svgDocument wraps SVG elements in a document of the given size
func svgDocument(width, height int, body string) string {
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d">
%s</svg>
`, width, height, width, height, body)
}

// svgText draws text centered in the cell whose top left corner is (left, top)
func svgText(left, top int, fill, text string) string {
	// Place the baseline explicitly: not all viewers support dominant-baseline
	return fmt.Sprintf(`<text x="%d" y="%d" fill="%s">%s</text>`+"\n",
		left+svgCell/2, top+svgCell/2+5, fill, html.EscapeString(text))
}

// svgTextGroup wraps the results of svgText
func svgTextGroup(text string) string {
	return `<g font-family="monospace" font-size="15" text-anchor="middle">` + "\n" + text + "</g>\n"
}

// boardSVG draws the same view as renderSolution, in the same colors, as an
// SVG document
func (m *model) boardSVG(solution [][]string) string {
	owner := m.solutionOwner(solution)

	var rects, text strings.Builder
	axis := hexColor(axisStyle.GetForeground())
	for y := 0; y < m.ncols; y++ {
		text.WriteString(svgText((y+1)*svgCell, 0, axis, string(coords[y])))
	}
	for x := 0; x < m.nrows; x++ {
		top := (x + 1) * svgCell
		text.WriteString(svgText(0, top, axis, string(coords[x])))

		for y := 0; y < m.ncols; y++ {
			p := taocp.Point{X: x, Y: y}
			label, style, ok := m.solutionCell(owner, p)
			if !ok {
				continue
			}
			left := (y + 1) * svgCell
			fmt.Fprintf(&rects, `<rect x="%d" y="%d" width="%d" height="%d" fill="%s"/>`+"\n",
				left, top, svgCell, svgCell, hexColor(style.GetBackground()))
			text.WriteString(svgText(left, top, hexColor(style.GetForeground()), label))
		}
	}

	// crispEdges avoids hairline gaps between adjacent cells
	return svgDocument((m.ncols+1)*svgCell, (m.nrows+1)*svgCell,
		`<g shape-rendering="crispEdges">`+"\n"+rects.String()+"</g>\n"+svgTextGroup(text.String()))
}

// outlineSVG draws the same view as taocp.PolyominoSolutionString, in black on
// white, as an SVG document
func (m *model) outlineSVG(items []string, solution [][]string) (string, error) {
	const (
		outside   = -1
		uncovered = -2
	)

	// Find the region containing each cell: the index of the option covering
	// it, so that copies of the same piece are separate regions
	regions := make(map[taocp.Point]int)
	var board taocp.Polyomino
	for _, item := range items {
		if p, err := taocp.ParsePoint(item); err == nil {
			board = append(board, p)
			regions[p] = uncovered
		}
	}
	if len(board) == 0 {
		return "", errors.New("the board is empty")
	}
	for i, option := range solution {
		for _, item := range option[1:] {
			if p, err := taocp.ParsePoint(item); err == nil {
				regions[p] = i
			}
		}
	}

	// region takes coordinates relative to the board's bounding box
	xMin, yMin, xMax, yMax := board.Bounds()
	rows, cols := xMax-xMin+1, yMax-yMin+1
	region := func(x, y int) int {
		if r, ok := regions[taocp.Point{X: x + xMin, Y: y + yMin}]; ok {
			return r
		}
		return outside
	}

	// Draw each run of collinear edges between different regions as one line
	var path []string
	runs := func(n int, edge func(i int) bool, draw func(from, to int)) {
		for i := 0; i < n; i++ {
			if !edge(i) {
				continue
			}
			from := i
			for i < n && edge(i) {
				i++
			}
			draw(svgMargin+from*svgCell, svgMargin+i*svgCell)
		}
	}
	for x := 0; x <= rows; x++ {
		runs(cols, func(y int) bool { return region(x-1, y) != region(x, y) }, func(from, to int) {
			path = append(path, fmt.Sprintf("M%d %dH%d", from, svgMargin+x*svgCell, to))
		})
	}
	for y := 0; y <= cols; y++ {
		runs(rows, func(x int) bool { return region(x, y-1) != region(x, y) }, func(from, to int) {
			path = append(path, fmt.Sprintf("M%d %dV%d", svgMargin+y*svgCell, from, to))
		})
	}

	var text strings.Builder
	for x := 0; x < rows; x++ {
		for y := 0; y < cols; y++ {
			label := "."
			switch r := region(x, y); r {
			case outside:
				continue
			case uncovered:
			default:
				label = string(m.cat.byName[solution[r][0]].label)
			}
			text.WriteString(svgText(svgMargin+y*svgCell, svgMargin+x*svgCell, "#000000", label))
		}
	}

	return svgDocument(cols*svgCell+2*svgMargin, rows*svgCell+2*svgMargin,
		`<rect width="100%" height="100%" fill="#ffffff"/>`+"\n"+
			`<path d="`+strings.Join(path, "")+`" fill="none" stroke="#000000" stroke-width="2" stroke-linecap="square"/>`+"\n"+
			svgTextGroup(text.String())), nil
}

// viewedSolution returns the solution displayed on the Solve screen, or nil
func (m *model) viewedSolution() [][]string {
	if s := &m.solve; len(s.solutions) > 0 {
		return s.solutions[s.idx]
	}
	return nil
}

// outlineProblem returns the items (including board cells) and solution to
// draw in outline mode: the solution being viewed or, if there is none, the
// current board and its fixed pieces
func (m *model) outlineProblem() (items []string, solution [][]string) {
	if solution = m.viewedSolution(); solution != nil {
		return append(append([]string{}, m.solve.items...), m.solve.secondary...), solution
	}

	item := func(p taocp.Point) string { return string([]byte{coords[p.X], coords[p.Y]}) }
	for _, p := range m.boardPolyomino() {
		items = append(items, item(p))
	}
	names := make([]string, 0, len(m.fixed))
	for name := range m.fixed {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		option := []string{name}
		for _, p := range m.fixed[name] {
			option = append(option, item(p))
		}
		solution = append(solution, option)
	}
	return items, solution
}

// hexColor converts an ANSI 256 color to #rrggbb. Colors 0-15 depend on the
// terminal's theme, so they and anything else are black. (Lipgloss's own
// conversion depends on the color support of the current terminal.)
func hexColor(c lipgloss.TerminalColor) string {
	var n int
	if color, ok := c.(lipgloss.Color); ok {
		n, _ = strconv.Atoi(string(color))
	}

	switch {
	case n >= 16 && n <= 231:
		// 6x6x6 color cube
		level := func(i int) int {
			if i == 0 {
				return 0
			}
			return 55 + 40*i
		}
		n -= 16
		return fmt.Sprintf("#%02x%02x%02x", level(n/36), level(n/6%6), level(n%6))
	case n >= 232 && n <= 255:
		grey := 8 + 10*(n-232)
		return fmt.Sprintf("#%02x%02x%02x", grey, grey, grey)
	}
	return "#000000"
}
