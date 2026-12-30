package main

import (
	"os"
	"path"
	"sort"
	"strings"
)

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

func scriptLanguageOf(file string) string {
	return scriptExtensions[path.Ext(file)]
}

func shebangInterp(first string) string {
	rest, ok := strings.CutPrefix(strings.TrimSpace(first), "#!")
	if !ok {
		return ""
	}
	fields := strings.Fields(rest)
	if len(fields) == 0 {
		return ""
	}
	if path.Base(fields[0]) == "env" {
		fields = fields[1:]
		for len(fields) > 0 && strings.HasPrefix(fields[0], "-") {
			fields = fields[1:]
		}
		if len(fields) == 0 {
			return ""
		}
	}
	return path.Base(fields[0])
}

func shellShebang(first string) bool {
	switch shebangInterp(first) {
	case "sh", "bash", "dash", "ksh", "mksh", "zsh":
		return true
	}
	return false
}

func scriptKind(file string, first string) string {
	if scriptLanguageOf(file) == python {
		return python
	}
	if scriptLanguageOf(file) == shell {
		return shell
	}
	if path.Ext(file) == "" && shellShebang(first) {
		return shell
	}
	return ""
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
		if info, err := os.Stat(p); err != nil || !info.Mode().IsRegular() {
			continue
		}
		if scriptLanguageOf(p) != "" || path.Ext(p) == "" {
			files = append(files, p)
		}
	}
	sort.Strings(files)
	return files, nil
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
