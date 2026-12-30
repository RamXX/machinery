# Contributing

This is machinery v2. v1, the 0.x releases, lives on branch `v1`.

## Ground rules

- `docs/formats.md` is the contract. Change it first, then the code, then the tests.
- Tests are end-to-end only: `testscript` files under `e2e/testdata/script/` that run the real
  built binary against real files, real git and the real external tools. No unit tests, no
  mocks. `make check` fails on a `_test.go` file outside `e2e/`.
- A missing tool fails a test. Nothing skips.
- Output is deterministic: sorted, no timestamps, no absolute paths.
- No emojis and no em dashes in code, docs or commit messages.

## Setup

```
make tools PROFILES=formal,xstate # repository check and formal scripts without a tracker
make tools PROFILES=native # full native integration suite, including bd and nd
make tools-ci     # compile the locked CI commands locally before checking currency
make tools-check PROFILES=native  # report all releases and enforce native tools
make tools-frozen PROFILES=native # use the exact native selection instead
make check     # gofmt, go vet, build, and machinery check on this repository
make e2e-one S=gen_shop    # one script
make -s compare # compare three tool workflows on the same ticket change
make formal    # the formal_ scripts: TLC and Alloy for real
make e2e       # the whole suite, once, at the end
make verify    # check, e2e and the reference project (needs Docker)
make clean     # remove build output, the installed tools and run receipts
```

The scripts that exercise the backlog bridge need the `bd` command on PATH. Each creates a
throwaway database in its own work directory. The nd migration scripts also use the pinned
`nd` in `.bin/current/` to create their source vaults.

## A change, start to finish

1. Find the section of `docs/formats.md` the change belongs to. If the behavior is not there,
   write it there first.
2. Explore the implementation and tests in the order that answers the uncertain questions
   most cheaply. Keep each command in `internal/cli` and each responsibility in its package.
3. Exercise the behavior and its refusals in `e2e/testdata/script/<command>_<case>.txtar`.
   Demonstrate that a regression check distinguishes the old fault, a controlled mutation
   or another independently observed counterexample. Check the message and exit code.
4. `make check` and the scripts your change affects. Run `make e2e` once before you hand over.
5. Commit: a short imperative subject, then what changed and why.

## What CI runs

Run `make ci` locally on a clean commit for native checks, security scans and a Linux
build and vet in Dagger. Run `make assurance` before integration to include `make verify`.
Inspect the result, commit only the three generated snapshot files and run
`make assurance-check`. The [assurance guide](docs/assurance.md) explains the Docker
boundary and how to reproduce a snapshot. There is no hosted or scheduled CI job.
Run the scans again when the vulnerability database changes.

## Releasing

Versions are numeric, `MAJOR.MINOR.PATCH`; the tag is `vMAJOR.MINOR.PATCH`. Only a release commit
changes the version, in all of these at once:

- `VERSION` in the `Makefile`, which `make build` stamps (`machinery --version`);
- `version` in `.claude-plugin/plugin.json` and `.codex-plugin/plugin.json`, and the version
  `e2e/testdata/script/plugins_manifest.txtar` expects;
- the install and clone lines in `README.md` and `docs/hooks.md`;
- `CHANGELOG.md`: the `[Unreleased]` section becomes `## [X.Y.Z] - YYYY-MM-DD`, with an empty
  `## [Unreleased]` above it.

Require a fresh `make tools-release PROFILES=native,ci,crm` before tagging. Run `make assurance` on the release candidate and check the snapshot commit. Run
`make verify` at the exact commit to tag. The tag goes on the commit `main` points to, and the
GitHub release notes are that version's section of the changelog. A new major version also
changes the module path suffix (`/v2`) in `go.mod` and in every import.

## Layout

See `CLAUDE.md`.

## Check the tool against its own promises

The [root design](docs/design-exploration.md#machinerys-own-design) models evidence,
acceptance and superseded reviews. On a clean commit after `make tools PROFILES=formal,xstate,backlog`, run `make self`.
Each testscript drives the real CLI and records an observation through `pkg/receipt`.
The outer run owns those receipts. The worktrees inside the replay have their own ledgers.

The self-test reproduces the TLA+ and Alloy results, verifies the full inventory
and checks that the critical gate refuses a missing independent review. This is
an expected refusal in a controlled experiment. Assess a real change with
[its accepted base and independent review](docs/outcomes.md).

`make -s compare` measures local command overhead. `make verify` collects the same
evidence during the whole suite and runs the CRM landing. See the
[design direction](docs/autonomy.md) and [evaluation plan](docs/autonomy-evaluation.md).
