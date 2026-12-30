package main

import (
	"reflect"
	"strings"
	"testing"
)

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
