package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"

	_ "embed"
)

//go:embed python_scan.py
var pythonScript string

type pyEvent struct {
	Kind  string `json:"kind"`
	Text  string `json:"text"`
	Value string `json:"value"`
	Line  int    `json:"line"`
	Start int    `json:"start"`
	End   int    `json:"end"`
}

type pyError struct {
	Msg  string `json:"msg"`
	Line int    `json:"line"`
}

type pyResult struct {
	Error  *pyError  `json:"error"`
	Path   string    `json:"path"`
	Events []pyEvent `json:"events"`
}

// Why: Python's own tokenizer and parser read its comments and docstrings, so no hand-written reader can misread a syntax a later review finds.
func pythonCommentBlocks(paths []string) (map[string][]commentBlock, error) {
	if len(paths) == 0 {
		return map[string][]commentBlock{}, nil
	}
	if _, err := exec.LookPath("python3"); err != nil {
		return nil, errors.New("the comment check of Python files needs python3 on PATH")
	}
	//nolint:gosec // python3 -I reads the embedded script from stdin and the paths as one JSON data argument, not shell words
	cmd := exec.Command("python3", "-I", "-", mustJSON(paths))
	cmd.Stdin = strings.NewReader(pythonScript)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("python3 -I: %s", strings.TrimSpace(stderr.String()))
	}
	var reply struct {
		Results []pyResult `json:"results"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &reply); err != nil {
		return nil, fmt.Errorf("python3 gave unreadable output: %w", err)
	}
	out := make(map[string][]commentBlock, len(paths))
	for _, r := range reply.Results {
		if r.Error != nil {
			return nil, fmt.Errorf("%s:%d: %s", r.Path, r.Error.Line, r.Error.Msg)
		}
		out[r.Path] = eventsToBlocks(r.Events)
	}
	return out, nil
}

func mustJSON(paths []string) string {
	data, err := json.Marshal(paths)
	if err != nil {
		panic(err)
	}
	return string(data)
}

func eventsToBlocks(events []pyEvent) []commentBlock {
	var acc commentAccumulator
	for _, e := range events {
		switch e.Kind {
		case "comment":
			acc.add(e.Line-1, strings.TrimSpace(e.Text))
		case "docstring":
			if b, ok := docstringBlock(e.Start, e.End, e.Value); ok {
				acc.commentRun = false
				acc.blocks = append(acc.blocks, b)
			}
		}
	}
	return acc.blocks
}

func docstringBlock(start, end int, value string) (commentBlock, bool) {
	var lines []string
	for _, t := range strings.Split(value, "\n") {
		if t = strings.TrimSpace(t); t != "" {
			lines = append(lines, "# "+t)
		}
	}
	if len(lines) == 0 {
		return commentBlock{}, false
	}
	return commentBlock{start: start, end: end, lines: lines, hash: true}, true
}
