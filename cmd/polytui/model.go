package main

import (
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/wallberg/sandbox-go/taocp"
)

// coords are the characters used for board coordinates, matching the cell
// item names and placement pair format of taocp/polyomino.go
const coords = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"

// maxSize is the maximum number of board rows or columns
const maxSize = len(coords)

// pieceInfo is one selectable piece from taocp.PolyominoSets
type pieceInfo struct {
	name       string // XCC item name, s<set>p<shape>
	set        string
	shape      string
	label      byte // display character
	color      lipgloss.Color
	size       int
	placements []taocp.Polyomino
}

// catalog holds the available pieces and named boards
type catalog struct {
	sets       []string
	pieces     []*pieceInfo // ordered by set, then shape
	byName     map[string]*pieceInfo
	boardNames []string
}

var palette = []string{
	"203", "214", "227", "120", "87", "75", "141", "213", "180", "36",
	"167", "221", "149", "44", "111", "176", "209", "155", "117", "183",
}

func newCatalog() *catalog {
	cat := &catalog{byName: make(map[string]*pieceInfo)}

	for set := range taocp.PolyominoSets.PieceSets {
		cat.sets = append(cat.sets, set)
	}
	sort.Strings(cat.sets)

	for _, set := range cat.sets {
		shapes := taocp.PolyominoSets.PieceSets[set]
		names := make([]string, 0, len(shapes))
		for name := range shapes {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			shape := shapes[name]
			p := &pieceInfo{
				name:       "s" + set + "p" + name,
				set:        set,
				shape:      name,
				label:      name[0],
				color:      lipgloss.Color(palette[len(cat.pieces)%len(palette)]),
				size:       len(shape.Points),
				placements: shape.Placements,
			}
			cat.pieces = append(cat.pieces, p)
			cat.byName[p.name] = p
		}
	}

	for name := range taocp.PolyominoSets.Boards {
		cat.boardNames = append(cat.boardNames, name)
	}
	sort.Strings(cat.boardNames)

	return cat
}

type screen int

const (
	screenPieces screen = iota
	screenBoard
	screenSolve
)

var screenNames = []string{"Pieces", "Board", "Solve"}

// model is the Bubble Tea model for the whole application
type model struct {
	cat    *catalog
	path   string // design file
	screen screen
	width  int
	height int
	status string
	isErr  bool

	// Pieces screen
	selected map[string]bool
	pcursor  int

	// Board screen
	nrows, ncols int
	cells        taocp.Pointset
	cur          taocp.Point
	visual       bool
	anchor       taocp.Point
	boardIdx     int // index into cat.boardNames of the last named board loaded, or -1
	fixed        map[string]taocp.Polyomino

	// Pre-placement mode on the Board screen
	placing  bool
	placeIdx int // index into placeable()
	orient   int

	// Solve screen
	solve solveState
}

func newModel(cat *catalog, path string) *model {
	return &model{
		cat:      cat,
		path:     path,
		screen:   screenPieces,
		selected: make(map[string]bool),
		nrows:    6,
		ncols:    10,
		cells:    make(taocp.Pointset),
		boardIdx: -1,
		fixed:    make(map[string]taocp.Polyomino),
		solve:    solveState{limit: 1},
	}
}

func (m *model) setStatus(s string) { m.status, m.isErr = s, false }
func (m *model) setError(err error) { m.status, m.isErr = err.Error(), true }

func (m *model) Init() tea.Cmd { return nil }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {

	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, nil

	case solveMsg:
		return m, m.updateSolver(msg)

	case tea.KeyMsg:
		key := msg.String()
		m.status = ""

		// Modal states get first refusal on keys
		if m.placing {
			return m, m.updatePlace(key)
		}
		if m.visual {
			return m, m.updateVisual(key)
		}

		switch key {
		case "ctrl+c", "q":
			m.cancelSolve()
			return m, tea.Quit
		case "tab":
			m.screen = (m.screen + 1) % 3
			return m, nil
		case "shift+tab":
			m.screen = (m.screen + 2) % 3
			return m, nil
		case "ctrl+s":
			if err := m.save(); err != nil {
				m.setError(err)
			} else {
				m.setStatus("saved " + m.path)
			}
			return m, nil
		case "ctrl+o":
			if err := m.load(); err != nil {
				m.setError(err)
			} else {
				m.setStatus("loaded " + m.path)
			}
			return m, nil
		case "ctrl+e":
			if path, err := m.export(); err != nil {
				m.setError(err)
			} else {
				m.setStatus("exported XCC problem to " + path + "; try: taocp xcc -y -i " + path)
			}
			return m, nil
		case "s":
			m.screen = screenSolve
			return m, m.startSolve()
		}

		switch m.screen {
		case screenPieces:
			m.updatePieces(key)
		case screenBoard:
			return m, m.updateBoard(key)
		case screenSolve:
			return m, m.updateSolve(key)
		}
	}

	return m, nil
}

var (
	titleStyle     = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("230")).Background(lipgloss.Color("62")).Padding(0, 1)
	tabStyle       = lipgloss.NewStyle().Padding(0, 1).Foreground(lipgloss.Color("245"))
	activeTabStyle = lipgloss.NewStyle().Padding(0, 1).Bold(true).Underline(true)
	dimStyle       = lipgloss.NewStyle().Foreground(lipgloss.Color("243"))
	helpStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
	errStyle       = lipgloss.NewStyle().Foreground(lipgloss.Color("203")).Bold(true)
	warnStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color("214"))
	okStyle        = lipgloss.NewStyle().Foreground(lipgloss.Color("120"))
	boldStyle      = lipgloss.NewStyle().Bold(true)
)

func (m *model) View() string {
	var b strings.Builder

	// Title and tabs
	b.WriteString(titleStyle.Render("polytui"))
	for i, name := range screenNames {
		if screen(i) == m.screen {
			b.WriteString(activeTabStyle.Render(name))
		} else {
			b.WriteString(tabStyle.Render(name))
		}
	}
	b.WriteString(dimStyle.Render("  " + m.path))
	b.WriteString("\n\n")

	var body, help string
	switch m.screen {
	case screenPieces:
		body, help = m.viewPieces()
	case screenBoard:
		body, help = m.viewBoard()
	case screenSolve:
		body, help = m.viewSolve()
	}
	b.WriteString(body)
	b.WriteString("\n\n")

	b.WriteString(m.summary())
	b.WriteString("\n")
	if m.status != "" {
		if m.isErr {
			b.WriteString(errStyle.Render(m.status))
		} else {
			b.WriteString(m.status)
		}
	}
	b.WriteString("\n")
	help += " • tab screens • s solve • ctrl+s save • ctrl+o reload • ctrl+e export • q quit"
	if m.width > 0 {
		b.WriteString(helpStyle.Width(m.width).Render(help))
	} else {
		b.WriteString(helpStyle.Render(help))
	}

	return b.String()
}

// selectedPieces returns the selected pieces in catalog order
func (m *model) selectedPieces() []*pieceInfo {
	var pieces []*pieceInfo
	for _, p := range m.cat.pieces {
		if m.selected[p.name] {
			pieces = append(pieces, p)
		}
	}
	return pieces
}

// pieceArea is the total number of cells in the selected pieces
func (m *model) pieceArea() int {
	area := 0
	for _, p := range m.selectedPieces() {
		area += p.size
	}
	return area
}

// summary describes piece area against board area
func (m *model) summary() string {
	pieces, area, cells := len(m.selectedPieces()), m.pieceArea(), len(m.cells)
	s := boldStyle.Render("pieces") + " " + itoa(pieces) + " (" + itoa(area) + " cells)  " +
		boldStyle.Render("board") + " " + itoa(m.nrows) + "x" + itoa(m.ncols) + " (" + itoa(cells) + " cells)  " +
		boldStyle.Render("fixed") + " " + itoa(len(m.fixed)) + "  "
	switch {
	case pieces == 0 || cells == 0:
		return s
	case area == cells:
		return s + okStyle.Render("areas match")
	default:
		return s + warnStyle.Render("area mismatch: "+itoa(area)+" ≠ "+itoa(cells))
	}
}
