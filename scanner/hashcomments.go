package main

import (
	"os"
	"path"
	"sort"
	"strings"
)

// The comment languages the smell check reads beyond Go and TypeScript. Python and
// shell share the # comment marker, so this file holds both.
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

// toolWords names a decorator whose function's docstring a tool shows to users.
var toolWords = map[string]bool{
	"command": true, "group": true, "callback": true, "tool": true, "prompt": true, "resource": true,
}

func scriptLanguageOf(file string) string {
	return scriptExtensions[path.Ext(file)]
}

// shellShebang reports whether the first line names a shell.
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

// scriptFiles lists the Python and shell files git knows about, whatever the baseline's
// languages and files.include say. files.exclude applies.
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

// scriptCommentBlocks builds the comment blocks of a Python or shell file, or nil when
// the file is neither.
func scriptCommentBlocks(file, src string) []commentBlock {
	switch scriptLanguageOf(file) {
	case python:
		return pythonBlocks(src)
	case shell:
		return shellBlocks(src)
	}
	if path.Ext(file) != "" || !shellShebang(firstLineOf(src)) {
		return nil
	}
	return shellBlocks(src)
}

func firstLineOf(src string) string {
	if i := strings.IndexByte(src, '\n'); i >= 0 {
		return src[:i]
	}
	return src
}

type pythonScanner struct {
	usesDoc bool
	blocks  []commentBlock

	triple       string
	tripleRecord bool
	tripleStart  int
	tripleBody   []string

	stack    []pyBlock
	decor    []string
	funcTool bool
	header   bool
	headerAt int

	commentRun bool
}

type pyBlock struct {
	indent int
	first  bool
}

func pythonBlocks(src string) []commentBlock {
	s := &pythonScanner{usesDoc: strings.Contains(src, "__doc__")}
	s.stack = []pyBlock{{indent: -1, first: true}}
	for i, line := range strings.Split(src, "\n") {
		s.line(i, line)
	}
	return s.blocks
}

func (s *pythonScanner) line(i int, raw string) {
	if s.triple != "" {
		if idx := strings.Index(raw, s.triple); idx >= 0 {
			s.tripleBody = append(s.tripleBody, raw[:idx])
			s.closeTriple()
			return
		}
		s.tripleBody = append(s.tripleBody, raw)
		return
	}
	s.codeLine(i, raw)
}

func (s *pythonScanner) closeTriple() {
	if s.tripleRecord {
		s.commentRun = false
		s.blocks = append(s.blocks, s.docBlock())
	}
	s.triple, s.tripleRecord, s.tripleBody = "", false, nil
}

func (s *pythonScanner) docBlock() commentBlock {
	body := s.tripleBody
	for len(body) > 0 && strings.TrimSpace(body[0]) == "" {
		body = body[1:]
		s.tripleStart++
	}
	for len(body) > 0 && strings.TrimSpace(body[len(body)-1]) == "" {
		body = body[:len(body)-1]
	}
	lines := make([]string, 0, len(body))
	for _, b := range body {
		lines = append(lines, "# "+strings.TrimSpace(b))
	}
	return commentBlock{start: s.tripleStart + 1, lines: lines}
}

func (s *pythonScanner) codeLine(i int, raw string) {
	indent := len(raw) - len(strings.TrimLeft(raw, " \t"))
	trimmed := strings.TrimSpace(raw)
	switch {
	case trimmed == "":
		return
	case strings.HasPrefix(trimmed, "#"):
		s.addComment(i, trimmed)
		return
	}
	for len(s.stack) > 1 && indent < s.stack[len(s.stack)-1].indent {
		s.stack = s.stack[:len(s.stack)-1]
	}
	if s.header && indent > s.headerAt {
		s.stack = append(s.stack, pyBlock{indent: indent, first: true})
		s.header = false
	}
	if strings.HasPrefix(trimmed, "@") {
		s.decor = append(s.decor, decorWord(trimmed))
		return
	}
	if fn, head := classOrDef(trimmed); head {
		s.header, s.headerAt = true, indent
		if fn {
			s.funcTool = isToolDecor(s.decor)
		} else {
			s.funcTool = false
		}
		s.decor = nil
		s.stack[len(s.stack)-1].first = false
		return
	}
	cur := &s.stack[len(s.stack)-1]
	first := cur.first
	cur.first = false
	if !first {
		s.openNonDoc(i, trimmed)
		return
	}
	s.docstring(i, trimmed)
}

func (s *pythonScanner) addComment(i int, text string) {
	if s.commentRun && s.blocks[len(s.blocks)-1].start+len(s.blocks[len(s.blocks)-1].lines) == i+1 {
		s.blocks[len(s.blocks)-1].lines = append(s.blocks[len(s.blocks)-1].lines, text)
		return
	}
	s.commentRun = true
	s.blocks = append(s.blocks, commentBlock{start: i + 1, lines: []string{text}})
}

func (s *pythonScanner) docstring(i int, trimmed string) {
	quote, open, bare := bareString(trimmed)
	if !bare {
		s.openNonDoc(i, trimmed)
		return
	}
	s.startTriple(i, trimmed, quote, open, !s.docExempt())
}

func (s *pythonScanner) docExempt() bool {
	if len(s.stack) == 1 && s.usesDoc {
		return true
	}
	return s.funcTool
}

func (s *pythonScanner) openNonDoc(i int, trimmed string) {
	if quote, open := findOpenTriple(trimmed); open {
		s.startTriple(i, trimmed, quote, true, false)
	}
}

func (s *pythonScanner) startTriple(i int, trimmed, quote string, open, record bool) {
	if !open {
		if record {
			s.commentRun = false
			body := strings.TrimSuffix(strings.TrimPrefix(trimmed, quote), quote)
			s.blocks = append(s.blocks, commentBlock{start: i + 1, lines: []string{"# " + strings.TrimSpace(body)}})
		}
		return
	}
	s.triple, s.tripleRecord = quote, record
	s.tripleStart = i
	s.tripleBody = []string{trimmed[len(quote):]}
}

// classOrDef reports whether a line opens a function or a class body.
func classOrDef(line string) (fn, head bool) {
	switch {
	case strings.HasPrefix(line, "def "), strings.HasPrefix(line, "async def "):
		return true, true
	case strings.HasPrefix(line, "class "):
		return false, true
	}
	return false, false
}

func isToolDecor(decor []string) bool {
	for _, d := range decor {
		if toolWords[d] {
			return true
		}
	}
	return false
}

// decorWord returns the last identifier of a decorator, before any call.
func decorWord(line string) string {
	t := strings.TrimPrefix(strings.TrimSpace(line), "@")
	if i := strings.IndexByte(t, '('); i >= 0 {
		t = t[:i]
	}
	if i := strings.LastIndexByte(t, '.'); i >= 0 {
		t = t[i+1:]
	}
	return t
}

// bareString reports whether a line is one string literal and nothing else, returning
// its quote and whether the string stays open past the line.
func bareString(line string) (quote string, open, bare bool) {
	if line == "" || line[0] != '\'' && line[0] != '"' {
		return "", false, false
	}
	q := line[0]
	quote = string(q)
	if len(line) >= 3 && line[1] == q && line[2] == q {
		quote = strings.Repeat(quote, 3)
	}
	end, closed := scanStringEnd(line, len(quote), quote)
	if !closed {
		return quote, true, true
	}
	rest := line[end:]
	if i := strings.IndexByte(rest, '#'); i >= 0 {
		rest = rest[:i]
	}
	if strings.TrimSpace(rest) != "" {
		return "", false, false
	}
	return quote, false, true
}

// findOpenTriple returns a triple-quoted string that a line opens and leaves open.
func findOpenTriple(line string) (string, bool) {
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case '\'', '"':
			c := line[i]
			quote := string(c)
			triple := i+2 < len(line) && line[i+1] == c && line[i+2] == c
			if triple {
				quote = strings.Repeat(quote, 3)
			}
			end, closed := scanStringEnd(line, i+len(quote), quote)
			if triple && !closed {
				return quote, true
			}
			i = end - 1
		case '#':
			return "", false
		case '\\':
			i++
		}
	}
	return "", false
}

// scanStringEnd returns the index past the closing quote and whether it closed.
func scanStringEnd(line string, start int, quote string) (int, bool) {
	q := quote[len(quote)-1]
	triple := len(quote) == 3
	for i := start; i < len(line); i++ {
		if line[i] == '\\' {
			i++
			continue
		}
		if line[i] != q {
			continue
		}
		if !triple {
			return i + 1, true
		}
		if i+2 < len(line) && line[i+1] == q && line[i+2] == q {
			return i + 3, true
		}
	}
	return len(line), false
}

type shellScanner struct {
	blocks   []commentBlock
	quote    byte
	heredocs []heredoc

	commentRun bool
}

type heredoc struct {
	word      string
	stripTabs bool
}

func shellBlocks(src string) []commentBlock {
	s := &shellScanner{}
	for i, line := range strings.Split(src, "\n") {
		s.line(i, line)
	}
	return s.blocks
}

func (s *shellScanner) line(i int, raw string) {
	for len(s.heredocs) > 0 {
		h := s.heredocs[0]
		trimmed := raw
		if h.stripTabs {
			trimmed = strings.TrimLeft(trimmed, "\t")
		}
		if trimmed != h.word {
			return
		}
		s.heredocs = s.heredocs[1:]
		return
	}
	if s.quote == 0 {
		if rest := strings.TrimLeft(raw, " \t"); strings.HasPrefix(rest, "#") {
			s.addComment(i, strings.TrimSpace(rest))
			return
		}
	}
	s.scanCode(raw)
}

func (s *shellScanner) addComment(i int, text string) {
	if s.commentRun && s.blocks[len(s.blocks)-1].start+len(s.blocks[len(s.blocks)-1].lines) == i+1 {
		s.blocks[len(s.blocks)-1].lines = append(s.blocks[len(s.blocks)-1].lines, text)
		return
	}
	s.commentRun = true
	s.blocks = append(s.blocks, commentBlock{start: i + 1, lines: []string{text}})
}

func (s *shellScanner) scanCode(line string) {
	for i := 0; i < len(line); i++ {
		c := line[i]
		if s.quote != 0 {
			if c == '\\' && s.quote == '"' {
				i++
				continue
			}
			if c == s.quote {
				s.quote = 0
			}
			continue
		}
		switch c {
		case '\'', '"':
			s.quote = c
		case '\\':
			i++
		case '#':
			return
		case '<':
			if i+1 < len(line) && line[i+1] == '<' {
				if w, strip, next, ok := heredocAfter(line, i+2); ok {
					s.heredocs = append(s.heredocs, heredoc{word: w, stripTabs: strip})
					i = next - 1
				}
			}
		}
	}
}

// heredocAfter parses the word after << or <<-, returning it and the next index.
func heredocAfter(line string, i int) (word string, stripTabs bool, next int, ok bool) {
	j := i
	if j < len(line) && line[j] == '-' {
		stripTabs = true
		j++
	}
	for j < len(line) && (line[j] == ' ' || line[j] == '\t') {
		j++
	}
	var b strings.Builder
	var q byte
	if j < len(line) && (line[j] == '\'' || line[j] == '"') {
		q = line[j]
		j++
	}
	for j < len(line) {
		c := line[j]
		if q != 0 {
			if c == q {
				j++
				break
			}
		} else if c == ' ' || c == '\t' || c == ';' {
			break
		}
		b.WriteByte(c)
		j++
	}
	if b.Len() == 0 {
		return "", false, j, false
	}
	return b.String(), stripTabs, j, true
}
