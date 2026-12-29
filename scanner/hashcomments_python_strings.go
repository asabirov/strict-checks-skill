package main

type docstring struct {
	content   int
	end       int
	tail      int
	quote     byte
	triple    bool
	raw       bool
	closed    bool
	isBytes   bool
	isFString bool
}

func stringLiteral(raw string, j int) (docstring, bool) {
	var d docstring
	prefix, q := docStringPrefix(raw, j)
	if q < 0 {
		return d, false
	}
	setDocPrefix(&d, prefix)
	d.quote = raw[q]
	d.triple = q+2 < len(raw) && raw[q+1] == d.quote && raw[q+2] == d.quote
	d.content = q + 1
	if d.triple {
		d.content = q + 3
	}
	d.end, d.closed = scanStringEnd(raw, d.content, d.quote, d.triple, d.raw)
	return d, true
}

func parenCandidate(raw string, j int) bool {
	m := skipDocSpaces(raw, j+1)
	if m >= len(raw) {
		return true
	}
	lit, ok := stringLiteral(raw, m)
	if !ok {
		return false
	}
	return !lit.closed
}

func parseDocstring(raw string, j int) (docstring, bool) {
	var d docstring
	paren := false
	if raw[j] == '(' {
		paren = true
		j = skipDocSpaces(raw, j+1)
		if j >= len(raw) {
			return d, false
		}
	}
	lit, ok := stringLiteral(raw, j)
	if !ok {
		return d, false
	}
	d = lit
	if !d.closed {
		return d, !paren && d.triple
	}
	tail, ok := docTailOK(raw, d, paren)
	if !ok {
		return d, false
	}
	d.tail = tail
	return d, true
}

func skipDocSpaces(raw string, j int) int {
	for j < len(raw) && (raw[j] == ' ' || raw[j] == '\t') {
		j++
	}
	return j
}

func docStringPrefix(raw string, j int) (string, int) {
	k := j
	for k < len(raw) && isStringPrefix(raw[j:k+1]) {
		k++
	}
	if k >= len(raw) || (raw[k] != '\'' && raw[k] != '"') {
		return raw[j:k], -1
	}
	return raw[j:k], k
}

func setDocPrefix(d *docstring, prefix string) {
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

func docTailOK(raw string, d docstring, paren bool) (int, bool) {
	m := d.end
	for m < len(raw) && (raw[m] == ' ' || raw[m] == '\t') {
		m++
	}
	if !paren {
		switch {
		case m >= len(raw), raw[m] == '#':
			return -1, true
		case raw[m] == ';':
			return skipDocSpaces(raw, m+1), true
		}
		return -1, false
	}
	if m >= len(raw) || raw[m] != ')' {
		return -1, false
	}
	m = skipDocSpaces(raw, m+1)
	switch {
	case m >= len(raw), raw[m] == '#':
		return -1, true
	case raw[m] == ';':
		return skipDocSpaces(raw, m+1), true
	}
	return -1, false
}
