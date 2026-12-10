package main

import (
	"bytes"
	"fmt"
	"io"
	"log"
	"os"
	"strings"
	"time"

	"github.com/wallberg/sandbox-go/taocp"
	"gopkg.in/yaml.v2"
)

// initialize this command by adding it to the parser
func init() {
	var command xccCommand

	_, err := parser.AddCommand("xcc",
		"Exact Cover w/ Colors (XCC)",
		`Solve Exact Cover w/ Colors (XCC) problems using taocp.XCC
Uses YAML for input and output`,
		&command,
	)
	if err != nil {
		log.Fatalf("Error adding xcc command: %v", err)
	}
}

type xccCommand struct {
	Input            string `short:"i" long:"input" description:"Input YAML" default:"-"`
	Output           string `short:"o" long:"output" description:"Output YAML" default:"-"`
	Verbosity        int    `short:"v" long:"verbosity" description:"Verbosity level" default:"1"`
	Delta            int    `short:"d" long:"delta" description:"Display progress ~Delta nodes (Verbosity > 0)" default:"100000000"`
	Compact          bool   `short:"c" long:"compact" description:"Output solutions in compact format, one per line"`
	Minimax          bool   `short:"m" long:"minimax" description:"Return minimax solutions (multiple)"`
	MinimaxSingle    bool   `short:"s" long:"minimax-single" description:"Return minimax solutions (single)"`
	Exercise83       bool   `short:"e" long:"exercise83" description:"Use the curious extension of Exercise 7.2.2.1-83"`
	DisableSharp     bool   `short:"p" long:"disable-sharp" description:"Disable use of the sharp preference heuristic"`
	Limit            int    `short:"l" long:"limit" description:"Halt after this number of solutions found" default:"0"`
	Polyomino        bool   `short:"y" long:"polyomino" description:"Display solutions as polyomino outlines on a 2D board (input from 'po xc')"`
	PolyominoCompact bool   `short:"Y" long:"polyomino-compact" description:"Display solutions as a polyomino letter grid on a 2D board (input from 'po xc')"`
}

func (command xccCommand) Execute(args []string) error {
	var err error

	// Validate Minimax options
	if command.Minimax && command.MinimaxSingle {
		return fmt.Errorf("please select only one of --minimax, --minimax-single")
	}

	// Validate Polyomino options
	if command.Polyomino && command.PolyominoCompact {
		return fmt.Errorf("please select only one of --polyomino, --polyomino-compact")
	}

	// Open input file for reading
	var input *os.File
	if command.Input == "-" {
		input = os.Stdin
	} else {
		if input, err = os.Open(command.Input); err != nil {
			return err
		}
	}
	defer input.Close()

	// Read the input
	buf := bytes.NewBuffer(nil)
	if _, err := io.Copy(buf, input); err != nil {
		return err
	}

	// Deserialize from YAML
	var xcYaml taocp.ExactCoverYaml
	err = yaml.Unmarshal(buf.Bytes(), &xcYaml)
	if err != nil {
		return err
	}
	options := make([][]string, len(xcYaml.Options))
	for i, option := range xcYaml.Options {
		options[i] = strings.Split(option, " ")
	}

	// Open output file for writing
	var output *os.File
	if command.Output == "-" {
		output = os.Stdout
	} else {
		if output, err = os.Create(command.Output); err != nil {
			return err
		}
	}
	defer output.Close()

	// Solve
	stats := &taocp.ExactCoverStats{
		Debug:     command.Verbosity > 1,
		Progress:  command.Verbosity > 0,
		Verbosity: command.Verbosity - 2,
		Delta:     command.Delta,
	}

	// XCC processing options
	xccOptions := &taocp.XCCOptions{
		Minimax:               command.Minimax || command.MinimaxSingle,
		MinimaxSingle:         command.MinimaxSingle,
		Exercise83:            command.Exercise83,
		EnableSharpPreference: !command.DisableSharp,
	}

	start := time.Now()
	defer func() {
		stop := time.Now()
		elapsed := stop.Sub(start)
		log.Printf("Elapsed Time: %v", elapsed)
	}()

	if !command.Compact {
		output.WriteString("solutions:\n")
	}
	for solution, err := range taocp.XCC(xcYaml.Items, options, xcYaml.SItems, stats, xccOptions) {

		if err != nil {
			return err
		}

		if command.Polyomino || command.PolyominoCompact {
			render := taocp.PolyominoSolutionString
			if command.PolyominoCompact {
				render = taocp.PolyominoSolutionCompactString
			}
			// Optional board cells are secondary items
			cells := append(append([]string{}, xcYaml.Items...), xcYaml.SItems...)
			board, err := render(cells, solution)
			if err != nil {
				return err
			}
			if !command.Compact {
				// Explicit indentation indicator, since a row may begin with ' '
				output.WriteString("  - |2\n")
				for line := range strings.SplitSeq(board, "\n") {
					output.WriteString("    ")
					output.WriteString(line)
					output.WriteString("\n")
				}
			} else {
				output.WriteString(board)
				output.WriteString("\n\n")
			}
		} else if !command.Compact {
			output.WriteString("  -\n")
			for _, option := range solution {
				output.WriteString("    - \"")
				output.WriteString(strings.Join(option, " "))
				output.WriteString("\"\n")
			}
		} else {
			var s strings.Builder
			for _, option := range solution {
				if s.Len() > 0 {
					s.WriteString(", ")
				}
				s.WriteString("\"")
				s.WriteString(strings.Join(option, " "))
				s.WriteString("\"")
			}
			s.WriteString("\n")
			output.WriteString(s.String())
		}

		if command.Limit > 0 && stats.Solutions == command.Limit {
			return nil
		}
	}

	return nil
}
