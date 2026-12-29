package main

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

const (
	tkString  = 's'
	tkName    = 'n'
	tkOp      = 'o'
	tkComment = 'c'
	tkNewline = 'N'
	tkIndent  = 'I'
	tkDedent  = 'D'
)

type pyToken struct {
	lit  *pyStringLit
	text string
	line int
	kind byte
}

// Why: a docstring opens only a module, class or function body, never an if or for body.
type pyBlock struct {
	tool  bool
	first bool
	doc   bool
}

type pyLexer struct {
	err       error
	src       string
	indents   []int
	toks      []pyToken
	pos       int
	line      int
	depth     int
	lineStart bool
}

func tokenizePython(src string) ([]pyToken, error) {
	l := &pyLexer{src: src}
	l.run()
	return l.toks, l.err
}

func (l *pyLexer) run() {
	l.indents = []int{0}
	l.line = 1
	l.lineStart = true
	for l.pos < len(l.src) {
		indent := 0
		for l.pos < len(l.src) && (l.src[l.pos] == ' ' || l.src[l.pos] == '\t') {
			indent++
			l.pos++
		}
		if l.pos >= len(l.src) {
			break
		}
		if l.src[l.pos] == '\n' {
			l.pos++
			l.line++
			l.lineStart = true
			continue
		}
		if l.src[l.pos] == '#' {
			l.emitComment()
			l.skipToNewline()
			l.lineStart = true
			continue
		}
		l.emitIndents(indent)
		l.scanTokens()
		l.toks = append(l.toks, pyToken{kind: tkNewline, line: l.line})
		l.lineStart = true
	}
	for len(l.indents) > 1 {
		l.indents = l.indents[:len(l.indents)-1]
		l.toks = append(l.toks, pyToken{kind: tkDedent, line: l.line})
	}
}

func (l *pyLexer) emitComment() {
	start := l.pos
	l.skipToNewline()
	l.toks = append(l.toks, pyToken{kind: tkComment, text: l.src[start:l.pos], line: l.line})
}

func (l *pyLexer) skipToNewline() {
	for l.pos < len(l.src) && l.src[l.pos] != '\n' {
		l.pos++
	}
}

func (l *pyLexer) emitIndents(indent int) {
	if indent > l.indents[len(l.indents)-1] {
		l.indents = append(l.indents, indent)
		l.toks = append(l.toks, pyToken{kind: tkIndent, line: l.line})
		return
	}
	for len(l.indents) > 1 && indent < l.indents[len(l.indents)-1] {
		l.indents = l.indents[:len(l.indents)-1]
		l.toks = append(l.toks, pyToken{kind: tkDedent, line: l.line})
	}
}

func (l *pyLexer) scanTokens() {
	for l.pos < len(l.src) {
		c := l.src[l.pos]
		switch c {
		case ' ', '\t':
			l.pos++
		case '\n':
			if l.takeNewline() {
				return
			}
		case '#':
			if l.lineStart {
				l.emitComment()
			}
			l.skipToNewline()
		case '\\':
			l.takeContinuation()
		case '\'', '"':
			l.litToken("")
		default:
			l.takeNameOrOp()
		}
	}
}

func (l *pyLexer) takeNewline() bool {
	l.pos++
	l.line++
	l.lineStart = true
	return l.depth == 0
}

func (l *pyLexer) takeContinuation() {
	l.pos++
	l.lineStart = false
	if l.pos < len(l.src) && l.src[l.pos] == '\n' {
		l.pos++
		l.line++
		l.lineStart = true
	}
}

func (l *pyLexer) takeNameOrOp() {
	r, _ := utf8.DecodeRuneInString(l.src[l.pos:])
	if isPyIdentStart(r) {
		l.nameToken()
	} else {
		l.opToken()
	}
}

func (l *pyLexer) opToken() {
	c := l.src[l.pos]
	switch c {
	case '(', '[', '{':
		l.depth++
	case ')', ']', '}':
		l.depth--
	}
	l.toks = append(l.toks, pyToken{kind: tkOp, text: string(c), line: l.line})
	l.pos++
	l.lineStart = false
}

func (l *pyLexer) nameToken() {
	start := l.pos
	for l.pos < len(l.src) {
		r, size := utf8.DecodeRuneInString(l.src[l.pos:])
		if !isPyIdentChar(r) {
			break
		}
		l.pos += size
	}
	name := l.src[start:l.pos]
	if l.pos < len(l.src) && (l.src[l.pos] == '\'' || l.src[l.pos] == '"') && isStringPrefix(name) {
		l.litToken(name)
		return
	}
	l.toks = append(l.toks, pyToken{kind: tkName, text: name, line: l.line})
	l.lineStart = false
}

func (l *pyLexer) litToken(prefix string) {
	lit := l.scanString(prefix)
	if !lit.closed && l.err == nil {
		l.err = fmt.Errorf("unfinished string starting at line %d", lit.start)
	}
	l.toks = append(l.toks, pyToken{kind: tkString, lit: &lit, line: lit.start})
	l.lineStart = false
}

func (l *pyLexer) scanString(prefix string) pyStringLit {
	lit := pyStringLit{quote: l.src[l.pos], start: l.line}
	setDocPrefix(&lit, prefix)
	n := 1
	if l.pos+2 < len(l.src) && l.src[l.pos+1] == lit.quote && l.src[l.pos+2] == lit.quote {
		lit.triple = true
		n = 3
	}
	start := l.pos + n
	end, closed := scanStringEnd(l.src, start, lit.quote, lit.triple)
	lit.closed = closed
	if closed {
		lit.content = l.src[start : end-n]
		l.advanceTo(end)
	} else {
		lit.content = l.src[start:]
		l.advanceTo(len(l.src))
	}
	lit.end = l.line
	return lit
}

func (l *pyLexer) advanceTo(pos int) {
	for l.pos < pos {
		if l.src[l.pos] == '\n' {
			l.line++
		}
		l.pos++
	}
}

type pyParser struct {
	toks  []pyToken
	stack []pyBlock
	decor []string
	commentAccumulator
	usesDoc  bool
	pending  bool
	pendTool bool
}

func pythonBlocks(src string) ([]commentBlock, error) {
	toks, err := tokenizePython(src)
	if err != nil {
		return nil, err
	}
	p := &pyParser{toks: toks, usesDoc: usesDocInTokens(toks)}
	p.stack = []pyBlock{{first: true, doc: true}}
	p.walk()
	return p.blocks, nil
}

func usesDocInTokens(toks []pyToken) bool {
	for _, t := range toks {
		if t.kind == tkName && t.text == "__doc__" {
			return true
		}
	}
	return false
}

func (p *pyParser) walk() {
	for i := 0; i < len(p.toks); i++ {
		switch p.toks[i].kind {
		case tkComment:
			p.add(p.toks[i].line-1, p.toks[i].text)
		case tkIndent:
			p.stack = append(p.stack, pyBlock{first: true, tool: p.pendTool, doc: p.pending})
			p.pending = false
		case tkDedent:
			p.stack = p.stack[:len(p.stack)-1]
		case tkNewline:
		default:
			i = p.statement(i)
		}
	}
}

// Why: a comment inside a bracket or parenthesis is still a whole-line comment.
func (p *pyParser) statement(i int) int {
	var stmt []pyToken
	for i < len(p.toks) && p.toks[i].kind != tkNewline {
		if p.toks[i].kind == tkComment {
			p.add(p.toks[i].line-1, p.toks[i].text)
			i++
			continue
		}
		stmt = append(stmt, p.toks[i])
		i++
	}
	p.processLine(stmt)
	return i
}

func (p *pyParser) processLine(toks []pyToken) {
	var cur []pyToken
	for _, t := range toks {
		if isOp(t, ";") {
			p.processStatement(cur)
			cur = nil
			continue
		}
		cur = append(cur, t)
	}
	p.processStatement(cur)
}

func (p *pyParser) processStatement(stmt []pyToken) {
	if len(stmt) == 0 {
		return
	}
	top := &p.stack[len(p.stack)-1]
	switch {
	case isOp(stmt[0], "@"):
		top.first = false
		p.decor = append(p.decor, decorWordToks(stmt))
	case isDefClass(stmt):
		top.first = false
		p.defClass(stmt)
	default:
		if !top.first {
			return
		}
		top.first = false
		if !top.doc {
			return
		}
		if lits, ok := docstringOf(stmt); ok && !p.exempt(top) {
			p.recordDocstring(stmt, lits)
		}
	}
}

func (p *pyParser) defClass(stmt []pyToken) {
	tool := isDefToks(stmt) && isToolDecor(p.decor)
	p.decor = nil
	colon := headerColon(stmt)
	if colon < 0 {
		return
	}
	rest := stmt[colon+1:]
	if len(rest) == 0 {
		p.pending = true
		p.pendTool = tool
		return
	}
	p.stack = append(p.stack, pyBlock{first: true, tool: tool, doc: true})
	p.processLine(rest)
	p.stack = p.stack[:len(p.stack)-1]
}

func (p *pyParser) exempt(b *pyBlock) bool {
	if len(p.stack) == 1 && p.usesDoc {
		return true
	}
	return b.tool
}

func (p *pyParser) recordDocstring(stmt []pyToken, lits []*pyStringLit) {
	var body strings.Builder
	for _, lit := range lits {
		body.WriteString(lit.content)
	}
	p.recordStringBlock(stmt[0].line, stmtEndLine(stmt), body.String())
}

func (p *pyParser) recordStringBlock(start, end int, content string) {
	var lines []string
	for _, t := range strings.Split(content, "\n") {
		if t = strings.TrimSpace(t); t != "" {
			lines = append(lines, "# "+t)
		}
	}
	if len(lines) == 0 {
		return
	}
	p.commentRun = false
	p.blocks = append(p.blocks, commentBlock{start: start, end: end, lines: lines, hash: true})
}

func isOp(t pyToken, s string) bool {
	return t.kind == tkOp && t.text == s
}

func stmtEndLine(stmt []pyToken) int {
	last := stmt[len(stmt)-1]
	if last.kind == tkString && last.lit != nil {
		return last.lit.end
	}
	return last.line
}

func headerColon(stmt []pyToken) int {
	depth := 0
	for i, t := range stmt {
		switch {
		case isOp(t, "(") || isOp(t, "[") || isOp(t, "{"):
			depth++
		case isOp(t, ")") || isOp(t, "]") || isOp(t, "}"):
			depth--
		case isOp(t, ":") && depth == 0:
			return i
		}
	}
	return -1
}

func isDefClass(stmt []pyToken) bool {
	if len(stmt) == 0 || stmt[0].kind != tkName {
		return false
	}
	if stmt[0].text == "def" || stmt[0].text == "class" {
		return true
	}
	return stmt[0].text == "async" && len(stmt) > 1 && stmt[1].kind == tkName && stmt[1].text == "def"
}

func isDefToks(stmt []pyToken) bool {
	if len(stmt) == 0 || stmt[0].kind != tkName {
		return false
	}
	if stmt[0].text == "def" {
		return true
	}
	return stmt[0].text == "async" && len(stmt) > 1 && stmt[1].kind == tkName && stmt[1].text == "def"
}

func decorWordToks(stmt []pyToken) string {
	var last string
	for _, t := range stmt[1:] {
		if isOp(t, "(") {
			break
		}
		if t.kind == tkName {
			last = t.text
		}
	}
	return last
}

func isToolDecor(decor []string) bool {
	for _, d := range decor {
		if toolWords[d] {
			return true
		}
	}
	return false
}

// Why: a docstring may be parenthesized, so matching outer parens are stripped before checking that every token is a plain string literal.
func docstringOf(stmt []pyToken) ([]*pyStringLit, bool) {
	st := stripOuterParens(stmt)
	if len(st) == 0 {
		return nil, false
	}
	var lits []*pyStringLit
	for _, t := range st {
		if t.kind != tkString || t.lit.isBytes || t.lit.isFString {
			return nil, false
		}
		lits = append(lits, t.lit)
	}
	return lits, true
}

func stripOuterParens(stmt []pyToken) []pyToken {
	for len(stmt) >= 2 && isOp(stmt[0], "(") && isOp(stmt[len(stmt)-1], ")") && outerParensMatch(stmt) {
		stmt = stmt[1 : len(stmt)-1]
	}
	return stmt
}

func outerParensMatch(stmt []pyToken) bool {
	depth := 0
	for i, t := range stmt {
		switch {
		case isOp(t, "(") || isOp(t, "[") || isOp(t, "{"):
			depth++
		case isOp(t, ")") || isOp(t, "]") || isOp(t, "}"):
			depth--
		}
		if depth == 0 {
			return i == len(stmt)-1
		}
	}
	return false
}
