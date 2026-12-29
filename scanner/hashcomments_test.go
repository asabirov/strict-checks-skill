package main

import (
	"reflect"
	"strings"
	"testing"
)

func TestPythonBlocks(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want map[int][]string
	}{
		{
			"comments and docstrings",
			"# top\n\"\"\"Module.\"\"\"\n\ndef f():\n    \"\"\"Doc.\"\"\"\n    return 1\n",
			map[int][]string{1: {"# top"}, 2: {"# Module."}, 5: {"# Doc."}},
		},
		{
			"hash inside a triple string is not a comment",
			"text = \"\"\"\n# not a comment\n\"\"\"\n",
			map[int][]string{},
		},
		{
			"a triple string that is not a docstring",
			"x = \"\"\"\n# not a comment\n\"\"\"\n",
			map[int][]string{},
		},
		{
			"module docstring with __doc__",
			"\"\"\"Module.\"\"\"\nprint(__doc__)\n",
			map[int][]string{},
		},
		{
			"tool decorator docstring",
			"@click.command\ndef f():\n    \"\"\"Shown to users.\"\"\"\n    return 1\n",
			map[int][]string{},
		},
		{
			"tool decorator with a call",
			"@app.group()\ndef f():\n    \"\"\"Shown.\"\"\"\n",
			map[int][]string{},
		},
		{
			"a Why docstring",
			"def f():\n    \"\"\"Why: the provider.\"\"\"\n",
			map[int][]string{2: {"# Why: the provider."}},
		},
		{
			"a class docstring is checked",
			"class C:\n    \"\"\"A container.\"\"\"\n",
			map[int][]string{2: {"# A container."}},
		},
		{
			"a class with a tool decorator is checked",
			"@click.group\nclass C:\n    \"\"\"A container.\"\"\"\n",
			map[int][]string{3: {"# A container."}},
		},
	}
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

func TestShellBlocks(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want map[int][]string
	}{
		{"a whole-line comment", "# does a thing\necho hi\n", map[int][]string{1: {"# does a thing"}}},
		{"a shebang is a comment line", "#!/bin/sh\necho hi\n", map[int][]string{1: {"#!/bin/sh"}}},
		{"hash inside a heredoc", "cat <<EOF\n# not a comment\nEOF\n", map[int][]string{}},
		{"hash inside a multi-line string", "echo \"start\n# not a comment\nend\"\n", map[int][]string{}},
		{"consecutive comments form one block", "# one\n# two\n", map[int][]string{1: {"# one", "# two"}}},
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
		lines []string
		want  string
	}{
		{[]string{"# Why: the reason."}, ""},
		{[]string{"# says what it does"}, "a comment that says what the code does"},
		{[]string{"# noqa"}, ""},
		{[]string{"# pylint: disable=all"}, ""},
		{[]string{"# shellcheck disable=SC2034"}, ""},
		{[]string{"# See issue #12"}, "an issue number"},
		{[]string{"# /// script", "# requires-python = \">=3.11\"", "# ///"}, ""},
		{[]string{"# Copyright 2026"}, ""},
		{[]string{"# Copyright 2007 Google, Inc.", "# Licensed to PSF."}, ""},
		{[]string{"# SPDX-License-Identifier: MIT"}, ""},
		{[]string{"#!/bin/sh"}, ""},
		{[]string{"# /// script"}, ""},
		{[]string{"# type: ignore"}, ""},
		{[]string{"# -*- coding: utf-8 -*-"}, ""},
	}
	for _, c := range cases {
		got := slop(commentBlock{lines: c.lines, hash: true})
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
