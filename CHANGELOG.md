# Changelog

Notable changes to machinery, newest first. v1, the 0.x releases, keeps its history in
`CHANGELOG.md` on branch `v1`.

## [Unreleased]

- Export static Alloy counterexamples as version 2 relational traces from the
  matching solution XML. Regenerate and review older evidence before replay.
  Formal results now identify the solver, reader and runtimes.
- Select verified stable core tools with `make tools`. Opt into additional
  workflows with `PROFILES`, including backlog and migration. Check currency with
  `make tools-check` and reproduce a revision with `make tools-replay`.
  The [toolchain guide](docs/toolchain.md) covers exact installs and host drift.

- Route agents from the riskiest design question to a Modelith or XState design,
  a bounded TLA+ or Alloy experiment, an external check or a runtime observation.
  Add a runnable CRM walkthrough and tier its abuse cases and audit invariants.
- Model Machinery's own acceptance rules. Reproduce the models in `make self` and
  `make verify`, replay a late approval across worktrees and require that missing
  independent review blocks critical acceptance.

- Replace hosted CI with local scans, a disposable Dagger Linux build and revision-specific
  assurance badges. Root verification gives the CRM its own temporary Postgres instance.

- Require review at outcome and landing when an implementation changes alongside
  an existing tagged test, including insertions that can disable assertions.

- Follow checker obligations through impact selection, risk and contract review.
  Use `checkers run --compare` to reproduce a report without replacing it.

- Preview and gate autonomous outcomes without reading a tracker. Independent review
  records bind the intent, IDs, contract and exact revision. Removing or replacing
  lines in a previously tagged test also requires review.
- Compare parallel worktrees with `overlap`. Retain old trace links when calculating
  impact and widen uncertain selections.
- Group related obligations with `plan --group` and `intake plan --group`. Preserve
  the strongest tier and existing assignments as the backlog grows.
- Distinguish required design IDs from current execution evidence. The assessment
  JSON retains the previous design count as a compatibility alias.
- Allow explicitly scoped supplementary tests. Only real boundary tests contribute
  execution evidence.
- Require a passing control and a matching observation for mutation credit.
- Check Machinery's own declared failure modes and compare the local cost of
  alternative workflows.

## [2.5.1] - 2026-12-22

### Upgrading from 2.5.0

- Building or installing machinery now needs Go 1.27.5.

### Changes

- Require Go 1.27.5, which fixes four standard library vulnerabilities that machinery reaches
  in `net/http` and `encoding/json` (among them GO-2026-7049 and GO-2026-7038).

## [2.5.0] - 2026-12-05

### Upgrading from 2.4.0

- Update scripts that match these lines as a whole:
  - An unknown `--adapter` value now ends
    `write --adapter go-test-json or --adapter junit-xml`.
  - A receipt line with an unknown `source` is refused with
    `source must be adapter, junit-xml or absent`.

### Changes

- Add `machinery run --adapter junit-xml -- <command>`, evidence from any test runner that
  writes JUnit XML (docs/formats.md section 10.6). The command writes its reports into the
  directory named by `MACHINERY_JUNIT_XML`; each claimant file under the e2e roots gets one
  `pass`, `fail` or `skip` receipt at file granularity, under the policy of
  `evidence.adapter`. A report path from inside a container resolves by its suffix.
- A `pass` from the adapter needs a whole run: the command exits 0, every report is complete
  JUnit XML, nothing that failed is without a file, and the report lists at least as many test
  cases of a file as the file declares. The new setting `evidence.junit.declares` maps a glob
  to the line pattern that counts declared tests, with defaults for JavaScript and TypeScript,
  Python, Elixir and Rust test files (section 2). A file that no entry matches gets no `pass`.
- Rule `adapter-widened` of stage `ratchet` warns for each entry of
  `evidence.junit.declares` that changed, was removed or was added since the base.

### Fixes

- The project scan no longer walks `.claude/worktrees` at the project root, so the test files of
  a linked Git worktree kept there are no longer reported as unit tests of the parent checkout
  (docs/formats.md section 9.4). A directory of that name deeper in the tree is still walked.

## [2.4.0] - 2026-12-01

### Upgrading from 2.3.0

- A check that passed can fail after the upgrade. Each of these is a new failure:
  - Stage `xref-failure` now checks `tiered-action-abuse` when no failure-mode file is
    configured, as long as a consequential, critical or vital area names an action that yields
    an obligation. Add a failure mode of kind `abuse` for each reported action, or waive
    `tiered-action-abuse` for it with a reason (docs/formats.md section 6.7).
  - A claim or a receipt from a test file with a `test-double` finding no longer counts, even
    when the finding is in the tests baseline. Stage `trace` reports `test-double` for each
    claim, `verify` ignores the receipts of the file, and the Go adapter writes none. Remove
    the double, or move the claim to a test that runs against the real dependency, then run
    `machinery run` again. A baseline entry for the double only turns the finding of stage `tests` into a warning.
  - An explicit `tests.e2e: []` now means zero path roots. Before, it fell back to
    `trace.tests`. Without a `tests.e2e_marked` entry it is a config error. Omit `tests.e2e`
    to keep the fallback.
  - A `tests.e2e_marked` entry that matches no file by both path and text is an error in
    stage `tests`.
  - `machinery check --base` fails when a path glob or a marked pair added since the base
    takes in a unit test that the base baselined or allowed under `tests.unit`. It warns when
    a retained marker makes a unit test file of the base end to end.
  - Digits now separate the words of a name in the tier vocabulary, so `store2tenants` matches
    `tenant`. Tier candidates can be added, and the candidate lists of `assess` and stage
    `tiers` can change.
- Update scripts that match these lines as a whole:
  - `ERROR  tiered-action-abuse: ...` now ends with a second remedy, to waive the rule for the
    action with a reason (docs/formats.md section 6.7). With no failure-mode file, the stage is no longer
    `not applicable` while a tiered action exists, and its `checked:` line counts the tiered
    actions first.
  - An `unsupported key` or `unsupported root key` machine error ends with a remedy that
    starts `; read the machines through import.machines with rename`. In `adopt`, an error
    with that remedy does not trigger the last line of the blockers.
  - An unknown command that was a machinery v1 command prints
    `usage: unknown command "<name>": a command of machinery v1; v2: <guidance>`. A `check`
    with one positional argument and only v1 flags prints
    `usage: machinery check takes no arguments: this is a v1 command line ...`. Both exit 2.
  - With nd files in the project (`.vault/issues`, `.vault/.nd-shared.yaml` or
    `.vault/.nd.yaml`) and no bd, `assess`, `adopt` and `adopt --rehearse` print
    `backlog: nd found ...` in place of `backlog: none found`, and the `assess` backlog section
    is `not demonstrated` in place of `not applicable`. `plan` with no `backlog.tool` says
    `config: no backlog configured: this project keeps a backlog in nd: ...`, and the
    remedy names `machinery backlog migrate --from nd`.
  - Stage `tests` and the `inventory` section of `assess` print
    `warn   test files outside scope: <n>; add their directories to scope so they are judged`
    when test files sit outside `scope` and every e2e root. The line does not change a result.
  - With a `tests.e2e_marked` entry, the `checked:` line of stage `tests` and the test-file
    line of `adopt` and of the `assess` inventory split the files under e2e roots by path and
    by marker. The `unit-test` and `outside-e2e` remedies read `(tests.e2e or tests.e2e_marked)`.
  - The `ratchet: e2e roots widened` lines now cover marked pairs, and the ERROR line names the
    added root. A new warning line reports unit tests that became end to end by a marker.
  - `verify` can print `ERROR  receipt test-double: <file>: ignored receipts for <n> id(s); ...`,
    and `run` can print `adapter: <file>: no receipts written; the file uses a test double`.

### Changes

- Add `machinery backlog migrate --from file --file <path>`, which previews and imports a bd
  JSONL export into bd with its issue ids, dependencies and provenance. `--apply` writes.
- Add `machinery backlog migrate --from nd`, which reads nd through its executable
  (`tools.nd`) and imports into bd with original ids, history and relationships.
- Keep an nd body whole when its section headings are not certain: it is split only when the
  seven headings occur once each, in nd's order, outside fenced code. Otherwise the whole body is
  the bd description, the label `migrated:unsplit` is added and the issues are named in the output.
- Detect nd backlogs from local files in `assess`, `adopt`, rehearsals and `plan`, and point to the
  migration command.
- Add `tests.e2e_marked`: a file is end to end when its path matches a glob and it contains
  marker text.
- Hold marked roots to the ratchet, and count test files outside scope in `tests` and `assess`.
- Exclude claims and receipts from files with a test double from trace, verify and the Go
  adapter, baselined or not.
- Treat `tests.e2e: []` as an empty set of path roots, and require a marked root then.
- Check tiered actions for abuse coverage without a failure-mode file.
- Split tier vocabulary words at digits.
- Say how to keep machine sources as written when an import key is unsupported.
- Guide usage errors for retired v1 commands and v1 `check` syntax to the v2 command.
- Add a section on other test stacks to the brownfield guide.

## [2.3.0] - 2026-11-30

### Upgrading from 2.2.0

- Move tests that claim obligations under the e2e roots (`tests.e2e`) or remove their tags,
  because stage `trace` now reports `outside-e2e` and `verify` can lose proof of their claims.
- With `tests.unit`, stage `tests` adds an allowed-unit-file count and fails on unused globs,
  use in a project that was not adopted, or stale entries for newly allowed files. Run
  `machinery tests --write-baseline` to drop the stale entries. The `tests` help and `checks`
  descriptions now mention the policy for adopted projects.
- Stage `ratchet` reports new `tests.unit.paths` globs and fails if the current paths match no
  unit test file committed at the base ref.
- Update exact-line matches for `ERROR  unit-test:` and `ERROR  ratchet: baseline grew: unit-test`
  to include the remedies in sections 9.4 and 11.3 of `docs/formats.md`.
- Stage `ratchet` now fails when a new e2e root covers a unit test that the base allowed or
  baselined, and warns for other new e2e roots.

### Changes

- Count only claims under the e2e roots in trace and evidence, including Go adapter receipts.
- Let adopted projects declare the paths where they keep unit tests.
- Report new unit test paths in the ratchet and require an inherited unit test.
- Add remedies to unit test errors and ratchet errors for new unit test baseline entries.
- Check widened end-to-end test roots against the base's unit tests.

## [2.2.0] - 2026-11-30

### Upgrading from 2.1.0

- A check that passed can fail after the upgrade: `machinery check --base` now reports an action
  that the code served at the base and that is owed now, as it does for a proven obligation.
- Nine lines of `machinery check` end with what to do. A script that matches one of them as a
  whole line needs the new text (docs/formats.md gives each).

### Changes

- Reject marking a previously served action as owed after removing its serving marker.
- Count critical and vital areas once each when their formal models are owed.
- Add remedies to adoption-to-gate diagnostics and point tier findings to the risk declaration.

## [2.1.0] - 2026-11-29

### Upgrading from 2.0.0

- A check that passed can fail after the upgrade. In a project without `design.risk` whose
  design has a tier candidate, stage `formal` is not demonstrated and `machinery check` exits 1
  until the risk file declares the areas or states `none: "<why>"` (Tiers, below).
- `machinery adopt --write` prints two gate lines. Run `machinery check` until it passes, then
  put `machinery check --base <base>` in the project's own check; `<base>` is the branch changes
  land on.

### Adoption and the gate

- First adoption waives uncovered cross-reference errors of waivable rules and inherited unlinked
  failure modes.
- `adopt --write` names `machinery check` for the initial check and
  `machinery check --base <base>` for the ongoing gate.
- First adoption records owed ids even when the generated obligation list was committed
  beforehand.
- The ratchet lets first adoption record owed obligations and baseline files already present at
  the base, and warns about added unlinked waivers.

- Adopted projects can waive inherited unlinked failure modes. Waived rows still count as
  unlinked and cover no subject. The ratchet rejects waivers for failure modes added since the base.
  The id of such a waiver is `fm:<failure mode id>`; any other id is a config error. In a project
  that was not adopted the waiver takes no effect and stage `xref-failure` reports it as an ERROR.

- `machinery check --base` warns about each cross-reference waiver added since the base, with
  its reason. Moving a waiver between configuration files or rewording its reason is silent.

### Tiers

- Tier candidates (docs/formats.md section 23.5): the ids the structured design flags as needing
  a tier, from fixed rules and a fixed vocabulary, and no prose: failure modes of kind `abuse`,
  entities (by name or `subtypeOf`), actions and invariants whose names match one of `access`,
  `audit`, `authentic`, `authoriz`, `balance`, `encrypt`, `erasure`, `key`, `ledger`,
  `payment`, `permission`, `retention`, `role`, `secret`, `signature`, `tenant` and
  `visib`, the cases of a machine's `_refusal_events`, and transitions whose `_requires` names
  an actor or a role. Each prints with the id and what matched.
- Stage `formal` in a project without `design.risk` and without a formal model is not
  demonstrated while the design has a tier candidate, with one warning that names the count, the
  first three candidates and the two remedies; `check` exits 1 and `landing` stops at it. It
  was not applicable, which read as if no area needed a formal model. Without a candidate it stays
  not applicable, and a project with a risk file is judged as before.
- The risk file may state that no area is tiered, with the reason, on one line:
  `none: "<why>"`. Stages `risk` and `formal` are then not applicable and say the statement is
  why, and the intake step `tiers` says so. A statement that is empty, not a string or more than
  one line, and one beside areas, are ERRORs of stage `risk`.
- `machinery assess` has a section `tiers` (eleven sections now): the declaration and every
  candidate, not demonstrated without a risk file while there is a candidate.
- `adopt --write` without `design.risk` ends, after the gate, with one line that counts the
  candidates and says where tiers are declared; it writes nothing about tiers.
- A risk file that lists an area: stage `risk` names the tier candidates in no area in one warn
  line (rule `untiered`), and the section `tiers` of `assess` counts them (`<n> in no area`), without
  failing either. The remedies of stage `formal` and `adopt` spell out the smallest file:
  `design.risk: design/risk.yaml` in `machinery.yaml`, and that file with `version: 1` and the
  areas or `none:`. The section `tiers` prints the vocabulary, and a match through `subtypeOf`
  names the supertype.
- The ratchet rule `tiers-weakened`: a risk file of the base that listed areas, or stated that
  none is tiered, and is gone or empty now is an ERROR; areas replaced by the statement are a
  warning with its reason, beside the `tier lowered` finding of each id.

### Evidence

- Evidence says where it ran. Every run header records `platform`, the os/arch the machinery
  binary was built for, and for a direct run of the adapter the `GOOS`/`GOARCH` of `go env`; a
  command that runs its tests elsewhere (a container, another host) has its caller state the
  platform in `MACHINERY_PLATFORM`, recorded with `"platform_stated":true` as the caller's claim.
  A value that is not an os/arch pair of `go tool dist list` is refused by `run`, `landing` and
  `probe` before anything runs, and a direct run of the adapter refuses a stated platform other
  than its `GOOS`/`GOARCH`. Old headers read as platform `unknown`. `verify` and `status`
  print one line, `platforms: <platform> (<n> run(s)[, <k> stated]), ...`.
- `evidence.platforms` lists the platforms on which an id must be proven. With `evidence.platforms`
  set, the judgment of sections 10.3 and 12 is made once for each listed platform, over the runs of
  that platform only, and an id is proven only when it is proven on every listed platform: two
  claimants that passed on two platforms, one each, leave the id partly run on each. An id failed
  by any run is failed; any other is in its weakest state on a listed platform, and one unproven
  there with evidence elsewhere is `not on every platform`, never proven and never failed.
  `verify` names its state on each platform. Runs of different commits, each valid at HEAD, count
  for their platforms. `verify`, `verify --story`, `verify --affected`, `status`, `proof`,
  `owed sync` (reason `no pass on <platforms> at <sha>` for an id proven on every other platform)
  and the story gate, for every kind of id including the `cx` ids of a critical area, read the
  one judgment. An unknown os or arch, a pair Go does not build for, a platform listed twice, an
  empty list and the key with no value are config errors. Receipts copied from another machine stay
  refused by the run ledger: evidence of another platform is a run made here whose command runs the
  tests there. There is no exception per id. The ratchet warns, and does not fail, for an id owed
  with exactly the reason `no pass on <platforms> at <sha>`, platforms the base did not list and a
  commit of this repository; it reads that text, not evidence, so a hand-written reason of that
  shape passes as a warning too. It reports a platform removed as a weakening (an ERROR with a
  critical or vital area).
- Runs that disagree are named (docs/formats.md section 10.5). The runs used at HEAD are read in
  ledger order, and an id that one run fails and another passes is `inconsistent`, whatever its
  verdict: `verify` prints the count and the first ten ids with the outcome of each run
  (`--inconsistent` names every one, `--story` and `--affected` their own ids), and `status`
  prints the count by kind. Without `evidence.settle` nothing else changes: a fail stands, before
  or after a pass, while its run is valid at HEAD.
- `evidence.settle: <N>`, an integer of at least 1, lets a project recover from a fail without a
  commit: N passing runs after the last fail outweigh it, and the id is judged by the runs after
  it. Fewer leave it `settling: <id>: <k> of <N> passes since the last fail`, neither proven nor
  failed, in `verify`, `verify --story`, `verify --affected`, `status`, `proof` and the story
  gate, and `owed sync` does not prune it. An id of a critical or vital area needs at least 3.
  With `evidence.platforms` only passes on the platform of the fail outweigh it. A run that exits
  non-zero without a `fail` receipt fails no id; `run exited` stays its only trace. The ratchet
  rule `settle-changed` reports a lower value, or the key set where the base had none, as a
  weakening (an ERROR when it lowers what an id of a critical or vital area needs), and a higher
  value or the key removed as a warning.
- A deleted or changed receipts file no longer goes unseen after the next run. `machinery run`
  deletes a ledger entry only once its commit is no longer valid at HEAD, so the run stays a
  missing run, and `verify`, `status`, `proof` and the story gate print one `ledger:` line with the
  count, the first five files and the remedy. With no complete run after it, it is refused as
  before. After one, it holds back the ids its entry records it failed, or every id the runs
  would prove when the entry has no record of them, as `run missing`, until runs after it pass
  each: 1 by default, the trust a fresh clone gives its first run, or what `evidence.settle` asks of
  a fail; with `evidence.platforms`, passes on the platform the entry records. Once every id has
  passed, the run is outweighed and prints nothing, so deleting the receipts directory before each
  run stays clean. `owed sync` keeps held ids and the story gate fails them. A ledger entry names
  its receipts directory by the work tree, the project and the directory relative to it, never an
  absolute path, so a moved or copied repository or a symlinked path keeps its missing runs; an
  older entry is read as this directory's. Removing `.machinery` leaves the ledger, which is in the
  git directory; a fresh clone or CI machine has neither, as before, and a ledger removed with the
  receipts is a named limit. `status` names the first ten inconsistent ids as `verify` does.
- After a fail, a pass counts toward `evidence.settle` only from a run in which every test that
  failed the id passed again, and `proof` shows the fail and pass counts of an id whose fails are
  outweighed, or the history of a failed or settling id. `evidence.settle` must be a YAML integer:
  `2.5`, a string, a boolean, no value, `null`, `~`, a list or a mapping is a config error with the
  remedy, a list or a mapping printed in flow form.
- A finished ledger entry records the ids each test failed. A missing run with that record holds
  back only those ids, each until the test that failed it passes again; an older entry, or a run
  that never ended, holds back every id as before. An old entry whose file is not here, which may
  be another work tree's, is reported as an entry of unknown place, never as this directory's.
- A claiming file with no test function of its own that is a candidate of a package of the run
  (a helper) is judged by its set: it passes only when every test function of that package
  passed in one run, a fail of the set fails it, and `verify` says `by its set`. A helper that
  carries a build constraint (a `//go:build` or `// +build` line, a `_GOOS`, `_GOARCH` or
  `_GOOS_GOARCH` name, by the lists of `go/build`, or an import of `C`, written `"C"` or
  `` `C` ``) is judged by no set: go test may not have built it, and `verify` says so. A file
  without a test function is one the adapter cannot judge only when no set judges it. A marker
  above a helper, a method or `TestMain` is a marker of its file.
- `verify` names up to three claimants without a pass for each of the first ten partly run ids,
  then how many more there are, in place of the first ten claimants; `verify --partly` still
  names every one.
- `verify` prints how many globs each `evidence.adapter.excused` entry has (the globs under
  `verify --partly`). The entries may be kept in `design/excused.yaml`, read with
  `machinery.yaml`, where a change keeps earlier runs valid.
- Evidence across commits: a run of an earlier commit is valid at HEAD when its commit is an
  ancestor of HEAD and every path changed since inside the project directory (a rename by both
  of its paths, a copy by its new path) is the tool's own (the owed list, the adoption and
  excused files, receipts, property records) or matches a glob of `evidence.exempt`; `verify`
  and `status` say through how many commits, and `verify` prints every exempt glob with
  the paths it exempted since each run. A glob that would exempt a test, the code, a design
  source, `machinery.yaml`, a build manifest, a submodule pointer or a path below a submodule
  is a config error, a submodule pointer is never exempt, and the ratchet reports every exempt
  glob added or widened. The contract says what a glob cannot protect: the other files a test
  reads (fixtures, golden files, scripts, data), which the tool cannot know.
- `owed sync` writes nothing while `machinery.yaml`, the adoption or excused file, a design
  source or a test file has uncommitted changes, and names them, each once, both paths of a
  rename (a test file moved out of `trace.tests` by its old path); `--allow-dirty` syncs as
  `verify --allow-dirty` judges.
- Every git command goes through one place: plumbing (`diff-tree`, `diff-index`, `ls-tree`,
  `cat-file`, `rev-list` and the like) and `git status --porcelain=v2 -z`, optional locks off,
  `--ignore-submodules=none`, `--no-renames` and the settings section 10.1 lists fixed on the
  command line. `core.fileMode` is honoured: where it is `false` (a filesystem without
  executable bits), a change of only a file's mode in the work tree is not dirty. A submodule
  pointer that `submodule.<name>.ignore` or `diff.ignoreSubmodules` hides still voids earlier
  runs and still makes the tree dirty, and `assess` writes its snapshot from `ls-tree` and
  `cat-file`, so `export-ignore` and filters change nothing. A git failure stops the command
  with one line that names the git command with its arguments, the directory, what git said and
  what to do; none reads as "nothing changed".
- A helper with no test function is said to be judged `by its set` only when its set ran in full
  in one run and every test function of it passed. A set that ran in full with a skip gives it a
  `skip`, which `verify` names as a skip. A set cut by a `-run` or `-skip` filter, a build tag
  or a failed package leaves it without a receipt, even when a function that ran skipped (a fail
  of the set still fails it), and `verify` says `cannot be judged by the adapter (no test
  function; its set did not run in full)` of it, as the run summary says `its set did not run in
  full in this run`. The run summary says `<functions> of its set skipped` and `its set failed
  in this run` for the others.
- The advice of a partly run id, and of an id no claimant of which can run here, names where
  excused entries go: `design/excused.yaml` when the project has that file, the configuration
  key `evidence.adapter.excused` otherwise.
- An acceptance is bound to its commit by the rule of evidence across commits, and the story gate
  says so. When a story has an accept verdict and no verdict counts at HEAD, `machinery story`
  prints `acceptance is for <sha>, HEAD is <sha>: <why>; ...` with what to do, `<why>` the first
  path changed since that is not exempt and what it is (a file under `trace.code`, a file under
  `trace.tests`, matched by no glob of `evidence.exempt`, ...), a commit that is no ancestor of
  HEAD (an amend, a rebase) or a submodule pointer. A merge is compared with the accepted commit
  path by path. An accept that counts at an earlier commit prints
  `acceptance: made at <sha> by <actor>, valid at HEAD through <n> commit(s)`: the rule compares
  the two commits, so `<n>` counts every commit since, a code commit and its revert included. The
  gate names the latest accept verdict, also one at a commit the evidence is valid for that does
  not count: `acceptance at <sha> by <actor> does not count: <why>; ...`, the actor being the
  builder, or without a prediction there, or before it.

### Backlog

- A closed story whose acceptance the story gate would not count at HEAD is seen without running
  the gate: `machinery status` prints `closed, acceptance void at HEAD: <n> (<id>, <id>, <id> and
  <k> more)`, and `closed without acceptance: <n> (...)` for those closed with no accept verdict;
  stage `intake` of `machinery check` warns with the same counts, and `status --voided` lists each
  story with the commit, the actor and the gate's reason. Only stories whose tier asks for a
  verifier are judged, by the gate's own rule, so routine stories are never reported; a verdict for
  a commit HEAD does not descend from is passed over, so a squashed or rebased history does not
  report every story it ever closed. The judgment reads the backlog once and runs at most three git
  commands, whatever the number of stories. With `--no-backlog` or `MACHINERY_NO_BACKLOG=1` nothing
  is judged and `backlog: not read` says so; `--voided` is refused there, and a git command that
  fails stops `status` and fails stage `intake`.
- The commit of a proof, prediction or verdict line is a commit id, a full sha or a prefix of at
  least four hex digits in either case, resolved alike by the gate and by `status`. A name that
  moves (a branch, a tag, `HEAD`, `HEAD~1`) is not a commit id and counts for nothing, so a
  verdict with `commit=HEAD` no longer counts; neither does an id that names no object, several
  commits, or no commit, nor a hex prefix that a ref of that name shadows. A value that is no
  commit id is printed as it is written. When `bd` cannot run or list the backlog, `status` says
  the closed stories were not judged.
- The contract states a limit of the gate: the proof, prediction and verdict lines are backlog
  text, so whoever can write the backlog can write them by hand; the evidence they cannot fake
  still needs receipts made by `machinery run`.

- `waves` warns for open stories in the design's name whose acceptance criteria are empty, with
  the `bd` command that fills them, the first ten and then how many more (`--criteria` names
  every one), and counts the stories outside machinery that lack them.
### Design

- `design.rendering: tool|project|off` (default `tool`) says who keeps the Markdown beside a model.
  With `project` (a house-style pass of the project's own) the tool neither compares nor writes
  it and stage `model` says `rendering: kept by the project` once; with `off` it does neither and
  says nothing. `gen` and `adopt` respect it, and the ratchet warns on a change from `tool` to
  `project` or `off`.

### Adoption

- `adopt --write` ends, unless adoption is blocked, with the line the project's own gate runs from
  now on: `gate: ...`, then `  machinery check`, the line to paste. adopt never reads or edits the
  project's Makefile or CI files, and until something runs `machinery check` nothing judges the
  adopted project.
- `machinery check` with every stage, and the check step of `machinery landing`, record their
  verdict at the commit they ran at, one file per project per commit in
  `<git common dir>/machinery/checks/<key>/<full sha>.json`, local to the clone and shared by its
  worktrees; the latest run at a commit is the one kept. A check of a tree dirty by the rule of a
  run records nothing and says so on stderr, and a record that cannot be written is a warning: the
  exit code stays that of the stages. A check judges the owed list, the adoption file and the
  excused file, so, unlike a run, a check record is voided by a commit that changes one of them
  and is not written while one has an uncommitted change. In an adopted project
  `machinery status` always prints one check line, from the nearest record HEAD reaches through
  commits that change only exempt paths: `check: passed at
  <sha>`, `check: failed at <sha>: fix what machinery check finds before work lands` (each with
  `, valid at HEAD through <n> commit(s)` when it ran earlier), or
  `check: none recorded in this clone at <sha>; run machinery check`, naming the check at the
  parent and the path that voids it when there is one. For this line a project is
  adopted while its configuration sets `tests.baseline` or its owed list holds an entry adopt
  wrote; adopt sets `tests.baseline` in every project it adopts, so the line keeps printing for a
  project adopted before any design exists and once the entries adopt owed are proven and pruned.
  The walk to the nearest record lists the records first and reads the history once, one
  `rev-list` piped into one `diff-tree --stdin`, whatever the number of commits it crosses.
- The backlog section of `assess` lists every line of the project's gate files (the makefiles
  at its root, the workflows of `.github/workflows`) whose command word, in a recipe line or a
  `run` value, is `bd` or a machinery command that reads the backlog, with a count: those
  checks cannot run in a clone without the tracker. Comments, quoted words and prose run nothing,
  and a variable the makefile assigns is expanded. The rehearsal prints the same lines. The section also counts the open issues without acceptance
  criteria.
- An unknown key of `design/adoption.yaml` is named by its path (`design.risk`) and says what to
  do, in place of the decoder's Go type. The header adopt writes into the file says that a comment
  written there is lost on the next adopt.
- `init` refuses, exit 2 and before anything is written, in a directory that holds a
  `design/adoption.yaml` and no `machinery.yaml`, as `adopt` does.

### Failure modes

- A failure mode without a required value no longer prints `Required behavior ()` in its
  story's acceptance line. A finding of `invoke-failure-mode`, `dependency-failure-mode`,
  `failure-state-mode` or `failure-event-mode` for a subject that only rows without a valid
  required value name names the rows, says whether the value is missing or none of the four,
  and where to set it.

### Adapter

- With `--streams`, a function that only events naming no package started and gave no verdict
  gets the receipt text `started, no verdict, in events that name no package`; it said that the
  package failed, which no package did.

### Method

- `docs/method.md`: the sequence from brief to landed commit, each step with its role and the
  command that holds it, what the tool does not check, a change to a stored or shipped format,
  and how a project states a measured bound with what exists. The test suite runs its commands
  (`docs_method`). The planner, builder, verifier and checker briefs follow it.

## [2.0.0] - 2026-11-27

### Upgrading from v1

2.0.0 is a rewrite, not an in-place upgrade. The design is data: a Modelith model, XState
machines, contracts, failure modes and a risk file. Evidence comes only from end-to-end runs on
the real system, recorded as receipts. `design/owed.yaml` is the one list of what is not proven
yet. The backlog is `bd`, planned by `machinery plan`, in place of v1's execution packets and
slice maps. v2 reads no v1 artifact. v1 remains on branch `v1`, with its `install.sh`; its
last release is 0.11.2. To move a project, install 2.0.0 (`README.md`, "Install"), then start
with `docs/getting-started.md` for a new project or `docs/brownfield.md` for an existing one.
The Go module path is now `github.com/RamXX/machinery/v2`, so a Go suite imports
`github.com/RamXX/machinery/v2/pkg/receipt`.

Nothing of v1 that is not listed under "Carried forward" remains in this tree. `docs/formats.md`
is the contract for every format, command, output line and exit code.

### Design

- Design sources as data: a Modelith 0.6.0 model, machines in the XState v5 JSON subset, OpenAPI
  or proto contracts, failure modes and a risk file. `machinery lint` checks each and
  cross-checks them (`xref-model-machine`, `xref-contract`, `xref-failure`).
- Obligations with stable ids from the model (`inv`, `sc`), the machines (`tc`: transition,
  ignore, refusal and guard-clause cases), failure modes (`fm`), formal models (`fv`, `cx`),
  external checkers (`ck`) and vital properties (`pf`). `machinery gen` writes them with the
  runtime tables, and stage `gen-drift` keeps them current.
- Stage `xstate`: the generated tables are compared with what the real XState 5.33.4 executes.
- Machines bind to the model: a lifecycle machine per entity (one per `_aspect` when its state
  lives in several attributes), or an operational machine that lists `_serves`. Also
  `_entries`, `_terminal`, `_requires`, `_delays`, `_guards` with clause cases, and
  fail-closed tags.
- Failures are first class: states tagged `failure` and `_failure_events` ask for a failure
  mode, as every invoke, dependency and tiered action does. A failure-looking name that is not
  marked is hinted, and `_not_failures` dismisses a hint with a reason.
- `_aliases` (an event that is a model action under another name) and `_refusal_events` (an
  event by which a machine writes that it refused an action, with a reason). Stage
  `xref-model-machine` prints and counts both. An alias hides nothing, an action is never
  external, and an event that moves the machine into a failure state it was not in is no
  refusal.
- Failure-mode subjects `machine:<id>` (a machine as a whole) and `system:<name>` (declared
  under `systems`), and `no_subject: "<reason>"` for a failure mode about nothing modeled.
- Statuses in `design/status.yaml`: a proposed id is a candidate and yields no obligation; a
  retired id is no longer promised.
- Risk tiers in `design/risk.yaml`: routine, consequential, critical and vital. A vital area
  states exact properties over its ids (proof obligations, awaiting proof), a core held to a
  shape a later proof can use (stage `arch`), and assumptions with their evidence.
  `machinery vital candidates` lists the ids that look vital.
- Formal models by question: TLA+ skeletons generated from machines, Alloy skeletons from the
  model; reach predicates, numbered assumptions, mutations, a baseline, a sync marker with
  drift classification, and counterexample traces replayed as `cx` obligations.

### Evidence

- `machinery run` records receipts bound to a commit, `verify` joins them to the obligations,
  `owed.yaml` is the single ratchet, and `proof` and `status` report. The receipts header
  records the machinery build's version and commit.
- A receipts file counts only when `machinery run` entered it in the run ledger of the git
  directory and nothing changed it since, and a `pass` proves only when its `test` names a
  test file that claims the id (`receipt.Test` in `pkg/receipt` builds it). A refused receipts
  file (typed, changed or deleted after its run) or an incomplete run fails `verify` and the
  story gate, replaces the counts of `proof` and stops `owed sync`. This guards against
  mistakes and casual edits, not against a party who can run commands as the tool.
- Run adapter `go-test-json`: `machinery run --adapter go-test-json -- go test ...` reads the
  event stream of an existing Go suite and writes the receipts itself, for the ids the test
  files already claim, by function or by file. Direct mode accepts a narrow `go test` in the
  project's own module and records the go environment in the header; `--streams` reads the
  streams a wrapper leaves in `MACHINERY_GO_TEST_JSON`, mapped by `evidence.adapter.sources`.
  An entry of the sources names its files (`files`, which may be staged test sources under
  `trace.tests` that are not `*_test.go` files; a wildcard entry gives each package the files of
  its own directory when it names some) or gives each package of an import path pattern the test
  files of its own directory (`dir: true`). A wrapper names each staged set with
  `go tool test2json -t -p <name>` or by rewriting the `Package` field of its `go test -json`
  stream. The summary limits non-test function marker diagnostics to packages seen in the run
  and counts those markers on the whole-project line.
- A verdict goes to the claiming file in its package's directory, never through a test of the
  same name in another file. No fail is lost: in a package that failed, a function with a run
  event and no verdict (a timeout, `os.Exit`, a panic) fails, a function a filter left out or a
  crash never reached gets nothing, and no pass counts; a package that ran none of its tests (a
  build failure, a `TestMain` that exits first) fails every claimed function. With `--streams`
  a fail needs no package and no exact entry: it goes by function name to every file of the
  sources that defines it, also from a test binary run under `test2json` without `-p` (there a
  function with more `run` events than verdicts in its stream fails too), and that name gets no
  pass in the run; a pass needs its package and its entry. The summary reports how many
  passing functions lost credit because another run of their package failed. A stream cut
  short or holding two interleaved runs leaves the run incomplete. A cached pass counts
  nothing, and `tc` and `cx` ids are never proven this way. The rules aim at mistakes, not at
  planted code or a controlled environment.
- Policy `evidence.adapter` (kinds, tiers, minimum granularity): by default adapter evidence
  never proves an id of a critical or vital area. `status`, `verify` and `proof` count it
  apart, and the ratchet reports a policy that admits more (`adapter widened`, an ERROR for a
  critical or vital tier).
- A symbolic link under `trace.tests` or `trace.code` (a linked file or a linked directory) is not
  read, while a test runner may build what it points to: every such link is an ERROR of stage
  `trace` (`trace: <path> is a symbolic link; markers behind it are not read`), so a failing test
  behind a linked directory never leaves the project passing `check`. Links are found at any
  depth, a link inside a linked directory included (`e2e/linked/inner`), and a cycle of links
  ends the walk. Nothing under `node_modules`, `.git` and the other directories the scan never
  walks is a finding, nor is a link with one of those names. A waiver of rule `trace` is refused
  with what to do instead, and `trace --non-action-serves` names on stderr each link it did not
  read.
- Every claimant must pass (`evidence.adapter.claims: all`, the default). The claimants of an
  id are every file under `trace.tests` that carries a marker for it, as stage `trace` reads
  markers, whatever its name or language: the test function a marker stands above in a Go test
  file the adapter reads, and otherwise the file. Once a counted adapter pass is used for an
  id, it is proven only when each claimant is satisfied at the commit, by a verdict of the
  adapter or by a pass receipt its own test emitted. Otherwise it is
  `partly run: <n> of <m> claimants passed` in `verify`, `status`, `proof` and the run
  summary: not proven, not failed, not pruned, and the story gate fails it. `verify` names the
  first ten claimants without a pass, `verify --partly` every one, and says what to do; a file
  the adapter cannot judge (not Go, not named `_test.go`, not a mapped staged source, not
  parsing, without a test function) is named with why and with what it needs: fixing the file when it does
  not parse, and removing the marker when it is not Go and no test (a README, a golden file). A file under
  `trace.tests` that cannot be read fails the commands that read markers. An id with no
  counted adapter pass is judged as before: a receipt a test emits proves it. `claims: any` is
  the rule of one claimant, and the ratchet reports it.
- `evidence.adapter.excused` leaves claimants that cannot run here out of that rule, each entry
  with globs of test files, optional function patterns and a one-line reason; a file-level
  claimant is excused by its file, never by a function. `verify` prints every entry with the
  claimants it covers and an ERROR, with why, for each glob or pattern through which it covers
  nothing; an id whose claimants are all excused is not proven; the ratchet names an entry
  added or widened, an ERROR when it covers a claimant of a critical or vital id.
- A `--streams` run that reads no stream exits 1 (the wrapper ran no `go test`, or cleared the
  environment with `env -i`); `--allow-no-streams` accepts a wrapper that may run nothing.
  `--keep-streams <dir>` copies every stream read into `<dir>/<run id>/` and records it in the
  header. The verdicts that find no file are split: packages no file under `trace.tests`
  belongs to, each with its count and none left out, and each function of a mapped package
  that no candidate file defines, by name. The whole-project line of a run that wrote no
  receipt counts only the ids without evidence at the commit. An adapter pass through a parent
  test records how many subtests ran, and `verify --partly` hints at a test whose count
  differs between runs at the commit.
- Stage `tests`: end-to-end only, no test doubles, with a baseline that only shrinks.
- `probe`: mutation probing of the generated tables as the measure of test quality.
- Shift-right testing: `affected`, targeted `run` and `verify`, and `landing` as the one full
  verification, with a count of fix-forwards and a red integration branch until it is repaired.
- An owed file that does not parse, or has a problem of its own, is never read as empty: every
  command refuses with the error, and machinery writes the file through a YAML encoder.

### Brownfield

- `machinery assess`: a read-only report on a snapshot of `HEAD`; nothing is written in the
  project or its `.git`.
- `machinery adopt`: one area at a time, without touching code; `scope` bounds the static
  stages and only widens. Existing unit tests are baselined, and existing failures without a
  failure mode and unbound machines are waived; a waiver goes stale when its cause is fixed.
- `machinery adopt --rehearse`: adoption on a snapshot, with what it writes and owes, the check,
  the plan and what blocks it. Every reason and waivable line names the project's HEAD.
- `adopt --write` writes only a `machinery.yaml` where there is none, files under `design/` and
  the gen directory, the owed list and the baselines: the rendering beside a model kept elsewhere
  is the project's file, and adopt says `<file> is stale; the project regenerates it` (or
  `is missing`) and leaves it.
- `adopt` never writes a `machinery.yaml` that exists, whatever it holds. What adoption adds to
  the configuration of such a project (scope and trace globs, design sources, baselines,
  `backlog.tool`, waivers) goes to `design/adoption.yaml`, which the tool owns and writes whole
  through a YAML encoder. Every command reads the two files merged: lists are joined, and a
  scalar set in both with two values is a config error that names both files. The ratchet reads
  both at the base, `assess` and the rehearsal take both, and `machinery config` prints the
  merged configuration. A project adopted by an earlier build keeps what is in its
  `machinery.yaml`.
- `import`: machines in a dialect of the project's own (`states`, `rename`, `terminal`,
  `register`, `bind`), and `import.machines.annotate` for what the dialect has no key for:
  `external_events`, `failure_events`, `failure_states`, `aliases`, `refusal_events` and
  `not_failures`, by name or `*` pattern. A pattern that matches nothing is an error, and a
  pattern of `*` only is refused.
- Failure catalogs kept as Markdown tables, with a links file: `ids` takes ranges
  (`FM-01..FM-23`), two entries that name one row are a finding, and `columns.required` reads
  the required value from the catalog. A row is linked when its subject resolves and it has a
  required value. A row with a subject and no required value is counted apart and owed, and
  stage `xref-failure` is not demonstrated while a row is unlinked.
- `trace.markers`: the project's own markers, with `scenarios_exact` for a marker that also
  carries other text. Serves tags that name ids which are not actions are one counted warn;
  `machinery trace --non-action-serves` lists them.
- Claims beside owed: `adopt` owes an id a test already claims as `claimed at adoption` and an
  id the project marked planned (`import.planned`) as `planned at adoption`, with its story.
  `status`, `assess` and the rehearsal count ids by claim, and `plan` gives the claimed ones
  one `Wire evidence` story per test file (per directory past `plan.wire_max_files`).
- `machinery decisions import`: the records of an existing decision file become backlog
  decisions, once each.

### Method

- `machinery --version` and `machinery version` report the version, source revision and
  build date.
- Stage outcomes: passed, failed, not applicable, not demonstrated (which blocks like failed).
  Exit codes 0, 1, 2. `machinery checks` names what each stage protects.
- Backlog bridge on `bd`: `plan` (stories and edges from what is owed), `waves`, the contract
  freeze (stage `contract`), `brief` by file pointer with model routing, and tier gates
  (`predict`, `accept`, `story`): from consequential up, a fresh verifier predicts before
  reading the proof.
- Markdown `machinery plan` output gains story count lines. `plan --apply` gains counts by
  kind and prints its wire totals on the shared `wire evidence:` line, including the grouping
  by test file or directory. `plan --summary` prints just the count lines.
- `adopt`, `status`, `verify`, `check`, `trace` and `owed` never need the backlog tool: the
  last three never run it, and `adopt`, `status` and `check` skip it with `--no-backlog` or
  `MACHINERY_NO_BACKLOG=1` and print `backlog: not read`; `--story` is refused under the
  switch.
- Intake (`machinery intake new`, `intake status`, `intake plan`): a requirement changes the
  design first; `intake plan --apply` then writes every story at once, the design story first
  and a capstone last.
- Stage `scope` (`machinery check --base <ref> --story <id>`): a story changes only files of its
  scope, and design sources only as the design story of an intake.
- Roles for a many-agent run: planner, modeler, builder, verifier, checker and an experimental
  delegate, described in `docs/roles.md`. Design roles run on the strongest class of model,
  builders on a standard class, a verifier at least at its builder's.
- The checker's reviews are recorded (`machinery review backlog|design <id>|intake <id>`) and
  gate dispatch; the ratchet reports a review switched off.
- Decisions (`decide`, `decisions`), observations and learnings of stories, and questions for
  the owner (`ask`, `questions`, `answer`), answered on the owner's behalf only by a
  `*-delegate` agent under a clause of the owner's policy (experimental).
- `init`, `config`, and external checkers through a neutral projection and an evidence file.
- A reference project, `examples/crm`, on a real Postgres.

### Harness

- A Claude Code plugin: one skill, six agent prompts and three hooks, each running
  `machinery hook <event>`: the status when a session starts, the check before `git commit` and
  `git push`, and the check after a turn that changed files. `hooks` in `machinery.yaml` sets
  each to block, warn or off.
- The session-start hook exports `MACHINERY_SESSION`. Proofs, predictions and verdicts record
  it with `MACHINERY_AGENT`, and the story gate refuses a verifier from the builder's session
  and agent.
- A Codex plugin manifest with the skill; it wires no hooks.

### Carried forward from v1

- Modelith integration (now 0.6.0), through the real executable.
- The XState v5 JSON subset and its lint, and the stable transition ids.
- The pinned tla2tools v1.7.4 and Alloy v6.2.0, fetched by checksum.
- External checkers as an extension point.

### Removed

- Attestations and re-attestation, acceptance files, checkpoint gates.
- The threat ledger as a separate artifact: an abuse case is now a failure mode.
- The built-in rules engine and its baselines.
- READS, WRITES, USES and similar matrix declarations; matrix and oracle markdown files.
- The custody, integrity and isolation layers, and v1's hooks.
- Locked-test amendment rules, execution packets, slice maps, hard TDD phases.
- Mandatory C4 architecture documents and the four-phase handoff with its agents.
- Unit tests, in this repository and as something machinery asks of a project.
