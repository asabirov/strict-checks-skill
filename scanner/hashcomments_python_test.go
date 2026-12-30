package main

import (
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func checkPythonBlocks(t *testing.T, cases []blockCase) {
	t.Helper()
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 not on PATH")
	}
	dir := t.TempDir()
	paths := make([]string, len(cases))
	for i, c := range cases {
		paths[i] = filepath.Join(dir, "case_"+strconv.Itoa(i)+".py")
		write(t, paths[i], c.src)
	}
	blocks, err := pythonCommentBlocks(paths)
	if err != nil {
		t.Fatal(err)
	}
	for i, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := map[int][]string{}
			for _, b := range blocks[paths[i]] {
				got[b.start] = b.lines
			}
			if !reflect.DeepEqual(got, c.want) {
				t.Fatalf("blocks %v, want %v", got, c.want)
			}
		})
	}
}

func TestPythonBlocks(t *testing.T) {
	checkPythonBlocks(t, []blockCase{
		{
			name: "comments and docstrings",
			src:  "# top\n\"\"\"Module.\"\"\"\n\ndef f():\n    \"\"\"Doc.\"\"\"\n    return 1\n",
			want: map[int][]string{1: {"# top"}, 2: {"# Module."}, 5: {"# Doc."}},
		},
		{
			name: "hash inside a triple string is not a comment",
			src:  "text = \"\"\"\n# not a comment\n\"\"\"\n",
			want: map[int][]string{},
		},
		{
			name: "a triple string that is not a docstring",
			src:  "x = \"\"\"\n# not a comment\n\"\"\"\n",
			want: map[int][]string{},
		},
		{
			name: "module docstring with __doc__",
			src:  "\"\"\"Module.\"\"\"\nprint(__doc__)\n",
			want: map[int][]string{},
		},
		{
			name: "tool decorator docstring",
			src:  "@click.command\ndef f():\n    \"\"\"Shown to users.\"\"\"\n    return 1\n",
			want: map[int][]string{},
		},
		{
			name: "tool decorator with a call",
			src:  "@app.group()\ndef f():\n    \"\"\"Shown.\"\"\"\n",
			want: map[int][]string{},
		},
		{
			name: "a Why docstring",
			src:  "def f():\n    \"\"\"Why: the provider.\"\"\"\n",
			want: map[int][]string{2: {"# Why: the provider."}},
		},
		{
			name: "a class docstring is checked",
			src:  "class C:\n    \"\"\"A container.\"\"\"\n",
			want: map[int][]string{2: {"# A container."}},
		},
		{
			name: "a class with a tool decorator is checked",
			src:  "@click.group\nclass C:\n    \"\"\"A container.\"\"\"\n",
			want: map[int][]string{3: {"# A container."}},
		},
		{
			name: "a multiline def header",
			src:  "def f(\n    x,\n):\n    \"\"\"Doc.\"\"\"\n",
			want: map[int][]string{4: {"# Doc."}},
		},
		{
			name: "a one-line def body",
			src:  "def f(): \"\"\"Doc.\"\"\"\n",
			want: map[int][]string{1: {"# Doc."}},
		},
	})
}

func TestPythonDocstringForms(t *testing.T) {
	checkPythonBlocks(t, []blockCase{
		{
			name: "a one-line class body",
			src:  "class C: \"\"\"Doc.\"\"\"\n",
			want: map[int][]string{1: {"# Doc."}},
		},
		{
			name: "a raw docstring",
			src:  "def f():\n    r\"\"\"Description.\"\"\"\n",
			want: map[int][]string{2: {"# Description."}},
		},
		{
			name: "a unicode docstring",
			src:  "def f():\n    u\"Description.\"\n",
			want: map[int][]string{2: {"# Description."}},
		},
		{
			name: "a parenthesized docstring",
			src:  "def f():\n    (\"Description.\")\n",
			want: map[int][]string{2: {"# Description."}},
		},
		{
			name: "a bytes literal is not a docstring",
			src:  "def f():\n    b\"data\"\n",
			want: map[int][]string{},
		},
		{
			name: "an f-string is not a docstring",
			src:  "def f():\n    f\"data\"\n",
			want: map[int][]string{},
		},
		{
			name: "a one-line body with a statement separator",
			src:  "def f(): 'Doc.'; return 1\n",
			want: map[int][]string{1: {"# Doc."}},
		},
		{
			name: "a multiline string in a definition header",
			src:  "def f(x=\"\"\"a\nb\"\"\"):\n    \"Doc.\"\n",
			want: map[int][]string{3: {"# Doc."}},
		},
		{
			name: "a multiline parenthesized docstring",
			src:  "(\n    'Doc.'\n)\n",
			want: map[int][]string{1: {"# Doc."}},
		},
		{
			name: "a multiline parenthesized triple docstring",
			src:  "(\"\"\"Doc.\nMore.\"\"\")\n",
			want: map[int][]string{1: {"# Doc.", "# More."}},
		},
		{
			name: "a docstring with an inline issue comment keeps its body",
			src:  "def f():\n    \"\"\"Why: required.\"\"\" # issue #12\n",
			want: map[int][]string{2: {"# Why: required."}},
		},
	})
}

func TestPythonStringEscapes(t *testing.T) {
	checkPythonBlocks(t, []blockCase{
		{
			name: "an escaped triple quote stays in the literal",
			src:  "x = \"\"\"before \\\"\"\" after\n# not a comment\n\"\"\"\n# real comment\n",
			want: map[int][]string{4: {"# real comment"}},
		},
		{
			name: "code after a closing quote is scanned",
			src:  "x = \"\"\"a\n\"\"\" + \"\"\"\n# not a comment\n\"\"\"\n",
			want: map[int][]string{},
		},
		{
			name: "a backslash-continued single-quoted string",
			src:  "x = 'foo\\\nbar'\n# real comment\n",
			want: map[int][]string{3: {"# real comment"}},
		},
		{
			name: "a raw string with an escaped quote",
			src:  "x = r\"a\\\"b\"\n# real\n",
			want: map[int][]string{2: {"# real"}},
		},
	})
}

func TestPythonDocExemption(t *testing.T) {
	checkPythonBlocks(t, []blockCase{
		{
			name: "a docstring that names __doc__ is still a docstring",
			src:  "\"\"\"Uses __doc__.\"\"\"\n",
			want: map[int][]string{1: {"# Uses __doc__."}},
		},
		{
			name: "__doc__ in a comment does not exempt the docstring",
			src:  "# __doc__ here\n\"\"\"Module.\"\"\"\n",
			want: map[int][]string{1: {"# __doc__ here"}, 2: {"# Module."}},
		},
		{
			name: "an identifier suffix does not exempt the module docstring",
			src:  "\"Module.\"\nother__doc__ = 1\n",
			want: map[int][]string{1: {"# Module."}},
		},
		{
			name: "a non-ASCII letter before __doc__ is not a boundary",
			src:  "'Doc.'\n\u00e9__doc__ = 1\n",
			want: map[int][]string{1: {"# Doc."}},
		},
		{
			name: "another non-ASCII letter before __doc__ is not a boundary",
			src:  "'Doc.'\ncaf\u00e9__doc__ = 1\n",
			want: map[int][]string{1: {"# Doc."}},
		},
		{
			name: "a combining mark after the name is not __doc__",
			src:  "'Doc.'\na\u0301__doc__ = 1\n",
			want: map[int][]string{1: {"# Doc."}},
		},
		{
			name: "a combining mark after __doc__ is not __doc__",
			src:  "'Doc.'\n__doc__\u0301 = 1\n",
			want: map[int][]string{1: {"# Doc."}},
		},
		{
			name: "another identifier start before __doc__ is not __doc__",
			src:  "'Doc.'\n\u2118__doc__ = 1\n",
			want: map[int][]string{1: {"# Doc."}},
		},
		{
			name: "a tool decorator exempts a parenthesized docstring",
			src:  "@app.command()\ndef f():\n    ('Doc.')\n",
			want: map[int][]string{},
		},
		{
			name: "a module __doc__ exempts a parenthesized docstring",
			src:  "(\n 'Doc.'\n)\nprint(__doc__)\n",
			want: map[int][]string{},
		},
		{
			name: "an attribute __doc__ exempts the module docstring",
			src:  "\"\"\"Module help.\"\"\"\n\nimport sys\n\nprint(sys.modules[__name__].__doc__)\n",
			want: map[int][]string{},
		},
	})
}

func TestPythonParenthesizedDocstrings(t *testing.T) {
	checkPythonBlocks(t, []blockCase{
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
			name: "a continued plain docstring drops its escaped newline",
			src:  "('Why: rea\\\nson.')\n",
			want: map[int][]string{1: {"# Why: reason."}},
		},
		{
			name: "a comment inside a bracket is a comment",
			src:  "__all__ = [\n    # Two major classes\n    'Decimal',\n]\n",
			want: map[int][]string{2: {"# Two major classes"}},
		},
	})
}

func TestPythonCarriageReturns(t *testing.T) {
	checkPythonBlocks(t, []blockCase{
		{
			name: "a module docstring with a carriage return",
			src:  "'Doc.'\r\n",
			want: map[int][]string{1: {"# Doc."}},
		},
		{
			name: "a function docstring with a carriage return",
			src:  "def f():\r\n 'Doc.'\r\n",
			want: map[int][]string{2: {"# Doc."}},
		},
	})
}

func TestPythonParseErrors(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 not on PATH")
	}
	for _, c := range []blockCase{
		{name: "an unescaped newline in a single-quoted string", src: "x = 'bad\n# hidden\n'\n# real\n"},
		{name: "an unfinished triple string", src: "x = \"\"\"unfinished\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			p := filepath.Join(dir, "bad.py")
			write(t, p, c.src)
			_, err := pythonCommentBlocks([]string{p})
			if err == nil || !strings.Contains(err.Error(), "bad.py:1:") {
				t.Fatalf("pythonCommentBlocks error = %v, want a parse failure naming bad.py:1", err)
			}
		})
	}
}

func TestPythonNeedsPython3(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if _, err := pythonCommentBlocks([]string{"a.py"}); err == nil || !strings.Contains(err.Error(), "needs python3") {
		t.Fatalf("pythonCommentBlocks without python3 = %v, want the needs-python3 error", err)
	}
}

func TestDocstringSpanTouchesOpeningLine(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 not on PATH")
	}
	dir := t.TempDir()
	p := filepath.Join(dir, "doc.py")
	write(t, p, "\"\"\"\nBody.\n\"\"\"\n")
	blocks, err := pythonCommentBlocks([]string{p})
	if err != nil {
		t.Fatal(err)
	}
	if len(blocks[p]) != 1 {
		t.Fatalf("got %d blocks, want 1", len(blocks[p]))
	}
	b := blocks[p][0]
	if b.start != 1 || b.end != 3 {
		t.Fatalf("span %d..%d, want 1..3", b.start, b.end)
	}
	for _, line := range []int{1, 2, 3} {
		if !b.touched(map[int]bool{line: true}) {
			t.Fatalf("line %d did not touch the docstring", line)
		}
	}
	if b.touched(map[int]bool{5: true}) {
		t.Fatal("an unrelated line touched the docstring")
	}
}

func TestPep723Delimited(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 not on PATH")
	}
	dir := t.TempDir()
	p := filepath.Join(dir, "pep.py")
	src := "#!/usr/bin/env python3\n# /// script\n# requires-python = \">=3.11\"\n# ///\n# prose here\n"
	write(t, p, src)
	blocks, err := pythonCommentBlocks([]string{p})
	if err != nil {
		t.Fatal(err)
	}
	var starts []int
	for _, b := range blocks[p] {
		if slop(b) != "" {
			starts = append(starts, b.start)
		}
	}
	if !reflect.DeepEqual(starts, []int{5}) {
		t.Fatalf("slop starts %v, want [5]", starts)
	}
}
