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

type shellScanner struct {
	stack    []byte
	heredocs []heredoc
	commentAccumulator
	line      int
	quoteLine int
	inWord    bool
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
		switch line[j] {
		case ' ', '\t':
			s.inWord = false
		case '\\':
			s.inWord = true
			if j+1 >= len(line) {
				return true
			}
			j++
		case '\'', '"', '`':
			s.push(line[j])
			s.inWord = true
		case '$':
			j = s.scanDollar(line, j)
		case '#':
			if !s.inWord {
				return false
			}
		case '<':
			j = s.scanLess(line, j)
		case ';', '|', '&', '(', ')', '>':
			s.inWord = false
		default:
			s.inWord = true
		}
	}
	return false
}

func (s *shellScanner) scanDollar(line string, j int) int {
	if j+1 < len(line) && (line[j+1] == '(' || line[j+1] == '{') {
		s.push(line[j+1])
		j++
	}
	s.inWord = true
	return j
}

func (s *shellScanner) scanLess(line string, j int) int {
	if j+1 >= len(line) || line[j+1] != '<' {
		s.inWord = false
		return j
	}
	if j+2 < len(line) && line[j+2] == '<' {
		s.inWord = false
		return j + 2
	}
	w, strip, next, ok := heredocAfter(line, j+2)
	if ok {
		s.heredocs = append(s.heredocs, heredoc{word: w, stripTabs: strip, line: s.line})
		s.inWord = false
		return next - 1
	}
	s.inWord = false
	return j
}

func (s *shellScanner) scanStack(line string, j int) int {
	top := s.stack[len(s.stack)-1]
	switch top {
	case '\'':
		if line[j] == '\'' {
			s.pop()
		}
	case '"', '`':
		return s.scanInQuote(line, j, top)
	case '(', '{':
		return s.scanInSubst(line, j, top)
	}
	return j
}

func (s *shellScanner) scanInQuote(line string, j int, q byte) int {
	if line[j] == '\\' {
		return j + 1
	}
	if line[j] == q {
		s.pop()
		return j
	}
	if q == '"' {
		if line[j] == '`' {
			s.push('`')
			return j
		}
		if line[j] == '$' && j+1 < len(line) && (line[j+1] == '(' || line[j+1] == '{') {
			s.push(line[j+1])
			return j + 1
		}
	}
	return j
}

func (s *shellScanner) scanInSubst(line string, j int, open byte) int {
	switch line[j] {
	case '\'', '"', '`':
		s.push(line[j])
	case '\\':
		return j + 1
	case '$':
		if j+1 < len(line) && (line[j+1] == '(' || line[j+1] == '{') {
			s.push(line[j+1])
			return j + 1
		}
	case '(':
		if open == '(' {
			s.push('(')
		}
	case ')':
		if open == '(' {
			s.pop()
		}
	case '}':
		if open == '{' {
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
		switch line[j] {
		case '\\':
			quoted = true
			j = heredocBackslash(&b, line, j)
		case '\'', '"':
			quoted = true
			j = heredocQuoted(&b, line, j)
		case ' ', '\t', ';', '|', '&', '<', '>', '(', ')':
			return heredocWordDone(b.String(), j, start, quoted)
		default:
			b.WriteByte(line[j])
			j++
		}
	}
	return heredocWordDone(b.String(), j, start, quoted)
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

func heredocQuoted(b *strings.Builder, line string, j int) int {
	q := line[j]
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
	return j
}
