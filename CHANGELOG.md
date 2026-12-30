# Changelog

## 0.7.1 — 2026-12-30

### Fixed

- **Links to directories.** The smell check skips a link to a directory, such as `.agents/skills`. In 0.7.0, a new or changed link of this kind with no file extension stopped the check with the message `is a directory`. ([issue](https://github.com/asabirov/strict-checks-skill/issues/65))

## 0.7.0 — 2026-12-30

### Migration

1. If your repository holds Python files, install Python 3 on each machine that runs the smell check, and put `python3` on `PATH`. (See **Python and shell in the comment check**.)

### Added

- **Python and shell in the comment check.** The smell check now also applies its comment rule to new and changed lines of Python and shell files, in every repository with a `.smells.json`. ([issue](https://github.com/asabirov/strict-checks-skill/issues/65), [PR](https://github.com/asabirov/strict-checks-skill/pull/66))
  To keep a comment, write it as one line that starts with `Why: `, gives the reason and holds no issue number. Lines that a tool reads, such as a shebang or a lint directive, also pass. A Python docstring counts as a comment, with two exceptions: the docstring of a module that uses `__doc__`, and the docstring of a function that a command-line or tool decorator registers. See [the complete rule](https://github.com/asabirov/strict-checks-skill/blob/main/references/smell-check.md#the-rules-the-check-enforces). The size limits do not change, so you do not need to measure your baseline again.

### Changed

- **A changed Python or shell file must parse.** The smell check fails on a changed Python or shell file that it cannot read, and it names the file and the line. ([issue](https://github.com/asabirov/strict-checks-skill/issues/65), [PR](https://github.com/asabirov/strict-checks-skill/pull/66))
  It also refuses two shell subshells that open with `((`, which Bash accepts. Write `( (` instead.

## 0.6.0 — 2026-12-29

### Changed

- **TypeScript 6.0.3.** The scanner's TypeScript compiler moves from 5.9.3 to 6.0.3, so a template can record 6.0.3 in `.smells.json`. ([PR](https://github.com/asabirov/strict-checks-skill/pull/63))
  Action: Move the strict-checks pin of your repository to v0.6.0. Then re-measure `.smells.json` with `bin/smells baseline` in a change of its own, because a baseline measured with TypeScript 5.9.3 fails the check.
- **The TypeScript template uses TypeScript 6.0.3.** The TypeScript workflow template pins the strict-checks commit that moved the scanner to TypeScript 6.0.3, so a copied template passes the smell check. ([PR](https://github.com/asabirov/strict-checks-skill/pull/64))

### Fixed

- **Template baselines pass as copied.** The Go and TypeScript template `.smells.json` files record the measuring code that the scanner uses. Before, the smell check of a copied template failed until you re-measured it. ([PR](https://github.com/asabirov/strict-checks-skill/pull/64))

## 0.5.1 — 2026-12-21

### Fixed

- **Workflow templates work as copied.** The Go and TypeScript workflow templates pin the strict-checks skill to the v0.5.0 commit. Before, a copied workflow failed until you replaced a placeholder. ([PR](https://github.com/asabirov/strict-checks-skill/pull/61))
  Action: If your workflow holds `REPLACE_WITH_v0.5.0_COMMIT`, set `STRICT_CHECKS_COMMIT` to `d51fe70e930733fd109bda5545cf19070bdefae2`.

## 0.5.0 — 2026-12-08

### Added

- **Comment check.** The smell check fails on a comment in a new or changed Go or TypeScript line. One comment line that starts with `Why: ` passes, as `// Why: ` or `/* Why: */`. Build tags, lint directives, generated-file headers, licence headers, Go example output and `Deprecated:` lines pass too. A comment with an issue number fails. Old comments do not fail until their lines change. The backend and frontend skills give the rule. ([PR](https://github.com/asabirov/strict-checks-skill/pull/57))
  Action: Move the strict-checks pin in your Makefile to v0.5.0. Then remove or rewrite each comment that the check names.
- **Templates without doc comments.** The Go template turns off the revive rules that ask for doc comments and a package comment. The TypeScript template scripts keep only `Why: ` lines, so a copy passes the comment check. ([PR](https://github.com/asabirov/strict-checks-skill/pull/57))

## 0.4.0 — 2026-12-02

### Added

- **All strict checks.** The skill adds, runs and tunes every strict check. `make check` runs the linters, architecture rules, the smell check, dead code, coverage, vulnerable dependencies, secrets and workflow safety. `make bench-check` runs the speed gate. ([PR](https://github.com/asabirov/strict-checks-skill/pull/46))
- **Templates.** The skill folder has the passing Go and TypeScript configs, with the steps to apply them to a repository. ([PR](https://github.com/asabirov/strict-checks-skill/pull/47))
- **Ask first.** In a repository with no `make check`, the agent asks you before it adds the checks. ([PR](https://github.com/asabirov/strict-checks-skill/pull/46))

### Changed

- **New name.** The skill is `strict-checks` and the repository is `asabirov/strict-checks-skill`. The old repository address redirects, and an installed `code-smells` still works.
  Action: Install `strict-checks`. In each repository, change the skill folder name in the Makefile from `code-smells` to `strict-checks` when you move its pin to this version. ([PR](https://github.com/asabirov/strict-checks-skill/pull/46))
- **Smell check text.** The commands and rules of the smell check are in their own file of the skill, so an agent loads them only for a smell check. ([PR](https://github.com/asabirov/strict-checks-skill/pull/46))

## 0.3.0 — 2026-11-17

### Removed

- **Totals.** `.smells.json` no longer has `aggregate`, and `check` no longer compares totals. The per-item caps stop each case that the totals stopped. A failing check prints one line less.
- **Measured-by record.** `.smells.json` no longer has `measured_by`.

### Changed

- **Re-measure.** When `tools` differ from the default branch, a re-measure uses the normal rule. A tighter cap passes, and a looser or new cap needs an exception. The special path that compared every measured file and `go.mod` with the default branch is gone.
- **Old keys.** A `.smells.json` that still has `aggregate` or `measured_by` loads with no error. The next `baseline` drops the keys, also when the code does not change.
- **Shorter text.** `SKILL.md` gives the cap-passing rule and the re-measure steps in fewer words. The README is shorter, and `docs/metrics.md` holds the metric definitions.

## 0.2.0 — 2026-10-24

### Added

- **MIT licence.** You may use, copy and change the skill under the MIT licence.
- **Install and proof.** The README gives a global install command, a tested example and measured token estimates.

### Changed

- **General description.** The skill description applies to Go and TypeScript repositories with or without a baseline.
- **Private names.** The skill files and test example use public terms instead of private project and host names.

### Fixed

- **Same build on every host.** macOS and Linux now compute the same build id for the same scanner source. On macOS the id changes once, so the first run builds the scanner again. Baselines do not need a re-measure.

## 0.1.1 — 2026-10-23

- SKILL.md states the skill version in `metadata.version` for release installs.

## 0.1.0 — 2026-10-23

This skill checks code size, complexity, duplication and imports against limits set by Go and TypeScript projects. Developers and coding agents use it.

- The TypeScript scanner reads `.tsx` files with the same measures as `.ts` files, so a glob such as `ui/**/*.tsx` in `files.include` selects them. JSX counts like other code: element lines are code lines, and `&&` and `?:` inside JSX add to complexity. An import of a `.tsx` file or of a folder with `index.tsx` counts toward `fan_out`. This changes the `definitions` hash, so every existing baseline must be re-measured with `baseline`. Measured values of `.go` files do not change. A `.ts` file that imports `./component` or `./pkg` can now resolve `component.tsx` or `pkg/index.tsx`, so its `fan_out` can increase. Re-measure every baseline with `baseline` and review the changes.
- The scanner and ratchet are part of this skill and use pinned measuring tools: gocognit v1.2.0 and dupl v1.0.0 are compiled in, while TypeScript uses its pinned compiler, 5.9.3.
- On first use, `bin/smells` builds the scanner in `~/.cache/code-smells/`. Later runs work offline.
- `.smells.json` defines the files to measure (`files.include`) and the project's `languages`. The check fails if a listed language produces no measurements.
- The check fails, and reports both hashes, when the baseline was measured with different measuring code.
- Use `review --base <ref>` to see what a branch changed without failing the check. Use `report <dir>` to survey a repository that has no baseline.
- When a capped item is removed or drops to or below its limit, a new item may take its cap if it is not larger. The match uses size only, so moving, renaming, shrinking, moving to another package, or splitting code in one change can pass without a manual edit. Keeping the old function as a thin wrapper now frees its cap too. Each cap can pass to only one item no larger than it, caps and totals cannot grow, and `review` names each recipient and whether its source was removed or shrank to the limit. When nothing takes a removed item's cap, `check` says the item is gone and `baseline` drops the cap. `.smells.json` no longer contains `fingerprints`, and `check` no longer rejects them.
- `function_lines` counts only lines that contain code in Go and TypeScript. Comment and blank lines no longer count, so adding documentation to a capped function does not make the check fail. TypeScript lines and tokens come from the parsed tree, so a multi-line template literal with `${}` no longer makes later comment and blank lines count as code or hides duplicates after it.
- `baseline` re-measures a baseline written by another skill version, prints the old and new numbers, and records the build in `measured_by`. The check accepts a re-measure only when every measured file and `go.mod` match the default branch, and its caps are what `baseline` measures. The Go version is recorded there but no longer compared.
- The check and `review` compare with the repository's default branch (`origin/HEAD`) instead of `origin/main`, and say so when it is unknown.
- Bun starts in the skill's folder, not the project, so a project's `bunfig.toml` or `.env` cannot run code inside the scanner.
- `baseline` writes the repository's first baseline as a candidate for moving into place. `.smells.json` no longer contains `schema` or `metrics`; the README defines the metrics, and the check compares the complete `tools` block, including the `definitions` hash.
