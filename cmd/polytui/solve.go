package main

import (
	"errors"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/wallberg/sandbox-go/taocp"
)

// maxKept is the maximum number of solutions kept for viewing; any further
// solutions are only counted
const maxKept = 1000

// limits are the choices for the maximum number of solutions; 0 means all
var limits = []int{1, 10, 100, 1000, 0}

// solveState tracks the current or most recent XCC search
type solveState struct {
	gen       int // generation of the current search; stale messages are ignored
	running   bool
	cancel    chan struct{}
	msgs      chan solveMsg
	algo      string   // "XCC" or "MCC"
	items     []string // primary items
	secondary []string // secondary items (optional cells)
	solutions [][][]string
	stats     taocp.ExactCoverStats
	start     time.Time
	elapsed   time.Duration
	err       error
	idx       int // solution being viewed
	limit     int
	outline   bool
	started   bool   // a search has been run, or a solution loaded
	loaded    bool   // the solution was loaded from the design file
	design    []byte // the design (designData(false)) the solutions belong to
}

// solveMsg is sent from the solver goroutine (or the ticker) to Update
type solveMsg struct {
	gen      int
	solution [][]string             // a solution, if non-nil
	stats    *taocp.ExactCoverStats // progress or final stats, if non-nil
	done     bool
	err      error
	tick     bool
}

// waitSolve returns a command which waits for the next message from the solver
func waitSolve(ch <-chan solveMsg) tea.Cmd {
	return func() tea.Msg { return <-ch }
}

func tickSolve(gen int) tea.Cmd {
	return tea.Tick(250*time.Millisecond, func(time.Time) tea.Msg {
		return solveMsg{gen: gen, tick: true}
	})
}

// problem builds the XCC/MCC problem for the current design
func (m *model) problem() (items []string, mults [][2]int, options [][]string, secondary []string, err error) {
	pieces := m.selectedPieces()
	if len(pieces) == 0 {
		return nil, nil, nil, nil, errors.New("no pieces selected")
	}
	if len(m.cells) == 0 {
		return nil, nil, nil, nil, errors.New("the board is empty")
	}

	var ppieces []taocp.PolyominoPiece
	for _, p := range pieces {
		ppieces = append(ppieces, taocp.PolyominoPiece{
			Name:       p.name,
			Placements: p.placements,
			Fixed:      m.fixed[p.name],
			Count:      m.count(p.name),
		})
	}

	return taocp.PolyominoMultiProblem(m.boardPolyomino(), m.optional, ppieces)
}

func (m *model) cancelSolve() {
	if m.solve.running && m.solve.cancel != nil {
		close(m.solve.cancel)
		m.solve.cancel = nil
	}
}

// stopSolve cancels any running search, draining its messages so it can
// finish
func (m *model) stopSolve() {
	if m.solve.running {
		old := m.solve.msgs
		go func() {
			for range old {
			}
		}()
	}
	m.cancelSolve()
}

// startSolve starts a new XCC/MCC search in a goroutine
func (m *model) startSolve() tea.Cmd {
	m.stopSolve()

	s := &m.solve
	s.gen++
	s.running = false
	s.started = true
	s.loaded = false
	s.design = nil
	s.solutions = nil
	s.stats = taocp.ExactCoverStats{}
	s.err = nil
	s.idx = 0
	s.elapsed = 0

	items, mults, options, secondary, err := m.problem()
	if err != nil {
		s.err = err
		return nil
	}
	if ok, text := m.areaCheck(); !ok {
		s.err = errors.New("no covering possible: " + text)
		return nil
	}

	useMCC := m.needsMCC()
	s.algo = "XCC"
	if useMCC {
		s.algo = "MCC"
	}
	s.items, s.secondary = items, secondary
	s.design, _ = m.designData(false)
	s.running = true
	s.start = time.Now()
	s.cancel = make(chan struct{})
	s.msgs = make(chan solveMsg, 64)

	gen, cancel, msgs, limit := s.gen, s.cancel, s.msgs, s.limit

	go func() {
		defer close(msgs)

		stats := &taocp.ExactCoverStats{
			Progress: true,
			Delta:    1_000_000,
			Cancel:   cancel,
			ProgressFunc: func(snap taocp.ExactCoverStats) {
				// Never block the search for progress updates
				select {
				case msgs <- solveMsg{gen: gen, stats: &snap}:
				default:
				}
			},
		}

		search := taocp.XCC(items, options, secondary, stats, nil)
		if useMCC {
			search = taocp.MCC(items, mults, options, secondary, stats)
		}

		var err error
		count := 0
		for solution, xerr := range search {
			if xerr != nil {
				err = xerr
				break
			}
			count++
			if count <= maxKept {
				msgs <- solveMsg{gen: gen, solution: solution}
			}
			if limit > 0 && count >= limit {
				break
			}
		}

		final := *stats
		final.Cancel, final.ProgressFunc = nil, nil
		msgs <- solveMsg{gen: gen, stats: &final, done: true, err: err}
	}()

	return tea.Batch(waitSolve(msgs), tickSolve(gen))
}

// updateSolver handles messages from the solver goroutine and ticker
func (m *model) updateSolver(msg solveMsg) tea.Cmd {
	s := &m.solve
	if msg.gen != s.gen {
		return nil
	}

	if msg.tick {
		if !s.running {
			return nil
		}
		s.elapsed = time.Since(s.start)
		return tickSolve(s.gen)
	}

	if msg.solution != nil {
		s.solutions = append(s.solutions, msg.solution)
	}
	if msg.stats != nil {
		s.stats = *msg.stats
	}
	if msg.done {
		s.running = false
		s.cancel = nil
		s.elapsed = time.Since(s.start)
		s.err = msg.err
		return nil
	}
	return waitSolve(s.msgs)
}

func (m *model) updateSolve(key string) tea.Cmd {
	s := &m.solve
	switch key {
	case "esc", "c":
		if s.running {
			m.cancelSolve()
		}
	case "right", "n", "l", "j", "down":
		if s.idx < len(s.solutions)-1 {
			s.idx++
		}
	case "left", "p", "h", "k", "up":
		if s.idx > 0 {
			s.idx--
		}
	case "home", "g":
		s.idx = 0
	case "end", "G":
		s.idx = max(0, len(s.solutions)-1)
	case "L", "#":
		for i, limit := range limits {
			if limit == s.limit {
				s.limit = limits[(i+1)%len(limits)]
				break
			}
		}
	case "o":
		s.outline = !s.outline
	case "r", "enter":
		return m.startSolve()
	}
	return nil
}

func limitString(limit int) string {
	if limit == 0 {
		return "all"
	}
	return itoa(limit)
}

func (m *model) viewSolve() (string, string) {
	s := &m.solve
	help := "enter/r rerun • esc cancel • ←/→ solutions • L limit • o outline view"

	// Status line
	var status string
	switch {
	case !s.started:
		status = "press s to search for a covering"
	case s.running:
		status = warnStyle.Render("searching…")
	case errors.Is(s.err, taocp.ErrCancelled):
		status = warnStyle.Render("cancelled")
	case s.err != nil:
		status = errStyle.Render(s.err.Error())
	case s.loaded:
		status = okStyle.Render("solution loaded from " + m.path)
	case s.stats.Solutions == 0:
		status = errStyle.Render("no covering exists")
	case s.limit > 0 && s.stats.Solutions >= s.limit:
		status = okStyle.Render("covering found") + dimStyle.Render(" (stopped at limit)")
	default:
		status = okStyle.Render("search complete")
	}

	algo := s.algo
	if algo == "" {
		algo = "XCC"
		if m.needsMCC() {
			algo = "MCC"
		}
	}
	stats := boldStyle.Render(algo) + fmt.Sprintf("  limit %s  solutions %d  nodes %s  elapsed %s",
		limitString(s.limit), s.stats.Solutions, commas(s.stats.Nodes), s.elapsed.Round(10*time.Millisecond))
	if s.stats.Solutions > maxKept {
		stats += dimStyle.Render(fmt.Sprintf("  (first %d kept for viewing)", maxKept))
	}

	// Board
	var board string
	solution := m.viewedSolution()
	if solution != nil {
		board = boldStyle.Render(fmt.Sprintf("solution %d of %d", s.idx+1, len(s.solutions))) + "\n\n"
	}
	if s.outline && (solution != nil || len(m.cells) > 0) {
		text, err := taocp.PolyominoSolutionString(m.outlineProblem())
		if err != nil {
			text = errStyle.Render(err.Error())
		}
		board += text
	} else {
		board += m.renderSolution(solution)
	}

	return status + "\n" + stats + "\n\n" + board, help
}

// solutionOwner maps each cell covered by a solution (or just by the fixed
// pieces, if nil) to its piece
func (m *model) solutionOwner(solution [][]string) map[taocp.Point]*pieceInfo {
	owner := m.fixedOwner()
	for _, option := range solution {
		p := m.cat.byName[option[0]]
		for _, item := range option[1:] {
			if point, err := taocp.ParsePoint(item); err == nil {
				owner[point] = p
			}
		}
	}

	return owner
}

// solutionCell returns the symbol and style of a cell, given the result of
// solutionOwner; ok is false if there is nothing to draw
func (m *model) solutionCell(owner map[taocp.Point]*pieceInfo, p taocp.Point) (symbol string, style lipgloss.Style, ok bool) {
	switch {
	case owner[p] != nil:
		return string(owner[p].label), pieceCell(owner[p]), true
	case m.optional[p]:
		return "∘", optCellStyle, true
	case m.cells[p]:
		return "·", onCellStyle, true
	}
	return "", lipgloss.NewStyle(), false
}

// renderSolution draws a solution (or just the fixed pieces, if nil) on the
// board grid
func (m *model) renderSolution(solution [][]string) string {
	owner := m.solutionOwner(solution)
	return m.renderGrid(func(p taocp.Point) string {
		if symbol, style, ok := m.solutionCell(owner, p); ok {
			return style.Render(symbol + " ")
		}
		return "  "
	})
}

// commas formats an integer with thousands separators
func commas(n int) string {
	s := itoa(n)
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	return b.String()
}
