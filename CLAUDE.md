# CLAUDE.md

Guidance for coding agents working on the kis source code. Product context:
[docs/vision.md](docs/vision.md). Architecture: [docs/how-it-works.md](docs/how-it-works.md).

## Working on an issue: test first

Every bug fix and behaviour change follows these steps, in this order. A test
that passes without the fix protects nothing, so the test must be seen
failing before the fix exists.

1. **Write the test scenarios first.** Start from the issue's "Tests" section
   (every issue spec should have one). Each case the issue describes becomes
   an end-to-end scenario in `cmd/kis/testdata/script/` (language:
   `cmd/kis/testdata/script/README.md`) or a unit test next to the code.
   Assert the *outcome* that matters: what git stores (`stored`), which files
   changed (`snapshot` / `changed`), the exact message, the exit code.
2. **Run them against the current code and watch them fail.** For a bug, the
   failure must be the bug itself (the plaintext commit, the missing
   rotation), not a typo in the test. If a scenario already passes, either the
   bug isn't what the issue says, or the test doesn't reach it: fix the test
   before going further. Commit the scenarios alone: this **test commit**
   comes before any code change on the branch.
3. **Fix the code.** Keep the change to what the issue needs; follow the
   decisions below.
4. **Run the new tests, then everything:** `gofmt -l .` (prints nothing),
   `go vet ./...`, `make test`, and `make fuzz FUZZTIME=10s` when crypto or
   the filter protocol changed. If diagrams changed, regenerate them with
   `python3 docs/diagrams/generate.py docs/diagrams/kis-flows.drawio`.
5. **Prove the guard once more:** check out the test commit
   (`git switch --detach <test commit>`), run the new scenarios and check
   they still fail, then switch back. For a fix in several parts, also undo
   each part on its own (in a scratch copy, never committed) and check that a
   test catches it. Steps 2 and 5 together show the test catches the bug
   before and after.
6. **Document** what users or agents see differently: README, `docs/llms.txt`,
   the `AGENTS.md` section (`Block` in `internal/agents/agents.go`, kept in
   sync with `llms.txt` by `internal/agents/agents_test.go`),
   `docs/troubleshooting.md` for new messages, and the diagrams.
7. **Open a PR** with `Fixes #N`, listing the scenarios and saying that they
   failed before the fix. CI runs the suite on Linux, macOS and Windows and
   on every supported git version; merge only when all of it is green. A CI
   failure outside kis (a Docker image that fails to build, a download
   error) is re-run, not ignored.

Docs-only changes skip steps 1, 2 and 5, unless the docs make a promise that
a test can check (see `TestCatalogMatches` for the patterns catalog, and
`TestBlockAndLLMsTxtAgree` for the agent rules).

## How to test

kis is tested by running it the way users do: real git, real filters and
hooks, several people sharing one remote. Nothing is mocked.

| Layer | Where | Run |
|---|---|---|
| End-to-end scenarios (the main layer) | `cmd/kis/testdata/script/*.txtar` | `make test-e2e`; one: `go test ./cmd/kis -run TestScripts/NAME -v` |
| Unit tests | `*_test.go` next to the code in `internal/` | `make test` |
| Fuzz (crypto, filter protocol) | `internal/crypt`, `internal/filter` | `make fuzz FUZZTIME=10s` |
| Distros and git versions | `test/docker/` | `make test-docker` (needs Docker) |

Scenarios use [testscript](https://pkg.go.dev/github.com/rogpeppe/go-internal/testscript):
the test binary is also `kis`, so when git calls the filters or the
pre-commit hook it runs the code under test. Each scenario gets its own
`$WORK`, a bare `$REMOTE` that plays GitHub, and `as NAME` to switch people
(own `$HOME`, keys, git identity). The language and kis's own assertion
commands are in `cmd/kis/testdata/script/README.md`.

**Rules:**

- **Explore in `.txtar`, not in shell scripts.** When reviewing a command or
  checking a bug report, write the steps as a scenario right away and run it
  with `-testwork` to inspect `$WORK`. A confirmed finding is then already a
  test, and the issue's "Tests" section names the file. Use a shell script
  only for what testscript can't do, and say why in the PR.
- **Assert the correct behaviour, not today's.** For a known bug, the
  scenario says what *should* happen, so it fails until the fix lands.
- **One file per case for a bug** (`stale_key_commit.txtar`,
  `stale_key_add.txtar`, …), so each case fails for its own reason and a
  fixed case can't hide a broken one. Start each file with a comment naming
  the issue and what the scenario proves.
- **Assert outcomes over wording.** Prefer `stored`, `encrypted`, `changed`
  and the exit code. Match messages on the words that carry the fix (`kis
  unlock`, the file name), so a reworded message doesn't break the test.
- **Scenarios for unfixed bugs never go to `main`**, which must stay green.
  They are the test commit on the issue's fix branch, pushed with a draft PR
  (`Fixes #N`) so the open work is tracked. The fix goes on the same branch.
- **Missing assertion? Add a command** to `scriptCmds` in
  `cmd/kis/script_test.go` and document it in the README table, instead of
  repeating shell pipelines in scenarios.

## Decisions

### Guard only silent or destructive failures; document the rest (2026-11-25)

kis adds code to handle an unusual state **only when getting it wrong is
silent or destructive**: a secret leaves in plaintext, a key or a partner is
lost, or the obvious next step makes things worse. Every other odd state fails
with a clear error and gets an entry in
[docs/troubleshooting.md](docs/troubleshooting.md) instead of a patch.

**Why:** there is no end to the edge cases, and each guard is code to maintain
and behaviour to explain. git follows the same rule: `git clone` into a
non-empty directory refuses because it would overwrite files, while a damaged
`.git` gets a clear error and documentation.

**Example:** `.kis/` without `.kis/config.toml` (`repo.ErrBroken`). It is
guarded, because the natural next step, `kis init`, would replace the master
key and drop every partner, and the old message said "run `kis init`". A
pre-commit check against deleting `config.toml`, or rolling `.kis/` back when
init fails on a disk error, were left out: nothing is lost or leaked, git can
undo it, and the commands already report the state.

**How to apply:** before adding a guard, ask "is the failure silent, or
destructive?". If not, write a clear error and a troubleshooting entry.

### Only suggest commands that are certain to work (2026-11-25)

kis messages (errors, `kis status` fixes, hints, docs) name a command for the
user to run **only when that command is 100% certain to work on the user's
machine**. In practice that means kis's own commands (`kis sync`, `kis unlock`,
`kis add …`) and plain git commands whose effect kis controls.

When the fix depends on the machine (package manager, admin rights, distro
release, OS version, corporate policy), the message states the problem and
what has to change, and names no command.

**Why:** a suggested command that fails, or that changes the system in a way
nobody decided (`sudo`, adding a third-party package repository), creates a new
problem instead of solving one. Coding agents make this worse: kis promises
that every error names its fix, so agents treat suggested commands as
instructions and run them.

**Example:** git older than 2.28. `kis init` and `kis unlock` say which version
was found, which is needed, why, and "Upgrade git on this machine". They used
to print `brew install git`, `winget …` or `sudo add-apt-repository …` by OS,
which needs tools or permissions that may be missing, and on most Linux distros
installs the same old git (`internal/gitx/gitx.go` `VersionError`; the
`old_git.txtar` scenario asserts no such command is printed).

**How to apply:** before adding a command to any message or doc, ask "does this
work on every machine that can reach this message?". If not, describe the
outcome needed ("upgrade git to 2.28 or newer") instead of a command.
