package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func commentRepo(t *testing.T) *Baseline {
	t.Helper()
	t.Chdir(t.TempDir())
	git(t, "init", "-q")
	write(t, "old.go", "package old\n\n// Old says what the code does.\nfunc Old() {}\n")
	commit(t)
	b := defaultBaseline()
	b.Languages = []string{golang, typescript}
	b.Files.Include = []string{"*.go", "*.ts"}
	return b
}

func slopLines(t *testing.T, b *Baseline) []string {
	t.Helper()
	problems, err := commentProblems(b, "origin/main")
	if err != nil {
		t.Fatal(err)
	}
	return problems
}

func TestCommentSlopFails(t *testing.T) {
	dir, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	b := commentRepo(t)
	if err := os.CopyFS("slop", os.DirFS(filepath.Join(dir, "comments", "slop"))); err != nil {
		t.Fatal(err)
	}
	got := strings.Join(slopLines(t, b), "\n")
	for _, want := range []string{
		"slop/slop.go:3: a comment that says what the code does",
		"slop/slop.go:12: 3 comment lines",
		"slop/slop.go:19: an issue number",
		"slop/slop.ts:1: a comment that says what the code does",
		"slop/slop.ts:6: 4 comment lines",
		"slop/slop.ts:14: an issue number",
		"slop/slop.py:1: a comment that says what the code does",
		"slop/slop.py:5: a comment that says what the code does",
		"slop/slop.sh:3: a comment that says what the code does",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in:\n%s", want, got)
		}
	}
	if n := strings.Count(got, "comment slop at"); n != 9 {
		t.Errorf("got %d problems, want 9:\n%s", n, got)
	}
}

func TestCommentWhyLinesAndToolLinesPass(t *testing.T) {
	dir, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	b := commentRepo(t)
	if err := os.CopyFS("clean", os.DirFS(filepath.Join(dir, "comments", "clean"))); err != nil {
		t.Fatal(err)
	}
	if got := slopLines(t, b); len(got) > 0 {
		t.Fatalf("clean code failed: %q", got)
	}
}

func TestOldCommentsFailOnlyWhenChanged(t *testing.T) {
	b := commentRepo(t)
	write(t, "old.go", "package old\n\n// Old says what the code does.\nfunc Old() {}\n\nfunc New() {}\n")
	if got := slopLines(t, b); len(got) > 0 {
		t.Fatalf("an untouched old comment failed: %q", got)
	}
	write(t, "old.go", "package old\n\n// Old now says more about what the code does.\nfunc Old() {}\n")
	if got := slopLines(t, b); !slices.ContainsFunc(got, func(p string) bool { return strings.HasPrefix(p, "comment slop at old.go:3:") }) {
		t.Fatalf("a changed old comment passed: %q", got)
	}
}

func TestNoMergeBaseIsAProblem(t *testing.T) {
	b := commentRepo(t)
	out, err := exec.Command("git", "-c", "user.name=test", "-c", "user.email=test@users.noreply.github.com", "commit-tree", "-m", "other", "4b825dc642cb6eb9a060e54bf8d69288fbee4904").Output()
	if err != nil {
		t.Fatal(err)
	}
	git(t, "update-ref", "refs/remotes/origin/other", strings.TrimSpace(string(out)))
	got, err := commentProblems(b, "origin/other")
	if err != nil || len(got) != 1 || !strings.Contains(got[0], "no merge base with origin/other") {
		t.Fatalf("got %v %q", err, got)
	}
}

func TestGitDiffPrefixSettingsDoNotHideSlop(t *testing.T) {
	b := commentRepo(t)
	git(t, "config", "diff.noprefix", "true")
	git(t, "config", "diff.mnemonicPrefix", "true")
	write(t, "old.go", "package old\n\n// Old now says more about what the code does.\nfunc Old() {}\n")
	if got := slopLines(t, b); len(got) != 1 {
		t.Fatalf("got %q, want one problem", got)
	}
}

func TestQuotedFileNamesDoNotHideSlop(t *testing.T) {
	b := commentRepo(t)
	write(t, "say \"hi\".go", "package old\n\n// Hi says hello.\nfunc Hi() {}\n")
	write(t, "say bye.go", "package old\n\n// Bye says goodbye.\nfunc Bye() {}\n")
	git(t, "add", ".")
	git(t, "-c", "user.name=test", "-c", "user.email=test@users.noreply.github.com", "commit", "-qm", "quoted name")
	if got := slopLines(t, b); len(got) != 2 {
		t.Fatalf("got %q, want two problems", got)
	}
}
