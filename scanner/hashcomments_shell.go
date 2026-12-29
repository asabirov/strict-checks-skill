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

// Why: command frames hold their own depth and heredocs, so a closing parenthesis or heredoc body never belongs to the wrong frame.
type shellFrame struct {
	heredocs   []heredoc
	parenDepth int
	kind       byte
	inWord     bool
}

const (
	shCmd   = 'c'
	shSub   = 's'
	shParen = 'p'
	shBt    = '`'
	shAr    = 'a'
	shSq    = '\''
	shDq    = '"'
	shPe    = '{'
)

type shellScanner struct {
	src      string
	quoteErr string
	frames   []shellFrame
	commentAccumulator
	pos       int
	line      int
	quoteLine int
	lineStart bool
}

func shellBlocks(src string) ([]commentBlock, error) {
	s := &shellScanner{src: src, frames: []shellFrame{{kind: shCmd}}, line: 1, lineStart: true}
	s.scan()
	if len(s.frames[0].heredocs) > 0 {
		h := s.frames[0].heredocs[0]
		return nil, fmt.Errorf("unfinished heredoc %q starting at line %d", h.word, h.line)
	}
	if s.quoteErr != "" {
		return nil, fmt.Errorf("%s", s.quoteErr)
	}
	if len(s.frames) > 1 {
		return nil, fmt.Errorf("unfinished quote or substitution starting at line %d", s.quoteLine)
	}
	return s.blocks, nil
}

func (s *shellScanner) scan() {
	for s.pos < len(s.src) {
		switch s.top().kind {
		case shCmd, shSub, shParen, shBt:
			s.scanCmd()
		case shSq:
			s.scanSq()
		case shDq:
			s.scanDq()
		case shPe:
			s.scanPe()
		case shAr:
			s.scanAr()
		}
	}
}

func isCmdKind(kind byte) bool {
	return kind == shCmd || kind == shSub || kind == shParen || kind == shBt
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

// Why: a closed substitution or subshell is one word in the parent command.
func (s *shellScanner) parentWord() {
	if isCmdKind(s.top().kind) {
		s.top().inWord = true
	}
}

func (s *shellScanner) scanCmd() {
	top := s.top()
	c := s.src[s.pos]
	switch c {
	case '\n':
		s.pos++
		s.line++
		s.lineStart = true
		top.inWord = false
		s.readHeredocs()
	case ' ', '\t':
		top.inWord = false
		s.pos++
	case '#':
		s.hash()
	case '\\':
		s.backslash()
	case '\'', '"':
		s.push(shellFrame{kind: c})
		s.lineStart = false
		s.pos++
	case '`':
		s.backtick()
		s.lineStart = false
	case '$':
		s.scanDollar()
		s.lineStart = false
	case '(':
		s.openParen()
		s.lineStart = false
	case ')':
		s.closeParen()
		s.lineStart = false
	case '<':
		s.scanLess()
		s.lineStart = false
	case ';', '|', '&', '>':
		top.inWord = false
		s.lineStart = false
		s.pos++
	default:
		top.inWord = true
		s.lineStart = false
		s.pos++
	}
}

func (s *shellScanner) hash() {
	if !s.top().inWord {
		if s.lineStart {
			s.recordComment()
		} else {
			s.skipToNewline()
		}
		return
	}
	s.top().inWord = true
	s.lineStart = false
	s.pos++
}

func (s *shellScanner) recordComment() {
	start := s.pos
	s.skipToNewline()
	s.add(s.line-1, strings.TrimSpace(s.src[start:s.pos]))
}

func (s *shellScanner) skipToNewline() {
	for s.pos < len(s.src) && s.src[s.pos] != '\n' {
		s.pos++
	}
}

func (s *shellScanner) backslash() {
	if s.pos+1 < len(s.src) && s.src[s.pos+1] == '\n' {
		s.pos += 2
		s.line++
		s.lineStart = true
		return
	}
	s.top().inWord = true
	if s.pos+1 < len(s.src) {
		s.pos += 2
	} else {
		s.pos++
	}
	s.lineStart = false
}

func (s *shellScanner) backtick() {
	if s.top().kind == shBt {
		s.pop()
		s.parentWord()
	} else {
		s.push(shellFrame{kind: shBt})
	}
	s.pos++
}

func (s *shellScanner) openParen() {
	if s.pos+1 < len(s.src) && s.src[s.pos+1] == '(' && s.dparenArith() {
		s.push(shellFrame{kind: shAr})
		s.pos += 2
		return
	}
	s.push(shellFrame{kind: shParen})
	s.pos++
}

// Why: bash parses "((...))" as arithmetic only when the matching ')' is followed by ')'; otherwise it is two nested subshells (parse_arith_cmd).
func (s *shellScanner) dparenArith() bool {
	i := s.pos + 2
	depth := 0
	for i < len(s.src) {
		switch s.src[i] {
		case '\\':
			i += 2
		case '\'':
			i = s.skipLookaheadQuote(i, '\'')
		case '"':
			i = s.skipLookaheadQuote(i, '"')
		case '(':
			depth++
			i++
		case ')':
			if depth == 0 {
				return i+1 < len(s.src) && s.src[i+1] == ')'
			}
			depth--
			i++
		default:
			i++
		}
	}
	return false
}

func (s *shellScanner) skipLookaheadQuote(i int, q byte) int {
	i++
	for i < len(s.src) && s.src[i] != q {
		if s.src[i] == '\\' && q == '"' {
			i += 2
			continue
		}
		i++
	}
	return i + 1
}

func (s *shellScanner) closeParen() {
	top := s.top()
	if top.kind == shSub || top.kind == shParen {
		if top.parenDepth == 0 {
			s.pop()
			s.parentWord()
		} else {
			top.parenDepth--
		}
	} else {
		top.inWord = true
	}
	s.pos++
}

func (s *shellScanner) scanSq() {
	if s.src[s.pos] == '\n' {
		s.line++
		s.lineStart = true
	}
	if s.src[s.pos] == '\'' {
		s.pop()
		s.parentWord()
	}
	s.pos++
}

func (s *shellScanner) scanDq() {
	switch s.src[s.pos] {
	case '\n':
		s.line++
		s.lineStart = true
		s.pos++
	case '\\':
		s.dqBackslash()
	case '"':
		s.pop()
		s.parentWord()
		s.pos++
	case '`':
		s.push(shellFrame{kind: shBt})
		s.pos++
	case '$':
		s.scanDollar()
	default:
		s.pos++
	}
}

func (s *shellScanner) dqBackslash() {
	if s.pos+1 < len(s.src) {
		s.pos += 2
	} else {
		s.pos++
	}
}

func (s *shellScanner) scanPe() {
	switch s.src[s.pos] {
	case '\n':
		s.line++
		s.lineStart = true
		s.pos++
	case '}':
		s.pop()
		s.pos++
	case '$':
		s.scanDollar()
	case '\'', '"':
		s.push(shellFrame{kind: s.src[s.pos]})
		s.pos++
	case '`':
		s.push(shellFrame{kind: shBt})
		s.pos++
	case '\\':
		s.dqBackslash()
	default:
		s.pos++
	}
}

func (s *shellScanner) scanAr() {
	switch s.src[s.pos] {
	case '\n':
		s.line++
		s.lineStart = true
		s.pos++
	case '(':
		s.top().parenDepth++
		s.pos++
	case ')':
		switch {
		case s.top().parenDepth > 0:
			s.top().parenDepth--
			s.pos++
		case s.pos+1 < len(s.src) && s.src[s.pos+1] == ')':
			s.pop()
			s.parentWord()
			s.pos += 2
		default:
			s.pos++
		}
	case '$':
		s.scanDollar()
	case '\'', '"':
		s.push(shellFrame{kind: s.src[s.pos]})
		s.pos++
	case '`':
		s.push(shellFrame{kind: shBt})
		s.pos++
	case '\\':
		s.dqBackslash()
	default:
		s.pos++
	}
}

// Why: one dispatch handles $(), $(( )) and ${ } so each is marked a word once.
func (s *shellScanner) scanDollar() {
	s.top().inWord = true
	if s.pos+1 >= len(s.src) {
		s.pos++
		return
	}
	switch s.src[s.pos+1] {
	case '(':
		if s.pos+2 < len(s.src) && s.src[s.pos+2] == '(' {
			s.push(shellFrame{kind: shAr})
			s.pos += 3
			return
		}
		s.push(shellFrame{kind: shSub})
		s.pos += 2
	case '{':
		s.push(shellFrame{kind: shPe})
		s.pos += 2
	default:
		s.pos++
	}
}

func (s *shellScanner) scanLess() {
	top := s.top()
	if s.pos+1 >= len(s.src) || s.src[s.pos+1] != '<' {
		top.inWord = false
		s.pos++
		return
	}
	if s.pos+2 < len(s.src) && s.src[s.pos+2] == '<' {
		top.inWord = false
		s.pos += 3
		return
	}
	word, strip, next, quoteOpen, ok := heredocAfter(s.src, s.pos+2)
	if !ok {
		top.inWord = false
		s.pos = next
		return
	}
	if quoteOpen {
		s.quoteErr = fmt.Sprintf("unfinished quote in heredoc delimiter starting at line %d", s.line)
	}
	top.heredocs = append(top.heredocs, heredoc{word: word, stripTabs: strip, line: s.line})
	s.pos = next
	top.inWord = false
}

// Why: read in declaration order so an inner heredoc body is consumed first.
func (s *shellScanner) readHeredocs() {
	for len(s.top().heredocs) > 0 {
		if !s.readHeredocBody(s.top().heredocs[0]) {
			return
		}
		s.top().heredocs = s.top().heredocs[1:]
	}
}

func (s *shellScanner) readHeredocBody(h heredoc) bool {
	for s.pos < len(s.src) {
		lineEnd := s.pos
		for lineEnd < len(s.src) && s.src[lineEnd] != '\n' {
			lineEnd++
		}
		line := s.src[s.pos:lineEnd]
		s.pos = lineEnd
		if s.pos < len(s.src) && s.src[s.pos] == '\n' {
			s.pos++
			s.line++
			s.lineStart = true
		}
		if h.stripTabs {
			line = strings.TrimLeft(line, "\t")
		}
		if line == h.word {
			return true
		}
	}
	return false
}
