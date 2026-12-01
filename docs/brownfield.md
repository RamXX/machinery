# Adopting machinery in an existing project

You have code, tests, a way of working and a `bd` backlog, and work is in flight. This guide
brings one area under machinery without a rewrite, a freeze or a migration of the backlog.
The test suite runs the `sh` blocks in order. `brownfield_walkthrough.txtar` follows the depot
example through shipping, billing and its own backlog. `brownfield_other_stacks.txtar` runs the
configuration, unit test and shell evidence subsections on a separate fixture. The contract is
`docs/formats.md`.

| Step | Command | Writes in the project | Contract |
|---|---|---|---|
| 1. Assess | `machinery assess --config <file> --out <dir>` | Nothing | 18 |
| 2. Config | a `machinery.yaml` kept outside the project until you adopt | Nothing | 2 |
| 3. Rehearse | `machinery adopt --rehearse --config <file> --out <dir>` | Nothing | 17.3 |
| 4. Links file | the subject and required value of each catalog row | One design file | 5.4.1 |
| 5. Adopt | `machinery adopt --paths <glob> --write` | A `machinery.yaml` when there is none, `design/` | 17.2 |
| 6. Evidence | `machinery run`, with `--adapter go-test-json` for a Go suite | Receipts, never committed | 10 |
| 7. Owed sync, verify | `machinery owed sync --prune-only`, `machinery verify` | `design/owed.yaml` | 11, 12 |
| 8. Plan | `machinery plan --apply` | Stories in your backlog | 15.2 |
| 9. What stays owed | `machinery status` | Nothing | 14 |

`assess` and the rehearsal write nothing in the project, not even in `.git`. `adopt` never
changes existing code. Coverage only grows: the scope does not narrow, baselines do not grow
without a wider scope, and nothing proven becomes owed (`machinery check --base <ref>`).

## 1. Assess

Write a first `machinery.yaml` by hand, outside the project: the scope you care about and
where the end-to-end tests live. Then assess:

```sh
cat > ../depot.machinery.yaml <<'EOF'
version: 2
scope:
  - "internal/**"
tests:
  e2e:
    - "e2e/**"
EOF
machinery assess --config ../depot.machinery.yaml --out ../depot-assessment
```

`assess` runs on a snapshot of `HEAD`, read with `git ls-tree` and `git cat-file` and never
checked out: the inventory, every lint stage, the tier candidates, `gen`, the trace, tests and
arch stages, the formal tools, the history of the model, a census of decision records
(`assess.decisions`) and agent instruction files, and the tracker export, read as a file.
`report.md` is for the team, `report.json` for tools, `stages/` holds every output. Here the
tests section fails with two `unit-test` findings: what adoption will baseline.

The backlog section also counts the open issues without acceptance criteria, and lists each line
of the makefiles at your root and of your workflows whose command is `bd` or a machinery command
that reads the backlog (`story`, `waves`, `verify --story` and the like): a clone without the
tracker and its database cannot run those checks, so the evidence they make is out of reach
there. The rehearsal lists the same lines. A check called through a script of its own, or kept
in a makefile below the root, is not read.

If machinery finds an nd backlog, move its issues to `bd` before using machinery's backlog
commands. If the issues are already in `bd`, use that backlog. Detection uses local file names
and an issue file count. For server trackers that leave no local files, see the integrations in
the [bd migration guide][bd-migration]. The guide also describes converting an export to JSONL
and importing it into `bd`.

[bd-migration]: https://github.com/gastownhall/beads/blob/main/docs/reference/faq.md#migration

## 2. Say where your design already lives

A design you keep in formats of your own is read as it is, never converted and never written:

| Key | Reads |
|---|---|
| `import.machines` | Machines in a JSON dialect of your own: `files` (globs anywhere), `states` (`capitalize`, `pascal`, `keep`), `rename` per level, `terminal.from_root`, `register` (the transitions your code makes, checked both ways) and `bind` (`lifecycle_of`, with an `aspect`, or `serves`). |
| `import.machines.annotate` | What the dialect has no key for, per glob of files or machine id: `external_events`, `failure_events` and `failure_states` (names and `*` patterns), `aliases` (an event that is a model action under another name), `refusal_events` (an event that writes the refusal of an action, with a reason) and `not_failures` (a failure-looking name dismissed, with a reason). |
| `import.failure_modes` | A failure catalog kept as Markdown tables: `file`, the `id` pattern, `columns` (`failure`, `behavior`, and `required` when the catalog has one) and `links` (step 4). |
| `import.planned` | Your own planned marks: `in` (`model-statement`, `scenario-description` or `failure-row`) and a `pattern` whose group `story` names the story. |
| `trace.markers` | Your own markers in comments: `serves`, `verifies`, `scenarios`, and `scenarios_exact` for a marker that also carries other text. |
| `systems` | Parts of the system a failure mode may be about that the design does not model. |

```yaml
import:
  machines:
    files: ["machines/*.json"]
    states: pascal
    rename:
      state: {skip: _ignores}
    bind:
      "machines/loan-desk.json": {lifecycle_of: Loan}
      hold_queue: {serves: ["act:Loan.lend"]}
    annotate:
      "machines/*.json":
        failure_events: ["*_failed"]
      loan_desk:
        external_events: ["due_*"]
        failure_states: ["*_failed"]
        aliases: {handed_back: giveBack}
      hold_queue:
        external_events: [notice_sent]
        aliases: {lend_requested: lend}
  failure_modes:
    file: docs/risks.md
    id: "^RISK-[0-9]+$"
    columns:
      failure: ["Failure", "What goes wrong"]
      behavior: ["Required behavior", "Expected"]
      required: ["Required"]
    links: design/risk-links.yaml
  planned:
    - {in: scenario-description, pattern: '^Planned \(story (?P<story>[a-z0-9-]+)\)\.'}
systems:
  - {name: build, about: "how the desk is built and released"}
trace:
  markers:
    serves: ["Implements:"]
    verifies: ["Checks:", "Proves:"]
    scenarios_exact: ["Objective:"]
```

The config cannot hide a command: an event that is an action of the model stays a finding
whether you list it as external or alias it. A pattern that matches nothing in a machine it
applies to is an error, and a pattern of `*` alone is refused. An event that moves the machine
into a failure state it was not in is no refusal event. Stage `xref-model-machine` prints every
alias and refusal event in effect, with its reason. The fixture `library` is read this way.

## 3. Rehearse

The rehearsal takes another snapshot, runs `adopt --write`, `machinery check` and
`machinery plan` there, and never runs the backlog tool:

```sh
machinery adopt --rehearse --config ../depot.machinery.yaml --out ../depot-rehearsal
```

`rehearsal.md` (and `rehearsal.json`) holds:

| Part | What |
|---|---|
| Files, waivers, baselines | What adopt would write, with sizes, the waivers by rule and the baseline entries. |
| Owed | By kind, then by claim: claimed by a test with no receipt yet, named by no test, planned. |
| Check | The result of `machinery check` and each stage's outcome. |
| Plan | The stories `plan` would create, by kind and tier, wire-evidence stories last. |
| Blocks adoption | Each stage that fails or is not demonstrated; a cross-reference finding comes with the waiver that would cover it, offered and never written. |
| Fix in the project first | Findings about the sources themselves (a machine that does not lint, a catalog row outside its tables): no waiver covers them, and `adopt --write` owes nothing until they are fixed. |

Every reason and offered waiver names the commit of your project, never that of the snapshot.
A rehearsal reads only what is committed: to try a config or a links file first, commit it on a
scratch branch of a clone and rehearse there.

## 4. Link the failure catalog

A catalog read through `import.failure_modes` owes every row. Stage `xref-failure` prints how
many rows are linked and is not demonstrated while one is unlinked: one linked row among
hundreds is no pass. The links file gives each row its subject and required value:

```yaml
version: 1
links:
  - {id: RISK-1, kind: abuse, subject: "act:Loan.lend", required: refuse}
  - {id: RISK-2, subject: "state:loan_desk.ScanFailed", required: surface}
  - {id: RISK-3, subject: "event:loan_desk.scan_failed"}
  - {id: RISK-4, subject: "event:hold_queue.notice_failed", required: retry-bounded}
  - {ids: [RISK-10..RISK-24, RISK-31], subject: "system:build", required: fail-closed}
  - {id: RISK-32, subject: "machine:hold_queue", required: surface}
  - {id: RISK-40, no_subject: "the shelf list is kept on paper, outside the system"}
```

| Entry | Means |
|---|---|
| `id` or `ids` | One row, or many: ids and inclusive ranges (`RISK-10..RISK-24`). Two entries that name one row are a finding that names both. |
| `subject` | `act:`, `entity:`, `invoke:`, `dependency:`, `state:`, `event:`, `machine:<id>` (the machine as a whole, covering none of its states, events or invokes) or `system:<name>` (declared under `systems`; an unknown name has no waiver). |
| `required` | `fail-closed`, `retry-bounded`, `surface` or `refuse` (abuse only). Left out, the row's `columns.required` cell gives it (RISK-3 above). |
| `no_subject` | The row names nothing in the system, with the reason. |

A row is linked when its subject resolves and it has a required value. A row with a subject and
no required value is no error: `gen` and `adopt` go on, the row is owed, and stages
`failure-modes` and `xref-failure` count it apart (`name a subject and no required value`). It
is unlinked all the same. A `required` that is given and is none of the four is an error.

## 5. Adopt

Point `adopt` at the area that hurts most. Without `--write` it changes nothing:

```sh
machinery adopt --paths 'internal/shipping/**' --e2e 'e2e/**'
machinery adopt --paths 'internal/shipping/**' --e2e 'e2e/**' --write
echo '.machinery/' >> .gitignore
git add -A
git commit -q -m "adopt machinery for the shipping area"
machinery check
```

The report counts languages, code files, test files (unit tests, those with test doubles),
design sources and the backlog. Reading the backlog runs `bd`; `adopt`, `status` and `check`
skip it with `--no-backlog` or `MACHINERY_NO_BACKLOG=1` and say `backlog: not read`, and a `bd`
that is missing or fails is never an error for them (`verify`, `trace` and `owed` never run it).
`adopt` never edits `.gitignore`: it tells you to add
`.machinery/`, where receipts are kept. `check` passes on day one: the unit tests of the area
are listed in `design/tests-baseline.yaml` and print as warnings. See the
[test policy contract](formats.md#94-stage-tests-end-to-end-roots-and-unit-test-policy) before
adding to the suite.

On the first adoption, `adopt --write` also records waivers for uncovered waivable cross-reference
errors and unlinked failure modes (section 17.2).

After the files it wrote, `adopt --write` names what your own gate runs from now on:

```
gate: commit what adopt wrote and run the first line until it passes; from then on the project's own check runs the second, <base> the branch changes land on:
  machinery check
  machinery check --base <base>
```

Once `machinery check` passes, use `machinery check --base <base>` in your Makefile or CI step,
with `<base>` set to the branch your changes land on.
adopt never reads or edits those files, and until something
runs `machinery check` the configuration, the owed list and the baselines judge nothing. Each
check of a committed tree records its verdict at the commit it ran at, in the git directory of
this clone, which every worktree shares, and `machinery status` says what the nearest one found
(step 9). A check of a tree with uncommitted changes records nothing and says so.

Without a risk file, the last line counts the tier candidates of the design:

```
tiers: no tier declared and machinery assess finds 0 tier candidate(s); add design.risk: design/risk.yaml to machinery.yaml and write that file with version: 1 and the areas (docs/formats.md section 23), or with version: 1 and none: "<why no area is tiered>"
```

A tier candidate is an id that the structured design flags as access control, audit, money or
secrets: a failure mode of kind `abuse`, an entity, action or invariant whose name matches a
short fixed vocabulary (`role`, `permission`, `audit`, `ledger`, `payment`, `key` and a few more),
a refusal event, a transition that requires a caller (`docs/formats.md` section 23.5). The
section `tiers` of `assess` lists each with what matched. adopt decides nothing about them: which
areas need more formality is your decision. While the design has one and there is no risk file,
stage `formal` is not demonstrated and `check` fails, so that the areas that most need a formal
model do not look as if they needed none. Declare the areas in a risk file (`design.risk`,
section 23), or state there why none is tiered:

```yaml
version: 1
none: "<why no area of this design needs more than routine formality>"
```

The statement is recorded and reviewed like a tier, and the ratchet reports it when it takes the
place of areas. Once the file lists an area, stage `risk` names in one warning the candidates in
no area, which stay routine by your choice and in view. The depot has no candidate: the shipment
lifecycle names no access control, audit or money, so `formal` stays not applicable.

Now model the riskiest stateful resource, the shipment, from the code as it is (fixture
`brownfield-design`), and name the ids in the end-to-end tests that check them (fixture
`brownfield-tests`: a shell script that emits receipts and a Go test that emits none):

```sh
cp -R "$MACHINERY_REPO/e2e/testdata/fixtures/brownfield-design/." .
cp -R "$MACHINERY_REPO/e2e/testdata/fixtures/brownfield-tests/." .
printf 'waivers:\n  - {rule: action-event, id: "act:Shipment.create", reason: "creation enters the initial state"}\n' >> machinery.yaml
machinery adopt --write
machinery owed list
machinery check
git add -A
git commit -q -m "model the shipment lifecycle"
```

The first `adopt --write` wrote `machinery.yaml`, and from then on the file is yours: the line
above appends a waiver to it by hand. The second `adopt --write` does not touch it. It puts the
new sources in `design/adoption.yaml`, runs `gen`, and owes every obligation in
`design/owed.yaml` with the first reason that applies:

| Reason | For |
|---|---|
| `planned at adoption` | An id your own mark says is planned (`import.planned`), with its story. A mark that captures more than a story id stops `adopt` before it writes. |
| `claimed at adoption` | An id a test already claims. A claim is not evidence: it stays owed until a receipt proves it. |
| `unproven at adoption` | Every other obligation, and every action no code serves. |

It also waives what the design already had, so the check passes: a failure state or event with
no failure mode yet (`unmodeled at adoption`), and a machine that binds to nothing or an entity
with actions and no lifecycle machine (`unbound at adoption`). A waiver whose cause is fixed is
a `stale waiver` ERROR, so the list only shrinks.

Adopt never writes a `machinery.yaml` that exists, whatever it holds and however it is laid
out. What a later adoption adds to the configuration (a wider scope, the design sources it
finds, baselines, waivers) goes to `design/adoption.yaml`, a file the tool owns and writes
whole. Every command reads the two files as one configuration: lists are joined, and a key
such as `tests.baseline` set to two different values is an error that names both files.
`machinery config` prints the result. You may edit `design/adoption.yaml`, say to drop a waiver
once its cause is fixed, but a comment you leave there is lost the next time adopt adds
something. Commit it with the rest of `design/`.

Besides those two files adopt writes only under `design/` and the gen directory: when you
keep a model elsewhere with a Markdown rendering of your own beside it, adopt leaves that file
alone and says when it is stale (`machinery gen` rewrites it when you run it).

When the project passes the Markdown through its own filter (a house-style pass), the tool's
rendering never equals the committed file and stage `model` reports a DRIFT for good. Say who
keeps it with `design.rendering` in `machinery.yaml`: `project` leaves the file to your pass (the
tool neither compares nor writes it, adopt does not mention it, and stage `model` says
`rendering: kept by the project` once), and `off` keeps none and says nothing. The default,
`tool`, is the behavior above. The ratchet reports a change from `tool` to either, as a warn.

Mark failures where the code records them: tag the state `failure` and list the events in
`_failure_events` (`docs/machine-format.md`, "Failure idioms"), or say it in
`import.machines.annotate`. Bind every machine: a lifecycle machine names its entity, an
operational one lists in `_serves` what it exists for, and an entity whose state lives in two
attributes gets one lifecycle machine per `_aspect`.

### Put the configuration in the project before you adopt

Copy the configuration you rehearsed into the project root as `machinery.yaml`. `adopt` reads
that file and refuses `--config` unless you also pass `--rehearse`. See the contract for
[adoption](formats.md#172-machinery-adopt) and [rehearsal](formats.md#173-rehearsing-machinery-adopt---rehearse).

```sh
cp ../project.machinery.yaml machinery.yaml
machinery adopt
machinery adopt --write
```

### Unit tests your project keeps

Use `tests.unit` in machinery 2.3.0 to declare where you keep unit tests. Give `paths`
project-relative globs and put your reason on one line. See the
[test policy contract](formats.md#94-stage-tests-end-to-end-roots-and-unit-test-policy).

In this example, start with the adoption committed and an inherited unit test in `unit/`. Add
`unit` under `tests`, the last mapping in the example's `machinery.yaml`, and add a new test in
`unit/`. Regenerate the baseline so it holds the remaining violations, such as the inherited
unit test outside `unit/` in this example. Stage `tests` passes with the new test in place.
The ratchet prints `unit tests allowed since` with the new glob and its reason. See the
[ratchet contract](formats.md#113-stage-ratchet-machinery-check---base-git-ref) for the base requirements.

```sh
cat >> machinery.yaml <<'EOF'
  unit:
    paths: ["unit/**"]
    reason: "Keep the input parsing tests"
EOF
machinery tests --write-baseline
machinery check --stage tests
machinery check --stage ratchet --base HEAD
```

## 6. Evidence

A receipt proves only when `machinery run` wrote its file, nothing changed it since, and its
`test` names a test file that claims the id (`docs/formats.md` section 10.2). A file typed by
hand or edited after the run is refused, and a refused file fails `verify`, the story gate and
`owed sync`. That guards against mistakes, not against someone who can run commands as the tool.

**A Go suite, direct.** Tests that name their ids in comments get evidence without a change:

```sh
machinery run --adapter go-test-json -- go test ./e2e/...
```

machinery adds `-json` and `-count=1`, reads the event stream and writes the receipts itself.
The command is held narrow: `go test` with relative package patterns and the usual test flags,
in the module of the project root, for the machine it runs on. `-C`, `-modfile`, `-exec`, a
`-run` that selects subtests and the like go through `--streams`. The header records the go
version, binary, `GOFLAGS`, `GOWORK`, `GOOS`/`GOARCH` and the digests of `go.mod` and `go.work`.

| What the run saw | Receipt |
|---|---|
| Every function the claim belongs to passed, and its package ended with pass | `pass` |
| A function failed | `fail` |
| Its package failed and the function started with no verdict (a timeout, `os.Exit`, a panic) | `fail`; no pass of that package counts |
| Its package ran none of its tests (a build failure, a `TestMain` that exits first) | `fail` for every claimed function |
| A `-run` filter left the function out, or a crash came before it | none |
| A function, or one of its subtests, skipped | `skip` |
| A function did not run, or its pass came from the test cache | none |
| Two Go files of the directory define the same `Test` function, whatever their build tags | none for a pass or a skip; a fail fails both |
| The stream ended before its package did | none: the run is incomplete; delete its receipts file |

A marker directly above a test function claims for that function (`granularity: function`); a
marker above no function, or above a helper, claims for every test function of the file
(`granularity: file`); one above a fuzz test, a benchmark or an example gives no receipt and is
named in the summary (its file is then a claimant the adapter cannot judge, below). A file of
helpers with no test function of its own is judged by its set: it passes when every test
function of its package passed in the same run, and a `-run` filter or a build tag that leaves
one out gives it nothing, even when one that ran skipped: `verify` then says `no test function;
its set did not run in full`. A set that ran in full with a skip gives the helper a skip, which
`verify` names as a skip: it says `by its set` only of a helper whose set ran in full and
passed. A pass through a parent test records how many subtests ran (`subtests: 2`).

**Every claimant.** An id that several tests claim is proven by the adapter only when every one
of them passed at the commit, in this run or another one. One that did not leaves the id
`partly run: 1 of 2 claimants passed`: not proven, not failed, kept in the owed list. `verify`
names up to three claimants without a pass for each of the first ten such ids, and how many
more there are; `verify --partly` names every one. The claimants are
all the files under `trace.tests` that carry a marker for the id, not only the Go test files: a
shell script, a test in another language, a Go file that is not named `_test.go`, a file that
does not parse. The adapter cannot judge such a file, so it needs a receipt its own test emits
at the commit (or, for a staged Go source, an entry in `evidence.adapter.sources`), and
`verify` says so by name. When it is not a Go file and not a test at all (a README or a golden
file that quotes the marker), the fix is to remove its marker for the id; a Go test file that does
not parse is to be fixed. An id with no counted adapter
pass is not under this rule: a receipt a test emits proves it as before. A test that
cannot run where you make the evidence goes into `evidence.adapter.excused` with a reason (or
into `design/excused.yaml`, which the advice of `verify` names when the project has that file):

```yaml
evidence:
  adapter:
    excused:
      - tests: ["e2e/cluster/*_test.go"]
        reason: "needs three nodes; runs in the nightly job"
```

`verify` prints every entry with what it covers, and an id whose claimants are all excused is
not proven (`no claimant can run here`). `claims: any` brings back the rule of one claimant;
the ratchet reports it, and an entry added or widened, as a widening. The same entries may be
kept in `design/excused.yaml` (`version: 1` and a list `excused:`), which the tool reads with
`machinery.yaml`: a change to that file leaves the runs of earlier commits valid, while a change
to `machinery.yaml` voids them.

**A Go suite behind a wrapper: `--streams`.** When a make target or a script starts `go test`
itself, machinery cannot add `-json`. The wrapper writes each stream to a file in the directory
machinery names in `MACHINERY_GO_TEST_JSON`, and `evidence.adapter.sources` names the files each
package is built from. The smallest wrapper:

```sh
cat > e2e/go-suite.sh <<'EOF'
#!/bin/sh
set -eu
go test -count=1 -json ./e2e/... > "${MACHINERY_GO_TEST_JSON:?}/e2e.json"
EOF
cat >> machinery.yaml <<'EOF'
evidence:
  adapter:
    sources:
      - {package: example.test/depot/e2e, files: ["e2e/*_test.go"]}
EOF
git add -A
git commit -q -m "run the Go suite through a wrapper"
machinery run --adapter go-test-json --streams -- sh e2e/go-suite.sh
```

The wrapper passes `-count=1` itself: machinery reads only `GOFLAGS`. A run that reads no stream
exits 1: the wrapper ran no `go test`, or started it under `env -i`, which drops
`MACHINERY_GO_TEST_JSON`. `--allow-no-streams` accepts a wrapper that may run nothing, and
`--keep-streams <dir>` keeps a copy of every stream in `<dir>/<run id>/` so that what the
wrapper ran can be read later. A file may hold several runs
appended one after the other, each judged on its own, and a fail in any of them is a fail; a run
that starts again before the one before it ended (a killed run and its retry, two runs writing at
once) leaves the run incomplete. The entries of `evidence.adapter.sources` are read only in this
mode, and a direct run refuses an entry for a package tested in its own directory: pick one way per
package. One entry `{package: "<module path>/e2e/...", dir: true}` gives every package it
matches the test files of its own directory. Tests staged as copies elsewhere map back with
`files`, which may name sources kept under `trace.tests` without the `_test.go` name. When the
wrapper tests several staged sets, name each one by running its compiled test binary under
`go tool test2json -t -p <name>` or by setting the `Package` field of its `go test -json`
events before writing the stream. Use the import path of the source directory as the name so
one wildcard entry can map each set to its own sources. A pass needs its package and
its entry; a fail goes by function name to every file of the entries that defines it, also from a
test binary run without `-p`, and that name gets no pass in the run. The summary identifies
when one run of a package suppresses passes from another. It reports individual non-test
function marker claims for the packages seen and counts those claims across the whole project.

**Symbolic links.** Markers are read in regular files only. A symbolic link under `trace.tests`
or `trace.code`, to a file or to a directory, is not followed, while `go test` may build what it
points to, so a failing test behind a linked directory would belong to no file machinery reads.
Stage `trace` makes every such link an ERROR (`trace: e2e/linked is a symbolic link; markers
behind it are not read: replace it with the files, or leave it out of trace.tests`), and no
waiver covers it: put the files where the link is, or narrow the globs so that they do not reach
it. A link inside a linked directory is found too, under the path the runner sees
(`e2e/linked/inner`). A link to a README that no glob reaches is no finding, and so is a link
under `node_modules` or another directory the scan never walks, or one with such a name.

**A test that emits receipts.** A transition case (`tc`) needs the effects the test observed,
which a verdict of `go test` does not carry. `e2e/shipment_e2e.sh` drives the real binary,
asserts, and only then appends one receipt per id to `MACHINERY_RECEIPTS` (`pkg/receipt` does
that for a Go test):

```sh
machinery run -- sh e2e/shipment_e2e.sh
```

**Where the evidence ran.** Every run records its platform in its header, the os/arch the
machinery binary was built for (`"platform":"darwin/arm64"`; for a direct run of the adapter, the
`GOOS`/`GOARCH` of `go env`), and `verify` and `status` say where the runs they use were made:
`platforms: darwin/arm64 (1 run(s))`. A pass on a laptop says nothing about the release machine: a
test pinned to a number measured on one architecture, a step that breaks only on Linux. A project
that ships on several platforms lists them:

```yaml
evidence:
  platforms: [darwin/arm64, linux/amd64]
```

With `evidence.platforms` set, the judgment of sections 10.3 and 12 is made once for each listed
platform, over the runs of that platform only, and an id is proven only when it is proven on every
listed platform. Every claimant, the sets, the excused entries and the granularity are judged on
each platform alone: two claimants of one id, one that passed on darwin/arm64 and the other on
linux/amd64, leave it `partly run on darwin/arm64 (1 of 2 claimants passed), partly run on
linux/amd64 (1 of 2 claimants passed)`. An id proven on darwin/arm64 and with no evidence on
linux/amd64 is `not on every platform: <id>: proven on darwin/arm64, unproven on linux/amd64`:
not proven and not failed. A fail on any platform fails the id. A run of an earlier commit that is
valid at HEAD counts for its platform, so the two platforms' passes may come from two commits.
`owed sync` owes an id proven on every other platform with the reason `no pass on linux/amd64 at
<sha>`, and the story gate fails every id that is not proven on every platform.

A receipts file copied from a CI job is refused (`not produced by machinery run`): the run ledger
is in this clone, and CI judges its own. Evidence of the other platform is a run made here whose
command runs the tests there, in a container or on another host, with the platform stated (a
script of your own, not a step of this walkthrough):

```
MACHINERY_PLATFORM=linux/amd64 machinery run -- ./scripts/e2e-in-linux.sh
```

The command leaves what the tests emit in `MACHINERY_RECEIPTS` as any run does. The header records
the platform as stated (`"platform_stated":true`) and the `platforms` line counts it as stated:
it is your claim, and machinery does not check it. A direct run of the adapter runs `go test`
here, so it refuses a stated platform other than the one `go test` builds for.

Adding a platform makes ids owed again. The ratchet warns, and does not fail, for an id whose owed
reason is exactly `no pass on <platforms> at <sha>` with platforms the base did not list and a
commit of this repository. It reads that text, not evidence: an entry you write by hand in that
shape passes as a warning too, so read the owed list in review. The ratchet reports a platform
removed as a weakening. There is no exception per id: an id that cannot run on a listed platform
stays owed.

**When runs disagree.** A test whose stack does not always start fails on one run and passes on the
next, at the same commit, with nothing fixed. Every run used at HEAD counts, and an id that one run
fails and another passes is `inconsistent`: `verify` says so whatever the verdict,

```
warn   inconsistent: 1 id(s) failed in some runs and passed in others
warn   inconsistent: tc:SHIP-422414: 1 failing and 2 passing run(s): pass, fail, pass
```

and `status` prints the count (`verify --inconsistent` names every id past the first ten). By
default the fail stands: the id is `failed` while its run is valid at HEAD, whatever passed before
or after it. Deleting the failing run's file does not forget it: the run ledger, in the git
directory, keeps the run as a missing run, and `verify`, `status` and `proof` print

```
ledger: 1 run(s) at a commit valid at HEAD have no receipts file that matches what machinery run recorded: .machinery/receipts/<file>; their verdicts are unknown, and a fail may have been removed: run the tests again at this commit through machinery run
```

The ledger entry records which test failed which id, so only those ids are held, each until the
test that failed it passes again (every id, when the entry has no such record: an old entry or a
run that never ended). Until then the id is `run missing: <id>: 0 of 1 passes since the last
missing run`, refused by the story gate and kept by `owed sync`. Once each has passed again the
missing run is outweighed and the line goes, so deleting `.machinery/receipts` before each run
leaves no warning behind a complete run. With `evidence.platforms` only passes on the platform of
the deleted run count. The ledger names the receipts directory by the work tree, the project and
the directory relative to it, so a moved or copied repository, or one reached through a symlink,
keeps it. Removing `.machinery` leaves the ledger; only removing the ledger with it, as a fresh
clone has none, goes unseen. To recover from a fail without a commit, say how many passing runs outweigh it:

```yaml
evidence:
  settle: 3
```

A pass counts only from a run in which every test that failed the id passed again: another test
of the id passing outweighs nothing. Fewer passes after the last fail leave the id
`settling: tc:SHIP-422414: 1 of 3 passes since the last fail`, neither proven nor failed: `owed sync` keeps it owed and the story gate refuses it. An
id of a critical or vital area needs 3 passes whatever the value. With `evidence.platforms`, only
passes on the platform of the fail count. A run that exits non-zero without a `fail` receipt says
nothing of an id: have the test emit `fail` when it cannot reach its stack, so that the failure is
its id's. The ratchet reports a lower value, or the key set where the base had none, as a
weakening.

### Your tests are not in Go

Put `machinery:verifies <id>` on its own comment line in the end-to-end test file. Use the
comment syntax for your language and see the [trace contract](formats.md#8-trace) for how to
include the file in `trace.tests` and `tests.e2e`.

Assert first, then append one JSON line to the file named by `MACHINERY_RECEIPTS`. Use the
fields below for this failure-mode receipt. For other kinds, see the
[receipt contract](formats.md#10-runs-and-receipts).

Commit your configuration and baseline before running the example. The shell test claims
`fm:empty-input` and checks that `bin/validate` rejects an empty argument and reports `EMPTY_INPUT`.

```sh
mkdir -p e2e
cat > e2e/empty-input_test.sh <<'EOF'
#!/bin/sh
# machinery:verifies fm:empty-input
set -eu
if output=$(sh bin/validate ''); then
  exit 1
fi
[ "$output" = EMPTY_INPUT ]
[ -n "${MACHINERY_RECEIPTS:-}" ] || exit 0
printf '%s\n' '{"v":1,"type":"receipt","id":"fm:empty-input","outcome":"pass","test":"e2e/empty-input_test.sh","observed":"The command rejected empty input."}' >> "$MACHINERY_RECEIPTS"
EOF
git add e2e/empty-input_test.sh
git commit -qm "Add the empty input test"
machinery run -- sh e2e/empty-input_test.sh
machinery owed sync --prune-only
machinery verify
```

The `verify` summary shows one proven obligation, `fm:empty-input`.

When the suite runs in a container, give `machinery run` your container-launching wrapper.
Have the wrapper mount the host file named by `MACHINERY_RECEIPTS` so the test can append to it.
Set `MACHINERY_RECEIPTS` inside the container to the mounted file's path and set
`MACHINERY_PLATFORM` when you call `machinery run` to state the container's `os/arch`. See the
[platform contract](formats.md#104-where-a-run-ran-evidenceplatforms).

```sh
MACHINERY_PLATFORM=linux/amd64 machinery run -- sh scripts/e2e-wrapper.sh
```

## 7. Sync the owed list, then verify

```sh
machinery owed sync --prune-only
git add -A
git commit -q -m "prune the owed list"
machinery verify
```

`owed sync --prune-only` removes exactly the ids the runs proved and adds nothing. Prune before
you verify: `verify` fails on an owed id that is proven (`stale owed entry`). Pruning changes
only the owed file, so the runs stay valid at the new commit. `owed sync` writes nothing while
`machinery.yaml`, the adoption or excused file, a design source or a test file has uncommitted
changes, and names them: commit them first, or pass `--allow-dirty`, which also uses a run made
on a dirty tree, as `verify --allow-dirty` does.

A run stays valid at a later commit when every path changed since is the tool's own (the owed
list, the adoption and excused files, receipts) or matches a glob of `evidence.exempt` (say
`docs/**`), and its commit is an ancestor of HEAD; `verify` and `status` print
`valid at HEAD through <n> commit(s)` for such a run. A glob that would exempt a test, the
code, a design source, `machinery.yaml` or a build manifest is a config error, and the ratchet
reports every glob added or widened. `verify` counts adapter evidence
apart (`4 by adapter at function granularity`) and prints the go environment of each adapter run.

## 8. Plan: stories beside the ones you have

```sh
machinery plan --apply
machinery waves
git add -A
git commit -q -m "plan stories for the owed ids"
```

`plan --apply` adds one story per group of owed ids to the same backlog, with dependency edges
and a tier label; your stories are untouched. An id a test claimed at adoption gets no story of
its own: one `Wire evidence <test file>` story per file (per directory past
`plan.wire_max_files`) makes the tests that exist emit receipts. An id planned at adoption keeps
the story your mark names. `machinery plan --link <story> <id>...` attaches ids to a story you
have. `plan --apply` writes the story of each id into the owed list: commit it, since a check
judges that list and records nothing while it has an uncommitted change (step 9). Decisions kept in a file move into the backlog with `machinery decisions import`. An
adopted project may set `review.backlog` and `review.design` to `off` until the checker reviews
its plans; the ratchet reports turning one off later.

## 9. What stays owed, and why

```sh
machinery status
```

`status` counts the owed ids by what stands behind each: claimed by a test with no receipt yet,
named by no test, planned, and actions by whether code serves them.

In an adopted project it also says, in one line, what the nearest check of the project found:
`check: passed at <sha>`, `check: failed at <sha>: fix what machinery check finds before work
lands`, either with `, valid at HEAD through <n> commit(s)` when the check ran at an earlier
commit, or `check: none recorded in this clone at <sha>; run machinery check`, which names the check at the
parent and the path that voids it when there is one. A check stays reported across commits that
change only paths a glob of `evidence.exempt` matches, and the latest one wins; any other commit
needs a check of its own, a change of the owed list, the adoption file or the excused file too:
a check judges those files, while a run stays valid across them (step 7). An uncommitted change
anywhere but in the receipts files and the property records keeps a check from being recorded. The records are local to this clone: a gate that runs only in CI leaves none here. Here
the last check ran before the shipment was modeled, so the line says none until the gate runs:

```sh
machinery check
machinery status
```

| Still owed | Why | What ends it |
|---|---|---|
| A `tc` id a Go test claims | The adapter never proves a `tc` or `cx` id: a verdict carries no effects and no replay. | Its `Wire evidence` story: the test emits receipts. |
| An id of a critical or vital area | By default adapter evidence proves routine and consequential ids only (`warn   adapter: <id> not counted`). | A receipt the test emits after its own assertions. |
| An id no test names | Nothing claims it. | Its `Prove` story. |
| A claimed id with no verdict | Its test did not run, was cached, or has a twin (`claimed, not run`, `claimed, verdict not counted`). | Run it, or rename the twin. |
| A partly run id | One of the files that claim it has no pass at the commit (`partly run: 1 of 2 claimants passed`): a test that did not run, or a file the adapter cannot judge. | Run that test at the same commit, have a file the adapter cannot judge emit its own receipt, excuse it with a reason, fix a Go file that does not parse, or remove the marker of a file that is not Go and no test. |
| An id planned at adoption | Your project said it is not delivered. | The story your mark names. |
| An action | No `machinery:serves` in the code yet. | The `Serve <Entity> actions` story. |

`evidence.adapter` changes what adapter evidence proves: `allow` (kinds), `tiers` and
`min_granularity` (`function` asks for the marker above the function). The ratchet compares the
policy by what it admits: `adapter widened` warns, and is an ERROR for a critical or vital tier.

## 10. Hold the line, then widen

```sh
machinery check --base HEAD~3
machinery adopt --paths 'internal/billing/**' --write
machinery check
```

The ratchet compares with an earlier commit: nothing proven there is owed now, and the adapter
sources added since are named. A second `adopt` widens the scope to the next area, in
`design/adoption.yaml`; its unit tests join the baseline, and from then on the area is held to
the same rules.

## What you did not have to do

Rewrite code, stop the stories in flight, migrate the backlog, model everything, delete tests or
convert a design you keep. The owed list and the baselines show how far along you are.
