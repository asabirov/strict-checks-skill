package main

import "testing"

func TestPythonParenthesizedDocstrings(t *testing.T) {
	checkPythonBlocks(t, []pythonBlockCase{
		{
			name: "a parenthesized docstring closed on the next line",
			src:  "('Doc.'\n)\n",
			want: map[int][]string{1: {"# Doc."}},
		},
		{
			name: "a doubly parenthesized docstring",
			src:  "(('Doc.'))\n",
			want: map[int][]string{1: {"# Doc."}},
		},
		{
			name: "an inline comment after the opening parenthesis",
			src:  "( # comment\n 'Doc.'\n)\n",
			want: map[int][]string{1: {"# Doc."}},
		},
		{
			name: "a parenthesized tuple is not a docstring",
			src:  "(\n 'Doc.',\n)\n",
			want: map[int][]string{},
		},
		{
			name: "a parenthesized concatenation is not a docstring",
			src:  "(\n 'Doc.' + 'More.'\n)\n",
			want: map[int][]string{},
		},
		{
			name: "an operator after the closing parenthesis",
			src:  "('Doc.') + 'More.'\n",
			want: map[int][]string{},
		},
		{
			name: "a continued parenthesized docstring keeps its value",
			src:  "(\n'Doc.' \\\n'More.'\n)\n",
			want: map[int][]string{1: {"# Doc.More."}},
		},
		{
			name: "a continued parenthesized docstring with two joins",
			src:  "(\n'A' \\\n'B' \\\n'C'\n)\n",
			want: map[int][]string{1: {"# ABC"}},
		},
		{
			name: "a comment inside a bracket is a comment",
			src:  "__all__ = [\n    # Two major classes\n    'Decimal',\n]\n",
			want: map[int][]string{2: {"# Two major classes"}},
		},
	})
}
