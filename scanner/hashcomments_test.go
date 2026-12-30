package main

import (
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

type blockCase struct {
	want map[int][]string
	name string
	src  string
}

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

func checkShellBlocks(t *testing.T, cases []blockCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			blocks, err := shellBlocks(c.src)
			if err != nil {
				t.Fatal(err)
			}
			got := map[int][]string{}
			for _, b := range blocks {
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

func TestShellBlocks(t *testing.T) {
	checkShellBlocks(t, []blockCase{
		{name: "a whole-line comment", src: "# does a thing\necho hi\n", want: map[int][]string{1: {"# does a thing"}}},
		{name: "a shebang is a comment line", src: "#!/bin/sh\necho hi\n", want: map[int][]string{1: {"#!/bin/sh"}}},
		{name: "hash inside a heredoc", src: "cat <<EOF\n# not a comment\nEOF\n", want: map[int][]string{}},
		{name: "hash inside a multi-line string", src: "echo \"start\n# not a comment\nend\"\n", want: map[int][]string{}},
		{name: "consecutive comments form one block", src: "# one\n# two\n", want: map[int][]string{1: {"# one", "# two"}}},
		{name: "a here-string is not a heredoc", src: "cat <<< \"text\"\n# after here-string\n", want: map[int][]string{2: {"# after here-string"}}},
		{name: "an arithmetic shift is not a heredoc", src: "echo $((1 << 2))\n# after shift\n", want: map[int][]string{2: {"# after shift"}}},
		{name: "a quoted heredoc delimiter", src: "cat <<\\EOF\n# not a comment\nEOF\n# real comment\n", want: map[int][]string{4: {"# real comment"}}},
		{name: "a heredoc with a redirection", src: "cat <<EOF>/dev/null\n# not a comment\nEOF\n# real comment\n", want: map[int][]string{4: {"# real comment"}}},
		{name: "a partly quoted delimiter", src: "cat <<E\"OF\"\n# not a comment\nEOF\n", want: map[int][]string{}},
		{name: "an empty quoted delimiter", src: "cat <<''\n# not a comment\n\n# real comment\n", want: map[int][]string{4: {"# real comment"}}},
		{name: "a hash in a parameter expansion", src: "echo ${x#y}\n# real comment\n", want: map[int][]string{2: {"# real comment"}}},
		{name: "a hash inside a word", src: "echo value#suffix\n# real comment\n", want: map[int][]string{2: {"# real comment"}}},
		{name: "a backslash-newline keeps the word", src: "echo value\\\n#suffix\n# real comment\n", want: map[int][]string{3: {"# real comment"}}},
		{name: "quotes inside a command substitution", src: "echo \"$(printf \"%s\" \"first\n# not a comment\nlast\")\"\n# real comment\n", want: map[int][]string{4: {"# real comment"}}},
		{name: "an arithmetic command is not a heredoc", src: "(( x = 1 << 2 ))\n# after arithmetic\n", want: map[int][]string{2: {"# after arithmetic"}}},
		{name: "a backslash in a double-quoted delimiter", src: "cat <<\"E\\OF\"\nbody\nE\\OF\n", want: map[int][]string{}},
		{name: "a continued space keeps the token boundary", src: "echo \\\n# real\n", want: map[int][]string{2: {"# real"}}},
		{name: "a comment inside a command substitution", src: "x=$(echo ok\n# don't\n)\n# real\n", want: map[int][]string{2: {"# don't"}, 4: {"# real"}}},
		{name: "a heredoc inside a command substitution", src: "x=$(cat <<'EOF'\ndon't\nEOF\n)\n# real\n", want: map[int][]string{5: {"# real"}}},
		{name: "nested arithmetic parentheses", src: "(( x = ((1)) << 2 ))\n# real\n", want: map[int][]string{2: {"# real"}}},
		{name: "nested arithmetic inside a substitution", src: "echo $(( (1 + ((2))) << 2 ))\n# real\n", want: map[int][]string{2: {"# real"}}},
		{name: "grouped arithmetic terms", src: "(( x = (a + b) * (c - d) ))\n# after\n", want: map[int][]string{2: {"# after"}}},
		{name: "a subshell inside a command substitution", src: "x=\"$( (echo ok)\n# don't\n)\"\n# real\n", want: map[int][]string{2: {"# don't"}, 4: {"# real"}}},
		{name: "nested subshells keep their comments", src: "x=\"$( (echo hi; (echo bye) )\n# inner\n)\"\n# outer\n", want: map[int][]string{2: {"# inner"}, 4: {"# outer"}}},
		{name: "two subshells inside a substitution", src: "x=\"$( (echo a)\n(echo b)\n# mid\n)\"\n# real\n", want: map[int][]string{3: {"# mid"}, 5: {"# real"}}},
		{name: "a heredoc inside a command substitution before an outer heredoc", src: "cat <<OUT $(cat <<IN\ninside\nIN\n)\noutside\nOUT\n# real\n", want: map[int][]string{7: {"# real"}}},
		{name: "two heredocs in one command", src: "cat <<A <<B\nfirst\nA\nsecond\nB\n# real\n", want: map[int][]string{6: {"# real"}}},
		{name: "a quoted delimiter continued by backslash-newline", src: "cat <<\"E\\\nOF\"\nbody\nEOF\n# real\n", want: map[int][]string{5: {"# real"}}},
		{name: "an unquoted delimiter continued by backslash-newline", src: "cat <<E\\\nOF\nbody\nEOF\n# real\n", want: map[int][]string{5: {"# real"}}},
		{name: "a delimiter word joined across lines", src: "cat <<\"A\\\nB\"\nx\nAB\n# real\n", want: map[int][]string{5: {"# real"}}},
		{name: "a backslash-newline inside double quotes", src: "echo \"a\\\nb\"\n# real\n", want: map[int][]string{3: {"# real"}}},
		{name: "a case pattern inside a command substitution", src: "x=\"$(case x in x) echo ok;; esac\n# inner\n)\"\n# real\n", want: map[int][]string{2: {"# inner"}, 4: {"# real"}}},
		{name: "an inline comment after a closing quote", src: "echo \"a\nb\" # inline\n# real\n", want: map[int][]string{3: {"# real"}}},
		{name: "a space between parentheses keeps two subshells", src: "( (cat) >&-) 5<&0\n# real\n", want: map[int][]string{2: {"# real"}}},
		{name: "an unfinished heredoc holds its hash lines as text", src: "cat <<EOF\n# not a comment\n", want: map[int][]string{}},
	})
}

func TestShellParseErrors(t *testing.T) {
	for _, c := range []blockCase{
		{name: "an unfinished double quote", src: "echo \"unfinished\n"},
		{name: "an unfinished quote in a heredoc delimiter", src: "cat <<'EOF\nbody\nEOF\n"},
		{name: "a double parenthesis that is two nested subshells", src: "((gzip -cdfq -- \"$f\" 4>&-; echo $? >&4) 3>&-) 5<&0\n# real\n"},
		{name: "a nested subshell after a pipe", src: "echo | ((cat) >&-) 5<&0\n# real\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if _, err := shellBlocks(c.src); err == nil || !strings.Contains(err.Error(), "1:") {
				t.Fatalf("shellBlocks error = %v, want a parse failure on line 1", err)
			}
		})
	}
}

func TestSlopHashComments(t *testing.T) {
	cases := []struct {
		want  string
		lines []string
		start int
	}{
		{lines: []string{"# Why: the reason."}, want: ""},
		{lines: []string{"# says what it does"}, want: "a comment that says what the code does"},
		{lines: []string{"# noqa"}, want: ""},
		{lines: []string{"# pylint: disable=all"}, want: ""},
		{lines: []string{"# shellcheck disable=SC2034"}, want: ""},
		{lines: []string{"# See issue #12"}, want: "an issue number"},
		{lines: []string{"# /// script", "# requires-python = \">=3.11\"", "# ///"}, want: ""},
		{lines: []string{"# Copyright 2026"}, want: ""},
		{lines: []string{"# Copyright 2007 Google, Inc.", "# Licensed to PSF."}, want: ""},
		{lines: []string{"# SPDX-License-Identifier: MIT"}, want: ""},
		{lines: []string{"#!/bin/sh"}, want: ""},
		{lines: []string{"# /// script"}, want: ""},
		{lines: []string{"# type: ignore"}, want: ""},
		{lines: []string{"# -*- coding: utf-8 -*-"}, want: ""},
		{lines: []string{"# coding=utf-8"}, want: ""},
		{lines: []string{"#\tcoding: utf-8"}, want: ""},
		{lines: []string{"# encoding: latin-1"}, want: ""},
		{lines: []string{"# vim: set fileencoding=latin-1 :"}, want: ""},
		{lines: []string{"# fileencoding: utf-8"}, want: ""},
		{lines: []string{"# coding: utf-8"}, start: 3, want: "a comment that says what the code does"},
		{lines: []string{"# coding:"}, want: "a comment that says what the code does"},
		{lines: []string{"# coding: !!!"}, want: "a comment that says what the code does"},
	}
	for _, c := range cases {
		got := slop(commentBlock{lines: c.lines, start: c.start, hash: true})
		if c.want == "" {
			if got != "" {
				t.Errorf("slop(%q) = %q, want no comment", c.lines, got)
			}
			continue
		}
		if !strings.Contains(got, c.want) {
			t.Errorf("slop(%q) = %q, want %q", c.lines, got, c.want)
		}
	}
}

func TestSlopGoToolComments(t *testing.T) {
	for _, lines := range [][]string{
		{"// c8 ignore next"},
		{"/* c8 ignore next */"},
	} {
		if got := slop(commentBlock{lines: lines}); got != "" {
			t.Errorf("slop(%q) = %q, want no comment", lines, got)
		}
	}
}

func TestShellShebang(t *testing.T) {
	cases := []struct {
		line string
		want bool
	}{
		{"#!/bin/sh", true},
		{"#!/bin/bash", true},
		{"#!/usr/bin/env bash", true},
		{"#!/usr/bin/env -S bash -e", true},
		{"#!/bin/zsh", true},
		{"#!/bin/dash", true},
		{"#!/bin/ksh", true},
		{"#!/bin/mksh", true},
		{"#!/usr/bin/env python3", false},
		{"#!/bin/false", false},
		{"echo hi", false},
	}
	for _, c := range cases {
		if got := shellShebang(c.line); got != c.want {
			t.Errorf("shellShebang(%q) = %v, want %v", c.line, got, c.want)
		}
	}
}

func TestShellVariant(t *testing.T) {
	cases := []struct {
		src  string
		want string
	}{
		{"#!/bin/bash\necho hi\n", "bash"},
		{"#!/bin/sh\necho hi\n", "bash"},
		{"#!/bin/zsh\necho hi\n", "zsh"},
		{"#!/usr/bin/env zsh\necho hi\n", "zsh"},
		{"#!/bin/mksh\necho hi\n", "mksh"},
		{"echo hi\n", "bash"},
	}
	for _, c := range cases {
		if got := shellVariant(c.src).String(); got != c.want {
			t.Errorf("shellVariant(%q) = %q, want %q", c.src, got, c.want)
		}
	}
}

func TestScriptKind(t *testing.T) {
	cases := []struct {
		file  string
		first string
		want  string
	}{
		{"a.py", "", python},
		{"b.pyi", "", python},
		{"c.sh", "", shell},
		{"d.bash", "", shell},
		{"e", "#!/bin/bash\n", shell},
		{"f", "#!/usr/bin/env zsh\n", shell},
		{"g", "#!/usr/bin/env python3\n", ""},
		{"h.txt", "# note\n", ""},
	}
	for _, c := range cases {
		if got := scriptKind(c.file, c.first); got != c.want {
			t.Errorf("scriptKind(%q, %q) = %q, want %q", c.file, c.first, got, c.want)
		}
	}
}

func TestScriptFiles(t *testing.T) {
	t.Chdir(t.TempDir())
	git(t, "init", "-q")
	for name, src := range map[string]string{
		"a.py":   "x = 1\n",
		"b.pyi":  "x: int\n",
		"c.sh":   "echo hi\n",
		"d.bash": "echo hi\n",
		"e":      "#!/bin/bash\necho hi\n",
		"f":      "#!/usr/bin/env zsh\necho hi\n",
		"g":      "#!/usr/bin/env python3\nprint(1)\n",
		"h.txt":  "hello\n",
		"i.json": "{}\n",
	} {
		write(t, name, src)
	}
	git(t, "add", "-A")
	git(t, "-c", "user.name=test", "-c", "user.email=test@users.noreply.github.com", "commit", "-qm", "files")
	files, err := scriptFiles(&defaultBaseline().Files)
	if err != nil {
		t.Fatal(err)
	}
	got := "," + strings.Join(files, ",") + ","
	for _, want := range []string{"a.py", "b.pyi", "c.sh", "d.bash", "e", "f", "g"} {
		if !strings.Contains(got, ","+want+",") {
			t.Errorf("scriptFiles lacks %s: %s", want, got)
		}
	}
	for _, bad := range []string{"h.txt", "i.json"} {
		if strings.Contains(got, ","+bad+",") {
			t.Errorf("scriptFiles wrongly includes %s: %s", bad, got)
		}
	}
}

func TestScanMeasuredRejectsEmptyLanguages(t *testing.T) {
	b := defaultBaseline()
	b.Languages = nil
	if _, err := scanMeasured(b); err == nil {
		t.Fatal("an empty languages list passed")
	}
	b.Languages = []string{python, shell}
	if _, err := scanMeasured(b); err != nil {
		t.Fatalf("a python and shell list failed: %v", err)
	}
	b.Languages = []string{"cobol"}
	if _, err := scanMeasured(b); err == nil {
		t.Fatal("an unknown language passed")
	} else {
		for _, want := range []string{"cobol", golang, typescript, python, shell} {
			if !strings.Contains(err.Error(), want) {
				t.Fatalf("an unknown language error %q lacks %q", err, want)
			}
		}
	}
}

func TestPythonShellOnlyRepoChecksComments(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 not on PATH")
	}
	t.Chdir(t.TempDir())
	git(t, "init", "-q")
	write(t, "tool.py", "def f():\n    return 1\n")
	b := defaultBaseline()
	b.Languages = []string{python, shell}
	b.Files.Include = []string{"*.py", "*.sh"}
	b.Tools = newScan().Tools
	if err := saveBaseline(baselinePath, b); err != nil {
		t.Fatal(err)
	}
	commit(t)
	git(t, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
	write(t, "tool.py", "def f():\n    # why is this here\n    return 1\n")
	problems, _, err := check()
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(problems, "\n")
	if !strings.Contains(got, "comment slop at tool.py:2:") {
		t.Fatalf("problems %q lack the python comment", got)
	}
	if n := len(problems); n != 1 {
		t.Fatalf("got %d problems, want only the comment: %q", n, got)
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

func TestGoHashExemptionsDoNotLeak(t *testing.T) {
	goBlock := commentBlock{lines: []string{"/*", "# Copyright 2026", "unrelated prose", "*/"}}
	if got := slop(goBlock); got == "" {
		t.Fatal("a Go block with a hash copyright line passed")
	}
	hashBlock := commentBlock{lines: []string{"# Copyright 2026"}, hash: true}
	if got := slop(hashBlock); got != "" {
		t.Fatalf("a hash copyright block failed: %q", got)
	}
}
