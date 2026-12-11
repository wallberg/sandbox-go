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
	"203", "214", "143", "120", "87", "75", "141", "213", "180", "36",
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
	counts   map[string][2]int // piece multiplicities {u, v}, when not {1, 1}
	pcursor  int

	// Board screen
	nrows, ncols int
	cells        taocp.Pointset
	optional     taocp.Pointset // cells which may be left uncovered; a subset of cells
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

	saved   []byte        // design as last saved or loaded; see dirty()
	confirm *confirmation // open confirmation dialog, if non-nil
}

// confirmation is a y/n dialog guarding an operation which would lose work
type confirmation struct {
	prompt string
	action func() tea.Cmd
}

// ask opens a confirmation dialog; action runs if the user confirms
func (m *model) ask(prompt string, action func() tea.Cmd) tea.Cmd {
	m.confirm = &confirmation{prompt: prompt, action: action}
	return nil
}

// guard runs action now if lossy is false, otherwise after confirmation
func (m *model) guard(lossy bool, prompt string, action func() tea.Cmd) tea.Cmd {
	if lossy {
		return m.ask(prompt, action)
	}
	return action()
}

// updateConfirm handles keys while the confirmation dialog is open
func (m *model) updateConfirm(key string) tea.Cmd {
	switch key {
	case "y", "Y", "enter":
		action := m.confirm.action
		m.confirm = nil
		return action()
	case "n", "N", "esc", "q":
		m.confirm = nil
		m.setStatus("cancelled")
	}
	return nil
}

func newModel(cat *catalog, path string) *model {
	m := &model{
		cat:      cat,
		path:     path,
		screen:   screenPieces,
		selected: make(map[string]bool),
		counts:   make(map[string][2]int),
		nrows:    6,
		ncols:    10,
		cells:    make(taocp.Pointset),
		optional: make(taocp.Pointset),
		boardIdx: -1,
		fixed:    make(map[string]taocp.Polyomino),
		solve:    solveState{limit: 1},
	}
	m.markSaved()
	return m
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
		if m.confirm != nil {
			return m, m.updateConfirm(key)
		}
		if m.placing {
			return m, m.updatePlace(key)
		}
		if m.visual {
			return m, m.updateVisual(key)
		}

		switch key {
		case "ctrl+c", "q":
			return m, m.guard(m.dirty(), "Quit without saving changes to "+m.path+"?", func() tea.Cmd {
				m.cancelSolve()
				return tea.Quit
			})
		case "tab":
			m.screen = (m.screen + 1) % 3
			return m, nil
		case "shift+tab":
			m.screen = (m.screen + 2) % 3
			return m, nil
		case "ctrl+s":
			if withSolution, err := m.save(); err != nil {
				m.setError(err)
			} else if withSolution {
				m.setStatus("saved " + m.path + " with solution " + itoa(m.solve.idx+1))
			} else {
				m.setStatus("saved " + m.path)
			}
			return m, nil
		case "ctrl+o":
			return m, m.guard(m.dirty(), "Discard unsaved changes and reload "+m.path+"?", func() tea.Cmd {
				if err := m.load(); err != nil {
					m.setError(err)
				} else {
					m.setStatus("loaded " + m.path)
				}
				return nil
			})
		case "ctrl+e":
			if path, command, err := m.export(); err != nil {
				m.setError(err)
			} else {
				try := "taocp " + command + " -i " + path
				if command == "xcc" {
					try = "taocp xcc -y -i " + path
				}
				m.setStatus("exported " + strings.ToUpper(command) + " problem to " + path + "; try: " + try)
			}
			return m, nil
		case "ctrl+g":
			if path, err := m.exportSVG(); err != nil {
				m.setError(err)
			} else {
				m.setStatus("exported drawing to " + path)
			}
			return m, nil
		case "s":
			m.screen = screenSolve
			return m, m.startSolve()
		}

		switch m.screen {
		case screenPieces:
			return m, m.updatePieces(key)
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
	dialogStyle    = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("214")).Padding(1, 3)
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
	if m.dirty() {
		b.WriteString(warnStyle.Render(" [modified]"))
	}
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
	if m.confirm != nil {
		prompt := boldStyle
		if m.width > 0 {
			prompt = prompt.Width(min(60, max(20, m.width-10)))
		}
		box := dialogStyle.Render(prompt.Render(m.confirm.prompt) + "\n\n" +
			dimStyle.Render("y confirm • n/esc cancel"))
		width := max(m.width, lipgloss.Width(box))
		height := max(lipgloss.Height(body), lipgloss.Height(box))
		body = lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, box)
		help = "y confirm • n/esc cancel"
	} else {
		help += " • tab screens • s solve • ctrl+s save • ctrl+o reload • ctrl+e export • ctrl+g svg • q quit"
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

// count returns the multiplicity {u, v} of a piece
func (m *model) count(name string) [2]int {
	if c, ok := m.counts[name]; ok {
		return c
	}
	return [2]int{1, 1}
}

// needsMCC reports whether any selected piece has a multiplicity other than
// {1, 1}, requiring MCC (Algorithm M) instead of XCC (Algorithm C)
func (m *model) needsMCC() bool {
	for _, p := range m.selectedPieces() {
		if m.count(p.name) != [2]int{1, 1} {
			return true
		}
	}
	return false
}

// pieceArea is the range of cells the selected pieces can cover, counting each
// piece between u and v times (and a fixed piece at least once)
func (m *model) pieceArea() (lo, hi int) {
	for _, p := range m.selectedPieces() {
		c := m.count(p.name)
		u := c[0]
		if _, ok := m.fixed[p.name]; ok {
			u = max(u, 1)
		}
		lo += u * p.size
		hi += c[1] * p.size
	}
	return lo, hi
}

// areaCheck returns whether a covering is possible on area grounds and a
// description of the piece and board areas
func (m *model) areaCheck() (bool, string) {
	lo, hi := m.pieceArea()
	opt := len(m.optional)
	req := len(m.cells) - opt

	if lo == hi && opt == 0 {
		if lo == req {
			return true, "areas match"
		}
		return false, "area mismatch: " + itoa(lo) + " ≠ " + itoa(req)
	}

	pieces := itoa(lo)
	if hi != lo {
		pieces += "–" + itoa(hi)
	}
	board := itoa(req)
	if opt > 0 {
		board += " (+" + itoa(opt) + " optional)"
	}
	if lo <= req+opt && hi >= req {
		return true, "areas compatible: pieces " + pieces + ", board " + board
	}
	return false, "area mismatch: pieces " + pieces + ", board " + board
}

// summary describes piece area against board area
func (m *model) summary() string {
	pieces, cells := len(m.selectedPieces()), len(m.cells)
	lo, hi := m.pieceArea()
	area := itoa(lo)
	if hi != lo {
		area += "–" + itoa(hi)
	}
	s := boldStyle.Render("pieces") + " " + itoa(pieces) + " (" + area + " cells)  " +
		boldStyle.Render("board") + " " + itoa(m.nrows) + "x" + itoa(m.ncols) + " (" + itoa(cells) + " cells)  " +
		boldStyle.Render("fixed") + " " + itoa(len(m.fixed)) + "  "
	if pieces == 0 || cells == 0 {
		return s
	}
	ok, text := m.areaCheck()
	if ok {
		return s + okStyle.Render(text)
	}
	return s + warnStyle.Render(text)
}
