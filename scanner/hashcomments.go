package main

import (
	"os"
	"path"
	"sort"
	"strings"
)

// Why: Python and shell share the # comment marker, so one reader covers both.
const (
	python = "python"
	shell  = "shell"
)

var scriptExtensions = map[string]string{
	".py":   python,
	".pyi":  python,
	".sh":   shell,
	".bash": shell,
}

// Why: a tool shows the docstring of a tool-decorated function to users.
var toolWords = map[string]bool{
	"command": true, "group": true, "callback": true, "tool": true, "prompt": true, "resource": true,
}

func scriptLanguageOf(file string) string {
	return scriptExtensions[path.Ext(file)]
}

func shellShebang(first string) bool {
	rest, ok := strings.CutPrefix(strings.TrimSpace(first), "#!")
	if !ok {
		return false
	}
	fields := strings.Fields(rest)
	if len(fields) == 0 {
		return false
	}
	if path.Base(fields[0]) == "env" {
		fields = fields[1:]
		for len(fields) > 0 && strings.HasPrefix(fields[0], "-") {
			fields = fields[1:]
		}
		if len(fields) == 0 {
			return false
		}
	}
	switch path.Base(fields[0]) {
	case "sh", "bash", "dash", "ksh", "zsh":
		return true
	}
	return false
}

// Why: comment slop is checked in scripts whatever the baseline's languages size.
func scriptFiles(r *Rules) ([]string, error) {
	out, err := gitFiles(nil)
	if err != nil {
		return nil, err
	}
	var files []string
	for _, p := range out {
		if r.excluded(p) {
			continue
		}
		if _, err := os.Stat(p); err != nil {
			continue
		}
		if scriptLanguageOf(p) != "" || path.Ext(p) == "" {
			files = append(files, p)
		}
	}
	sort.Strings(files)
	return files, nil
}

func scriptCommentBlocks(file, src string) ([]commentBlock, error) {
	switch scriptLanguageOf(file) {
	case python:
		return pythonBlocks(src)
	case shell:
		return shellBlocks(src)
	}
	if path.Ext(file) != "" || !shellShebang(firstLineOf(src)) {
		return nil, nil
	}
	return shellBlocks(src)
}

func firstLineOf(src string) string {
	if i := strings.IndexByte(src, '\n'); i >= 0 {
		return src[:i]
	}
	return src
}

type commentAccumulator struct {
	blocks     []commentBlock
	commentRun bool
}

func (a *commentAccumulator) add(i int, text string) {
	if strings.HasPrefix(text, "# /// script") {
		a.commentRun = false
	}
	if a.commentRun && len(a.blocks) > 0 && a.blocks[len(a.blocks)-1].start+len(a.blocks[len(a.blocks)-1].lines) == i+1 {
		a.blocks[len(a.blocks)-1].lines = append(a.blocks[len(a.blocks)-1].lines, text)
	} else {
		a.commentRun = true
		a.blocks = append(a.blocks, commentBlock{start: i + 1, lines: []string{text}, hash: true})
	}
	if text == "# ///" {
		a.commentRun = false
	}
}
