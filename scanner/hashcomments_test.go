package main

import (
	"reflect"
	"strings"
	"testing"
)

type pythonBlockCase struct {
	want map[int][]string
	name string
	src  string
}

func checkPythonBlocks(t *testing.T, cases []pythonBlockCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			blocks, err := pythonBlocks(c.src)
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
	checkPythonBlocks(t, []pythonBlockCase{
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
	checkPythonBlocks(t, []pythonBlockCase{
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
	checkPythonBlocks(t, []pythonBlockCase{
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
			src:  "x = 'foo\\\n# not a comment\nbar'\n# real comment\n",
			want: map[int][]string{4: {"# real comment"}},
		},
		{
			name: "a raw string with an escaped quote",
			src:  "x = r\"a\\\"b\"\n# real\n",
			want: map[int][]string{2: {"# real"}},
		},
	})
}

func TestPythonDocExemption(t *testing.T) {
	checkPythonBlocks(t, []pythonBlockCase{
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
			src:  "'Doc.'\né__doc__ = 1\n",
			want: map[int][]string{1: {"# Doc."}},
		},
		{
			name: "another non-ASCII letter before __doc__ is not a boundary",
			src:  "'Doc.'\ncafé__doc__ = 1\n",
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
	})
}

func TestShellBlocks(t *testing.T) {
	cases := []struct {
		want map[int][]string
		name string
		src  string
	}{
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
		{name: "a quoted delimiter continued by backslash-newline", src: "cat <<\"E\\\nOF\"\nbody\nEOF\n# real\n", want: map[int][]string{4: {"# real"}}},
		{name: "an unquoted delimiter continued by backslash-newline", src: "cat <<E\\\nOF\nbody\nEOF\n# real\n", want: map[int][]string{4: {"# real"}}},
		{name: "a delimiter word joined across lines", src: "cat <<\"A\\\nB\"\nx\nAB\n# real\n", want: map[int][]string{4: {"# real"}}},
		{name: "a double parenthesis that is two nested subshells", src: "((gzip -cdfq -- \"$f\" 4>&-; echo $? >&4) 3>&-) 5<&0\n# real\n", want: map[int][]string{2: {"# real"}}},
		{name: "a nested subshell after a pipe", src: "echo | ((cat) >&-) 5<&0\n# real\n", want: map[int][]string{2: {"# real"}}},
	}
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

func TestScriptCommentBlocks(t *testing.T) {
	if got, err := scriptCommentBlocks("g", "#!/usr/bin/env python3\nprint(1)\n"); err != nil || got != nil {
		t.Fatalf("a python shebang made shell blocks: %v %v", got, err)
	}
	if got, err := scriptCommentBlocks("e", "#!/bin/bash\n# note\n"); err != nil || len(got) != 1 {
		t.Fatalf("a shell shebang made no blocks: %v %v", got, err)
	}
	if got, err := scriptCommentBlocks("h.txt", "# note\n"); err != nil || got != nil {
		t.Fatalf("a non-script extension made blocks: %v %v", got, err)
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
}

func TestPythonShellOnlyRepoChecksComments(t *testing.T) {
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

func TestUnfinishedBlocksReport(t *testing.T) {
	if _, err := pythonBlocks("x = \"\"\"unfinished\n"); err == nil {
		t.Fatal("an unfinished python string passed")
	}
	if _, err := shellBlocks("cat <<EOF\nbody\n"); err == nil {
		t.Fatal("an unfinished heredoc passed")
	}
	if _, err := shellBlocks("echo \"unfinished\n"); err == nil {
		t.Fatal("an unfinished quote passed")
	}
	if _, err := shellBlocks("cat <<'EOF\nbody\nEOF\n"); err == nil {
		t.Fatal("an unfinished quote in a heredoc delimiter passed")
	}
}

func TestDocstringSpanTouchesOpeningLine(t *testing.T) {
	blocks, err := pythonBlocks("\"\"\"\nBody.\n\"\"\"\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(blocks) != 1 {
		t.Fatalf("got %d blocks, want 1", len(blocks))
	}
	b := blocks[0]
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
	src := "#!/usr/bin/env python3\n# /// script\n# requires-python = \">=3.11\"\n# ///\n# prose here\n"
	blocks, err := pythonBlocks(src)
	if err != nil {
		t.Fatal(err)
	}
	var starts []int
	for _, b := range blocks {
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
