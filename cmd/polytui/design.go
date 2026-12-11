package main

import (
	"bytes"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/wallberg/sandbox-go/taocp"
	"gopkg.in/yaml.v2"
)

// designFile is the saved form of a design. Board and fixed placements use the
// placement pair format of taocp/assets/polyominoes.yaml, so a board can be
// pasted directly into its boards: section. Optional cells (a subset of the
// board) may be left uncovered; counts give piece multiplicities as "n" or
// "u..v", for pieces not used exactly once.
type designFile struct {
	Rows     int               `yaml:"rows"`
	Cols     int               `yaml:"cols"`
	Board    string            `yaml:"board"`
	Optional string            `yaml:"optional,omitempty"`
	Pieces   []string          `yaml:"pieces,flow"`
	Counts   map[string]string `yaml:"counts,omitempty"`
	Fixed    map[string]string `yaml:"fixed,omitempty"`
	Solution *solutionFile     `yaml:"solution,omitempty"`
}

// solutionFile is the saved form of the solution being viewed. Placements are
// "<piece> <cells>", with cells in placement pair format, and are read back by
// load; the outline is for reading only.
type solutionFile struct {
	Placements []string `yaml:"placements"`
	Outline    string   `yaml:"outline"`
}

// currentSolution returns the solution being viewed on the Solve screen, if it
// belongs to the current design
func (m *model) currentSolution() [][]string {
	s := &m.solve
	if len(s.solutions) == 0 || s.design == nil {
		return nil
	}
	if data, err := m.designData(false); err != nil || !bytes.Equal(data, s.design) {
		return nil
	}
	return s.solutions[s.idx]
}

// solutionData returns the saved form of a solution
func (m *model) solutionData(solution [][]string) *solutionFile {
	sf := &solutionFile{}
	for _, option := range solution {
		var cells taocp.Polyomino
		for _, item := range option[1:] {
			if p, err := taocp.ParsePoint(item); err == nil {
				cells = append(cells, p)
			}
		}
		sf.Placements = append(sf.Placements, option[0]+" "+cells.PairsString())
	}
	sort.Strings(sf.Placements)

	items := append(append([]string{}, m.solve.items...), m.solve.secondary...)
	outline, err := taocp.PolyominoSolutionString(items, solution)
	if err != nil {
		outline = err.Error()
	}
	sf.Outline = outline
	return sf
}

// parseCount parses a piece multiplicity, "n" or "u..v"
func parseCount(s string) ([2]int, error) {
	lo, hi, found := strings.Cut(strings.TrimSpace(s), "..")
	u, err := strconv.Atoi(lo)
	if err != nil {
		return [2]int{}, fmt.Errorf("invalid count %q", s)
	}
	v := u
	if found {
		if v, err = strconv.Atoi(hi); err != nil {
			return [2]int{}, fmt.Errorf("invalid count %q", s)
		}
	}
	if u < 0 || v < 1 || u > v || v > maxCount {
		return [2]int{}, fmt.Errorf("invalid count %q: want 0 <= u <= v, 1 <= v <= %d", s, maxCount)
	}
	return [2]int{u, v}, nil
}

// boardPolyomino returns the board cells as a sorted Polyomino
func (m *model) boardPolyomino() taocp.Polyomino { return m.sortedCells(m.cells) }

// sortedCells returns a set of board cells as a sorted Polyomino
func (m *model) sortedCells(cells taocp.Pointset) taocp.Polyomino {
	var po taocp.Polyomino
	for x := 0; x < m.nrows; x++ {
		for y := 0; y < m.ncols; y++ {
			if p := (taocp.Point{X: x, Y: y}); cells[p] {
				po = append(po, p)
			}
		}
	}
	return po
}

// designData returns the design in its saved form, including the solution
// being viewed if withSolution is true and it belongs to the design
func (m *model) designData(withSolution bool) ([]byte, error) {
	d := designFile{
		Rows:  m.nrows,
		Cols:  m.ncols,
		Board: m.boardPolyomino().PairsString(),
	}
	if len(m.optional) > 0 {
		d.Optional = m.sortedCells(m.optional).PairsString()
	}
	for _, p := range m.selectedPieces() {
		d.Pieces = append(d.Pieces, p.name)
		if c := m.count(p.name); c != [2]int{1, 1} {
			if d.Counts == nil {
				d.Counts = make(map[string]string)
			}
			d.Counts[p.name] = strings.TrimPrefix(countString(c), "×")
		}
	}
	if len(m.fixed) > 0 {
		d.Fixed = make(map[string]string)
		for name, cells := range m.fixed {
			d.Fixed[name] = cells.PairsString()
		}
	}
	if withSolution {
		if solution := m.currentSolution(); solution != nil {
			d.Solution = m.solutionData(solution)
		}
	}

	data, err := yaml.Marshal(d)
	if err != nil {
		return nil, err
	}
	return append([]byte("--- # polytui design\n"), data...), nil
}

// markSaved records the current design as the last saved or loaded one
func (m *model) markSaved() {
	m.saved, _ = m.designData(false)
}

// dirty reports whether the design has changed since it was last saved or
// loaded
func (m *model) dirty() bool {
	data, err := m.designData(false)
	return err != nil || !bytes.Equal(data, m.saved)
}

// save writes the design, and the solution being viewed if it belongs to the
// design, to m.path. It returns whether a solution was written.
func (m *model) save() (bool, error) {
	data, err := m.designData(true)
	if err != nil {
		return false, err
	}
	if err := os.WriteFile(m.path, data, 0o644); err != nil {
		return false, err
	}
	m.markSaved()
	return m.currentSolution() != nil, nil
}

// load replaces the current design with the one in m.path; on error the
// current design is unchanged
func (m *model) load() error {
	data, err := os.ReadFile(m.path)
	if err != nil {
		return err
	}

	var d designFile
	if err := yaml.Unmarshal(data, &d); err != nil {
		return fmt.Errorf("%s: %w", m.path, err)
	}
	if d.Rows < 1 || d.Rows > maxSize || d.Cols < 1 || d.Cols > maxSize {
		return fmt.Errorf("%s: rows and cols must be between 1 and %d", m.path, maxSize)
	}

	inBounds := func(po taocp.Polyomino) bool {
		for _, p := range po {
			if p.X >= d.Rows || p.Y >= d.Cols {
				return false
			}
		}
		return true
	}

	cells := make(taocp.Pointset)
	if strings.TrimSpace(d.Board) != "" {
		board, err := taocp.ParsePlacementPairs(strings.TrimSpace(d.Board))
		if err != nil {
			return fmt.Errorf("%s: board: %w", m.path, err)
		}
		if !inBounds(board) {
			return fmt.Errorf("%s: board extends past %dx%d", m.path, d.Rows, d.Cols)
		}
		for _, p := range board {
			cells[p] = true
		}
	}

	optional := make(taocp.Pointset)
	if strings.TrimSpace(d.Optional) != "" {
		po, err := taocp.ParsePlacementPairs(strings.TrimSpace(d.Optional))
		if err != nil {
			return fmt.Errorf("%s: optional: %w", m.path, err)
		}
		for _, p := range po {
			if !cells[p] {
				return fmt.Errorf("%s: optional cell %c%c is not on the board", m.path, coords[p.X], coords[p.Y])
			}
			optional[p] = true
		}
	}

	selected := make(map[string]bool)
	for _, name := range d.Pieces {
		if m.cat.byName[name] == nil {
			return fmt.Errorf("%s: unknown piece %q", m.path, name)
		}
		selected[name] = true
	}

	counts := make(map[string][2]int)
	for name, s := range d.Counts {
		if !selected[name] {
			return fmt.Errorf("%s: counted piece %q is not in pieces", m.path, name)
		}
		c, err := parseCount(s)
		if err != nil {
			return fmt.Errorf("%s: %s: %w", m.path, name, err)
		}
		if c != [2]int{1, 1} {
			counts[name] = c
		}
	}

	fixed := make(map[string]taocp.Polyomino)
	names := make([]string, 0, len(d.Fixed))
	for name := range d.Fixed {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if !selected[name] {
			return fmt.Errorf("%s: fixed piece %q is not in pieces", m.path, name)
		}
		po, err := taocp.ParsePlacementPairs(d.Fixed[name])
		if err != nil {
			return fmt.Errorf("%s: fixed %s: %w", m.path, name, err)
		}
		if len(po) != m.cat.byName[name].size {
			return fmt.Errorf("%s: fixed %s has %d cells; want %d", m.path, name, len(po), m.cat.byName[name].size)
		}
		for _, p := range po {
			if !cells[p] {
				return fmt.Errorf("%s: fixed %s cell %c%c is not on the board", m.path, name, coords[p.X], coords[p.Y])
			}
		}
		fixed[name] = po
	}

	var solution [][]string
	if d.Solution != nil {
		for _, placement := range d.Solution.Placements {
			name, pairs, _ := strings.Cut(strings.TrimSpace(placement), " ")
			if !selected[name] {
				return fmt.Errorf("%s: solution piece %q is not in pieces", m.path, name)
			}
			po, err := taocp.ParsePlacementPairs(strings.TrimSpace(pairs))
			if err != nil {
				return fmt.Errorf("%s: solution %s: %w", m.path, name, err)
			}
			if len(po) != m.cat.byName[name].size {
				return fmt.Errorf("%s: solution %s has %d cells; want %d", m.path, name, len(po), m.cat.byName[name].size)
			}
			option := []string{name}
			for _, p := range po {
				if !cells[p] {
					return fmt.Errorf("%s: solution %s cell %c%c is not on the board", m.path, name, coords[p.X], coords[p.Y])
				}
				option = append(option, string([]byte{coords[p.X], coords[p.Y]}))
			}
			solution = append(solution, option)
		}
	}

	m.nrows, m.ncols = d.Rows, d.Cols
	m.cells, m.optional, m.selected, m.counts, m.fixed = cells, optional, selected, counts, fixed
	m.boardIdx = -1
	m.cur = taocp.Point{}
	m.markSaved()

	// Show the saved solution on the Solve screen
	m.stopSolve()
	m.solve = solveState{gen: m.solve.gen + 1, limit: m.solve.limit, outline: m.solve.outline}
	if solution != nil {
		s := &m.solve
		s.items, _, _, s.secondary, _ = m.problem()
		s.algo = "XCC"
		if m.needsMCC() {
			s.algo = "MCC"
		}
		s.solutions = [][][]string{solution}
		s.stats.Solutions = 1
		s.started, s.loaded = true, true
		s.design = m.saved
	}
	return nil
}

// basePath is the design file path without its YAML extension, for naming
// exported files
func (m *model) basePath() string {
	return strings.TrimSuffix(strings.TrimSuffix(m.path, ".yaml"), ".yml")
}

// export writes the problem for the current design in the YAML format read by
// `taocp xcc` (to <design>.xcc.yaml) or, when piece counts need MCC, by
// `taocp mcc` (to <design>.mcc.yaml, with {u,v} suffixes on items whose
// multiplicity is not {1, 1}). It returns the path written and the taocp
// command which reads it.
func (m *model) export() (path, command string, err error) {
	items, mults, options, secondary, err := m.problem()
	if err != nil {
		return "", "", err
	}

	command = "xcc"
	if m.needsMCC() {
		command = "mcc"
		named := make([]string, len(items))
		for i, item := range items {
			named[i] = item
			if u, v := mults[i][0], mults[i][1]; u != 1 || v != 1 {
				named[i] = fmt.Sprintf("%s{%d,%d}", item, u, v)
			}
		}
		items = named
	}

	data, err := yaml.Marshal(taocp.NewExactCoverYaml(items, secondary, options))
	if err != nil {
		return "", "", err
	}

	path = m.basePath() + "." + command + ".yaml"
	header := "--- # polytui export of " + m.path + "\n"
	return path, command, os.WriteFile(path, append([]byte(header), data...), 0o644)
}
