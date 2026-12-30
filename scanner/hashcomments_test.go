package main

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

type blockCase struct {
	want map[int][]string
	name string
	src  string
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

func TestScriptFilesReadsLinksToFilesOnly(t *testing.T) {
	t.Chdir(t.TempDir())
	git(t, "init", "-q")
	if err := os.Mkdir("real", 0o750); err != nil {
		t.Fatal(err)
	}
	write(t, "real/run", "#!/bin/sh\necho hi\n")
	for link, target := range map[string]string{"skills": "real", "tool": "real/run", "lib.sh": "real"} {
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
	}
	git(t, "add", "-A")
	files, err := scriptFiles(&defaultBaseline().Files)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(files, ","); got != "real/run,tool" {
		t.Errorf("scriptFiles = %s, want real/run,tool", got)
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
