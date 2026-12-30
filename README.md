# strict-checks

[![Go](https://github.com/asabirov/strict-checks-skill/actions/workflows/go.yml/badge.svg?branch=main)](https://github.com/asabirov/strict-checks-skill/actions/workflows/go.yml)

This agent skill adds, runs and tunes the strict checks of a Go or TypeScript repository. One command, `make check`, runs all of these checks:

- The linters
- The architecture rules
- The size and complexity limits (the smell check)
- Dead code
- Coverage
- Vulnerable dependencies
- Secrets
- Workflow safety

The `make bench-check` command guards speed.

Until version 0.3.0, the name of the skill was `code-smells`, and it had only the smell check. [Old name](#old-name) tells you what still works.

**Design choice:** One skill holds the config templates and the shared smell scanner. A repository copies the templates for its language once. After that, the repository keeps only its configs, a `.smells.json` file and a Makefile. Two other designs were turned down:

- Templates in a second repository. With this design, an agent needs two sources, and the pins between them drift.
- One skill for each check. This design does not fit, because `make check` is one command and an agent adds, runs and tunes the checks together.

The deciding fact is that the template Makefiles pin a release of this skill for the smell check. So the templates and the scanner already change together.

**The smell scanner:** The skill has one shared scanner, so every repository measures the same way and no repository installs the tools. A copy of the scanner in every repository was turned down, because the copies drift apart. The size measures cover `.go`, `.ts` and `.tsx` files. They do not measure `.d.ts` files. The comment check also reads Python and shell files.

**Limits:** Code that is already over a limit can get smaller, but it cannot get larger. New code stays within the limits. If a capped item is removed or drops to its limit, a new item of the same size or smaller can take its cap. The match uses only size. So in one change, a function can move, get a new name, get smaller or change package. A match by content hash was turned down, because moved and edited code broke the match and forced an exception.

**Comments:** The smell check fails on comment slop in new and changed Go, TypeScript, Python and shell lines. A comment passes in only two cases:

- The comment is one comment line that starts with `Why: `, such as `// Why: `, `# Why: ` or a one-line docstring that starts with `Why: `.
- The comment is a tool line, such as a build tag, a lint directive, a shebang, a Python coding or type directive, or a PEP 723 `# /// script` block.

Python files are `.py` and `.pyi`. Shell files are `.sh`, `.bash`, and files with no extension whose first line is a shell shebang, such as `bin/smells`. A module, class or function docstring counts as a comment; a triple-quoted string that is not a docstring does not. A `#` line inside a multi-line string, a heredoc or a multi-line quoted string does not count. A module docstring passes when the file uses `__doc__`, and the docstring of a function whose decorator ends in `command`, `group`, `callback`, `tool`, `prompt` or `resource` passes, because a tool shows that text to users. Shell comments come from the `mvdan.cc/sh/v3` parser, and Python comments and docstrings come from Python's own `tokenize` and `ast` modules, run once as `python3 -I` for all changed Python files. It never imports or runs a checked file. Checking Python files needs `python3` on `PATH`; when it is missing, the check fails and says so.

Three other designs were turned down:

- A model that judges each comment. This design does not fit, because the same code must give the same result on each run.
- A check of all files. With this design, old comments would need a mass cleanup.
- Hand-written readers of Python and shell. They misread heredocs, multi-line strings and continued lines, which a real parser already knows.

The deciding fact is that the `Why: ` prefix lets a plain text match see the one exception that the rule allows, and that Python and the shell parser already know their syntax, so the check reads each language the way its own tools do. The rule text is in the backend and frontend skills.

**Not here:** The database checks are in the backend skill. The UI checks are in the frontend skill.

## The checks and the templates

[templates/README.md](templates/README.md) tells you these things:

- What the strict checks are
- How you use them
- Which file holds each check
- How to apply them to a repository

[templates/go/](templates/go/) and [templates/typescript/](templates/typescript/) hold the configs. These configs pass in two real repositories.

If a repository has no `make check`, the skill tells the agent to ask you first. The agent adds the checks only after you say yes.

## What it changes

Take the smell check as an example. If a function gets worse, the result is a failed command, and an agent can read the output and fix the function.

The output below is from a real run on the Go code of the scanner itself. The run used a scratch copy with a baseline from `bin/smells baseline`. The change added two `if` statements to one function, and `bin/smells check` exits 1:

```text
smell: production complexity: files.go:detectFiles is 17, over the limit of 15
smells (code-smells 6e7467c85c59, build 24071777bd786b75): the smell check failed with 1 problem(s); the limits are in .smells.json
```

The fix moved the two checks into a new function, `defaultRules`. Then `detectFiles` went back to complexity 15, and the check exits 0:

```text
smell check passed (code-smells 6e7467c85c59, build 24071777bd786b75): nothing grew past its limit in .smells.json
```

## Token cost

An agent loads the name and the description when a session starts. It loads `SKILL.md` only when a task needs it. The command outputs in the table are from the run above.

No tokenizer was available. So each token count is the number of characters divided by 4, rounded up, and the real counts are somewhat different.

| Item | Characters | Tokens (about) |
| --- | ---: | ---: |
| Name and description, always loaded | 671 | 168 |
| `SKILL.md`, loaded when used | 3,507 | 877 |
| `references/smell-check.md`, loaded for the smell check | 4,518 | 1,130 |
| `bin/smells check`, passing | 115 | 29 |
| `bin/smells check`, failing with one problem | 211 | 53 |
| `bin/smells report`, ten worst functions | 1,077 | 270 |
| `bin/smells review`, passing | 747 | 187 |
| `bin/smells review`, failing | 993 | 249 |

## Install

Install the latest version:

```sh
DO_NOT_TRACK=1 npx skills add https://github.com/asabirov/strict-checks-skill --skill strict-checks --agent claude-code codex --global -y
```

Update it later:

```sh
DO_NOT_TRACK=1 npx skills update strict-checks --global
```

`DO_NOT_TRACK=1` turns off the telemetry of the [skills CLI](https://github.com/vercel-labs/skills). The CLI needs Node.js, npm and Git.

- `--skill` names this skill. `--agent` names the agents that get the skill: Claude Code and Codex.
- `--global` installs the skill for your user, because the scanner measures a skill inside a project as part of that project.
- If you install the skill for a project, add the skill's folder to `files.exclude` in `.smells.json`. An example is `".agents/skills/strict-checks/"`.
- The command installs the main branch. A new skill version can measure differently, so an update can make a passing check fail.
- To keep one version, install from the tag of a [release](https://github.com/asabirov/strict-checks-skill/releases). `metadata.version` in the `SKILL.md` frontmatter gives the version.
- To remove the skill, run `DO_NOT_TRACK=1 npx skills remove --global strict-checks -y`.

After the install, ask your agent to add the checks. For example: "Add the strict checks to this repository."

| Dependency | Needed for |
| --- | --- |
| Node.js 22.20 or newer, npm and Git | Installing the skill. Git also lets the check compare with the default branch. |
| Go 1.26 or newer | Building the scanner on the first run. An older Go downloads the 1.26.5 toolchain. |
| Bun | Measuring TypeScript, running this repository's tests, and running its TypeScript lint (tsc, ESLint, Prettier) |
| Python 3 | Checking Python files for comment slop. The check fails and names `python3` when it is missing. |
| Network access, once | Fetching the Go modules, the TypeScript compiler, the TypeScript lint tools and the safety tools (osv-scanner, gitleaks) on the first build |
| pipx | Running the workflow check, only when `.github/workflows` holds a workflow |

The scanner compiles in gocognit (Go complexity), dupl (Go duplication) and golang.org/x/tools. It also uses the TypeScript compiler. These tools check the scanner's own code:

- golangci-lint checks the Go code. `scanner/.golangci.yml` holds its configuration.
- ESLint, typescript-eslint, eslint-plugin-eslint-comments and Prettier check the TypeScript code.
- osv-scanner checks the dependencies, gitleaks checks for secrets, and zizmor checks the workflows.

`scanner/go.mod`, `scanner/typescript/package.json` and the `Makefile` pin the versions.

### Old name

Until version 0.3.0, the repository was `asabirov/code-smells-skill` and the skill was `code-smells`.

- GitHub redirects the old repository address. An install command, a clone or a workflow that names `asabirov/code-smells-skill` with a tag or a commit still gets that version.
- An installed `code-smells` folder still works. If a repository's Makefile pins `code-smells` v0.3.0, its smell check passes until the repository moves its pin.
- The scanner keeps its names: `bin/smells`, `.smells.json`, the cache folder `~/.cache/code-smells/` and the `code-smells` label in its output. The rename does not change the measuring code.
- To move a repository to the new name, install `strict-checks`. Then use the `SMELLS_SKILL` lookup and the version pin of the template Makefile. If `check` then says that other tools measured the baseline, re-measure as [references/smell-check.md](references/smell-check.md) says.
- `skills update code-smells` finds no skill of that name in the new versions. Install `strict-checks`. When no repository pins `code-smells`, remove it.

## Use the smell check

In a repository, run `bin/smells` from the installed skill folder:

```sh
bin/smells baseline                        # once: writes .smells.candidate.json
mv .smells.candidate.json .smells.json     # after reading it; then commit it
bin/smells check                           # fails if anything grew
```

- The first run builds the scanner in `~/.cache/code-smells/<build>/`. `<build>` is a hash of the scanner's source. After the first run, the scanner works offline.
- Bun starts in the skill's folder. So a project's `bunfig.toml` or `.env` never loads and cannot run code during a review.
- The scanner finds the Go module by its `go.mod`. Usually, `go.mod` is at the repository root. If the module is in a subdirectory, `go.mod` is next to the measured Go files.
- The import graph names each package by its directory below the repository root. So the sources and the targets of a subdirectory module use the same root.
- The check compares the branch's `.smells.json` with the `.smells.json` on the default branch. Git records the default branch as `origin/HEAD`. If `origin/HEAD` is not set, the check fails and tells you to run `git remote set-head origin --auto`.
- If a new skill version measures differently, `check` fails until the repository re-measures. [references/smell-check.md](references/smell-check.md) gives the steps and the rule, and lists every command.

A project can run the check from its Makefile. If the environment already sets `SMELLS_SKILL`, for example in a provisioning script, the Makefile uses that value instead of this lookup.

```make
SMELLS_SKILL ?= $(firstword $(wildcard $(CURDIR)/.agents/skills/strict-checks $(CURDIR)/.claude/skills/strict-checks $(HOME)/.agents/skills/strict-checks $(HOME)/.claude/skills/strict-checks))
smell-check smell-report smell-baseline:
	@test -x "$(SMELLS_SKILL)/bin/smells" || { echo "The strict-checks skill is not installed, so the smell check cannot run. Install it with DO_NOT_TRACK=1 npx skills add https://github.com/asabirov/strict-checks-skill --skill strict-checks --agent claude-code codex --global -y, or set SMELLS_SKILL to its folder." >&2; exit 1; }
	"$(SMELLS_SKILL)/bin/smells" $(subst smell-,,$@)
```

### Known limits

- Old builds stay in the build cache, and nothing removes them. Each skill version adds about 29 MB.
- The scanner reads symlinked source files, and `baseline` writes through a symlinked `.smells.candidate.json`. Run the scanner only on repositories that you trust.
- If a cached build is broken, it does not rebuild itself. To force a rebuild, delete `~/.cache/code-smells/`.

## Test it

```sh
make check
make bench-check
```

Run `make check` locally before you open a pull request. GitHub does not run it. `make check` needs Go and Bun. [AGENTS.md](AGENTS.md) gives the time budget.

On each pull request and each push to `main`, GitHub runs only `go vet` and `go test` in `scanner/` (`.github/workflows/go.yml`). The workflow uses Bun and the pinned TypeScript compiler, because these tests need them.

`make check` runs the checks below. The two template checks run last.

| Check | Target | What it runs |
| --- | --- | --- |
| Architecture | `make arch` | go-arch-lint on the Go code |
| Architecture | `make ts-arch` | dependency-cruiser on `scanner/typescript` |
| Code quality | `make lint` | tsc, ESLint and Prettier on `scanner/typescript` |
| Code quality | `make go-lint` | golangci-lint with `scanner/.golangci.yml` |
| Size and complexity | `make smell-check` | This repository's own `bin/smells check` against the root `.smells.json` |
| Dead code | `make deadcode-check` | `golang.org/x/tools/cmd/deadcode` |
| Dead code | `make ts-deadcode-check` | knip |
| Coverage | `make coverage-check` | go-test-coverage on the profile of the one `go test` run |
| Coverage | `make ts-coverage-check` | `bun test --coverage` against the per-file floor in `scanner/typescript/bunfig.toml` |
| Scanner tests | `make test` | One `go test -race -coverprofile` run that feeds `coverage-check` |
| Smoke test | Part of `make check` | `bin/smells` on a copy of a fixture project |
| Dependencies | `make vuln-check` | osv-scanner on the Go module and the bun lockfile |
| Secrets | `make secrets-check` | gitleaks on the git history and the working tree |
| Workflows | `make actions-check` | zizmor on this repository's workflows and on the template workflows |
| Template | `make templates-bench-test` | The speed-gate self-test of the Go template |
| Template | `make templates-go-check` | Copies `templates/go/` over a small Go fixture, then runs the template targets that need no network |

`templates/` holds files to copy. So the smell check, the linters, the dead-code checks and the coverage checks do not measure it.

`make vuln-check` accepts `OSV_SCANNER_ARGS`. To scan with no network, do these steps:

1. While you have a network connection, download the database once with `--offline --download-offline-databases --local-db-path <db>`.
2. Set `OSV_SCANNER_ARGS` to `--offline --local-db-path <db>`.

The root `.smells.json` measures the code of this repository: `scanner/*.go` and `scanner/typescript/ts-scan.ts`. `scanner/testdata/` holds the inputs of the scanner, and the measurement excludes it. `make smell-check` runs `bin/smells check` from this checkout, not from an installed copy of the skill.

The lint tools, knip and dependency-cruiser are dev dependencies of `scanner/typescript/package.json`. `bin/smells` installs that package with `--production`. So the cache of a user holds only the TypeScript compiler, not the dev tools.

The coverage floors are the measured values, rounded down:

- The Go total is in `COVERAGE_FLOOR` in the Makefile.
- The per-file TypeScript line coverage is in `scanner/typescript/bunfig.toml`.

`make bench-check` is the speed gate, and it is not part of `make check`. Run it when you change the hot path of the scanner. It runs `BenchmarkScan` on the merge base and on HEAD with `-benchtime=1s`. Then it compares the two results with benchstat. It fails when the scan is more than 10% slower with p < 0.05.

## What is measured

[docs/metrics.md](docs/metrics.md) defines each metric: `function_lines`, `complexity`, `file_lines`, `fan_out`, `duplicate_lines`, `duplicate_groups` and `cycles`.

## License

The license is MIT. See [LICENSE](LICENSE).
