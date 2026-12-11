// polytui is an interactive terminal UI for designing polyomino packing
// problems: select a set of pieces, draw a board, optionally pre-place some
// pieces, then search for an exact covering using taocp.XCC (Algorithm C,
// §7.2.2.1 Dancing Links).
//
// Usage:
//
//	polytui [design.yaml]
//
// The design file is loaded at startup if it exists, and is the target of
// save (ctrl+s), reload (ctrl+o), and export to XCC YAML (ctrl+e). The board as
// displayed is exported to an SVG file next to it with ctrl+g.
package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"

	tea "github.com/charmbracelet/bubbletea"
)

const defaultDesignPath = "polytui.yaml"

func main() {
	path := defaultDesignPath
	switch len(os.Args) {
	case 1:
	case 2:
		path = os.Args[1]
	default:
		fmt.Fprintln(os.Stderr, "usage: polytui [design.yaml]")
		os.Exit(2)
	}

	m := newModel(newCatalog(), path)

	if err := m.load(); err == nil {
		m.setStatus("loaded " + path)
	} else if errors.Is(err, fs.ErrNotExist) {
		m.setStatus("new design; ctrl+s saves to " + path)
	} else {
		fmt.Fprintf(os.Stderr, "polytui: %v\n", err)
		os.Exit(1)
	}

	if _, err := tea.NewProgram(m, tea.WithAltScreen()).Run(); err != nil {
		fmt.Fprintf(os.Stderr, "polytui: %v\n", err)
		os.Exit(1)
	}
}
