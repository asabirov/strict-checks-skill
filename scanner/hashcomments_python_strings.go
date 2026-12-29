package main

import (
	"unicode"
)

type pyStringLit struct {
	content   string
	start     int
	end       int
	quote     byte
	triple    bool
	raw       bool
	isBytes   bool
	isFString bool
	closed    bool
}

func isPyIdentStart(r rune) bool {
	return r == '_' || unicode.IsLetter(r)
}

func isPyIdentChar(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r)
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

func setDocPrefix(d *pyStringLit, prefix string) {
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
}

// Why: raw and plain literals close at the same quote, so one scanner serves both.
func scanStringEnd(line string, start int, quote byte, triple bool) (int, bool) {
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

func quoteEnd(i int, line string, quote byte, triple bool) (int, bool) {
	if !triple {
		return 1, true
	}
	if i+2 < len(line) && line[i+1] == quote && line[i+2] == quote {
		return 3, true
	}
	return 0, false
}
