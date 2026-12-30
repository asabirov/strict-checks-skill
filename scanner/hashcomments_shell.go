package main

import (
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

// Why: mksh and zsh parse constructs that bash does not, so the dialect comes from the shebang.
func shellVariant(src string) syntax.LangVariant {
	switch shebangInterp(firstLineOf(src)) {
	case "zsh":
		return syntax.LangZsh
	case "mksh":
		return syntax.LangMirBSDKorn
	default:
		return syntax.LangBash
	}
}

func shellBlocks(src string) ([]commentBlock, error) {
	parser := syntax.NewParser(syntax.KeepComments(true), syntax.Variant(shellVariant(src)))
	file, err := parser.Parse(strings.NewReader(src), "")
	if err != nil {
		return nil, err
	}
	lines := strings.Split(src, "\n")
	var acc commentAccumulator
	syntax.Walk(file, func(n syntax.Node) bool {
		c, ok := n.(*syntax.Comment)
		if !ok {
			return true
		}
		if shellWholeLine(lines, c) {
			acc.add(int(c.Hash.Line())-1, strings.TrimSpace("#"+c.Text))
		}
		return true
	})
	return acc.blocks, nil
}

func shellWholeLine(lines []string, c *syntax.Comment) bool {
	line := int(c.Hash.Line())
	col := int(c.Hash.Col())
	if line < 1 || line > len(lines) || col < 1 {
		return false
	}
	if col-1 > len(lines[line-1]) {
		return false
	}
	return strings.Trim(lines[line-1][:col-1], " \t") == ""
}
