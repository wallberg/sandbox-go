package taocp

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func TestParsePlacementPairs(t *testing.T) {

	cases := []struct {
		s     string    // string to parse
		pairs Polyomino // sorted pairs
		err   bool      // true if error is expected
	}{
		{
			"[14-7]2 5[0-3]",
			Polyomino{
				Point{X: 1, Y: 2}, Point{X: 4, Y: 2}, Point{X: 5, Y: 0},
				Point{X: 5, Y: 1}, Point{X: 5, Y: 2}, Point{X: 5, Y: 3},
				Point{X: 6, Y: 2}, Point{X: 7, Y: 2},
			},
			false,
		},
		{
			"[0-2][a-c]",
			Polyomino{
				Point{X: 0, Y: 10}, Point{X: 0, Y: 11}, Point{X: 0, Y: 12},
				Point{X: 1, Y: 10}, Point{X: 1, Y: 11}, Point{X: 1, Y: 12},
				Point{X: 2, Y: 10}, Point{X: 2, Y: 11}, Point{X: 2, Y: 12},
			},
			false,
		},
		{
			"",
			nil,
			true,
		},
		{
			"x",
			nil,
			true,
		},
	}

	for _, c := range cases {
		pairs, err := ParsePlacementPairs(c.s)

		if (err != nil) != c.err {
			t.Errorf("(err != nil) = %v; want %v", err != nil, c.err)
		}

		if !reflect.DeepEqual(c.pairs, pairs) {
			t.Errorf("pairs = %v; want %v", pairs, c.pairs)
		}
	}
}

func TestParsePoint(t *testing.T) {

	cases := []struct {
		s     string // string to parse
		point Point  // parsed point
		err   bool   // true if error is expected
	}{
		{"00", Point{X: 0, Y: 0}, false},
		{"0a", Point{X: 0, Y: 10}, false},
		{"Z9", Point{X: 61, Y: 9}, false},
		{"0", Point{}, true},
		{"000", Point{}, true},
		{"0-", Point{}, true},
		{"s5pP", Point{}, true},
	}

	for _, c := range cases {
		point, err := ParsePoint(c.s)

		if (err != nil) != c.err {
			t.Errorf("ParsePoint(%q): (err != nil) = %v; want %v", c.s, err != nil, c.err)
		}

		if point != c.point {
			t.Errorf("ParsePoint(%q) = %v; want %v", c.s, point, c.point)
		}
	}
}

func TestPolyominoSolutionCompactString(t *testing.T) {

	items, options, sitems := Polyominoes([]string{"2", "3"}, "3x3-1")

	// Hand-built solution; the board has no cell 00
	solution := [][]string{
		{"s2pB", "01", "02"},
		{"s3pC", "10", "11", "12"},
		{"s3pD", "20", "21"},
	}
	got, err := PolyominoSolutionCompactString(items, solution)
	if err != nil {
		t.Fatalf("PolyominoSolutionCompactString: unexpected error: %v", err)
	}
	want := " BB\nCCC\nDD."
	if got != want {
		t.Errorf("PolyominoSolutionCompactString =\n%s\nwant\n%s", got, want)
	}

	// Point outside the board
	_, err = PolyominoSolutionCompactString(items, [][]string{{"s2pB", "33", "34"}})
	if err == nil {
		t.Errorf("PolyominoSolutionCompactString: expected error for point outside the board")
	}

	// Solver solutions fully cover the board
	count := 0
	stats := &ExactCoverStats{}
	for solution := range ExactCover(items, options, sitems, stats) {
		got, err := PolyominoSolutionCompactString(items, solution)
		if err != nil {
			t.Fatalf("PolyominoSolutionCompactString: unexpected error: %v", err)
		}
		lines := strings.Split(got, "\n")
		if len(lines) != 3 || lines[0][0] != ' ' || strings.ContainsAny(got, ".?") {
			t.Errorf("PolyominoSolutionCompactString =\n%s\nnot a full 3x3-1 board", got)
		}
		count++
	}
	if count != 4 {
		t.Errorf("Found %d solutions; want 4", count)
	}
}

func TestPolyominoSolutionString(t *testing.T) {

	cases := []struct {
		shapes   []string   // names of the piece shapes
		board    string     // name of the board shape
		solution [][]string // solution to render
		want     string     // expected rendering
	}{
		{
			// Single shape: no interior edges
			[]string{"4"}, "2x2",
			[][]string{{"s4pH", "00", "01", "10", "11"}},
			"+---+---+\n" +
				"| H   H |\n" +
				"+       +\n" +
				"| H   H |\n" +
				"+---+---+",
		},
		{
			// Missing cell 00 and an uncovered cell 22
			[]string{"2", "3"}, "3x3-1",
			[][]string{
				{"s2pB", "01", "02"},
				{"s3pC", "10", "11", "12"},
				{"s3pD", "20", "21"},
			},
			"    +---+---+\n" +
				"    | B   B |\n" +
				"+---+---+---+\n" +
				"| C   C   C |\n" +
				"+---+---+---+\n" +
				"| D   D | . |\n" +
				"+---+---+---+",
		},
	}

	for _, c := range cases {
		items, _, _ := Polyominoes(c.shapes, c.board)
		got, err := PolyominoSolutionString(items, c.solution)
		if err != nil {
			t.Fatalf("PolyominoSolutionString: unexpected error: %v", err)
		}
		if got != c.want {
			t.Errorf("PolyominoSolutionString =\n%s\nwant\n%s", got, c.want)
		}
	}
}

func TestBasePlacements(t *testing.T) {

	cases := []struct {
		first      Polyomino
		placements []Polyomino
		transform  bool
	}{
		{
			Polyomino{Point{X: 1, Y: 0}},
			[]Polyomino{{Point{X: 0, Y: 0}}},
			true,
		},
		{
			Polyomino{Point{X: 0, Y: 1}, Point{X: 0, Y: 2}, Point{X: 0, Y: 3}},
			[]Polyomino{
				{Point{X: 0, Y: 0}, Point{X: 0, Y: 1}, Point{X: 0, Y: 2}},
				{Point{X: 0, Y: 0}, Point{X: 1, Y: 0}, Point{X: 2, Y: 0}},
			},
			true,
		},
		{
			Polyomino{Point{X: 0, Y: 1}, Point{X: 0, Y: 2}, Point{X: 0, Y: 3}},
			[]Polyomino{
				{Point{X: 0, Y: 0}, Point{X: 0, Y: 1}, Point{X: 0, Y: 2}},
			},
			false,
		},
		{
			Polyomino{Point{X: 0, Y: 0}, Point{X: 0, Y: 1}, Point{X: 0, Y: 2}, Point{X: 1, Y: 0}},
			[]Polyomino{
				{Point{X: 0, Y: 0}, Point{X: 0, Y: 1}, Point{X: 0, Y: 2}, Point{X: 1, Y: 0}},
				{Point{X: 0, Y: 0}, Point{X: 0, Y: 1}, Point{X: 0, Y: 2}, Point{X: 1, Y: 2}},
				{Point{X: 0, Y: 0}, Point{X: 0, Y: 1}, Point{X: 1, Y: 0}, Point{X: 2, Y: 0}},
				{Point{X: 0, Y: 0}, Point{X: 0, Y: 1}, Point{X: 1, Y: 1}, Point{X: 2, Y: 1}},
				{Point{X: 0, Y: 0}, Point{X: 1, Y: 0}, Point{X: 1, Y: 1}, Point{X: 1, Y: 2}},
				{Point{X: 0, Y: 0}, Point{X: 1, Y: 0}, Point{X: 2, Y: 0}, Point{X: 2, Y: 1}},
				{Point{X: 0, Y: 1}, Point{X: 1, Y: 1}, Point{X: 2, Y: 0}, Point{X: 2, Y: 1}},
				{Point{X: 0, Y: 2}, Point{X: 1, Y: 0}, Point{X: 1, Y: 1}, Point{X: 1, Y: 2}},
			},
			true,
		},
	}

	for _, c := range cases {
		placements := BasePlacements(c.first, c.transform)

		if !reflect.DeepEqual(placements, c.placements) {
			fmt.Println(placements)
			fmt.Println(c.placements)
			t.Errorf("placements = %v; want %v", placements, c.placements)
		}
	}
}

func TestLoadPolyominoes(t *testing.T) {

	sets := LoadPolyominoes()

	cases := []struct {
		name  string // name of the set
		count int    // number of shapes in the set
	}{
		{"1", 1},
		{"2", 1},
		{"3", 2},
		{"4", 5},
		{"5", 12},
	}

	for _, c := range cases {
		if set, ok := sets.PieceSets[c.name]; !ok {
			t.Errorf("Did not find set name='%s'", c.name)
		} else {
			if len(set) != c.count {
				t.Errorf("Set '%s' has %d shapes; want %d",
					c.name, len(set), c.count)
			}
		}
	}
}

func TestPolyominoes(t *testing.T) {
	cases := []struct {
		shapes []string // names of the piece shapes
		board  string   // name of the board shape
		count  int      // number of expected results
	}{
		{[]string{"5"}, "3x20", 8},
		{[]string{"1"}, "1x1", 1},
		{[]string{"2"}, "1x1", 0},
		{[]string{"1", "2"}, "2x2", 0},
		{[]string{"1", "2"}, "2x2-1", 2},
		{[]string{"2", "3"}, "2x3", 0},
		{[]string{"1", "2", "3"}, "3x3", 48},
		{[]string{"2", "3"}, "3x3-1", 4},
		{[]string{"1", "2", "3", "4"}, "5x6-1", 100593}, // tautology
		// {[]string{"4", "5"}, "8x8", 0},                   // too slow
		// {[]string{"1", "2", "3", "4", "5"}, "5x18-1", 0}, // too slow
	}

	for _, c := range cases {
		items, options, sitems := Polyominoes(c.shapes, c.board)

		// if true /*c.board == "8x8"*/ {
		// 	fmt.Println(items)
		// 	for _, option := range options {
		// 		fmt.Println(option)
		// 	}
		// }

		// Generate solutions
		count := 0
		if len(options) > 0 {
			stats := &ExactCoverStats{Debug: false, Progress: true, Delta: 10000000}
			for range ExactCover(items, options, sitems, stats) {
				count++
			}
		}

		if count != c.count {
			t.Errorf("Found %d solutions for shape sets=%v, board=%s; want %d", count, c.shapes, c.board, c.count)
		}
	}
}

func TestPolyominoPacking(t *testing.T) {
	cases := []struct {
		x                int
		y                int
		n                int
		includeStraight  bool
		includeNonConvex bool
		count            int
	}{
		{2, 3, 2, true, true, 7},
		{2, 3, 2, false, true, 0},
		{3, 3, 5, true, false, 41},
		{3, 3, 3, false, true, 16},
		{4, 4, 4, false, true, 105},
		{5, 5, 5, false, true, 561},
		{6, 6, 6, false, true, 2804},
		{7, 7, 7, false, true, 13602},
	}

	for _, c := range cases {
		pos := PolyominoPacking(c.x, c.y, c.n, c.includeStraight,
			c.includeNonConvex)

		count := len(pos)
		if count != c.count {
			t.Errorf("Got %d shapes for PolyominoPacking(%d,%d,%d,%t,%t); want %d",
				count, c.x, c.y, c.n, c.includeStraight, c.includeNonConvex,
				c.count)
		}
	}
}

func TestPolyominoXC(t *testing.T) {
	// These tests verify Exercise 7.2.2.1-62
	cases := []struct {
		n     int
		count int
	}{
		{3, 0},
		{4, 33},
		{5, 2082},
		// {6, 320098},    // too slow (10s)
		// {7, 132418528}, // too slow (9h)
	}

	for _, c := range cases {
		name := fmt.Sprintf("p=%v", c.n)

		t.Run(name, func(t *testing.T) {
			t.Parallel()

			board := make(Polyomino, 0)
			for x := 0; x < c.n; x++ {
				for y := 0; y < c.n; y++ {
					board = append(board, Point{X: x, Y: y})
				}
			}

			shapes := PolyominoPacking(c.n, c.n, c.n, false, true)

			items, options := PolyominoXC(board, shapes)

			count := 0
			for _, err := range XCC(items, options, []string{}, nil, nil) {
				if err != nil {
					t.Errorf("Error in XCC: %v", err)
					break
				}
				count++
			}

			if count != c.count {
				t.Errorf("Got %d solutions for n=%d; want %d",
					count, c.n, c.count)
			}
		})
	}

	// These tests verify Exercise 7.2.2.1-68a
	cases2 := []struct {
		n          int
		placements int
		count      int
	}{
		{1, 1, 1},
		{2, 4, 2},
		{3, 22, 10},
		{4, 113, 117},
		{5, 523, 2908},
		{6, 2196, 162616},
		// {7, 8438, 18187302}, // too slow (30m)
	}

	for _, c := range cases2 {
		name := fmt.Sprintf("n=%v, placements=%v", c.n, c.placements)

		t.Run(name, func(t *testing.T) {
			t.Parallel()

			board := make(Polyomino, 0)
			for x := 0; x < c.n; x++ {
				for y := 0; y < c.n; y++ {
					board = append(board, Point{X: x, Y: y})
				}
			}

			shapes := PolyominoPacking(c.n, c.n, c.n, true, false)
			items, options := PolyominoXC(board, shapes)

			if len(options) != c.placements {
				t.Errorf("Got %d placements for n=%d; want %d", len(options), c.n,
					c.placements)
			}

			count := 0
			// stats := &ExactCoverStats{Progress: true, Delta: 100000000}
			for _, err := range XCC(items, options, []string{}, nil, nil) {
				if err != nil {
					t.Errorf("Error in XCC: %v", err)
					break
				}

				count++
			}

			if count != c.count {
				t.Errorf("Got %d solutions for n=%d; want %d",
					count, c.n, c.count)
			}
		})
	}

}

func TestPolyominoFill(t *testing.T) {
	cases := []struct {
		board      Polyomino
		shapes     []Polyomino
		boardWant  Polyomino
		shapesWant []Polyomino
	}{
		{
			Polyomino{Point{1, 1}, Point{1, 2}, Point{1, 3}, Point{2, 3},
				Point{2, 2}, Point{2, 1}, Point{3, 1}, Point{3, 2}},
			[]Polyomino{
				{Point{0, 0}, Point{0, 1}},
				{Point{1, 0}, Point{1, 1}},
				{Point{1, 1}, Point{2, 1}},
			},
			Polyomino{Point{0, 0}, Point{0, 1}, Point{0, 2}, Point{1, 0},
				Point{1, 1}, Point{1, 2}, Point{2, 0}, Point{2, 1}},
			[]Polyomino{
				{Point{0, 0}, Point{0, 1}},
				{Point{0, 1}, Point{0, 2}},
				{Point{1, 0}, Point{1, 1}},
				{Point{1, 1}, Point{1, 2}},
				{Point{2, 0}, Point{2, 1}},
				{Point{0, 0}, Point{1, 0}},
				{Point{0, 1}, Point{1, 1}},
				{Point{0, 2}, Point{1, 2}},
				{Point{1, 0}, Point{2, 0}},
				{Point{1, 1}, Point{2, 1}},
			},
		},
	}

	for _, c := range cases {
		boardGot, shapesGot := PolyominoFill(c.board, c.shapes)

		if !reflect.DeepEqual(boardGot, c.boardWant) {
			t.Errorf("Got board %v; want %v", boardGot, c.boardWant)
		}

		if !reflect.DeepEqual(shapesGot, c.shapesWant) {
			t.Errorf("Got shapes %v; want %v", shapesGot, c.shapesWant)
		}
	}

	// This test verifies Exercise 7.2.2.1-68b
	cases2 := []struct {
		x              int
		y              int
		n              int
		allowNonConvex bool
		placements     int
		count          int
	}{
		// {4, 4, 9, false, 12097, 8113709}, // slow (80m)
	}

	for _, c := range cases2 {

		// the board
		board := make(Polyomino, 0)
		for x := 0; x < c.n; x++ {
			for y := 0; y < c.n; y++ {
				board = append(board, Point{X: x, Y: y})
			}
		}

		// Generate the shapes
		shapes := PolyominoPacking(c.x, c.y, c.n, true, c.allowNonConvex)

		// Fill the board with all possible shape placements
		board, shapes = PolyominoFill(board, shapes)

		// Generate items and options for XC solving
		items, options := PolyominoXC(board, shapes)

		if len(options) != c.placements {
			t.Errorf("Got %d placements; want %d", len(options), c.placements)
		}

		// Solve using XC
		count := 0
		// stats := &ExactCoverStats{Progress: true, Delta: 100000000}
		for _, err := range XCC(items, options, []string{}, nil, nil) {
			if err != nil {
				t.Errorf("Error in XCC: %v", err)
				break
			}
			count++
		}

		if count != c.count {
			t.Errorf("Got %d solutions; want %d", count, c.count)

		}
	}
}

// polyominoPieces collects the PolyominoPiece list for the named piece sets
func polyominoPieces(shapeSetNames ...string) (pieces []PolyominoPiece) {
	for _, setName := range shapeSetNames {
		for shapeName, shape := range PolyominoSets.PieceSets[setName] {
			pieces = append(pieces, PolyominoPiece{
				Name:       fmt.Sprintf("s%sp%s", setName, shapeName),
				Placements: shape.Placements,
			})
		}
	}
	return pieces
}

// countXCC counts the solutions of an XCC problem, failing on error
func countXCC(t *testing.T, items []string, options [][]string, secondary []string) (count int) {
	t.Helper()
	for _, err := range XCC(items, options, secondary, nil, nil) {
		if err != nil {
			t.Fatalf("XCC: unexpected error: %v", err)
		}
		count++
	}
	return count
}

func TestPolyominoProblem(t *testing.T) {

	board := PolyominoSets.Boards["3x3"].Placements[0]

	// Same solution count as the named-board equivalent
	items, options, secondary, err := PolyominoProblem(board, polyominoPieces("1", "2", "3"))
	if err != nil {
		t.Fatalf("PolyominoProblem: unexpected error: %v", err)
	}
	if got := countXCC(t, items, options, secondary); got != 48 {
		t.Errorf("3x3 with sets 1,2,3: got %d solutions; want 48", got)
	}

	// A board away from the origin has the same solutions
	shifted := make(Polyomino, len(board))
	for i, point := range board {
		shifted[i] = Point{X: point.X + 2, Y: point.Y + 3}
	}
	items, options, secondary, err = PolyominoProblem(shifted, polyominoPieces("1", "2", "3"))
	if err != nil {
		t.Fatalf("PolyominoProblem: unexpected error: %v", err)
	}
	if got := countXCC(t, items, options, secondary); got != 48 {
		t.Errorf("shifted 3x3 with sets 1,2,3: got %d solutions; want 48", got)
	}

	// Fixing the monomino at 00 keeps exactly the solutions with A at 00
	want := 0
	for solution := range XCC(items, options, secondary, nil, nil) {
		for _, option := range solution {
			if option[0] == "s1pA" && option[1] == "23" {
				want++
			}
		}
	}
	pieces := polyominoPieces("1", "2", "3")
	for i := range pieces {
		if pieces[i].Name == "s1pA" {
			pieces[i].Fixed = Polyomino{{X: 2, Y: 3}}
		}
	}
	items, options, secondary, err = PolyominoProblem(shifted, pieces)
	if err != nil {
		t.Fatalf("PolyominoProblem: unexpected error: %v", err)
	}
	if got := countXCC(t, items, options, secondary); got != want || want == 0 {
		t.Errorf("fixed monomino: got %d solutions; want %d (> 0)", got, want)
	}

	// Errors
	pieces[0].Fixed = Polyomino{{X: 9, Y: 9}}
	pieces[0].Name = "s1pA"
	if _, _, _, err := PolyominoProblem(shifted, pieces[:1]); err == nil {
		t.Error("fixed point off the board: expected error")
	}
	if _, _, _, err := PolyominoProblem(Polyomino{{X: 62, Y: 0}}, nil); err == nil {
		t.Error("board point out of range: expected error")
	}
}

func TestPolyominoPairsString(t *testing.T) {

	cases := []struct {
		s    string // pair string to parse
		want string // canonical pair string
	}{
		{"00", "00"},
		{"0[01]", "0[01]"},
		{"0[1-9] [1-8][0-9]", "0[1-9] [1-8][0-9]"},
		{"0[1-8] [1-4][0-8] [0-4][a-i]", "0[1-8a-i] [1-4][0-8a-i]"},
		{"00 02 1[012]", "0[02] 1[0-2]"},
		{"10 [012]1 02", "0[12] 1[01] 21"},
		{"[0-2][0-j]", "[0-2][0-j]"},
	}

	for _, c := range cases {
		po, err := ParsePlacementPairs(c.s)
		if err != nil {
			t.Fatalf("ParsePlacementPairs(%q): unexpected error: %v", c.s, err)
		}
		got := po.PairsString()
		if got != c.want {
			t.Errorf("PairsString(%q) = %q; want %q", c.s, got, c.want)
		}

		// Round trip
		back, err := ParsePlacementPairs(got)
		if err != nil {
			t.Fatalf("ParsePlacementPairs(%q): unexpected error: %v", got, err)
		}
		if !reflect.DeepEqual(back, po) {
			t.Errorf("round trip of %q: got %v; want %v", c.s, back, po)
		}
	}
}

// countMCC counts the solutions of an MCC problem, failing on error
func countMCC(t *testing.T, items []string, mults [][2]int, options [][]string, secondary []string) (count int) {
	t.Helper()
	for _, err := range MCC(items, mults, options, secondary, nil) {
		if err != nil {
			t.Fatalf("MCC: unexpected error: %v", err)
		}
		count++
	}
	return count
}

func TestPolyominoMultiProblem(t *testing.T) {

	monomino := polyominoPieces("1")[0]
	domino := polyominoPieces("2")[0]
	row := func(n int) (board Polyomino) {
		for y := range n {
			board = append(board, Point{X: 0, Y: y})
		}
		return board
	}

	// Four copies of the monomino cover 2x2 in exactly one way
	piece := monomino
	piece.Count = [2]int{4, 4}
	items, mults, options, secondary, err := PolyominoMultiProblem(PolyominoSets.Boards["2x2"].Placements[0], nil, []PolyominoPiece{piece})
	if err != nil {
		t.Fatal(err)
	}
	if got := countMCC(t, items, mults, options, secondary); got != 1 {
		t.Errorf("4 monominoes on 2x2: got %d solutions; want 1", got)
	}

	// Optional cells are secondary items, so XCC can pack
	for _, c := range []struct {
		optional Pointset
		want     int
	}{
		{Pointset{{X: 0, Y: 0}: true}, 1},
		{Pointset{{X: 0, Y: 0}: true, {X: 0, Y: 2}: true}, 2},
	} {
		items, mults, options, secondary, err := PolyominoMultiProblem(row(3), c.optional, []PolyominoPiece{domino})
		if err != nil {
			t.Fatal(err)
		}
		if len(secondary) != len(c.optional) || len(items) != len(mults) {
			t.Errorf("optional %v: items %v mults %v secondary %v", c.optional, items, mults, secondary)
		}
		if got := countXCC(t, items, options, secondary); got != c.want {
			t.Errorf("domino on 1x3, optional %v: got %d solutions; want %d", c.optional, got, c.want)
		}
		if got := countMCC(t, items, mults, options, secondary); got != c.want {
			t.Errorf("domino on 1x3 (MCC), optional %v: got %d solutions; want %d", c.optional, got, c.want)
		}
	}

	// A fixed copy is forced by the "<name>@" item; the other copies are free
	piece = monomino
	piece.Count = [2]int{2, 2}
	piece.Fixed = Polyomino{{X: 0, Y: 0}}
	items, mults, options, secondary, err = PolyominoMultiProblem(row(2), nil, []PolyominoPiece{piece})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(items, []string{"s1pA", "s1pA@", "00", "01"}) {
		t.Errorf("fixed with count: items %v", items)
	}
	var solutions [][][]string
	for solution, err := range MCC(items, mults, options, secondary, nil) {
		if err != nil {
			t.Fatal(err)
		}
		solutions = append(solutions, solution)
	}
	if len(solutions) != 1 {
		t.Fatalf("fixed monomino x2 on 1x2: got %d solutions; want 1", len(solutions))
	}
	if s, err := PolyominoSolutionCompactString(items, solutions[0]); err != nil || s != "AA" {
		t.Errorf("fixed monomino x2: got %q, %v; want \"AA\"", s, err)
	}

	// Too few copies to cover the board
	piece.Count = [2]int{1, 2}
	items, mults, options, secondary, _ = PolyominoMultiProblem(row(3), nil, []PolyominoPiece{piece})
	if got := countMCC(t, items, mults, options, secondary); got != 0 {
		t.Errorf("at most 2 monominoes on 1x3: got %d solutions; want 0", got)
	}

	// Uncovered optional cells are drawn as '.'
	items, _, options, secondary, _ = PolyominoMultiProblem(row(3), Pointset{{X: 0, Y: 0}: true}, []PolyominoPiece{domino})
	for solution := range XCC(items, options, secondary, nil, nil) {
		if s, err := PolyominoSolutionCompactString(append(items, secondary...), solution); err != nil || s != ".BB" {
			t.Errorf("domino with optional cell: got %q, %v; want \".BB\"", s, err)
		}
	}

	// Any subset of the pentominoes; 6x10 needs all of them
	pieces := polyominoPieces("5")
	for i := range pieces {
		pieces[i].Count = [2]int{0, 1}
	}
	items, mults, options, secondary, err = PolyominoMultiProblem(PolyominoSets.Boards["6x10"].Placements[0], nil, pieces)
	if err != nil {
		t.Fatal(err)
	}
	for solution, err := range MCC(items, mults, options, secondary, nil) {
		if err != nil {
			t.Fatal(err)
		}
		if len(solution) != 12 {
			t.Errorf("pentominoes 0..1 on 6x10: solution uses %d pieces; want 12", len(solution))
		}
		break
	}

	// Invalid counts and PolyominoProblem with counts are errors
	piece = monomino
	piece.Count = [2]int{2, 1}
	if _, _, _, _, err := PolyominoMultiProblem(row(2), nil, []PolyominoPiece{piece}); err == nil {
		t.Error("count {2, 1}: expected error")
	}
	piece.Count = [2]int{0, 1}
	if _, _, _, err := PolyominoProblem(row(2), []PolyominoPiece{piece}); err == nil {
		t.Error("PolyominoProblem with count: expected error")
	}
}
