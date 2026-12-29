package main

import (
	"fmt"
	"strings"
)

type heredoc struct {
	word      string
	stripTabs bool
	line      int
}

type shellFrame struct {
	kind   byte
	inWord bool
}

const (
	shCmd = 'c'
	shSub = 's'
	shPe  = '{'
	shAr  = 'a'
	shSq  = '\''
	shDq  = '"'
	shBt  = '`'
)

type shellScanner struct {
	frames   []shellFrame
	heredocs []heredoc
	commentAccumulator
	line      int
	quoteLine int
	quoteErr  string
}

func newShellScanner() *shellScanner {
	return &shellScanner{frames: []shellFrame{{kind: shCmd}}}
}

func shellBlocks(src string) ([]commentBlock, error) {
	s := newShellScanner()
	lines := strings.Split(src, "\n")
	for i, raw := range lines {
		s.line = i + 1
		s.lineProcess(i, raw)
	}
	if len(s.heredocs) > 0 {
		return nil, fmt.Errorf("unfinished heredoc %q starting at line %d", s.heredocs[0].word, s.heredocs[0].line)
	}
	if s.quoteErr != "" {
		return nil, fmt.Errorf("%s", s.quoteErr)
	}
	if len(s.frames) > 1 {
		return nil, fmt.Errorf("unfinished quote or substitution starting at line %d", s.quoteLine)
	}
	return s.blocks, nil
}

func (s *shellScanner) lineProcess(i int, raw string) {
	if len(s.heredocs) > 0 {
		s.heredocLine(raw)
		return
	}
	if top := s.top(); (top.kind == shCmd || top.kind == shSub) && !top.inWord {
		rest := strings.TrimLeft(raw, " \t")
		if strings.HasPrefix(rest, "#") {
			s.add(i, strings.TrimSpace(rest))
			return
		}
	}
	continued := s.scanLine(raw)
	if !continued {
		if top := s.top(); top.kind == shCmd || top.kind == shSub {
			top.inWord = false
		}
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
	if top := s.top(); top.kind == shCmd || top.kind == shSub {
		top.inWord = false
	}
}

func (s *shellScanner) top() *shellFrame {
	return &s.frames[len(s.frames)-1]
}

func (s *shellScanner) push(f shellFrame) {
	if len(s.frames) == 1 {
		s.quoteLine = s.line
	}
	s.frames = append(s.frames, f)
}

func (s *shellScanner) pop() {
	s.frames = s.frames[:len(s.frames)-1]
}

func (s *shellScanner) scanLine(line string) bool {
	continued := false
	for j := 0; j < len(line); j++ {
		top := s.top()
		switch top.kind {
		case shCmd, shSub:
			var c bool
			j, c = s.scanCmdText(line, j, top.kind == shSub)
			if c {
				continued = true
			}
		case shSq:
			if line[j] == '\'' {
				s.pop()
			}
		case shDq:
			j = s.scanDq(line, j)
		case shBt:
			j = s.scanBt(line, j)
		case shPe:
			j = s.scanPe(line, j)
		case shAr:
			j = s.scanAr(line, j)
		}
	}
	return continued
}

func (s *shellScanner) scanCmdText(line string, j int, closeParen bool) (int, bool) {
	c := line[j]
	switch c {
	case ' ', '\t':
		s.top().inWord = false
	case '\\':
		if j+1 >= len(line) {
			return j, true
		}
		s.top().inWord = true
		return j + 1, false
	case '\'', '"', '`':
		s.top().inWord = true
		s.push(shellFrame{kind: c})
	case '$':
		return s.scanDollarCmd(line, j), false
	case '#':
		if !s.top().inWord {
			return len(line), false
		}
	case '<':
		return s.scanLess(line, j), false
	case '(':
		if j+1 < len(line) && line[j+1] == '(' {
			s.top().inWord = true
			s.push(shellFrame{kind: shAr})
			return j + 1, false
		}
		s.top().inWord = false
	case ')':
		if closeParen {
			s.pop()
			s.top().inWord = true
			return j, false
		}
		s.top().inWord = false
	case ';', '|', '&', '>':
		s.top().inWord = false
	default:
		s.top().inWord = true
	}
	return j, false
}

func (s *shellScanner) scanDollarCmd(line string, j int) int {
	s.top().inWord = true
	if j+1 >= len(line) {
		return j
	}
	switch line[j+1] {
	case '(':
		if j+2 < len(line) && line[j+2] == '(' {
			s.push(shellFrame{kind: shAr})
			return j + 2
		}
		s.push(shellFrame{kind: shSub})
		return j + 1
	case '{':
		s.push(shellFrame{kind: shPe})
		return j + 1
	}
	return j
}

func (s *shellScanner) scanLess(line string, j int) int {
	if j+1 >= len(line) || line[j+1] != '<' {
		s.top().inWord = false
		return j
	}
	if j+2 < len(line) && line[j+2] == '<' {
		s.top().inWord = false
		return j + 2
	}
	w, strip, next, quoteOpen, ok := heredocAfter(line, j+2)
	if ok {
		if quoteOpen {
			s.quoteErr = fmt.Sprintf("unfinished quote in heredoc delimiter starting at line %d", s.line)
		}
		s.heredocs = append(s.heredocs, heredoc{word: w, stripTabs: strip, line: s.line})
		s.top().inWord = false
		return next - 1
	}
	s.top().inWord = false
	return j
}

func (s *shellScanner) scanDq(line string, j int) int {
	c := line[j]
	switch c {
	case '\\':
		if j+1 < len(line) {
			return j + 1
		}
	case '"':
		s.pop()
	case '`':
		s.push(shellFrame{kind: shBt})
	case '$':
		return s.scanDollarNested(line, j)
	}
	return j
}

func (s *shellScanner) scanBt(line string, j int) int {
	c := line[j]
	switch c {
	case '\\':
		if j+1 < len(line) {
			return j + 1
		}
	case '`':
		s.pop()
	}
	return j
}

func (s *shellScanner) scanPe(line string, j int) int {
	c := line[j]
	switch c {
	case '}':
		s.pop()
	case '$':
		return s.scanDollarNested(line, j)
	case '\'', '"', '`':
		s.push(shellFrame{kind: c})
	case '\\':
		if j+1 < len(line) {
			return j + 1
		}
	}
	return j
}

func (s *shellScanner) scanAr(line string, j int) int {
	c := line[j]
	switch c {
	case ')':
		if j+1 < len(line) && line[j+1] == ')' {
			s.pop()
			return j + 1
		}
	case '$':
		return s.scanDollarNested(line, j)
	case '\'', '"', '`':
		s.push(shellFrame{kind: c})
	case '\\':
		if j+1 < len(line) {
			return j + 1
		}
	}
	return j
}

func (s *shellScanner) scanDollarNested(line string, j int) int {
	if j+1 >= len(line) {
		return j
	}
	switch line[j+1] {
	case '(':
		if j+2 < len(line) && line[j+2] == '(' {
			s.push(shellFrame{kind: shAr})
			return j + 2
		}
		s.push(shellFrame{kind: shSub})
		return j + 1
	case '{':
		s.push(shellFrame{kind: shPe})
		return j + 1
	}
	return j
}

func heredocAfter(line string, i int) (word string, stripTabs bool, next int, quoteOpen bool, ok bool) {
	j := i
	stripTabs, j = heredocStripDash(line, j)
	j = skipSpaces(line, j)
	word, j, ok, quoteOpen = heredocWord(line, j)
	if !ok {
		return "", false, j, false, false
	}
	return word, stripTabs, j, quoteOpen, true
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

func heredocWord(line string, j int) (string, int, bool, bool) {
	var b strings.Builder
	start := j
	quoted := false
	openQuote := false
	for j < len(line) {
		switch line[j] {
		case '\\':
			quoted = true
			j = heredocBackslash(&b, line, j)
		case '\'', '"':
			quoted = true
			j, openQuote = heredocQuoted(&b, line, j)
		case ' ', '\t', ';', '|', '&', '<', '>', '(', ')':
			word, next, ok := heredocWordDone(b.String(), j, start, quoted)
			return word, next, ok, openQuote
		default:
			b.WriteByte(line[j])
			j++
		}
	}
	word, next, ok := heredocWordDone(b.String(), j, start, quoted)
	return word, next, ok, openQuote
}

func heredocWordDone(word string, j, start int, quoted bool) (string, int, bool) {
	if j == start && !quoted {
		return "", j, false
	}
	return word, j, true
}

func heredocBackslash(b *strings.Builder, line string, j int) int {
	if j+1 < len(line) {
		b.WriteByte(line[j+1])
		return j + 2
	}
	return j + 1
}

func heredocQuoted(b *strings.Builder, line string, j int) (int, bool) {
	q := line[j]
	j++
	for j < len(line) && line[j] != q {
		c := line[j]
		if c == '\\' && q == '"' && j+1 < len(line) && isDqEscape(line[j+1]) {
			b.WriteByte(line[j+1])
			j += 2
			continue
		}
		b.WriteByte(c)
		j++
	}
	if j >= len(line) {
		return j, true
	}
	return j + 1, false
}

func isDqEscape(c byte) bool {
	return c == '$' || c == '`' || c == '"' || c == '\\'
}
