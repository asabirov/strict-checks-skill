package main

import (
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var (
	toolComment       = regexp.MustCompile(`^(//go:|//line |//export |// \+build |//nolint|//lint:|// Code generated .* DO NOT EDIT\.|// SPDX-License-Identifier:|// Copyright |/// <reference |// eslint-|/\* eslint-|// @ts-expect-error|// @ts-ignore|// @ts-nocheck|// Deprecated: |// prettier-ignore|/\* istanbul ignore|// c8 ignore|/\* c8 ignore)`)
	hashToolComment   = regexp.MustCompile(`^(#!|# type:|# noqa|# pylint:|# pyright:|# mypy:|# ruff:|# fmt:|# isort:|# pragma:|# nosec|# shellcheck |# SPDX-License-Identifier:|# Copyright |# ///)`)
	hashCodingComment = regexp.MustCompile(`^#.*?coding[:=][ \t]*[-_.a-zA-Z0-9]+`)
	toolBlock         = regexp.MustCompile(`^(Copyright |SPDX-License-Identifier:|Licensed |Output:|Unordered output:)`)
	hashToolBlock     = regexp.MustCompile(`^(# Copyright |# Licensed |# SPDX-License-Identifier:|# /// script)`)
	whyComment        = regexp.MustCompile(`^(//|/\*+) ?Why: \S`)
	hashWhyComment    = regexp.MustCompile(`^# ?Why: \S`)
	issueNumber       = regexp.MustCompile(`#\d+\b|/(issues|pull)/\d+`)
	hunkHeader        = regexp.MustCompile(`^@@ -\d+(?:,\d+)? \+(\d+)(?:,(\d+))? @@`)
)

const everyLine = 0

type commentBlock struct {
	lines []string
	start int
	end   int
	hash  bool
}

func (c commentBlock) touched(changed map[int]bool) bool {
	if changed[everyLine] {
		return true
	}
	end := c.end
	if end == 0 {
		end = c.start + len(c.lines) - 1
	}
	for i := c.start; i <= end; i++ {
		if changed[i] {
			return true
		}
	}
	return false
}

func commentProblems(b *Baseline, base string) ([]string, error) {
	if base == "" {
		return nil, nil
	}
	//nolint:gosec // git merge-base only reads history for the default branch that git names
	from, err := exec.Command("git", "merge-base", "HEAD", base).Output()
	if err != nil {
		return []string{"comment check: this branch has no merge base with " + base + "; fetch the full history with git fetch --unshallow origin"}, nil
	}
	rules := b.Files
	if err = rules.compile(); err != nil {
		return nil, err
	}
	changed, err := changedLines(strings.TrimSpace(string(from)))
	if err != nil {
		return nil, err
	}
	langs := slices.DeleteFunc(slices.Clone(b.Languages), func(l string) bool {
		return l == python || l == shell
	})
	var problems []string
	found, err := languageProblems(&rules, langs, changed)
	if err != nil {
		return nil, err
	}
	problems = append(problems, found...)
	found, err = scriptProblems(&rules, changed)
	if err != nil {
		return nil, err
	}
	problems = append(problems, found...)
	return problems, nil
}

func languageProblems(rules *Rules, langs []string, changed map[string]map[int]bool) ([]string, error) {
	if len(langs) == 0 {
		return nil, nil
	}
	files, err := listFiles(rules, langs)
	if err != nil {
		return nil, err
	}
	var problems []string
	for _, lang := range sortedKeys(files) {
		for _, p := range files[lang] {
			found, err := fileSlop(p, changed[p], func(src string) ([]commentBlock, error) {
				return commentBlocks(src), nil
			})
			if err != nil {
				return nil, err
			}
			problems = append(problems, found...)
		}
	}
	return problems, nil
}

func scriptProblems(rules *Rules, changed map[string]map[int]bool) ([]string, error) {
	scripts, err := scriptFiles(rules)
	if err != nil {
		return nil, err
	}
	pythonFiles, shellFiles, err := splitScripts(scripts, changed)
	if err != nil {
		return nil, err
	}
	problems, err := shellScriptProblems(shellFiles, changed)
	if err != nil {
		return nil, err
	}
	found, err := pythonScriptProblems(pythonFiles, changed)
	if err != nil {
		return nil, err
	}
	return append(problems, found...), nil
}

func splitScripts(scripts []string, changed map[string]map[int]bool) ([]string, []string, error) {
	var pythonFiles, shellFiles []string
	for _, p := range scripts {
		if len(changed[p]) == 0 {
			continue
		}
		first, err := firstScriptLine(p)
		if err != nil {
			return nil, nil, err
		}
		switch scriptKind(p, first) {
		case python:
			pythonFiles = append(pythonFiles, p)
		case shell:
			shellFiles = append(shellFiles, p)
		}
	}
	return pythonFiles, shellFiles, nil
}

func firstScriptLine(p string) (string, error) {
	if scriptLanguageOf(p) != "" {
		return "", nil
	}
	//nolint:gosec // p is a file that git lists in this repository
	src, err := os.ReadFile(p)
	if err != nil {
		return "", err
	}
	return firstLineOf(string(src)), nil
}

func shellScriptProblems(shellFiles []string, changed map[string]map[int]bool) ([]string, error) {
	var problems []string
	for _, p := range shellFiles {
		found, err := fileSlop(p, changed[p], shellBlocks)
		if err != nil {
			return nil, err
		}
		problems = append(problems, found...)
	}
	return problems, nil
}

func pythonScriptProblems(pythonFiles []string, changed map[string]map[int]bool) ([]string, error) {
	if len(pythonFiles) == 0 {
		return nil, nil
	}
	blocks, err := pythonCommentBlocks(pythonFiles)
	if err != nil {
		return nil, err
	}
	var problems []string
	for _, p := range pythonFiles {
		problems = append(problems, slopList(p, changed[p], blocks[p])...)
	}
	return problems, nil
}

func fileSlop(path string, changed map[int]bool, blocks func(string) ([]commentBlock, error)) ([]string, error) {
	if len(changed) == 0 {
		return nil, nil
	}
	//nolint:gosec // path is a file that git lists in this repository
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	list, err := blocks(string(src))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return slopList(path, changed, list), nil
}

func slopList(path string, changed map[int]bool, list []commentBlock) []string {
	var problems []string
	for _, c := range list {
		if reason := slop(c); reason != "" && c.touched(changed) {
			problems = append(problems, fmt.Sprintf("comment slop at %s:%d: %s", path, c.start, reason))
		}
	}
	return problems
}

func commentBlocks(src string) []commentBlock {
	var blocks []commentBlock
	inside := false
	for i, line := range strings.Split(src, "\n") {
		text := strings.TrimSpace(line)
		opens := strings.HasPrefix(text, "/*")
		if !inside && !opens && !strings.HasPrefix(text, "//") {
			continue
		}
		if opens || inside {
			inside = !strings.Contains(text, "*/")
		}
		if n := len(blocks); n > 0 && blocks[n-1].start+len(blocks[n-1].lines) == i+1 {
			blocks[n-1].lines = append(blocks[n-1].lines, text)
		} else {
			blocks = append(blocks, commentBlock{start: i + 1, lines: []string{text}})
		}
	}
	return blocks
}

func firstText(lines []string) string {
	for _, l := range lines {
		if text := strings.TrimLeft(l, "/* "); text != "" {
			return text
		}
	}
	return ""
}

func slop(c commentBlock) string {
	tb, tc, wc := toolBlock, toolComment, whyComment
	if c.hash {
		tb, tc, wc = hashToolBlock, hashToolComment, hashWhyComment
	}
	if tb.MatchString(firstText(c.lines)) {
		return ""
	}
	var prose []string
	for i, l := range c.lines {
		if issueNumber.MatchString(l) {
			return "an issue number; put it in the commit message"
		}
		if tc.MatchString(l) || (c.hash && c.start+i <= 2 && hashCodingComment.MatchString(l)) {
			continue
		}
		prose = append(prose, l)
	}
	switch {
	case len(prose) > 1:
		return fmt.Sprintf("%d comment lines; rename or split the code, or keep one comment line that starts with \"Why: \"", len(prose))
	case len(prose) == 1 && !wc.MatchString(prose[0]):
		return "a comment that says what the code does; rename or split the code, or start the comment with \"Why: \""
	}
	return ""
}

func changedLines(from string) (map[string]map[int]bool, error) {
	//nolint:gosec // git diff only reads the changes since a merge base that git computed
	out, err := exec.Command("git", "-c", "core.quotePath=false", "diff", "-U0", "-M", "--src-prefix=a/", "--dst-prefix=b/", "--no-color", "--no-ext-diff", from).Output()
	if err != nil {
		return nil, fmt.Errorf("git diff: %w", err)
	}
	changed := map[string]map[int]bool{}
	var lines map[int]bool
	for _, l := range strings.Split(string(out), "\n") {
		if name, ok := diffName(l); ok {
			lines = map[int]bool{}
			changed[name] = lines
		} else if m := hunkHeader.FindStringSubmatch(l); m != nil && lines != nil {
			if err = addHunk(lines, m[1], m[2]); err != nil {
				return nil, err
			}
		}
	}
	untracked, err := exec.Command("git", "ls-files", "-z", "--others", "--exclude-standard").Output()
	if err != nil {
		return nil, fmt.Errorf("git ls-files: %w", err)
	}
	for _, name := range strings.Split(string(untracked), "\x00") {
		changed[name] = map[int]bool{everyLine: true}
	}
	return changed, nil
}

func diffName(line string) (string, bool) {
	name, ok := strings.CutPrefix(strings.TrimSuffix(line, "\t"), "+++ ")
	if !ok {
		return "", false
	}
	if unquoted, err := strconv.Unquote(name); err == nil {
		name = unquoted
	}
	return strings.CutPrefix(name, "b/")
}

func addHunk(lines map[int]bool, start, count string) error {
	first, err := strconv.Atoi(start)
	n := 1
	if err == nil && count != "" {
		n, err = strconv.Atoi(count)
	}
	if err != nil {
		return fmt.Errorf("git diff gave a bad hunk header: %w", err)
	}
	for i := range n {
		lines[first+i] = true
	}
	return nil
}
