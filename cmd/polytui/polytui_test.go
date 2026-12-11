package main

import (
	"encoding/xml"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/wallberg/sandbox-go/taocp"
	"gopkg.in/yaml.v2"
)

// press sends a sequence of keys to the model
func press(m *model, keys ...string) {
	for _, key := range keys {
		var msg tea.KeyMsg
		switch key {
		case " ":
			msg = tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}}
		case "enter":
			msg = tea.KeyMsg{Type: tea.KeyEnter}
		case "esc":
			msg = tea.KeyMsg{Type: tea.KeyEsc}
		case "tab":
			msg = tea.KeyMsg{Type: tea.KeyTab}
		case "down":
			msg = tea.KeyMsg{Type: tea.KeyDown}
		case "right":
			msg = tea.KeyMsg{Type: tea.KeyRight}
		default:
			msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)}
		}
		m.Update(msg)
	}
}

// waitDone feeds solver messages to the model until the search finishes
func waitDone(t *testing.T, m *model) {
	t.Helper()
	timeout := time.After(30 * time.Second)
	for m.solve.running {
		select {
		case msg, ok := <-m.solve.msgs:
			if !ok {
				t.Fatal("solver channel closed before done")
			}
			m.updateSolver(msg)
		case <-timeout:
			t.Fatalf("search did not finish: stats=%+v solutions=%d", m.solve.stats, len(m.solve.solutions))
		}
	}
}

// selectSet selects all pieces in a set via the Pieces screen
func selectSet(m *model, set string) {
	for i, row := range m.pieceRows() {
		if row.piece == nil && row.set == set {
			m.pcursor = i
			press(m, " ")
		}
	}
}

// namedBoard loads a named board via the Board screen
func namedBoard(t *testing.T, m *model, name string) {
	t.Helper()
	m.screen = screenBoard
	for range m.cat.boardNames {
		press(m, "n")
		if m.cat.boardNames[m.boardIdx] == name {
			return
		}
	}
	t.Fatalf("board %s not found", name)
}

func TestSolvePentominoes(t *testing.T) {
	m := newModel(newCatalog(), filepath.Join(t.TempDir(), "d.yaml"))

	selectSet(m, "5")
	if n := len(m.selectedPieces()); n != 12 {
		t.Fatalf("selected %d pieces; want 12", n)
	}
	namedBoard(t, m, "6x10")
	if len(m.cells) != 60 || m.nrows != 6 || m.ncols != 10 {
		t.Fatalf("board 6x10: got %d cells, %dx%d", len(m.cells), m.nrows, m.ncols)
	}

	// Default limit is 1
	press(m, "s")
	waitDone(t, m)
	if m.solve.err != nil || len(m.solve.solutions) != 1 {
		t.Fatalf("got err=%v, %d solutions; want 1 solution", m.solve.err, len(m.solve.solutions))
	}
	view := m.View()
	if !strings.Contains(view, "covering found") {
		t.Errorf("view missing 'covering found':\n%s", view)
	}

	// Outline view uses taocp.PolyominoSolutionString
	press(m, "o")
	if view := m.View(); !strings.Contains(view, "+---") {
		t.Errorf("outline view missing outline:\n%s", view)
	}

	// Limit 10
	press(m, "L", "enter")
	waitDone(t, m)
	if len(m.solve.solutions) != 10 {
		t.Errorf("limit 10: got %d solutions", len(m.solve.solutions))
	}
	press(m, "right", "right")
	if m.solve.idx != 2 {
		t.Errorf("solution index = %d; want 2", m.solve.idx)
	}
}

func TestAreaMismatch(t *testing.T) {
	m := newModel(newCatalog(), filepath.Join(t.TempDir(), "d.yaml"))
	selectSet(m, "5")
	namedBoard(t, m, "6x10")
	press(m, " ") // toggle off cell 00

	if !strings.Contains(m.summary(), "area mismatch") {
		t.Errorf("summary missing mismatch: %s", m.summary())
	}
	press(m, "s")
	if m.solve.running || m.solve.err == nil || !strings.Contains(m.solve.err.Error(), "no covering possible") {
		t.Errorf("got running=%v err=%v; want area error", m.solve.running, m.solve.err)
	}
}

func TestPlaceAndSolve(t *testing.T) {
	m := newModel(newCatalog(), filepath.Join(t.TempDir(), "d.yaml"))
	selectSet(m, "1")
	selectSet(m, "2")
	selectSet(m, "3")
	namedBoard(t, m, "3x3")

	// Fix the monomino A (first selected piece) at the center
	press(m, "down", "right", "p")
	if !m.placing {
		t.Fatal("not in placement mode")
	}
	press(m, "enter")
	if got := m.fixed["s1pA"]; len(got) != 1 || got[0] != (taocp.Point{X: 1, Y: 1}) {
		t.Fatalf("fixed s1pA = %v; want [11]", got)
	}
	// Placement advanced to the next piece; leave placement mode
	press(m, "esc")

	// The domino B can't overlap A
	press(m, "p")
	for m.placeable()[m.placeIdx].name != "s2pB" {
		press(m, "]")
	}
	if _, _, valid := m.ghost(); valid {
		t.Error("ghost overlapping a fixed piece should be invalid")
	}
	press(m, "esc")

	// Every covering keeps A in the middle
	m.solve.limit = 0
	press(m, "s")
	waitDone(t, m)
	if m.solve.err != nil || m.solve.stats.Solutions == 0 {
		t.Errorf("A at center: err=%v solutions=%d; want > 0", m.solve.err, m.solve.stats.Solutions)
	}
	for _, solution := range m.solve.solutions {
		for _, option := range solution {
			if option[0] == "s1pA" && option[1] != "11" {
				t.Errorf("solution places A at %v", option[1:])
			}
		}
	}

	// Move A to a corner
	m.screen = screenBoard
	press(m, "u")
	m.cur = taocp.Point{}
	press(m, "p", "enter", "esc")
	press(m, "s")
	waitDone(t, m)
	if m.solve.stats.Solutions == 0 {
		t.Error("A at corner: want solutions")
	}
	for _, solution := range m.solve.solutions {
		for _, option := range solution {
			if option[0] == "s1pA" && option[1] != "00" {
				t.Errorf("solution places A at %v", option[1:])
			}
		}
	}
}

func TestCancel(t *testing.T) {
	m := newModel(newCatalog(), filepath.Join(t.TempDir(), "d.yaml"))
	selectSet(m, "1")
	selectSet(m, "2")
	selectSet(m, "3")
	selectSet(m, "4")
	selectSet(m, "5")
	namedBoard(t, m, "5x18-1") // slow, per taocp/polyomino_test.go
	m.solve.limit = 0
	press(m, "s")
	if !m.solve.running {
		t.Fatalf("search not running: %v", m.solve.err)
	}
	time.Sleep(200 * time.Millisecond)
	press(m, "esc")
	waitDone(t, m)
	if !errors.Is(m.solve.err, taocp.ErrCancelled) {
		t.Errorf("err = %v; want ErrCancelled", m.solve.err)
	}
	if !strings.Contains(m.View(), "cancelled") {
		t.Error("view missing 'cancelled'")
	}

	// Superseding a running search doesn't leak or mix results
	press(m, "s")
	gen := m.solve.gen
	press(m, "s")
	if m.solve.gen != gen+1 || !m.solve.running {
		t.Fatalf("second search not started: gen=%d running=%v", m.solve.gen, m.solve.running)
	}
	time.Sleep(100 * time.Millisecond)
	press(m, "esc")
	waitDone(t, m)
	if !errors.Is(m.solve.err, taocp.ErrCancelled) {
		t.Errorf("err = %v; want ErrCancelled", m.solve.err)
	}
}

func TestSaveLoadExport(t *testing.T) {
	path := filepath.Join(t.TempDir(), "design.yaml")
	m := newModel(newCatalog(), path)
	selectSet(m, "5")
	namedBoard(t, m, "9x10-1")
	m.cur = taocp.Point{X: 0, Y: 1}
	press(m, "p", "enter", "esc")
	if len(m.fixed) != 1 {
		t.Fatalf("fixed = %v", m.fixed)
	}

	press(m, "ctrl+s")
	if _, err := m.save(); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), `board: 0[1-9] [1-8][0-9]`) {
		t.Errorf("saved design:\n%s", data)
	}

	m2 := newModel(newCatalog(), path)
	if err := m2.load(); err != nil {
		t.Fatal(err)
	}
	if m2.nrows != m.nrows || m2.ncols != m.ncols || len(m2.cells) != len(m.cells) ||
		len(m2.selectedPieces()) != 12 || len(m2.fixed) != 1 {
		t.Errorf("reloaded design differs: %dx%d cells=%d pieces=%d fixed=%v",
			m2.nrows, m2.ncols, len(m2.cells), len(m2.selectedPieces()), m2.fixed)
	}

	xccPath, _, err := m2.export()
	if err != nil {
		t.Fatal(err)
	}
	data, err = os.ReadFile(xccPath)
	if err != nil {
		t.Fatal(err)
	}
	var xc taocp.ExactCoverYaml
	if err := yaml.Unmarshal(data, &xc); err != nil {
		t.Fatal(err)
	}
	if len(xc.Items) != 12+89 {
		t.Errorf("exported %d items; want %d", len(xc.Items), 12+89)
	}

	// Bad designs are rejected and leave the model unchanged
	os.WriteFile(path, []byte("rows: 3\ncols: 3\nboard: '[0-2][0-2]'\npieces: [s9pQ]\n"), 0o644)
	if err := m2.load(); err == nil {
		t.Error("unknown piece: expected error")
	}
	if len(m2.cells) != len(m.cells) {
		t.Error("failed load changed the model")
	}
}

// pressCmd sends one key and returns the resulting command
func pressCmd(m *model, key string) tea.Cmd {
	var msg tea.KeyMsg
	switch key {
	case "esc":
		msg = tea.KeyMsg{Type: tea.KeyEsc}
	case "ctrl+o":
		msg = tea.KeyMsg{Type: tea.KeyCtrlO}
	case "ctrl+s":
		msg = tea.KeyMsg{Type: tea.KeyCtrlS}
	default:
		msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)}
	}
	_, cmd := m.Update(msg)
	return cmd
}

func isQuit(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	_, ok := cmd().(tea.QuitMsg)
	return ok
}

func TestConfirm(t *testing.T) {
	path := filepath.Join(t.TempDir(), "d.yaml")

	// A clean design quits immediately
	m := newModel(newCatalog(), path)
	if m.dirty() {
		t.Fatal("new model is dirty")
	}
	if cmd := pressCmd(m, "q"); !isQuit(cmd) || m.confirm != nil {
		t.Fatal("clean quit: want immediate quit")
	}

	// A dirty design asks first
	m = newModel(newCatalog(), path)
	selectSet(m, "5")
	if !m.dirty() || !strings.Contains(m.View(), "[modified]") {
		t.Fatal("want dirty design marked [modified]")
	}
	if cmd := pressCmd(m, "q"); isQuit(cmd) || m.confirm == nil {
		t.Fatal("dirty quit: want dialog")
	}
	if !strings.Contains(m.View(), "Quit without saving") {
		t.Errorf("view missing dialog:\n%s", m.View())
	}
	pressCmd(m, "x") // ignored
	if m.confirm == nil {
		t.Fatal("other keys should not close the dialog")
	}
	pressCmd(m, "n")
	if m.confirm != nil || len(m.selectedPieces()) != 12 {
		t.Fatal("cancel: want dialog closed, selection kept")
	}
	pressCmd(m, "q")
	if cmd := pressCmd(m, "y"); !isQuit(cmd) {
		t.Fatal("confirmed quit: want quit")
	}

	// Clearing pieces asks
	m = newModel(newCatalog(), path)
	selectSet(m, "5")
	pressCmd(m, "c")
	if m.confirm == nil {
		t.Fatal("clear pieces: want dialog")
	}
	pressCmd(m, "y")
	if len(m.selectedPieces()) != 0 {
		t.Fatal("clear pieces: not cleared")
	}

	// Saving makes the design clean again
	selectSet(m, "5")
	pressCmd(m, "ctrl+s")
	if m.dirty() || strings.Contains(m.View(), "[modified]") {
		t.Fatal("saved design is still dirty")
	}

	// Untouched named boards cycle without asking; edited ones ask
	namedBoard(t, m, "6x10")
	pressCmd(m, "n")
	if m.confirm != nil {
		t.Fatal("untouched named board: want no dialog")
	}
	namedBoard(t, m, "6x10")
	press(m, " ")
	pressCmd(m, "n")
	if m.confirm == nil {
		t.Fatal("edited board: want dialog")
	}
	pressCmd(m, "esc")
	if len(m.cells) != 59 {
		t.Fatalf("cancelled replace changed the board: %d cells", len(m.cells))
	}

	// Reload asks when dirty
	pressCmd(m, "ctrl+o")
	if m.confirm == nil {
		t.Fatal("dirty reload: want dialog")
	}
	pressCmd(m, "y")
	if len(m.cells) != 0 || m.dirty() {
		t.Fatalf("reload: %d cells, dirty=%v", len(m.cells), m.dirty())
	}

	// Clearing the board asks only when there is something to clear
	m.screen = screenBoard
	pressCmd(m, "c")
	if m.confirm != nil {
		t.Fatal("clear empty board: want no dialog")
	}
	namedBoard(t, m, "6x10")
	pressCmd(m, "c")
	if m.confirm == nil {
		t.Fatal("clear board: want dialog")
	}
	pressCmd(m, "y")
	if len(m.cells) != 0 {
		t.Fatal("clear board: not cleared")
	}
}

// pieceCursor moves the Pieces screen cursor to a piece, or a set header
func pieceCursor(t *testing.T, m *model, name string) {
	t.Helper()
	m.screen = screenPieces
	for i, row := range m.pieceRows() {
		if (row.piece != nil && row.piece.name == name) || (row.piece == nil && "set "+row.set == name) {
			m.pcursor = i
			return
		}
	}
	t.Fatalf("piece %s not found", name)
}

func TestCounts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "d.yaml")
	m := newModel(newCatalog(), path)

	// Count keys select the piece and clamp to 0 <= u <= v, 1 <= v
	pieceCursor(t, m, "s1pA")
	press(m, "-")
	if !m.selected["s1pA"] || m.count("s1pA") != [2]int{1, 1} {
		t.Fatalf("- at 1..1: selected=%v count=%v", m.selected["s1pA"], m.count("s1pA"))
	}
	press(m, "<", "<")
	if m.count("s1pA") != [2]int{0, 1} || !m.needsMCC() {
		t.Fatalf("<< : count=%v needsMCC=%v", m.count("s1pA"), m.needsMCC())
	}
	press(m, ">", ">", ">")
	if m.count("s1pA") != [2]int{3, 3} {
		t.Fatalf(">>> from 0..1: count=%v; want [3 3]", m.count("s1pA"))
	}
	press(m, "+", "-", "-", "-")
	if m.count("s1pA") != [2]int{1, 1} || m.needsMCC() || len(m.counts) != 0 {
		t.Fatalf("+--- from 3..3: count=%v counts=%v", m.count("s1pA"), m.counts)
	}

	// Four monominoes cover 2x2, using MCC
	press(m, "+", "+", "+", ">", ">", ">")
	if m.count("s1pA") != [2]int{4, 4} || !strings.Contains(m.View(), "×4") {
		t.Fatalf("count=%v; want [4 4] shown as ×4", m.count("s1pA"))
	}
	namedBoard(t, m, "2x2")
	if !strings.Contains(m.summary(), "areas match") {
		t.Errorf("summary: %s", m.summary())
	}
	m.solve.limit = 0
	press(m, "s")
	waitDone(t, m)
	if m.solve.algo != "MCC" || m.solve.err != nil || m.solve.stats.Solutions != 1 {
		t.Fatalf("2x2 by 4 monominoes: algo=%s err=%v solutions=%d", m.solve.algo, m.solve.err, m.solve.stats.Solutions)
	}
	press(m, "o")
	if view := m.View(); !strings.Contains(view, "MCC") || !strings.Contains(view, "+---") {
		t.Errorf("solve view:\n%s", view)
	}

	// Too few monominoes
	pieceCursor(t, m, "s1pA")
	press(m, "<", "-")
	if ok, text := m.areaCheck(); ok {
		t.Errorf("1..3 monominoes on 2x2: area check passed: %s", text)
	}

	// Set header: any subset of the pentominoes packs 6x10
	m = newModel(newCatalog(), path)
	pieceCursor(t, m, "set 5")
	press(m, "<")
	if n := len(m.selectedPieces()); n != 12 || m.count("s5pX") != [2]int{0, 1} {
		t.Fatalf("set header <: %d selected, X count %v", n, m.count("s5pX"))
	}
	namedBoard(t, m, "6x10")
	press(m, "s")
	waitDone(t, m)
	if m.solve.algo != "MCC" || m.solve.err != nil || len(m.solve.solutions) != 1 {
		t.Fatalf("pentominoes 0..1 on 6x10: algo=%s err=%v solutions=%d", m.solve.algo, m.solve.err, len(m.solve.solutions))
	}
}

func TestOptional(t *testing.T) {
	path := filepath.Join(t.TempDir(), "d.yaml")
	m := newModel(newCatalog(), path)

	// A domino on 2x2 with the top row optional: one packing, by XCC
	pieceCursor(t, m, "s2pB")
	press(m, " ")
	namedBoard(t, m, "2x2")
	m.cur = taocp.Point{}
	press(m, "o", "right", "o")
	if len(m.optional) != 2 || len(m.cells) != 4 {
		t.Fatalf("optional=%v cells=%d", m.optional, len(m.cells))
	}
	if !strings.Contains(m.summary(), "+2 optional") || !strings.Contains(m.View(), "∘") {
		t.Errorf("summary: %s", m.summary())
	}
	m.solve.limit = 0
	press(m, "s")
	waitDone(t, m)
	if m.solve.algo != "XCC" || m.solve.err != nil || m.solve.stats.Solutions != 1 {
		t.Fatalf("domino on 2x2 with optional top: algo=%s err=%v solutions=%d", m.solve.algo, m.solve.err, m.solve.stats.Solutions)
	}
	if view := m.View(); !strings.Contains(view, "∘") {
		t.Errorf("solution view missing uncovered optional cells:\n%s", view)
	}
	press(m, "o")
	if view := m.View(); !strings.Contains(view, ".") || !strings.Contains(view, "+---") {
		t.Errorf("outline view:\n%s", view)
	}

	// Toggling back makes the cell required; turning it off drops it
	m.screen = screenBoard
	press(m, "o")
	if m.optional[m.cur] || !m.cells[m.cur] {
		t.Error("o on an optional cell: want required")
	}
	press(m, "o", " ")
	if m.optional[m.cur] || m.cells[m.cur] {
		t.Error("space on an optional cell: want removed")
	}

	// Visual mode marks a rectangle optional
	press(m, "v", "down", "o")
	if !m.optional[taocp.Point{X: 0, Y: 1}] || !m.optional[taocp.Point{X: 1, Y: 1}] {
		t.Errorf("visual o: optional=%v", m.optional)
	}
}

func TestMultiSaveLoadExport(t *testing.T) {
	path := filepath.Join(t.TempDir(), "d.yaml")
	m := newModel(newCatalog(), path)
	pieceCursor(t, m, "s1pA")
	press(m, "+", "+", "+", ">", ">", ">")
	pieceCursor(t, m, "s2pB")
	press(m, "<")
	namedBoard(t, m, "2x2")
	m.cur = taocp.Point{X: 1, Y: 1}
	press(m, "o", "p", "enter", "esc")
	if _, ok := m.fixed["s1pA"]; !ok {
		t.Fatalf("fixed = %v", m.fixed)
	}

	if _, err := m.save(); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	for _, want := range []string{"optional: \"11\"", "s1pA: \"4\"", "s2pB: 0..1"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("saved design missing %q:\n%s", want, data)
		}
	}

	m2 := newModel(newCatalog(), path)
	if err := m2.load(); err != nil {
		t.Fatal(err)
	}
	if m2.count("s1pA") != [2]int{4, 4} || m2.count("s2pB") != [2]int{0, 1} ||
		len(m2.optional) != 1 || len(m2.fixed) != 1 || m2.dirty() {
		t.Errorf("reloaded: counts=%v optional=%v fixed=%v dirty=%v", m2.counts, m2.optional, m2.fixed, m2.dirty())
	}

	xPath, command, err := m2.export()
	if err != nil {
		t.Fatal(err)
	}
	if command != "mcc" || !strings.HasSuffix(xPath, ".mcc.yaml") {
		t.Errorf("export: %s %s", command, xPath)
	}
	data, _ = os.ReadFile(xPath)
	var xc taocp.ExactCoverYaml
	if err := yaml.Unmarshal(data, &xc); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(xc.Items, "s1pA{4,4}") || !slices.Contains(xc.Items, "s2pB{0,1}") ||
		!slices.Contains(xc.Items, "s1pA@") || !slices.Equal(xc.SItems, []string{"11"}) {
		t.Errorf("exported items %v sitems %v", xc.Items, xc.SItems)
	}

	// Invalid counts are rejected
	for _, bad := range []string{"2..1", "x", "0", "100"} {
		os.WriteFile(path, []byte("rows: 1\ncols: 1\nboard: '00'\npieces: [s1pA]\ncounts: {s1pA: '"+bad+"'}\n"), 0o644)
		if err := m2.load(); err == nil {
			t.Errorf("count %q: expected error", bad)
		}
	}
}

func TestSaveSolution(t *testing.T) {
	path := filepath.Join(t.TempDir(), "d.yaml")
	m := newModel(newCatalog(), path)
	selectSet(m, "5")
	namedBoard(t, m, "6x10")

	// Save the second of 10 solutions
	m.screen = screenSolve
	press(m, "L", "enter")
	waitDone(t, m)
	press(m, "right")
	viewed := m.solve.solutions[1]
	withSolution, err := m.save()
	if err != nil || !withSolution {
		t.Fatalf("save: withSolution=%v err=%v", withSolution, err)
	}
	if m.dirty() {
		t.Error("dirty after save")
	}

	var d designFile
	data, _ := os.ReadFile(path)
	if err := yaml.Unmarshal(data, &d); err != nil {
		t.Fatal(err)
	}
	if d.Solution == nil || len(d.Solution.Placements) != 12 {
		t.Fatalf("saved solution: %+v\n%s", d.Solution, data)
	}
	want, _ := taocp.PolyominoSolutionString(m.solve.items, viewed)
	if d.Solution.Outline != want {
		t.Errorf("saved outline:\n%s\nwant:\n%s", d.Solution.Outline, want)
	}

	// Reloading shows the saved solution
	m2 := newModel(newCatalog(), path)
	if err := m2.load(); err != nil {
		t.Fatal(err)
	}
	if !m2.solve.loaded || len(m2.solve.solutions) != 1 || m2.dirty() {
		t.Fatalf("reloaded: loaded=%v solutions=%d dirty=%v", m2.solve.loaded, len(m2.solve.solutions), m2.dirty())
	}
	m2.screen = screenSolve
	press(m2, "o")
	if view := m2.View(); !strings.Contains(view, "solution loaded") || !strings.Contains(view, want) {
		t.Errorf("reloaded view:\n%s", view)
	}

	// Saving again keeps it; once the design changes it is dropped
	if withSolution, _ := m2.save(); !withSolution {
		t.Error("resave: solution dropped")
	}
	data2, _ := os.ReadFile(path)
	if string(data2) != string(data) {
		t.Errorf("resave changed the file:\n%s\nwas:\n%s", data2, data)
	}
	m2.screen = screenBoard
	press(m2, " ")
	if withSolution, _ := m2.save(); withSolution {
		t.Error("changed design: solution saved")
	}
	data, _ = os.ReadFile(path)
	if strings.Contains(string(data), "solution:") {
		t.Errorf("changed design saved a solution:\n%s", data)
	}

	// Bad placements are rejected
	for _, bad := range []string{"s5pX [13]1 2[0-2]", "s4pE 0[0-3]", "s5pX 0[0-5]", "s5pX z[0-4]"} {
		os.WriteFile(path, []byte("rows: 6\ncols: 10\nboard: '[0-5][0-9]'\npieces: [s5pX]\nsolution:\n  placements: ['"+bad+"']\n"), 0o644)
		err := m2.load()
		if bad == "s5pX [13]1 2[0-2]" {
			if err != nil {
				t.Errorf("placement %q: %v", bad, err)
			}
		} else if err == nil {
			t.Errorf("placement %q: expected error", bad)
		}
	}
}

func TestSaveMultiSolution(t *testing.T) {
	path := filepath.Join(t.TempDir(), "d.yaml")
	m := newModel(newCatalog(), path)

	// Monomino x2 on 1x2 with one fixed: the "@" item is not saved
	pieceCursor(t, m, "s1pA")
	press(m, "+", ">")
	m.screen = screenBoard
	m.resize(1, 2)
	press(m, "a", "p", "enter", "esc")
	press(m, "s")
	waitDone(t, m)
	if m.solve.algo != "MCC" || len(m.solve.solutions) != 1 {
		t.Fatalf("algo=%s solutions=%d err=%v", m.solve.algo, len(m.solve.solutions), m.solve.err)
	}
	if _, err := m.save(); err != nil {
		t.Fatal(err)
	}
	var d designFile
	data, _ := os.ReadFile(path)
	yaml.Unmarshal(data, &d)
	if d.Solution == nil || !slices.Equal(d.Solution.Placements, []string{"s1pA 00", "s1pA 01"}) {
		t.Fatalf("saved solution:\n%s", data)
	}

	m2 := newModel(newCatalog(), path)
	if err := m2.load(); err != nil {
		t.Fatal(err)
	}
	if withSolution, _ := m2.save(); !withSolution {
		t.Error("reloaded MCC solution not resaved")
	}
}

func TestCursor(t *testing.T) {
	m := newModel(newCatalog(), filepath.Join(t.TempDir(), "d.yaml"))
	pieceCursor(t, m, "s2pB")
	press(m, " ")
	namedBoard(t, m, "2x2")

	// check that the only cursor is on a cell showing symbol, and that it
	// doesn't change the width of the grid
	check := func(name, symbol string) {
		t.Helper()
		view, _ := m.viewBoard()
		grid, _, _ := strings.Cut(view, "\n\n")
		if strings.Count(grid, cursorMark) != 1 || !strings.Contains(grid, symbol+cursorMark) {
			t.Errorf("%s: want one cursor %q in:\n%s", name, symbol+cursorMark, grid)
		}
		for _, line := range strings.Split(grid, "\n") {
			if w := lipgloss.Width(line); w != 2+2*m.ncols {
				t.Errorf("%s: line %q has width %d; want %d", name, line, w, 2+2*m.ncols)
			}
		}
	}

	m.cur = taocp.Point{}
	check("selected", "·")
	press(m, "o")
	check("optional", "∘")
	press(m, "v", "right")
	check("rectangle", "·")
	press(m, "esc")
	m.cur = taocp.Point{}
	press(m, " ")
	check("empty", " ")
	press(m, " ", "p")
	check("placing, fits", "B")
	m.cur = taocp.Point{X: 1, Y: 1}
	if _, _, valid := m.ghost(); valid {
		t.Fatal("domino fits at the corner")
	}
	check("placing, does not fit", "B")
	m.cur = taocp.Point{}
	press(m, "enter")
	if m.placing || len(m.fixed) != 1 {
		t.Fatalf("placing=%v fixed=%v", m.placing, m.fixed)
	}
	check("fixed piece", "B")

	// The cursors must not look like each other or like any piece
	board, place := boardCursorStyle.GetBackground(), placeCursorStyle.GetBackground()
	if board == place {
		t.Errorf("both cursors have background %v", board)
	}
	for _, c := range palette {
		if c := lipgloss.Color(c); c == board || c == place {
			t.Errorf("piece color %v is a cursor color", c)
		}
	}
}

// svgDoc is the content of an exported SVG file
type svgDoc struct {
	XMLName xml.Name `xml:"http://www.w3.org/2000/svg svg"`
	Cells   []struct {
		Fill string `xml:"fill,attr"`
	} `xml:"g>rect"`
	Text []string `xml:"g>text"`
	Path struct {
		D string `xml:"d,attr"`
	} `xml:"path"`
}

// fills counts the cells with a background color
func (d svgDoc) fills(color string) int {
	n := 0
	for _, cell := range d.Cells {
		if cell.Fill == color {
			n++
		}
	}
	return n
}

// symbols counts the text elements equal to s
func (d svgDoc) symbols(s string) int {
	n := 0
	for _, text := range d.Text {
		if text == s {
			n++
		}
	}
	return n
}

// exportedSVG presses ctrl+g and parses the file it should write
func exportedSVG(t *testing.T, m *model, name string) svgDoc {
	t.Helper()
	press(m, "ctrl+g")
	path := filepath.Join(filepath.Dir(m.path), name)
	if m.isErr || !strings.Contains(m.status, path) {
		t.Fatalf("status %q; want export to %s", m.status, path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc svgDoc
	if err := xml.Unmarshal(data, &doc); err != nil {
		t.Fatalf("%v:\n%s", err, data)
	}
	return doc
}

func TestExportSVG(t *testing.T) {
	m := newModel(newCatalog(), filepath.Join(t.TempDir(), "d.yaml"))

	press(m, "ctrl+g")
	if !m.isErr {
		t.Error("Pieces screen: expected an error")
	}
	for _, m.screen = range []screen{screenBoard, screenSolve} {
		press(m, "ctrl+g")
		if !m.isErr {
			t.Errorf("empty board on screen %d: expected an error", m.screen)
		}
	}

	// Two dominoes on 2x2, one of them fixed on the top row, with an extra
	// optional cell
	m.screen = screenPieces
	pieceCursor(t, m, "s2pB")
	press(m, " ", "+")
	namedBoard(t, m, "2x2")
	m.cur = taocp.Point{}
	press(m, "p")
	if _, cells, _ := m.ghost(); cells[0].X != cells[1].X {
		press(m, "o")
	}
	press(m, "enter", "esc", ">")
	m.cur = taocp.Point{X: 0, Y: 2}
	press(m, "o")

	piece := hexColor(m.cat.byName["s2pB"].color)
	on, opt := hexColor(onCellStyle.GetBackground()), hexColor(optCellStyle.GetBackground())

	for _, m.screen = range []screen{screenBoard, screenSolve} {
		doc := exportedSVG(t, m, "d.svg")
		if len(doc.Cells) != 5 || doc.fills(piece) != 2 || doc.fills(on) != 2 || doc.fills(opt) != 1 {
			t.Errorf("screen %d: cells %v", m.screen, doc.Cells)
		}
		if doc.symbols("B") != 2 || doc.symbols("·") != 2 || doc.symbols("∘") != 1 {
			t.Errorf("screen %d: text %q", m.screen, doc.Text)
		}
	}

	// Outline without a solution, on screen and exported
	press(m, "o")
	if view := m.View(); !strings.Contains(view, "+---") {
		t.Errorf("outline view without a solution:\n%s", view)
	}
	doc := exportedSVG(t, m, "d.outline.svg")
	if doc.symbols("B") != 2 || doc.symbols(".") != 3 || doc.Path.D == "" {
		t.Errorf("outline: path %q text %q", doc.Path.D, doc.Text)
	}

	// With a solution; the two copies of the domino are separated by a line
	press(m, "s")
	waitDone(t, m)
	if len(m.solve.solutions) != 1 {
		t.Fatalf("err=%v, %d solutions", m.solve.err, len(m.solve.solutions))
	}
	doc = exportedSVG(t, m, "d.solution-1.outline.svg")
	if doc.symbols("B") != 4 || doc.symbols(".") != 1 || !strings.Contains(doc.Path.D, "M4 28H76") {
		t.Errorf("solution outline: path %q text %q", doc.Path.D, doc.Text)
	}
	press(m, "o")
	doc = exportedSVG(t, m, "d.solution-1.svg")
	if doc.fills(piece) != 4 || doc.fills(opt) != 1 || doc.symbols("B") != 4 {
		t.Errorf("solution: cells %v text %q", doc.Cells, doc.Text)
	}
}

func TestHexColor(t *testing.T) {
	for color, want := range map[string]string{
		"0": "#000000", "16": "#000000", "203": "#ff5f5f", "231": "#ffffff", "238": "#444444", "255": "#eeeeee",
	} {
		if got := hexColor(lipgloss.Color(color)); got != want {
			t.Errorf("hexColor(%s) = %s; want %s", color, got, want)
		}
	}
}
