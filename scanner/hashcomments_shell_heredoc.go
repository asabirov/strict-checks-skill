package main

import "strings"

func heredocAfter(src string, i int) (word string, stripTabs bool, next int, quoteOpen bool, ok bool) {
	j := i
	stripTabs, j = heredocStripDash(src, j)
	j = skipHeredocSpaces(src, j)
	word, j, ok, quoteOpen = heredocWord(src, j)
	return word, stripTabs, j, quoteOpen, ok
}

func heredocStripDash(src string, j int) (bool, int) {
	if j < len(src) && src[j] == '-' {
		return true, j + 1
	}
	return false, j
}

func skipHeredocSpaces(src string, j int) int {
	for j < len(src) && (src[j] == ' ' || src[j] == '\t') {
		j++
	}
	return j
}

func heredocWord(src string, j int) (string, int, bool, bool) {
	var b strings.Builder
	start := j
	quoted := false
	openQuote := false
	for j < len(src) {
		switch src[j] {
		case '\\':
			if j+1 < len(src) && src[j+1] == '\n' {
				j += 2
				continue
			}
			quoted = true
			j = heredocBackslash(&b, src, j)
		case '\'', '"':
			quoted = true
			j, openQuote = heredocQuoted(&b, src, j)
		case '\n', ' ', '\t', ';', '|', '&', '<', '>', '(', ')':
			return heredocWordDone(b.String(), j, start, quoted, openQuote)
		default:
			b.WriteByte(src[j])
			j++
		}
	}
	return heredocWordDone(b.String(), j, start, quoted, openQuote)
}

func heredocWordDone(word string, j, start int, quoted, openQuote bool) (string, int, bool, bool) {
	if j == start && !quoted {
		return "", j, false, false
	}
	return word, j, true, openQuote
}

func heredocBackslash(b *strings.Builder, src string, j int) int {
	if j+1 < len(src) {
		b.WriteByte(src[j+1])
		return j + 2
	}
	return j + 1
}

// Why: bash removes a backslash-newline inside a quoted heredoc delimiter.
func heredocQuoted(b *strings.Builder, src string, j int) (int, bool) {
	q := src[j]
	j++
	for j < len(src) && src[j] != q && src[j] != '\n' {
		c := src[j]
		if c == '\\' && j+1 < len(src) && src[j+1] == '\n' {
			j += 2
			continue
		}
		if c == '\\' && q == '"' && j+1 < len(src) && isDqEscape(src[j+1]) {
			b.WriteByte(src[j+1])
			j += 2
			continue
		}
		b.WriteByte(c)
		j++
	}
	if j >= len(src) || src[j] == '\n' {
		return j, true
	}
	return j + 1, false
}

func isDqEscape(c byte) bool {
	return c == '$' || c == '`' || c == '"' || c == '\\'
}
