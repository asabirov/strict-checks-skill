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

func isIdentChar(c byte) bool {
	return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
}

func isIdentStart(c byte) bool {
	return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func isStringPrefix(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case 'r', 'u', 'b', 'f', 'R', 'U', 'B', 'F':
		default:
			return false
		}
	}
	return true
}

func scanStringEnd(line string, start int, quote byte, triple, raw bool) (int, bool) {
	if raw {
		return scanRawStringEnd(line, start, quote, triple)
	}
	return scanPlainStringEnd(line, start, quote, triple)
}

func scanPlainStringEnd(line string, start int, quote byte, triple bool) (int, bool) {
	i := start
	for i < len(line) {
		if line[i] == '\\' {
			i += 2
			continue
		}
		if line[i] != quote {
			i++
			continue
		}
		if n, ok := quoteEnd(i, line, quote, triple); ok {
			return i + n, true
		}
		i++
	}
	return len(line), false
}

func scanRawStringEnd(line string, start int, quote byte, triple bool) (int, bool) {
	i := start
	for i < len(line) {
		if line[i] == '\\' {
			i = rawEscapeEnd(line, i, quote)
			continue
		}
		if line[i] != quote {
			i++
			continue
		}
		if n, ok := quoteEnd(i, line, quote, triple); ok {
			return i + n, true
		}
		i++
	}
	return len(line), false
}

// Why: a raw literal's backslash run escapes a quote only when the run is odd, matching Python and shell.
func rawEscapeEnd(line string, i int, quote byte) int {
	n := 0
	for i+n < len(line) && line[i+n] == '\\' {
		n++
	}
	if n%2 == 1 && i+n < len(line) && line[i+n] == quote {
		return i + n + 1
	}
	return i + n
}

func quoteEnd(i int, line string, quote byte, triple bool) (int, bool) {
	if !triple {
		return 1, true
	}
	if i+2 < len(line) && line[i+1] == quote && line[i+2] == quote {
		return 3, true
	}
	return 0, false
}

func indentOf(raw string) int {
	return len(raw) - len(strings.TrimLeft(raw, " \t"))
}

func usesDocInCode(src string) bool {
	for i := 0; i < len(src); i++ {
		c := src[i]
		if c == '#' {
			i = skipToLineEnd(src, i)
			continue
		}
		if c == '\'' || c == '"' {
			i = skipString(src, i)
			continue
		}
		if isIdentStart(c) {
			k := i
			for k < len(src) && isIdentChar(src[k]) {
				k++
			}
			if src[i:k] == "__doc__" {
				return true
			}
			i = k - 1
		}
	}
	return false
}

func skipToLineEnd(src string, i int) int {
	for i < len(src) && src[i] != '\n' {
		i++
	}
	return i
}

func skipString(src string, i int) int {
	q := src[i]
	triple := i+2 < len(src) && src[i+1] == q && src[i+2] == q
	n := 1
	if triple {
		n = 3
	}
	end, closed := scanStringEnd(src, i+n, q, triple, false)
	if !closed {
		return len(src)
	}
	return end - 1
}
