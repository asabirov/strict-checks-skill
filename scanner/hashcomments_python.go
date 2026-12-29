package main

import (
	"fmt"
	"strings"
)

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
	body   []string
	start  int
	indent int
	quote  byte
	triple bool
	raw    bool
	record bool
	resume byte
}

type parenDoc struct {
	body   []string
	start  int
	indent int
	wait   bool
}

type pythonScanner struct {
	header  *pyHeader
	pending *pyPending
	str     *pyString
	paren   *parenDoc
	stack   []pyBlock
	decor   []string
	commentAccumulator
	usesDoc bool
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
	if s.paren != nil {
		s.parenLine(i, raw)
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
	switch st.resume {
	case 'h':
		s.resumeHeader(i, raw, st.indent, end)
	case 'p':
		s.resumeParen(i, raw, end, st)
	default:
		s.recordStringBlock(i, st)
		s.codeLine(i, raw, st.indent, end)
	}
}

func (s *pythonScanner) resumeHeader(i int, raw string, indent, from int) {
	colon := s.scanChars(i, raw, from, indent, s.header)
	if colon < 0 {
		return
	}
	h := s.header
	s.header = nil
	s.finishHeader(i, raw, h.indent, h.tool, colon)
}

func (s *pythonScanner) resumeParen(i int, raw string, from int, st *pyString) {
	p := s.paren
	p.body = st.body
	m := skipDocSpaces(raw, from)
	if m < len(raw) && raw[m] == ')' {
		s.paren = nil
		s.emitParenBlock(p, i+1)
		s.codeLine(i, raw, p.indent, m+1)
		return
	}
	p.wait = true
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

func (s *pythonScanner) emitParenBlock(p *parenDoc, end int) {
	var lines []string
	for _, b := range p.body {
		t := strings.TrimSpace(b)
		if t != "" {
			lines = append(lines, "# "+t)
		}
	}
	if len(lines) > 0 {
		s.commentRun = false
		s.blocks = append(s.blocks, commentBlock{start: p.start, end: end, lines: lines, hash: true})
	}
}

func (s *pythonScanner) parenLine(i int, raw string) {
	p := s.paren
	j := len(raw) - len(strings.TrimLeft(raw, " \t"))
	if j < len(raw) && raw[j] == '#' {
		s.add(i, strings.TrimSpace(raw[j:]))
		return
	}
	if p.wait {
		if j < len(raw) && raw[j] == ')' {
			s.paren = nil
			s.emitParenBlock(p, i+1)
			s.codeLine(i, raw, p.indent, j+1)
			return
		}
		s.paren = nil
		s.codeLine(i, raw, p.indent, j)
		return
	}
	if j >= len(raw) {
		return
	}
	if raw[j] == ')' {
		s.paren = nil
		s.codeLine(i, raw, p.indent, j)
		return
	}
	lit, ok := stringLiteral(raw, j)
	if !ok {
		s.paren = nil
		s.codeLine(i, raw, p.indent, j)
		return
	}
	s.parenOpenString(i, raw, lit)
}

func (s *pythonScanner) parenOpenString(i int, raw string, d docstring) {
	p := s.paren
	n := 1
	if d.triple {
		n = 3
	}
	if d.isBytes || d.isFString {
		s.paren = nil
		if !d.closed {
			s.str = &pyString{quote: d.quote, triple: d.triple, raw: d.raw, start: i + 1, indent: p.indent}
		}
		s.codeLine(i, raw, p.indent, d.end)
		return
	}
	if !d.closed {
		s.str = &pyString{quote: d.quote, triple: true, raw: d.raw, record: true, resume: 'p', start: p.start, indent: p.indent, body: []string{raw[d.content:]}}
		return
	}
	body := strings.TrimSpace(raw[d.content : d.end-n])
	p.body = []string{body}
	m := skipDocSpaces(raw, d.end)
	if m < len(raw) && raw[m] == ')' {
		s.paren = nil
		s.emitParenBlock(p, i+1)
		s.codeLine(i, raw, p.indent, m+1)
		return
	}
	p.wait = true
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
	j := skipDocSpaces(raw, from)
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
	if s.firstStatement(i, raw, indent, j) {
		return
	}
	s.stack[len(s.stack)-1].first = false
	s.scanChars(i, raw, j, indent, nil)
}

// Why: the first statement of a block can be a docstring, which the plain statement scan does not recognize.
func (s *pythonScanner) firstStatement(i int, raw string, indent, j int) bool {
	first := s.stack[len(s.stack)-1].first
	if !first {
		return false
	}
	if d, ok := parseDocstring(raw, j); ok {
		s.docstring(i, raw, indent, d)
		if d.tail >= 0 {
			s.scanStatement(i, raw, indent, d.tail)
		}
		return true
	}
	if raw[j] == '(' && parenCandidate(raw, j) {
		s.stack[len(s.stack)-1].first = false
		p := &parenDoc{start: i + 1, indent: indent}
		s.paren = p
		s.parenStart(i, raw, j, p)
		return true
	}
	return false
}

func (s *pythonScanner) parenStart(i int, raw string, j int, p *parenDoc) {
	m := skipDocSpaces(raw, j+1)
	if m >= len(raw) {
		return
	}
	lit, ok := stringLiteral(raw, m)
	if !ok {
		s.paren = nil
		s.codeLine(i, raw, p.indent, m)
		return
	}
	s.parenOpenString(i, raw, lit)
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
		if !d.closed {
			s.str = &pyString{quote: d.quote, triple: d.triple, raw: d.raw, start: i + 1, indent: indent}
		}
		return
	}
	n := 1
	if d.triple {
		n = 3
	}
	if !d.closed {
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
	resume := byte(0)
	if header != nil {
		resume = 'h'
	}
	j := from
	for j < len(raw) && s.str == nil {
		switch raw[j] {
		case ' ', '\t':
			j++
		case '#':
			return -1
		case '\\':
			j += 2
		case '\'', '"':
			j = s.scanBareQuote(i, raw, j, indent, resume)
		case '(', ')', '[', ']', '{', '}':
			j = s.scanBracket(raw, j, header)
		case ':':
			if header != nil && header.bracket <= 0 {
				return j + 1
			}
			j++
		default:
			if isIdentStart(raw[j]) {
				j = s.scanIdent(i, raw, j, indent, resume)
			} else {
				j++
			}
		}
	}
	return -1
}

func (s *pythonScanner) scanBareQuote(i int, raw string, j, indent int, resume byte) int {
	q := raw[j]
	triple := j+2 < len(raw) && raw[j+1] == q && raw[j+2] == q
	n := 1
	if triple {
		n = 3
	}
	end, closed := scanStringEnd(raw, j+n, q, triple, false)
	if !closed {
		s.str = &pyString{quote: q, triple: triple, resume: resume, start: i + 1, indent: indent}
	}
	return end
}

func (s *pythonScanner) scanIdent(i int, raw string, j, indent int, resume byte) int {
	k := j
	for k < len(raw) && isIdentChar(raw[k]) {
		k++
	}
	if k >= len(raw) || (raw[k] != '\'' && raw[k] != '"') || !isStringPrefix(raw[j:k]) {
		return k
	}
	q := raw[k]
	triple := k+2 < len(raw) && raw[k+1] == q && raw[k+2] == q
	rawStr := strings.ContainsAny(raw[j:k], "rR")
	n := 1
	if triple {
		n = 3
	}
	end, closed := scanStringEnd(raw, k+n, q, triple, rawStr)
	if !closed {
		s.str = &pyString{quote: q, triple: triple, raw: rawStr, resume: resume, start: i + 1, indent: indent}
	}
	return end
}

func (s *pythonScanner) scanBracket(raw string, j int, header *pyHeader) int {
	if header == nil {
		return j + 1
	}
	switch raw[j] {
	case '(', '[', '{':
		header.bracket++
	case ')', ']', '}':
		header.bracket--
	}
	return j + 1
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
