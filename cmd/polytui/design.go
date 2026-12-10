package main

import (
	"bytes"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/wallberg/sandbox-go/taocp"
	"gopkg.in/yaml.v2"
)

// designFile is the saved form of a design. Board and fixed placements use the
// placement pair format of taocp/assets/polyominoes.yaml, so a board can be
// pasted directly into its boards: section.
type designFile struct {
	Rows   int               `yaml:"rows"`
	Cols   int               `yaml:"cols"`
	Board  string            `yaml:"board"`
	Pieces []string          `yaml:"pieces,flow"`
	Fixed  map[string]string `yaml:"fixed,omitempty"`
}

// boardPolyomino returns the board cells as a sorted Polyomino
func (m *model) boardPolyomino() taocp.Polyomino {
	var po taocp.Polyomino
	for x := 0; x < m.nrows; x++ {
		for y := 0; y < m.ncols; y++ {
			if p := (taocp.Point{X: x, Y: y}); m.cells[p] {
				po = append(po, p)
			}
		}
	}
	return po
}

// designData returns the design in its saved form
func (m *model) designData() ([]byte, error) {
	d := designFile{
		Rows:  m.nrows,
		Cols:  m.ncols,
		Board: m.boardPolyomino().PairsString(),
	}
	for _, p := range m.selectedPieces() {
		d.Pieces = append(d.Pieces, p.name)
	}
	if len(m.fixed) > 0 {
		d.Fixed = make(map[string]string)
		for name, cells := range m.fixed {
			d.Fixed[name] = cells.PairsString()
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
	m.saved, _ = m.designData()
}

// dirty reports whether the design has changed since it was last saved or
// loaded
func (m *model) dirty() bool {
	data, err := m.designData()
	return err != nil || !bytes.Equal(data, m.saved)
}

func (m *model) save() error {
	data, err := m.designData()
	if err != nil {
		return err
	}
	if err := os.WriteFile(m.path, data, 0o644); err != nil {
		return err
	}
	m.saved = data
	return nil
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

	selected := make(map[string]bool)
	for _, name := range d.Pieces {
		if m.cat.byName[name] == nil {
			return fmt.Errorf("%s: unknown piece %q", m.path, name)
		}
		selected[name] = true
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

	m.nrows, m.ncols = d.Rows, d.Cols
	m.cells, m.selected, m.fixed = cells, selected, fixed
	m.boardIdx = -1
	m.cur = taocp.Point{}
	m.markSaved()
	return nil
}

// export writes the XCC problem for the current design in the YAML format read
// by `taocp xcc`, returning the path written
func (m *model) export() (string, error) {
	items, options, secondary, err := m.problem()
	if err != nil {
		return "", err
	}

	data, err := yaml.Marshal(taocp.NewExactCoverYaml(items, secondary, options))
	if err != nil {
		return "", err
	}

	path := strings.TrimSuffix(strings.TrimSuffix(m.path, ".yaml"), ".yml") + ".xcc.yaml"
	header := "--- # polytui export of " + m.path + "\n"
	return path, os.WriteFile(path, append([]byte(header), data...), 0o644)
}
