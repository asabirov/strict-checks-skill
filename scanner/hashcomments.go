package main

import (
	"fmt"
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
		return
	}
	a.commentRun = true
	a.blocks = append(a.blocks, commentBlock{start: i + 1, lines: []string{text}, hash: true})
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
	for i := start; i < len(line); i++ {
		c := line[i]
		if !raw && c == '\\' {
			i++
			continue
		}
		if !triple {
			if c == quote {
				return i + 1, true
			}
			continue
		}
		if c == quote && i+2 < len(line) && line[i+1] == quote && line[i+2] == quote {
			return i + 3, true
		}
	}
	return len(line), false
}

func indentOf(raw string) int {
	return len(raw) - len(strings.TrimLeft(raw, " \t"))
}

func usesDocInCode(src string) bool {
	for i := 0; i < len(src); i++ {
		c := src[i]
		switch {
		case c == '#':
			for i < len(src) && src[i] != '\n' {
				i++
			}
		case c == '\'' || c == '"':
			q := c
			triple := i+2 < len(src) && src[i+1] == q && src[i+2] == q
			n := 1
			if triple {
				n = 3
			}
			end, closed := scanStringEnd(src, i+n, q, triple, false)
			if closed {
				i = end - 1
			} else {
				i = len(src)
			}
		case isIdentStart(c):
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

type pyBlock struct {
	indent int
	first  bool
	tool   bool
}

type pyHeader struct {
	indent  int
	bracket int
	tool    bool
}

type pyPending struct {
	indent int
	tool   bool
}

type pyString struct {
	quote  byte
	triple bool
	raw    bool
	record bool
	start  int
	indent int
	body   []string
}

type docstring struct {
	quote     byte
	triple    bool
	raw       bool
	content   int
	end       int
	isBytes   bool
	isFString bool
}

type pythonScanner struct {
	commentAccumulator
	usesDoc bool

	stack   []pyBlock
	header  *pyHeader
	pending *pyPending
	decor   []string
	str     *pyString
}

func pythonBlocks(src string) ([]commentBlock, error) {
	s := &pythonScanner{usesDoc: usesDocInCode(src)}
	s.stack = []pyBlock{{indent: -1, first: true}}
	lines := strings.Split(src, "\n")
	for i, raw := range lines {
		s.line(i, raw)
	}
	if s.str != nil {
		return nil, fmt.Errorf("unfinished string starting at line %d", s.str.start)
	}
	return s.blocks, nil
}

func (s *pythonScanner) line(i int, raw string) {
	if s.str != nil {
		s.stringLine(i, raw)
		return
	}
	indent := indentOf(raw)
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return
	}
	if strings.HasPrefix(trimmed, "#") {
		s.add(i, trimmed)
		return
	}
	s.codeLine(i, raw, indent, indent)
}

func (s *pythonScanner) stringLine(i int, raw string) {
	st := s.str
	n := 1
	if st.triple {
		n = 3
	}
	end, closed := scanStringEnd(raw, 0, st.quote, st.triple, st.raw)
	if st.record {
		if closed {
			st.body = append(st.body, raw[:end-n])
		} else {
			st.body = append(st.body, raw)
		}
	}
	if !closed {
		return
	}
	s.str = nil
	s.recordStringBlock(i, st)
	s.codeLine(i, raw, st.indent, end)
}

func (s *pythonScanner) recordStringBlock(i int, st *pyString) {
	var lines []string
	for _, b := range st.body {
		t := strings.TrimSpace(b)
		if t != "" {
			lines = append(lines, "# "+t)
		}
	}
	if len(lines) > 0 {
		s.commentRun = false
		s.blocks = append(s.blocks, commentBlock{start: st.start, end: i + 1, lines: lines, hash: true})
	}
}

func (s *pythonScanner) codeLine(i int, raw string, indent, from int) {
	if from == indent {
		for len(s.stack) > 1 && indent <= s.stack[len(s.stack)-1].indent {
			s.stack = s.stack[:len(s.stack)-1]
		}
		if s.header != nil {
			s.headerLine(i, raw, indent)
			return
		}
		if s.pending != nil && indent > s.pending.indent {
			s.stack = append(s.stack, pyBlock{indent: indent, first: true, tool: s.pending.tool})
			s.pending = nil
		}
	}
	s.scanStatement(i, raw, indent, from)
}

func (s *pythonScanner) headerLine(i int, raw string, indent int) {
	colon := s.scanChars(i, raw, indent, indent, s.header)
	if colon < 0 {
		return
	}
	h := s.header
	s.header = nil
	s.finishHeader(i, raw, h.indent, h.tool, colon)
}

func (s *pythonScanner) finishHeader(i int, raw string, indent int, tool bool, colon int) {
	rest := colon
	for rest < len(raw) && (raw[rest] == ' ' || raw[rest] == '\t') {
		rest++
	}
	if rest < len(raw) && raw[rest] != '#' {
		s.stack = append(s.stack, pyBlock{indent: indent + 1, first: true, tool: tool})
		s.scanStatement(i, raw, indent+1, rest)
		return
	}
	s.pending = &pyPending{indent: indent, tool: tool}
}

func (s *pythonScanner) scanStatement(i int, raw string, indent, from int) {
	j := from
	for j < len(raw) && (raw[j] == ' ' || raw[j] == '\t') {
		j++
	}
	if j >= len(raw) || raw[j] == '#' {
		return
	}
	c := raw[j]
	if c == '@' {
		s.decor = append(s.decor, decorWord(raw[j:]))
		return
	}
	if isDefClass(raw, j) {
		s.defLine(i, raw, j, indent)
		return
	}
	first := s.stack[len(s.stack)-1].first
	if first {
		if d, ok := parseDocstring(raw, j); ok {
			s.docstring(i, raw, indent, d)
			return
		}
	}
	s.stack[len(s.stack)-1].first = false
	s.scanChars(i, raw, j, indent, nil)
}

func (s *pythonScanner) defLine(i int, raw string, j, indent int) {
	s.stack[len(s.stack)-1].first = false
	rest := raw[j:]
	isFunc := strings.HasPrefix(rest, "def ") || strings.HasPrefix(rest, "async def ")
	tool := isFunc && isToolDecor(s.decor)
	s.decor = nil
	s.header = &pyHeader{indent: indent, tool: tool}
	colon := s.scanChars(i, raw, j, indent, s.header)
	if colon < 0 {
		return
	}
	s.header = nil
	s.finishHeader(i, raw, indent, tool, colon)
}

func (s *pythonScanner) docstring(i int, raw string, indent int, d docstring) {
	s.stack[len(s.stack)-1].first = false
	if d.isBytes || d.isFString || s.docExempt() {
		if d.end < 0 {
			s.str = &pyString{quote: d.quote, triple: d.triple, raw: d.raw, start: i + 1, indent: indent}
		}
		return
	}
	n := 1
	if d.triple {
		n = 3
	}
	if d.end < 0 {
		s.str = &pyString{quote: d.quote, triple: true, raw: d.raw, record: true, start: i + 1, indent: indent, body: []string{raw[d.content:]}}
		return
	}
	body := strings.TrimSpace(raw[d.content : d.end-n])
	if body == "" {
		return
	}
	s.commentRun = false
	s.blocks = append(s.blocks, commentBlock{start: i + 1, end: i + 1, lines: []string{"# " + body}, hash: true})
}

func (s *pythonScanner) docExempt() bool {
	cur := &s.stack[len(s.stack)-1]
	if len(s.stack) == 1 && s.usesDoc {
		return true
	}
	return cur.tool
}

func (s *pythonScanner) scanChars(i int, raw string, from, indent int, header *pyHeader) int {
	j := from
	for j < len(raw) {
		c := raw[j]
		switch {
		case c == ' ' || c == '\t':
			j++
		case c == '#':
			return -1
		case c == '\\':
			j += 2
		case c == '\'' || c == '"':
			q := c
			triple := j+2 < len(raw) && raw[j+1] == q && raw[j+2] == q
			n := 1
			if triple {
				n = 3
			}
			end, closed := scanStringEnd(raw, j+n, q, triple, false)
			if !closed {
				s.str = &pyString{quote: q, triple: triple, start: i + 1, indent: indent}
				return -1
			}
			j = end
		case isIdentStart(c):
			k := j
			for k < len(raw) && isIdentChar(raw[k]) {
				k++
			}
			if k < len(raw) && (raw[k] == '\'' || raw[k] == '"') && isStringPrefix(raw[j:k]) {
				q := raw[k]
				triple := k+2 < len(raw) && raw[k+1] == q && raw[k+2] == q
				rawStr := strings.IndexAny(raw[j:k], "rR") >= 0
				n := 1
				if triple {
					n = 3
				}
				end, closed := scanStringEnd(raw, k+n, q, triple, rawStr)
				if !closed {
					s.str = &pyString{quote: q, triple: triple, raw: rawStr, start: i + 1, indent: indent}
					return -1
				}
				j = end
				continue
			}
			j = k
		case c == '(':
			if header != nil {
				header.bracket++
			}
			j++
		case c == ')':
			if header != nil {
				header.bracket--
			}
			j++
		case c == '[':
			if header != nil {
				header.bracket++
			}
			j++
		case c == ']':
			if header != nil {
				header.bracket--
			}
			j++
		case c == '{':
			if header != nil {
				header.bracket++
			}
			j++
		case c == '}':
			if header != nil {
				header.bracket--
			}
			j++
		case c == ':':
			if header != nil && header.bracket <= 0 {
				return j + 1
			}
			j++
		default:
			j++
		}
	}
	return -1
}

func parseDocstring(raw string, j int) (docstring, bool) {
	var d docstring
	paren := false
	if raw[j] == '(' {
		paren = true
		k := j + 1
		for k < len(raw) && (raw[k] == ' ' || raw[k] == '\t') {
			k++
		}
		if k >= len(raw) {
			return d, false
		}
		j = k
	}
	k := j
	for k < len(raw) && isStringPrefix(raw[j:k+1]) {
		k++
	}
	prefix := raw[j:k]
	if k >= len(raw) || (raw[k] != '\'' && raw[k] != '"') {
		return d, false
	}
	for i := 0; i < len(prefix); i++ {
		switch prefix[i] {
		case 'b', 'B':
			d.isBytes = true
		case 'f', 'F':
			d.isFString = true
		case 'r', 'R':
			d.raw = true
		}
	}
	d.quote = raw[k]
	d.triple = k+2 < len(raw) && raw[k+1] == d.quote && raw[k+2] == d.quote
	n := 1
	if d.triple {
		n = 3
	}
	d.content = k + n
	d.end, _ = scanStringEnd(raw, k+n, d.quote, d.triple, d.raw)
	if d.end < 0 {
		if paren || !d.triple {
			return d, false
		}
		return d, true
	}
	m := d.end
	for m < len(raw) && (raw[m] == ' ' || raw[m] == '\t') {
		m++
	}
	if paren {
		if m < len(raw) && raw[m] == ')' {
			m++
			for m < len(raw) && (raw[m] == ' ' || raw[m] == '\t') {
				m++
			}
			if m == len(raw) || raw[m] == '#' {
				return d, true
			}
		}
		return d, false
	}
	if m == len(raw) || raw[m] == '#' {
		return d, true
	}
	return d, false
}

func isDefClass(raw string, j int) bool {
	rest := raw[j:]
	return strings.HasPrefix(rest, "def ") || strings.HasPrefix(rest, "async def ") || strings.HasPrefix(rest, "class ")
}

func isToolDecor(decor []string) bool {
	for _, d := range decor {
		if toolWords[d] {
			return true
		}
	}
	return false
}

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

type heredoc struct {
	word      string
	stripTabs bool
	line      int
}

type shellScanner struct {
	commentAccumulator
	stack     []byte
	heredocs  []heredoc
	inWord    bool
	line      int
	quoteLine int
}

func shellBlocks(src string) ([]commentBlock, error) {
	s := &shellScanner{}
	lines := strings.Split(src, "\n")
	for i, raw := range lines {
		s.line = i + 1
		s.lineProcess(i, raw)
	}
	if len(s.heredocs) > 0 {
		return nil, fmt.Errorf("unfinished heredoc %q starting at line %d", s.heredocs[0].word, s.heredocs[0].line)
	}
	if len(s.stack) > 0 {
		return nil, fmt.Errorf("unfinished quote or substitution starting at line %d", s.quoteLine)
	}
	return s.blocks, nil
}

func (s *shellScanner) lineProcess(i int, raw string) {
	if len(s.heredocs) > 0 {
		s.heredocLine(raw)
		return
	}
	if len(s.stack) == 0 && !s.inWord {
		rest := strings.TrimLeft(raw, " \t")
		if strings.HasPrefix(rest, "#") {
			s.add(i, strings.TrimSpace(rest))
			return
		}
	}
	continued := s.scanCode(raw)
	if !continued {
		s.inWord = false
	}
}

func (s *shellScanner) heredocLine(raw string) {
	h := s.heredocs[0]
	trimmed := raw
	if h.stripTabs {
		trimmed = strings.TrimLeft(trimmed, "\t")
	}
	if trimmed != h.word {
		return
	}
	s.heredocs = s.heredocs[1:]
	s.inWord = false
}

func (s *shellScanner) push(c byte) {
	if len(s.stack) == 0 {
		s.quoteLine = s.line
	}
	s.stack = append(s.stack, c)
}

func (s *shellScanner) pop() {
	s.stack = s.stack[:len(s.stack)-1]
	if len(s.stack) == 0 {
		s.inWord = true
	}
}

func (s *shellScanner) scanCode(line string) bool {
	for j := 0; j < len(line); j++ {
		if len(s.stack) > 0 {
			j = s.scanStack(line, j)
			continue
		}
		c := line[j]
		switch c {
		case ' ', '\t':
			s.inWord = false
		case '\\':
			s.inWord = true
			if j+1 >= len(line) {
				return true
			}
			j++
		case '\'', '"', '`':
			s.push(c)
			s.inWord = true
		case '$':
			if j+1 < len(line) && (line[j+1] == '(' || line[j+1] == '{') {
				s.push(line[j+1])
				j++
			}
			s.inWord = true
		case '#':
			if !s.inWord {
				return false
			}
			s.inWord = true
		case '<':
			if j+1 < len(line) && line[j+1] == '<' {
				if j+2 < len(line) && line[j+2] == '<' {
					j += 2
					s.inWord = false
					continue
				}
				if w, strip, next, ok := heredocAfter(line, j+2); ok {
					s.heredocs = append(s.heredocs, heredoc{word: w, stripTabs: strip, line: s.line})
					j = next - 1
					s.inWord = false
					continue
				}
			}
			s.inWord = false
		case ';', '|', '&', '(', ')', '>':
			s.inWord = false
		default:
			s.inWord = true
		}
	}
	return false
}

func (s *shellScanner) scanStack(line string, j int) int {
	top := s.stack[len(s.stack)-1]
	c := line[j]
	switch top {
	case '\'':
		if c == '\'' {
			s.pop()
		}
	case '"':
		switch {
		case c == '\\':
			return j + 1
		case c == '"':
			s.pop()
		case c == '`':
			s.push('`')
		case c == '$' && j+1 < len(line) && (line[j+1] == '(' || line[j+1] == '{'):
			s.push(line[j+1])
			return j + 1
		}
	case '`':
		if c == '\\' {
			return j + 1
		}
		if c == '`' {
			s.pop()
		}
	case '(':
		switch c {
		case '\'', '"', '`':
			s.push(c)
		case '\\':
			return j + 1
		case '$':
			if j+1 < len(line) && (line[j+1] == '(' || line[j+1] == '{') {
				s.push(line[j+1])
				return j + 1
			}
		case '(':
			s.push('(')
		case ')':
			s.pop()
		}
	case '{':
		switch c {
		case '\'', '"', '`':
			s.push(c)
		case '\\':
			return j + 1
		case '$':
			if j+1 < len(line) && (line[j+1] == '(' || line[j+1] == '{') {
				s.push(line[j+1])
				return j + 1
			}
		case '}':
			s.pop()
		}
	}
	return j
}

func heredocAfter(line string, i int) (word string, stripTabs bool, next int, ok bool) {
	j := i
	stripTabs, j = heredocStripDash(line, j)
	j = skipSpaces(line, j)
	word, j, ok = heredocWord(line, j)
	if !ok {
		return "", false, j, false
	}
	return word, stripTabs, j, true
}

func heredocStripDash(line string, j int) (bool, int) {
	if j < len(line) && line[j] == '-' {
		return true, j + 1
	}
	return false, j
}

func skipSpaces(line string, j int) int {
	for j < len(line) && (line[j] == ' ' || line[j] == '\t') {
		j++
	}
	return j
}

func heredocWord(line string, j int) (string, int, bool) {
	var b strings.Builder
	start := j
	quoted := false
	for j < len(line) {
		c := line[j]
		switch c {
		case '\\':
			quoted = true
			if j+1 < len(line) {
				b.WriteByte(line[j+1])
				j += 2
				continue
			}
			j++
		case '\'', '"':
			quoted = true
			q := c
			j++
			for j < len(line) && line[j] != q {
				if line[j] == '\\' && q == '"' && j+1 < len(line) {
					j++
				}
				b.WriteByte(line[j])
				j++
			}
			if j < len(line) {
				j++
			}
		case ' ', '\t', ';', '|', '&', '<', '>', '(', ')':
			goto done
		default:
			b.WriteByte(c)
			j++
		}
	}
done:
	if j == start && !quoted {
		return "", j, false
	}
	return b.String(), j, true
}
