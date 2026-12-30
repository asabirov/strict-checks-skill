# The smell check

`bin/smells` in the skill folder measures the repository that contains your current directory. You can run it from anywhere inside that repository. The first run builds the scanner in `~/.cache/code-smells/`; this requires Go, Bun and network access once. Later runs work offline, and need Bun only when the repository lists TypeScript, and `python3` only when the check reads a changed Python file.

## Commands

| Run | When | Result |
|---|---|---|
| `bin/smells check` | Before you finish a change in a repository with `.smells.json`. Projects usually run it as `make smell-check` inside `make check`. | Exits 0 when no smell has grown. Otherwise, each `smell:` line identifies a problem and the command exits 1. |
| `bin/smells report [dir]` | To view the repository's current totals and the ten worst functions. It works without `.smells.json` and uses the default limits. | Shows a table for each language, followed by the worst functions. It never fails because of what it finds. |
| `bin/smells baseline` | Run once to create a repository's first `.smells.json`. Run it again when `check` prints `note:` lines saying that a cap can be reduced or has passed to a new item, or when `check` says the baseline was measured with other tools. | Writes `.smells.candidate.json`: the first baseline, with a cap for every existing limit violation; the current baseline with lower caps, or caps passed to new items; or a re-measured baseline, with the old and new numbers printed. Read it, `mv` it over `.smells.json`, and commit it. |
| `bin/smells review` | When reviewing a branch or pull request. Add `--base <ref>` to compare with something other than the default branch. | Reports whether the check passes, how the baseline changed, the stated reasons, new hotspots, and the worst functions. It exits 0 unless the code cannot be measured. |

## The rules the check enforces

- If a function, file or package already exceeds a limit, `.smells.json` records a cap for it. The code may become smaller, but it must not grow beyond that cap.
- When a capped item is removed or drops to or below its limit, a new item in the same scope and metric may take its cap if it is not larger; each freed cap covers one new item. The match is by size only, so moved or renamed code passes, `check` notes the move, and `review` names the item that took the cap.
- New code must remain within these limits: 80 lines of code per function (comment and blank lines do not count), 500 lines per file, complexity 15, 8 local imports per package, no duplicated stretch of 100 tokens, and no import cycle.
- A branch's `.smells.json` must not be looser than the version on the default branch (`origin/HEAD`), unless `exceptions` lists the loosened key with a `reason` and an `issue`.
- A comment block in a new or changed line fails, unless it is one comment line that starts with `Why: `, such as `// Why: `, `/* Why: */` or `# Why: `, or tool lines only: build tags, lint directives, generated-file and licence headers, shebangs, Python coding and type directives, PEP 723 blocks, Go example output and `Deprecated:` lines. A comment with an issue number fails too. "Changed" means changed since the merge base with the default branch, plus files that git does not track yet. The check reads only whole comment lines, not a comment after code on the same line. The rule itself is in the backend and frontend skills.
- The comment check also reads Python and shell files. Python files are `.py` and `.pyi`. Shell files are `.sh`, `.bash`, and files with no extension whose first line is a `sh`, `bash`, `dash`, `ksh` or `zsh` shebang. A link to a file is read, and a link to a directory is skipped. The check reads them in every repository with a `.smells.json`, whatever `languages` and `files.include` say; `files.exclude` still applies. The size measures cover only Go and TypeScript. Shell comments and their lines and columns come from the `mvdan.cc/sh/v3` parser. Python comments and docstrings come from Python's own `tokenize` and `ast` modules, run once as `python3 -I` for all changed Python files; the check never imports or runs a checked file, and it passes the paths as data. Checking Python files needs `python3` on `PATH`, and a machine without it fails the check with a message that names `python3`. A file the parser cannot read fails the check and names the file, the line and the parser error.
- In Python, a module, class or function docstring is a comment. A one-line docstring that starts with `Why: ` passes. A triple-quoted string that is not a docstring, and a `#` line inside a multi-line string, are not comments. A module docstring passes when the file uses `__doc__`, and the docstring of a function whose decorator ends in `command`, `group`, `callback`, `tool`, `prompt` or `resource` passes, because a tool shows that text to users. In shell, a `#` line inside a heredoc or a multi-line quoted string is not a comment. The parser reads `((` as arithmetic, so it refuses two subshells that open with `((`; a space between the parentheses, such as `( (`, fixes it.
- The scan fails if it finds a file it cannot parse, or if a listed language has no files or no functions.
- The baseline records the measuring tools in `tools`, including a `definitions` hash of the measuring code. If this skill measures code differently, the check fails and names both sets of tools.
- A baseline whose `tools` differ from the default branch's is a re-measure. The check compares its caps by the normal rule: a tighter cap passes, and a looser or new cap needs an exception.

## Fixing a failed check

If code has grown, split or simplify it; do not raise its cap. If the growth is genuinely required, raise the cap by hand and add an exception with the reason and the issue. A reviewer must then decide whether to accept it.

If the check says the baseline was measured with other tools, this machine's skill measures differently from the one that wrote the baseline. Re-measure it with `bin/smells baseline` on a branch from the latest default branch, read the old and new numbers it prints, then move the candidate into place and commit it. A cap that grew in the re-measure needs an exception like any other loosening.

## `.smells.json`

A project records its `languages` and `files`: `include` contains git pathspecs such as `*.go`, `ui/*.ts` or `ui/**/*.tsx`, `exclude` contains path prefixes, and `tests` contains regular expressions. `languages` names the sized languages (`go`, `typescript`) and may name `python` and `shell`, which add only the comment check. The first `baseline` run fills in the remaining fields:

- `budgets` contain the limits.
- `caps` contain existing hotspots.
- `tools` contains the measuring versions.

## In a review

Use the numbers to see what grew. Decide whether an exception is justified, whether the growth is in decision code or plumbing, and whether a split creates separate responsibilities or only moves lines from one place to another.
