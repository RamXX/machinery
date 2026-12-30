# machinery v2 formats and contracts

This document is the contract between every part of machinery v2. Code, tests and other
documents cite it by section number. A change here is a design change: update this file first,
then the code, then the tests.

Status: released as 2.0.0. Later changes are listed in `CHANGELOG.md`. v1 lives on branch `v1`
and is unaffected.

Minimum supported releases are Modelith 0.6.0 (model format `v1`) and XState 5.33.4 (the v5
JSON-serializable subset in `docs/machine-format.md`). The formal tools, tla2tools and
Alloy, are fetched by checksum (section 16.8).

## 1. What the tool does

A project keeps hand-written design sources: a domain model (Modelith YAML), state machines (an
XState v5 JSON subset), contracts (API definitions), failure modes and a risk file. machinery
reads them and:

1. lints them and cross-checks them against each other (`machinery lint`);
2. generates what can be derived: runtime transition tables, the list of obligations, and the
   skeletons of formal models (`machinery gen`, `machinery formal gen`);
3. checks the code statically against the design (`machinery check`);
4. joins the design to evidence from real end-to-end test runs (`machinery run`,
   `machinery verify`), with one ratchet file for everything not yet proven (`owed.yaml`);
5. turns what is owed into backlog stories with a dependency graph and schedules them in
   parallel waves (`machinery plan`, `machinery waves`), writes the stories of a new requirement
   only from the design it changed (`machinery intake`), and gates each story by its risk tier
   (`machinery story`).

Three rules shape everything below:

- **Formality follows risk.** Each area of the design has a tier chosen at planning (section 23):
  routine (machines and generated end-to-end cases), consequential (plus a fresh verifier who
  predicts before reading the proof), critical (plus a formal model), vital (plus the exact
  properties its code must keep, a core shaped so that a later version can prove them, and the
  assumptions that core makes, each with its evidence).
- **Evidence comes from the real system.** End-to-end tests use real dependencies and no test
  doubles (section 9.4).
  A project can opt into supplementary tests in declared paths. Test quality is measured by probing
  (section 20).
- **A blocking check protects a named product behavior.** Every finding names a design id or a
  file that carries one. No check exists only to confirm that a sequence of steps was followed
  (section 3.4).

## 2. Project layout and `machinery.yaml`

A project is the directory that contains `machinery.yaml`. Every command finds it by walking up
from the current directory. The global flag `--project <dir>` (short `-C`) names it explicitly.
All paths in the file are relative to the project root, use forward slashes, and must stay inside
the root (`..` segments and absolute paths are a config error).

```yaml
version: 2                      # required, must be 2
scope: ["internal/**"]          # optional: the code paths this project covers; default ["**"]
design:
  models:                       # optional list of Modelith files (a new adoption may have none yet)
    - design/model/shop.modelith.yaml
  machines: design/machines     # optional: directory holding *.machine.json
  failure_modes: design/failure-modes.yaml   # optional
  risk: design/risk.yaml        # optional: risk tiers (section 23)
  formal: design/formal         # optional, this is the default; used when the directory exists
  facts: design/facts.yaml      # optional: facts the design declares about itself (section 22.2)
  owed: design/owed.yaml        # optional, this is the default
  status: design/status.yaml    # optional, this is the default; used when present (section 4.1)
  gen: design/gen               # optional, this is the default
  rendering: tool               # optional, this is the default: tool | project | off; who keeps the Markdown beside a model (section 5.1)
import:                         # optional: design sources kept in the project's own formats
  machines:                     # optional, instead of design.machines (section 5.2.1)
    files: ["machines/*.json"]  # required: globs of the project's machine files
    states: pascal              # optional: capitalize | pascal | keep; default keep (section 5.2.1)
    rename:                     # optional: the project's key -> the machinery key, per level
      root: {notes: _comment, startable: _entries}
      state: {skip: _ignores}
      transition: {allowed: _requires, denied: _refusal}
    terminal:                   # optional: a root key whose reason marks the states never left (section 5.2.1)
      from_root: forever
    register:                   # optional: a register of the transitions the code makes (section 5.2.1)
      file: design/transitions.yaml
      machine: flow             # the key of an entry that names its machine
      observed: seen            # the key of an entry that lists {from, event, to}
    bind:                       # optional: what a machine binds to in the model (section 5.2.1)
      "machines/loan*.json": {lifecycle_of: Loan}       # a glob of source files, or
      "machines/loan-fines.json": {lifecycle_of: Loan, aspect: fines}   # one aspect of a lifecycle
      hold_queue: {serves: ["act:Loan.lend"]}            # a machine id
    annotate:                   # optional: what the dialect has no key for (section 5.2.1)
      "machines/*.json":        # a glob of source files, or a machine id; every matching entry applies
        external_events: ["due_*"]         # events that arrive from outside: exact names, or patterns with *
        failure_events: ["*_failed"]       # events that report a failure
        failure_states: ["*_failed"]       # states that record one
        aliases: {handed_back: giveBack}   # an event that is a model action under another name
        refusal_events:                    # an event by which the machine writes that it refused an action, with the reason
          lend_refused: {action: lend, reason: "a blocked member is refused a loan; nothing fails"}
        not_failures: {count_aborted: "a stocktake that is called off changes no loan"}   # a name hint dismissed, with the reason
  failure_modes:                # optional: a failure-mode catalog kept as Markdown tables (section 5.4.1)
    file: docs/risks.md         # required
    id: "^RISK-[0-9]+$"         # required: the first cell of a failure-mode row matches it in full
    columns:                    # required: header names, case-insensitive, first match wins
      failure: ["Failure", "What goes wrong"]
      behavior: ["Required behavior", "Expected"]
      required: ["Required", "Class"]   # optional: the column that holds the required value, for a catalog that has one
    links: design/risk-links.yaml   # optional: the subject and required value of each row
  planned:                      # optional: the project's own "planned" marks, read by adopt (section 17.2)
    - {in: model-statement, pattern: '^Planned \(story (?P<story>[a-z0-9-]+)\)\.'}   # an invariant statement
    - {in: scenario-description, pattern: '^Planned \(story (?P<story>[a-z0-9-]+)\)\.'}   # a scenario description
    - {in: failure-row, pattern: '^planned: (?P<story>[a-z0-9-]+)$'}                  # a cell of a catalog row
contracts:                      # optional
  - kind: openapi               # openapi | proto
    path: contracts/openapi.yaml
checkers:                       # optional: external checkers (section 22)
  - id: rules
    covers: ["act:*", "inv:*"]
dependencies:                   # optional: external dependencies of the system
  - name: postgres
    posture: real               # real | sandbox
systems:                        # optional: the system as a whole and its named parts, for failure-mode subjects (section 5.4)
  - name: build                 # required: ^[a-z][a-z0-9-]*$, unique
    about: "how the shop is built and released"   # optional
trace:                          # optional
  code: ["internal/**/*.go"]    # files that may carry machinery:serves tags; default: scope
  tests: ["e2e/**"]             # files scanned for machinery:verifies tags (section 8)
  markers:                      # optional: the project's own markers, literal prefixes (section 8.1)
    serves: ["Implements:"]
    verifies: ["Checks:", "Proves:"]
    scenarios: ["Scenario:"]
    scenarios_exact: ["Objective:"]   # claim only when the text is a scenario name, silent otherwise
tests:                          # optional: the test policy (section 9.4)
  e2e: ["e2e/**"]               # path roots; defaults to trace.tests when omitted, [] disables path roots
  e2e_marked:                   # optional: file paths whose contents identify end-to-end tests
    - paths: ["tests/**/*_test.py"]
      contains: ["pytest.mark.e2e"]
  files: []                     # optional: replaces the default test-file patterns
  doubles: []                   # optional: replaces the default test-double markers
  unit:                         # optional: where the project keeps unit tests
    supplementary: true          # explicit opt-in, default false
    paths: ["kernel/**", "service/**"]   # required: globs inside the project
    reason: "the project's own gate checks unit test coverage"   # required: one line
  baseline: design/tests-baseline.yaml   # optional
constraints:                    # optional
  layers:                       # ordered from lowest to highest
    - {name: domain, paths: ["internal/domain/**"]}
    - {name: api, paths: ["internal/api/**"]}
  size:                         # optional; a size limit is a design constraint only when set
    paths: ["internal/**/*.go"] # optional, defaults to trace.code
    max_file_lines: 500
    max_func_lines: 80
  cores:                        # optional: the shape of the core of every vital area (section 9)
    deny_imports: ["net/http", "database/sql", "os", "time", "math/rand"]   # optional
    max_file_lines: 300         # required
    max_func_lines: 60          # required
  baseline: design/arch-baseline.yaml   # optional
receipts:
  dir: .machinery/receipts      # optional, this is the default
evidence:                       # optional
  exempt: ["docs/**", "*.md"]   # optional: paths a run of an earlier commit stays valid across (section 10.1)
  platforms: [darwin/arm64, linux/amd64]   # optional: judged once per platform over its own runs; an id must be proven on each (section 10.4)
  settle: 3                     # optional: the passing runs after a fail at the commit that outweigh it; without it a fail stands (section 10.5)
  adapter:                      # optional: what a pass written by a run adapter proves (section 10.3)
    allow: [inv, sc, fm, ck]    # optional, this is the default: the kinds an adapter pass may prove
    tiers: [routine, consequential]   # optional, this is the default: the tiers it may prove an id of
    min_granularity: file       # optional, this is the default: function | file, or a mapping (below)
    claims: all                 # optional, this is the default: all | any; whether every claimant of an id must pass (section 10.3)
    sources:                    # optional, read only with --streams: the files each test package of the run is built from
      - package: "example.test/shop/staged/**"   # required: a glob of package import paths
        files: ["e2e/suite/*_test.go"]           # the Go files the package is built from: *_test.go files, or staged sources under trace.tests
      - package: "example.test/shop/e2e/..."     # with dir: true, an import path pattern of go: ... matches any string
        dir: true                                 # each package it matches is built from the test files of its own directory
    excused:                    # optional, read with claims: all: claimants that cannot run where the evidence is made (section 10.3)
      - tests: ["e2e/cluster/*_test.go"]           # required: globs of files under trace.tests
        functions: ["TestFailover*"]               # optional: patterns of test function names; every function of the files when absent
        reason: "needs three nodes; runs in the nightly job"   # required: one line; entries may also be kept in design/excused.yaml (section 2.2)
  junit:                        # optional: the adapter junit-xml (section 10.6)
    declares:                   # optional: a glob of test files mapped to a line pattern that counts the tests a file declares; added to the defaults (below)
      "e2e/*.sh": "^test_"
commands:
  e2e: ["go", "test", "./e2e/...", "-count=1"]   # optional: the project's end-to-end command
backlog:                        # optional: the backlog bridge (section 15)
  tool: bd                      # only bd
  base: main                    # optional: the branch work is cut from; default main
plan:                           # optional: machinery plan (section 15.2)
  wire_max_files: 20            # optional, this is the default: past this many test files, wire-evidence stories are one per directory
hooks:                          # optional: what machinery hook does (section 21.1); block | warn | off
  commit: block                 # optional, this is the default
  push: block                   # optional, this is the default
  stop: warn                    # optional, this is the default
review:                         # optional: the checker's reviews that gate dispatch (section 15.10); required | off
  backlog: required             # default required when backlog.tool is set: waves --freeze waits for an approved review
  design: required              # default required when backlog.tool is set: intake plan --apply waits for one
delegate:                       # optional, experimental: answers on the owner's behalf (section 15.9)
  policy: ../owner/delegate.yaml   # required: the owner's policy file; may lie outside the project
routing:                        # optional: model routing by tier, printed in briefs and waves (section 21); these are the defaults
  routine: "standard model"
  consequential: "standard model; fresh verifier of at least the builder's class"
  critical: "strongest model for the formal model; standard model for code; fresh verifier of at least the builder's class"
  vital: "strongest model for the formal model and the core; standard model elsewhere; fresh verifier of at least the builder's class"
vital:                          # optional: the word lists of machinery vital candidates (section 23.3)
  names: [pay, charge]          # optional: replaces the default list for action, entity and event names
  failure: [lost, twice]        # optional: replaces the default list for failure-mode text
  effects: [charge, emit]       # optional: replaces the default list for transition effects
tools:
  modelith: modelith            # optional, executable name or path; this is the default
  java: java                    # optional
  node: node                    # optional
  bd: bd                        # optional
  nd: nd                        # optional, used by backlog migrate --from nd (section 15.12)
  dir: ""                       # optional: tools directory (section 16.8)
  xstate: false                 # optional: true enables stage xstate (section 6.8)
waivers:                        # optional, see section 6.7
  - {rule: action-event, id: "act:Order.place", reason: "creation enters the initial state"}
assess:                         # optional: read only by machinery assess (section 18)
  decisions:                    # optional: the project's own decision records (section 18.7)
    files: ["docs/adr/*.md"]   # required: globs of the files that hold them
    record: "^# ADR-[0-9]+: "  # required: a regular expression matching the heading line of one record
```

Rules:

- Unknown keys anywhere are a config error. A config error prints `config: <message>` on stderr
  and exits 2.
- `import` reads design sources that a project keeps in its own formats, so an existing project
  can be assessed and adopted before anything is converted. machinery never writes those sources.
  `design.machines` and `import.machines` together are a config error
  (`import.machines: design.machines is also set; read the machines from one of them`), and so
  are an empty `import.machines.files` (`import.machines.files is required`), a `states` value
  other than `capitalize`, `pascal` or `keep`
  (`import.machines.states must be capitalize, pascal or keep, got "<value>"`), an empty key
  or name in `rename`, and an `import.machines.terminal` without `from_root`
  (`import.machines.terminal.from_root is required`) or whose key `rename.root` also maps
  (`import.machines.terminal.from_root: <key> is also renamed by import.machines.rename.root; keep one`),
  and an `import.machines.register` without `file`, `machine` or `observed`
  (`import.machines.register.file is required`).
  `import.machines.bind` maps a glob of source files or a machine id to exactly one of
  `lifecycle_of` (an entity name, with an optional `aspect`, section 5.2) and `serves` (a
  non-empty list of model ids): an `aspect` without `lifecycle_of`
  (`import.machines.bind.<key>: aspect needs lifecycle_of; an aspect is part of an entity's lifecycle`), an empty key or
  one that is not a valid glob (`import.machines.bind: "<key>" is not a valid glob`), an entry
  with both or neither (`import.machines.bind.<key>: set lifecycle_of or serves, not both`,
  `import.machines.bind.<key>: set lifecycle_of or serves`) and an empty id in `serves`
  (`import.machines.bind.<key>.serves: an id must not be empty`) are config errors.
  `import.machines.annotate` maps a glob of source files or a machine id to at least one of
  `external_events`, `failure_events`, `failure_states` (lists of names and patterns),
  `aliases` (event name to action name), `refusal_events` (event name to `{action, reason}`: the action it refuses and
  the reason the event is a refusal and no failure) and `not_failures` (event or state name to a
  reason).
  An empty key or one that is not a valid glob
  (`import.machines.annotate: "<key>" is not a valid glob`), a key that is no path inside the
  project (`import.machines.annotate: "<key>" must stay inside the project root`), an entry with
  none of the six
  (`import.machines.annotate.<key>: set external_events, failure_events, failure_states, aliases, refusal_events or not_failures`),
  an empty pattern (`import.machines.annotate.<key>.<list>: a pattern must not be empty`), a
  pattern made of `*` only, which would name everything
  (`import.machines.annotate.<key>.<list>: pattern "<pattern>" has no literal part; a pattern names the events or states it is for`),
  an empty event or action in `aliases`
  (`import.machines.annotate.<key>.aliases: an event and its action must not be empty`), the
  same in `refusal_events`
  (`import.machines.annotate.<key>.refusal_events: an event and its action must not be empty`), a
  refusal without a reason
  (`import.machines.annotate.<key>.refusal_events.<event>: reason is required: say why the event is a refusal and no failure`),
  a refusal entry that is no `{action, reason}`, such as a bare action name
  (`machinery.yaml: line <n>: a refusal_events entry must be {action: <action>, reason: "<why the event is a refusal and no failure>"}, got <value>`),
  a name, an action or a reason of `aliases`, `refusal_events` or `not_failures` that is not one
  line, since the tool prints them and a line break would put text of the author's choice at
  the start of an output line
  (`import.machines.annotate.<key>.<list>: "<text>" has a line break or a control character; a name, an action and a reason are one line`,
  the text quoted with its escapes), and an
  empty name or reason in `not_failures`
  (`import.machines.annotate.<key>.not_failures: a name and its reason must not be empty`) are
  config errors.
  `import.failure_modes` needs `file` (`import.failure_modes.file is required`), an `id` that is
  a regular expression (`import.failure_modes.id is required`,
  `import.failure_modes.id is not a regular expression: <error>`) and a non-empty list for each of
  `columns.failure` and `columns.behavior` (`import.failure_modes.columns.failure is required`).
  `columns.required` is optional: the header names of the column that holds the required value,
  for a catalog that has one (section 5.4.1). An empty header name in any of the three lists is
  `import.failure_modes.columns.<name>: a header name must not be empty`.
  It may be set beside `design.failure_modes`.
  `import.planned` lists where a project already marks an id as planned, with the story that will
  deliver it. Each entry has `in`, `model-statement` (the statement of every invariant of the
  models), `scenario-description` (the `description` of every scenario of the models that has
  one) or `failure-row` (every cell of every row of the imported catalog), and `pattern`, a
  regular expression searched in that text, trimmed, whose named group `story` is the story id;
  anchor it with `^` to ask for a statement that begins with the mark. The first entry that
  matches an id decides, and a match whose `story` is empty is no mark. What `story` captured
  must be a story id, `^[A-Za-z0-9._-]+$`: anything else is refused by `machinery adopt`, by
  source line, and never written (section 17.2, step 3). Only `machinery adopt`
  reads the marks. Config errors, each naming its entry by number, from 1:
  `import.planned: entry <n>: in must be model-statement, scenario-description or failure-row, got "<value>"`,
  `import.planned: entry <n>: pattern is required`,
  `import.planned: entry <n>: pattern is not a regular expression: <error>`,
  `import.planned: entry <n>: pattern "<pattern>" needs a named group story, as in (?P<story>[a-z0-9-]+)` and,
  without `import.failure_modes`,
  `import.planned: entry <n>: in: failure-row needs import.failure_modes; it reads the rows of that catalog`.
- `evidence.adapter` is the policy for adapter evidence (section 10.3). `allow` lists kinds
  among `inv`, `sc`, `fm` and `ck`
  (`evidence.adapter.allow: <value>: the adapter proves only inv, sc, fm and ck ids`) and `tiers`
  lists tiers (`evidence.adapter.tiers: "<value>" is not a tier: routine, consequential, critical or vital`).
  A list that is set replaces its default, and an empty one admits nothing. `min_granularity` is
  `function` or `file`, or a mapping whose keys are `default`, a kind or a tier and whose values
  are `function` or `file`: `{default: file, fm: function, consequential: function}` asks
  function granularity of every `fm` id and of every id of a consequential area. Config errors:
  `evidence.adapter.min_granularity must be function or file, got "<value>"`,
  `evidence.adapter.min_granularity.<key> must be function or file, got "<value>"` and
  `evidence.adapter.min_granularity: "<key>" is not default, a kind (inv, sc, fm, ck) or a tier`.
  Each entry of `sources` needs `package`
  (`evidence.adapter.sources: entry <n>: package is required`) and exactly one of two forms,
  entries numbered from 1:
  - `files`, a non-empty list of valid globs inside the project, with `package` a valid glob
    (`evidence.adapter.sources: entry <n>: package "<value>" is not a valid glob`,
    `evidence.adapter.sources: entry <n>: files "<value>" is not a valid glob`, and for a glob
    that leaves the project `evidence.adapter.sources.files: "<value>" must use forward slashes`,
    `... must be relative to the project root` or `... must stay inside the project root`): the
    packages the glob matches are built from the Go files the globs match;
  - `dir: true`, with `package` an import path pattern as `go` writes one, where `...` is the
    only wildcard
    (`evidence.adapter.sources: entry <n>: package "<value>" with dir: true is an import path pattern: ... is its only wildcard`
    for a value with `*`, `?`, `[`, `]`, `{`, `}` or `\`): each package the pattern matches is
    built from the test files of its own directory, as in direct mode, so that N packages tested
    in their own directories need one entry and not N.

  An entry with neither is `evidence.adapter.sources: entry <n>: files is required, or dir: true`,
  and one with both is
  `evidence.adapter.sources: entry <n>: files and dir: true do not combine; write one entry for each`.
  Section 10.3 ("Whose verdict") says which files each form gives a package. The
  entries are read only by `machinery run --adapter go-test-json --streams`; without `--streams`
  an entry for a package tested in its own directory is refused (section 10.3).

  `claims` is `all`, the default, or `any`
  (`evidence.adapter.claims must be all or any, got "<value>"`): with `all` adapter evidence
  proves an id only when every claimant of it is satisfied at the commit, with `any` a pass of one
  claimant is enough (section 10.3, "Every claimant"); the ratchet reports `any` as a widening
  (section 11.3). Each entry of `excused`, numbered from 1, needs `tests`, a non-empty list of
  valid globs inside the project
  (`evidence.adapter.excused: entry <n>: tests is required: globs of files under trace.tests`,
  `evidence.adapter.excused: entry <n>: tests "<value>" is not a valid glob`, and for a glob that
  leaves the project the messages of `sources` under the key `evidence.adapter.excused.tests`),
  `functions`, optional patterns of test function names as Go's `path.Match` reads them (an
  entry with `functions` covers only claimants above a test function, section 10.3)
  (`evidence.adapter.excused: entry <n>: functions "<value>" is not a valid pattern`, also for an
  empty one), and a `reason` of one line, since the tool prints it
  (`evidence.adapter.excused: entry <n>: reason is required: say why these tests cannot run here`,
  `evidence.adapter.excused: entry <n>: reason "<text>" has a line break or a control character; a reason is one line`,
  the text quoted with its escapes). The entries are read only with `claims: all`. They may also
  be kept in `design/excused.yaml`, where a change to them leaves the runs of earlier commits
  valid (section 2.2).
- `evidence.exempt` lists globs of paths that a run of an earlier commit stays valid across
  (section 10.1). Each is a valid glob inside the project
  (`evidence.exempt: "<value>" is not a valid glob`, and for one that leaves the project
  `evidence.exempt: "<value>" must use forward slashes`, `... must be relative to the project root`
  or `... must stay inside the project root`). A glob never exempts a file whose change can change
  what a test checks or what a verdict is: a file under `trace.tests` or `trace.code`, a design
  source, `machinery.yaml` or a build manifest (section 10.1). Every command that loads the
  project holds the globs, in the order written, against the files of the project in sorted
  order (those git tracks and the untracked ones it does not ignore; every file below the root
  outside git), and the first such file a glob matches is a config error:
  `evidence.exempt: "<glob>" would exempt <file>, <what>; a run is never valid across a change to it: narrow the glob`,
  `<what>` the first that applies of `a file under trace.tests`, `a file under trace.code`,
  `a design source`, `the configuration` and `a build manifest`. The files of the tool (the owed
  file, the adoption and excused files, receipts files, property records) are exempt anyway and
  are never named. With `trace` set and `trace.code` left out, `trace.code` is the scope
  (below), so a glob over files in the scope is refused until `trace.code` names the code.
  Submodules are refused too (section 10.1): a glob that matches a submodule pointer the index
  records (a gitlink, mode `160000`) is
  `evidence.exempt: "<glob>" would exempt <path>: <path> is a submodule pointer: a change of it voids earlier runs; narrow the glob`,
  and a glob that can match a path below a submodule (a pointer of the index, or a path
  `.gitmodules` records at the top of the work tree), whose files machinery never sees, is
  `evidence.exempt: "<glob>" matches paths below <path>, a submodule whose files machinery never sees: <path> is a submodule pointer: a change of it voids earlier runs; narrow the glob`.
  A glob can match a path below `<path>` when, read segment by segment with its braces
  expanded, each segment of `<path>` is matched by the segment of the glob in its place and the
  glob goes on after them, or a `**` segment comes before their end: `third_party/**` and
  `**/*.md` reach below `third_party/lib`, `docs/**` and `third_party/*.md` do not.
- `evidence.platforms` lists the platforms on which an id must be proven: with it set, the
  judgment of sections 10.3 and 12 is made once for each listed platform, over the runs of that
  platform only, and an id is proven only when it is proven on every listed platform (section
  10.4). Each is written `<os>/<arch>` exactly as `go tool dist list` prints it (`linux/amd64`,
  `darwin/arm64`, `windows/arm64`). The comparison is exact: `Linux/amd64` is an unknown os.
  Config errors, the first four followed by
  `; write os/arch as go tool dist list prints it, such as linux/amd64 or darwin/arm64`:
  `evidence.platforms: "<value>" is not os/arch` (no `/`, more than one, or an empty side),
  `evidence.platforms: "<value>": unknown os "<os>"`,
  `evidence.platforms: "<value>": unknown arch "<arch>"`,
  `evidence.platforms: "<value>": Go does not build for <os>/<arch>` (an os and an arch Go knows
  that no port of Go pairs), `evidence.platforms: "<value>" is listed twice: list each platform once`,
  and for a list with no entry, the key with no value (`platforms:`) and `platforms: null` included,
  `evidence.platforms: the list is empty: list the platforms on which an id must be proven, or leave the key out`.
- `evidence.settle` is the number of passing runs after a fail at the commit that outweigh it
  (section 10.5): an integer of at least 1, in the YAML sense (`3`; not `2.5`, `1.9`, `0.5`, a
  string or a boolean). Without the key a fail stands, as before the key existed. Any other value,
  the key with no value, `null` and `~` included, is a config error,
  `evidence.settle must be an integer of at least 1, got <value>: it counts the passing runs after a fail that outweigh it; leave the key out for a fail that stands`,
  `<value>` as written for a number or a boolean, a string in double quotes, `null` for no value,
  `null` or `~`, and a list or a mapping in YAML flow form (`[1]`, `{a: 1}`).
- `evidence.junit.declares` maps a glob of test files to a pattern that counts the tests a file
  declares: the lines of the file the pattern matches (section 10.6). A report that lists fewer
  test cases of a file than it declares is a partial run, and the adapter `junit-xml` writes no
  `pass` for the file. Each key is a glob inside the project, under the path rules of
  `evidence.exempt` with the key `evidence.junit.declares`
  (`evidence.junit.declares: "<value>" is not a valid glob`), and each value is a regular
  expression in the syntax of Go's `regexp` package, matched against each line of the file without
  its line break, and not empty
  (`evidence.junit.declares: "<glob>": "<pattern>" is not a valid pattern`). The entries written are
  added to the defaults, which are one for each default test-file pattern of section 9.4 except
  Go (a Go file is judged by `--adapter go-test-json`); an entry with the glob of a default takes its
  place. The defaults are these whatever `tests.files` says:
  - `**/*.{test,spec}.{js,jsx,ts,tsx,mjs,cjs}`: `^\s*(it|test)(\.(only|skip|concurrent|each))?\s*\(`
  - `**/test_*.py` and `**/*_test.py`: `^\s*(async\s+)?def test_`
  - `**/*_test.exs`: `^\s*test\s+"`
  - `**/*_test.rs`: `^\s*#\[(\w+::)*test\b`

  A file that no entry matches has no declared count, and a file is held to the greatest count of
  the entries that match it (section 10.6). `machinery config` prints the entries written, not the
  defaults.
- `plan.wire_max_files` is a count; `0` or unset is the default, 20, and a negative one is a
  config error (`plan.wire_max_files must not be negative`).
- `review.backlog` and `review.design` are `required` or `off`
  (`review.backlog must be required or off, got "<value>"`). Each defaults to `required` when
  `backlog.tool` is set and to `off` otherwise. A project being adopted may set them `off`; the
  ratchet reports a review switched off against a base that required it (section 11.3).
- `delegate.policy` is the one path that may leave the project root: it is absolute, or relative to
  the root, and names a file the owner keeps (section 15.9). An empty one is a config error
  (`delegate.policy is required`).
- `systems` names what a failure mode may be about that is not an entity, a dependency or a
  machine: the system as a whole, or a part of it such as its build or its deployment. A failure
  mode names one as `system:<name>` (section 5.4). An entry without a name
  (`systems: name is required`), a name that does not match the pattern
  (`systems: name "<name>" must match ^[a-z][a-z0-9-]*$`) and a name declared twice
  (`systems: duplicate name "<name>"`) are config errors.
- An empty marker in `trace.markers` is a config error
  (`trace.markers.verifies: a marker must not be empty`), and so is a marker listed in both
  `scenarios` and `scenarios_exact`
  (`trace.markers.scenarios_exact: "<marker>" is also in trace.markers.scenarios; a marker has one mode`).
- `tests.e2e: []` configures zero path roots. It requires at least one `tests.e2e_marked`
  entry (section 9.4). Otherwise the config error is
  `config: tests.e2e: no end-to-end root is configured; list path globs in tests.e2e, add an entry to tests.e2e_marked, or omit tests.e2e to use trace.tests`.
- `constraints.cores` needs `max_file_lines` and `max_func_lines`, each a positive number
  (`constraints.cores.max_file_lines is required and must be positive`), and an empty entry of
  `deny_imports` is a config error (`constraints.cores.deny_imports: an entry must not be empty`).
- An empty word in `vital.names`, `vital.failure` or `vital.effects` is a config error
  (`vital.names: a word must not be empty`). A list that is set replaces its default; words are
  compared lower-cased.
- `routing` keys are tier names: `routine`, `consequential`, `critical` and `vital`. A tier that is
  not set keeps its default text. The texts name classes of model, never a vendor's model.
- `assess.decisions` needs a non-empty `files` list of valid globs
  (`assess.decisions.files is required`) and a `record` that is a regular expression
  (`assess.decisions.record is required`,
  `assess.decisions.record is not a regular expression: <error>`).
- Globs use doublestar syntax: `**` matches any number of directories, `*` matches inside one path
  segment, `{a,b}` alternates.
- `scope` bounds the static stages that read code (`arch`, `tests`, `trace`). Stage `tests` also
  checks tests under e2e roots and counts the excluded test files by path (section 9.4).
  Scope lets an existing project adopt one area at a time
  (section 17.2). Scope only widens: narrowing it against the base is a ratchet error
  (section 11.3).
- `posture: real` means tests run against the real dependency. `posture: sandbox` means tests run
  against the vendor's real sandbox endpoint. There is no posture for a stand-in: a dependency
  proven only against a double is not proven.
- The receipts directory is never committed. Everything under `design/` is committed. The run
  ledger (section 10.2) is in the git directory, outside the working tree.
- The tools directory is `tools.dir` when set, else the environment variable `MACHINERY_TOOLS`,
  else `.machinery/tools` in the project.

### 2.1 What adoption added: `design/adoption.yaml`

`machinery adopt` never edits a `machinery.yaml` that exists (section 17.2). What it adds to the
configuration of such a project it keeps in a file of its own, `design/adoption.yaml`. The path
is fixed. Every command that reads `machinery.yaml` reads this file with it when it exists:

```yaml
# machinery adopt writes this file whole: what adoption added to the configuration. machinery.yaml is yours; adopt never edits it.
# A comment written here is lost the next time adopt writes the file: keep notes in machinery.yaml.
version: 1                      # required, must be 1
scope:                          # every key below is optional and means what it means in machinery.yaml
  - "internal/billing/**"
design:
  models:
    - design/model/depot.modelith.yaml
  machines: design/machines
contracts:
  - kind: openapi
    path: api/openapi.yaml
trace:
  code:
    - "internal/billing/**"
  tests:
    - "e2e/**"
tests:
  e2e:
    - "e2e/**"
  baseline: design/tests-baseline.yaml
constraints:
  baseline: design/arch-baseline.yaml
backlog:
  tool: bd
waivers:
  - {rule: machine-binding, id: "courierRun", reason: "unbound at adoption (1a2b3c4)"}
```

- These are all its keys: the ones `adopt` adds (section 17.2, steps 1, 4 and 5). Config errors
  that name the file: any other key, named by its path (`hooks`, `design.risk`, `tests.unit`,
  `waivers.note`),
  `config: design/adoption.yaml: line <n>: <key> is not a key adopt writes; remove it, or move it to machinery.yaml, which takes every key of section 2`,
  a `version` that is not 1 or a file with no document in it
  (`config: design/adoption.yaml: version must be 1`), and more than one document
  (`config: design/adoption.yaml: the file holds more than one YAML document`).
- **The merge.** The configuration is `machinery.yaml` with this file merged into it, before
  anything is validated and before any default applies. A list gets the items of this file
  after its own, in their order, and nothing is dropped: `scope`, `design.models`, `contracts`,
  `trace.code`, `trace.tests`, `tests.e2e` and `waivers`. A waiver that both files hold is two
  waivers, and the second is a `stale waiver` (section 6.7), as it is when one file holds it
  twice. A scalar is the one that is set: `design.machines`, `tests.baseline`,
  `constraints.baseline` and `backlog.tool`. Set in both files with the same value it is that
  value; with two values it is a config error that names both files:
  `config: <key>: machinery.yaml has "<value>" and design/adoption.yaml has "<value>": keep one`.
  A block that only this file has (`tests`, `trace`, `constraints`, `backlog`) is a block of
  the configuration.
- Everything sees the merged configuration: every stage, `machinery config` (which prints it),
  `status`, `verify`, the hooks, `assess` and the rehearsal (sections 17.3 and 18.1), and the
  ratchet, which reads both files at the base (section 11.3). A config error about a value
  names its key, as in section 2, whichever of the two files holds it.
- The file is the tool's. `adopt` writes it whole through a YAML encoder each time it adds
  something: the keys in the order above, lists in block style, one waiver per line, under the
  two comment lines above. It keeps every value the file holds and no comment or layout of the
  reader's: the second comment line says so where a reader would write one. Its content may be
  edited by hand all the same: removing a waiver, a glob or the whole file does what removing
  the same lines from `machinery.yaml` does, and the ratchet holds it the same way (a narrowed
  scope, a stage switched off). A later `adopt` adds a waiver again when its finding still
  stands.
- A `design/adoption.yaml` in a directory without `machinery.yaml` is no project, and neither
  `adopt` nor `init` starts one beside it (sections 17.1 and 17.2).
- It is committed, like everything under `design/`. It is configuration and no design source:
  the contract hash (section 15.4) covers neither it nor `machinery.yaml`, and covers the
  model, machine and contract files the two name.

### 2.2 Excused claimants kept apart: `design/excused.yaml`

The entries of `evidence.adapter.excused` (section 10.3) may also be kept in a file of their own,
`design/excused.yaml`. The path is fixed. Every command that reads `machinery.yaml` reads this
file with it when it exists:

```yaml
version: 1                      # required, must be 1
excused:                        # the entries, exactly as in evidence.adapter.excused
  - tests: ["e2e/cluster/*_test.go"]
    functions: ["TestFailover*"]
    reason: "needs three nodes; runs in the nightly job"
```

- `version` and `excused` are its only keys. Config errors that name the file: any other key
  (`config: design/excused.yaml: line <n>: field <key> not found in type project.ExcusedFile`, and
  `... in type project.AdapterExcused` for a key of an entry), a `version` that is not 1 or a file with no document in it
  (`config: design/excused.yaml: version must be 1`), more than one document
  (`config: design/excused.yaml: the file holds more than one YAML document`), and an entry that
  breaks a rule of `evidence.adapter.excused` (section 2), with its message and the file in place
  of the key: `config: design/excused.yaml: entry <n>: reason is required: say why these tests cannot run here`,
  and for a glob that leaves the project
  `config: design/excused.yaml: entry <n>: tests: "<value>" must stay inside the project root`.
- **The merge.** The entries of the file follow those of `machinery.yaml` and are read with them
  wherever they are read: only with `evidence.adapter.claims: all`, by `verify`, `status`,
  `proof`, the tier gates and the ratchet. Each keeps its number in its own file, from 1, and a
  message names an entry of the file `design/excused.yaml: entry <n>` where it names one of
  `machinery.yaml` `entry <n>` (sections 10.3, 11.3 and 12). `machinery config` prints
  `machinery.yaml` and `design/adoption.yaml`, not this file.
- **Why a file of its own.** An entry changes no test and no code: it changes how the evidence is
  judged, and evidence is judged with the entries of the commit where it is used. A change to the
  file leaves the runs of earlier commits valid (section 10.1); a change to `machinery.yaml`
  voids them, the same entry written there included. The ratchet holds the entries of the file
  as it holds those of `machinery.yaml` (section 11.3).
- It is committed, like everything under `design/`. It is no design source: the contract hash
  (section 15.4) does not cover it.

## 3. Commands, output and exit codes

### 3.1 Commands

| Command | Does |
|---|---|
| `machinery lint` | Stages `model`, `machines`, `failure-modes`, `risk`, `xref-model-machine`, `xref-contract`, `xref-failure`, `xstate`. |
| `machinery gen` | Writes generated files (section 7). |
| `machinery gen --check` | Stage `gen-drift`: fails when a generated file is stale, missing or unexpected. Writes nothing. |
| `machinery arch` | Stage `arch` (section 9). `--write-baseline` rewrites the baseline file. |
| `machinery tests` | Stage `tests` (section 9.4). `--write-baseline` rewrites the baseline file. |
| `machinery trace` | Stage `trace` (section 8). `--non-action-serves` lists the ids that serves tags name and that are not actions, and runs no check. |
| `machinery check` | Every stage of `lint`, then `gen-drift`, `formal`, `checkers`, `arch`, `tests`, `trace`, `contract`, `intake`. With `--base <git-ref>` also stage `ratchet` (section 11.3), and with `--story <id>` as well stage `scope` (section 15.11). `--no-backlog` (section 15.1). Records the commit it ran at and its verdict (section 14). |
| `machinery checks` | Prints the declaration of applicable checks (section 3.4). A report, never a gate. |
| `machinery run -- <command...>` | Runs a test command and records a receipts file (section 10). `--adapter go-test-json -- go test ...` also writes the receipts of an existing Go suite from its event stream, and with `--streams -- <command>` from the streams a wrapper leaves, with `--allow-no-streams` and `--keep-streams <dir>` (section 10.3). `--adapter junit-xml -- <command>` writes the receipts of a suite in any language from the JUnit XML reports the command leaves in `MACHINERY_JUNIT_XML`, with `--allow-no-streams` (section 10.6). |
| `machinery verify` | Stage `verify` (section 12). `--allow-dirty`, `--affected --base <ref>`, `--story <id>`, `--partly`, `--inconsistent`. |
| `machinery overlap --base <ref> --peer <project-root>` | Compare two worktrees for shared dependencies (section 12.4). |
| `machinery outcome --base <ref>` | Preview the obligations of a change or gate them without a tracker (section 12.3). |
| `machinery affected --base <ref>` | Prints the obligation ids a change touches (section 12.1). |
| `machinery landing --base <ref>` | The end gate: `check`, the full suite through `run`, `verify` (section 12.2). A failed landing marks the integration branch red. `--repair`; `--clear-red --reason <text>`. |
| `machinery owed list` | Prints the owed list. |
| `machinery owed sync` | Rewrites `owed.yaml` from the current evidence (section 11.2). `--prune-only` never adds; `--allow-dirty` syncs against uncommitted changes in files that can change a verdict. |
| `machinery proof` | Prints a proof block (section 13). `--limit`, `--learning`, `--observation`; `--story <id> --post` writes it to the story. |
| `machinery status` | Prints a summary (section 14). A report, never a gate. `--no-backlog` (section 15.1); `--voided` lists the closed stories whose acceptance the story gate would not count at HEAD (section 14). |
| `machinery probe -- <command...>` | Stage `probe`: mutates the generated tables and expects the tests to notice (section 20). Never part of `check`. |
| `machinery formal new <spec>` | Scaffolds a spec manifest and a property module (section 16.2). |
| `machinery formal gen` | Writes the generated skeletons of the formal models (section 16.2). `--check` reports drift. |
| `machinery formal check [<spec>...]` | Runs the model checkers and records results (section 16.9). |
| `machinery formal baseline` | Records the baseline of properties, fairness and bounds (section 16.6). |
| `machinery formal sync [<spec>]` | Shows or classifies source drift (section 16.7). |
| `machinery formal tools` | Fetches the pinned formal tools by checksum (section 16.8). |
| `machinery backlog migrate --from nd` or `--from file --file <path>` | Previews the import of an nd or JSONL backlog into bd. `--apply` imports it (section 15.12). |
| `machinery plan` | Prints backlog stories for owed ids. `--summary` prints the counts alone and `--apply` creates the stories in the backlog (section 15.2). |
| `machinery waves` | Prints the parallel waves of the backlog graph (section 15.3). `--freeze`, `--thaw` (section 15.4). |
| `machinery brief <story>` | Prints a brief by file pointer (section 15.5). |
| `machinery predict <story>` | Records a verifier's prediction (section 15.6). |
| `machinery accept <story>` | Records a verifier's verdict and runs the story gate (section 15.6). |
| `machinery story <story>` | Stage `story`: the tier gate of one story (section 15.6). |
| `machinery intake new "<title>" --intent "<text>"` | Records a requirement as an intake item (section 15.7). `--refuses`, `--parent`. |
| `machinery intake status <id>` | Prints where a requirement stands, one line per step (section 15.7). `--json`. |
| `machinery intake plan <id>` | Prints the stories the design change owes; `--apply` creates them in one backlog call (section 15.7). |
| `machinery decide "<title>" --why "<text>"` | Records a decision in the backlog (section 15.8). `--ids`, `--supersedes`, `--vetoable`. |
| `machinery decisions` | Lists the current decisions (section 15.8). `--ids`, `--open-vetoes`. |
| `machinery decisions import --file <path> --record "<regex>"` | Prints one backlog decision per record of an existing decision file; `--apply` creates them (section 15.8). |
| `machinery review <backlog\|design <id>\|intake <id>>` | Records the checker's review, approved or rejected, that `waves --freeze` and `intake plan --apply` wait for (section 15.10). |
| `machinery ask "<question>"` | Records a question for the owner, with its options, a recommendation and the default (section 15.9). Experimental. |
| `machinery answer <id>` | Records the owner's answer; with `--delegate`, an answer on the owner's behalf under the delegate policy (section 15.9). Experimental. |
| `machinery questions` | Lists the open questions and what each waits for (section 15.9). `--held`. |
| `machinery observations` | Lists the observations of stories that are not filed; `--file` files them (section 15.8). |
| `machinery learnings` | Prints the learnings of closed stories, by intake (section 15.8). `--since <ref>`. |
| `machinery checkers run [<id>...]` | Runs the external checkers registered on this machine and records their evidence (section 22). |
| `machinery checkers list` | Lists the configured checkers, whether each is registered locally, and the state of its evidence. |
| `machinery init` | Scaffolds a new project (section 17.1). |
| `machinery adopt` | Brings an existing project under machinery without touching its code (section 17.2); `--no-backlog` (section 15.1). `--rehearse` adopts a snapshot outside the project and reports what blocks (section 17.3). |
| `machinery assess` | Reports, read-only, where an existing project stands against its own design (section 18). |
| `machinery vital candidates` | Lists the design ids that look as if they belong in a vital area and are in none, with the reason (section 23.3). A report, never a gate. |
| `machinery hook <event>` | Reads a harness's hook JSON on stdin and answers with hook JSON on stdout: `session-start`, `pre-tool`, `stop` (section 21.1). Always exits 0. |
| `machinery config` | Prints the effective configuration as YAML, defaults applied. |
| `machinery version`, `machinery --version` | Print one line, `machinery <version> (<commit>, <build date>)`. |

The version defaults to `dev`. `make build` sets it from `VERSION` in the Makefile, which holds
the current release and changes only in a release commit. The commit is `vcs.revision` from
the binary's Go build information, with `-dirty` appended when `vcs.modified` is true, or
`unknown` when the revision is unavailable. The Makefile records the UTC build date as
`YYYY-MM-DD` by default. A build with no date recorded prints `unknown`.

`lint` and `check` accept `--stage <name>` (repeatable): only the named stages run, in their usual
order, and the exit code depends on them alone. An unknown stage name is a usage error (exit 2).

`machinery` with no arguments prints help and exits 0. `version`, `init`, `adopt`,
`formal tools`, `hook`, `backlog migrate` and help work without a `machinery.yaml`, and `assess` with
`--config`; every other command needs one.

### 3.2 Stage output

Every stage prints one block on stdout, in this exact shape:

```
== <stage name> ==
checked: <n> <noun>, <n> <noun>
  ERROR  <message>
  DRIFT  <message>
  warn   <message>
<outcome>
```

The last line is the stage's outcome, exactly one of four:

| Outcome line | Meaning | Blocks |
|---|---|---|
| `passed` | The stage looked at something and found no ERROR and no DRIFT. | No |
| `failed: <n> finding(s)` | `<n>` counts ERROR plus DRIFT. | Yes |
| `not applicable: <absent feature>` | The project does not have what the stage checks, and the line names what is absent (`no contracts configured`). No `checked:` line is printed. | No |
| `not demonstrated: <reason>` | The stage applies but could not establish its claim: a required tool is missing, nothing was executed, there is no evidence. | Yes |

- The `checked:` line lists what the stage looked at, as counts.
- Findings follow, one per line, ERROR first, then DRIFT, then warn, each group sorted by message.
- When a stage has findings and a reason for not demonstrated, the outcome is `failed`.
- The version rules (Modelith 0.6.0 or newer, XState 5.33.4 or newer and below 6) are floors,
  so that a patch release upstream does not break a project. This repository pins the exact
  versions in `internal/version/toolchain.json`.
- A stage that applies and found nothing to check is `not demonstrated: nothing to check`. A pass
  needs positive evidence; absence is never a pass.

After the last stage a command prints one summary line:

```
machinery <command>: <p> passed, <f> failed, <d> not demonstrated, <n> not applicable
```

For the same inputs, the stage blocks and the final command summary on stdout are deterministic.
They have stable ordering and omit timestamps. Messages name files by project-relative path.
The `machinery version` and `machinery --version` line includes the build date recorded by the
binary (section 3.1).

### 3.3 Exit codes

| Code | Meaning |
|---|---|
| 0 | Every stage passed or was not applicable. |
| 1 | At least one stage failed or was not demonstrated. |
| 2 | Usage or config error. Nothing was checked. |

`machinery run` is the exception: it exits with the exit code of the command it ran (section 10).

An unknown ref passed to `--base` prints
`usage: unknown git ref <ref>; use a Git ref that names a commit for --base (docs/formats.md section 11.3)`.

An unknown top-level command prints `usage: unknown command "<command>"; run machinery for the list`.
For these machinery v1 commands, the line instead reads
`usage: unknown command "<command>": a command of machinery v1; v2: <guidance>`.
Each command in a row uses that row's exact guidance.

| v1 command | Guidance |
|---|---|
| `attest` | `nothing replaces it: reviews and verdicts are recorded on stories (machinery review, machinery accept)` |
| `baseline` | `machinery arch --write-baseline or machinery tests --write-baseline` |
| `oracle` | `machinery gen writes the transition cases` |
| `verify-checkers` | `machinery checkers run` |
| `verify-formal` | `machinery formal check (docs/formats.md section 16.9)` |
| `alloy`, `compose`, `doctor`, `embed`, `hook-state`, `install`, `ir-dump`, `pack`, `packet`, `preflight`, `project`, `recover`, `refine`, `scale`, `sweep`, `tla`, `tokens-equal`, `uninstall`, `update`, `verify-c4` | `nothing replaces it` |

The v2 commands `lint`, `hook` and `version` are dispatched as usual. A `check` invocation
with one positional argument and only v1 flags is treated as v1 syntax. The positional argument
is the design directory. The optional flags are `--impl`, `--gate` and `--commit` with a value
(separate or joined with `=`), and the switches `--complete`, `--explain`, `--landing`, `--verbose`
and `--warnings-as-errors` (optionally with a boolean value joined with `=`).
The line is
`usage: machinery check takes no arguments: this is a v1 command line (a design directory, --impl, --gate); v2 reads machinery.yaml: run machinery check`.
Both forms of v1 usage error print one line on stderr and exit 2 before loading a project.

### 3.4 The declaration of applicable checks

`machinery checks` prints one line per stage: its name, whether it applies to this project
(with the absent feature when it does not) and the product behavior it protects. The
configuration file is the versioned declaration; this command renders it.

| Stage | Protects |
|---|---|
| `model` | The vocabulary every other artifact uses: entities, actions, invariants, scenarios. |
| `machines` | Every state answers every event: a transition, a refusal or a reasoned ignore. |
| `failure-modes` | Each declared failure and abuse case is well formed and has a required behavior. |
| `risk` | Each risk area and status entry names real design ids, so tier gates and statuses attach to real behavior. |
| `xref-model-machine` | The lifecycle a machine implements is the lifecycle the model promises. |
| `xref-contract` | Every action is reachable through a published operation. |
| `xref-failure` | Every side effect, dependency, failure state, failure event and tiered action has a declared failure behavior. |
| `xstate` | A generated table means what XState would execute for the same machine. |
| `gen-drift` | Tables and obligations in the tree are the ones the design produces. |
| `formal` | The formal model of a critical area is current, not vacuous and not weakened. |
| `checkers` | Verdicts of external checkers are for this exact design. |
| `arch` | The layering the design declares holds in the code. |
| `tests` | End-to-end tests use the real system; supplementary tests supply no evidence. |
| `trace` | Every action is served by code and every obligation is claimed by a test or owed. |
| `contract` | Stories running in parallel build against the same design. |
| `intake` | A requirement reaches the backlog only through the design it changed, and is closed once delivered; a closed story the story gate would not accept at HEAD is seen. |
| `ratchet` | What was proven, covered or modeled stays so. |
| `scope` | A story writes only inside its declared scope, and leaves the design to an intake. |
| `verify` | Each obligation is observed on the running system at this commit. |
| `probe` | The tests would notice a wrong transition or a missing effect. |
| `story` | A story is accepted with the formality its risk tier requires. |

## 4. Ids

Everything the design declares has an id. Ids are how code, tests, receipts, stories and the owed
list refer to the design. An id is `<kind>:<name>`.

| Kind | Form | Comes from | Role |
|---|---|---|---|
| `act` | `act:<Entity>.<action>` | Each action of each model entity | Served: code must declare it serves it. |
| `inv` | `inv:<invariant-id>` | Top-level and entity-level model invariants | Obligation. |
| `sc` | `sc:<slug>` | Each model scenario, slug of its `name` | Obligation. |
| `tc` | `tc:<TAG>-<hex>` | Each transition case of each machine (section 7.2) | Obligation. |
| `fm` | `fm:<failure-mode-id>` | Each failure mode (section 5.4) | Obligation. |
| `fv` | `fv:<area>` | Each critical or vital area of the risk file (section 23) | Obligation, proven by the formal stage. |
| `cx` | `cx:<spec>:<run>` | Each counterexample trace of a formal model (section 16.10) | Obligation, proven by replay. |
| `ck` | `ck:<checker id>:<name>` | Each obligation an external checker's evidence declares (section 22.5) | Obligation. |
| `pf` | `pf:<area>:<name>` | Each property of a vital area of the risk file (section 23.1) | Proof obligation: awaiting proof, never owed and never proven in this version (section 23.2). |

- The scenario slug is the scenario name lowercased, every run of characters outside `[a-z0-9]`
  replaced by one `-`, with leading and trailing `-` removed. Example: `Customer pays and the
  order ships` becomes `sc:customer-pays-and-the-order-ships`.
- Ids are unique across the whole project. A duplicate is an ERROR in the stage that reads it.
- An **obligation** is an id that must be either proven at the current commit or listed in
  `owed.yaml`. The obligation kinds are `inv`, `sc`, `tc`, `fm`, `fv`, `cx` and `ck`.
- A **proof obligation** (`pf`) is what a machine-checked proof of the code will one day
  discharge. Nothing in this version can: a `pf` id is awaiting proof, is not owed (it would
  block every gate forever), is never proven, is not in `obligations.json` and no test may claim
  it (section 23.2).
- An id pattern is a full id or a prefix ending in `*` (`tc:ORDE-*`, `act:Order.*`).
- An `fv` id and a `pf` id have the tier of their area, and a `cx` id the highest tier among the
  areas its formal model lists (section 23).

### 4.1 Statuses: `design/status.yaml`

Every `act` and obligation id the design declares has one of four statuses:

| Status | Meaning | Yields an obligation |
|---|---|---|
| `proposed` | A candidate. The design declares it; nobody is committed to deliver it. | No |
| `owed` | Committed and not proven yet: listed in `owed.yaml` (section 11). | Yes |
| `required` | Committed and outside the owed list. Verification requires current evidence (section 12). | Yes |
| `retired` | No longer promised. The design still declares it; its entry is the record. | No |

Earlier v2 output called the required design bucket `proven`. Existing serialized design
records keep that spelling. Neither spelling on a design record certifies execution.
A run can also cover an owed id before its removal from the list. Proposed and retired are data in an
optional file, `design.status` (default `design/status.yaml`), read when it exists:

```yaml
version: 1
proposed:
  - {id: "inv:refund-window", note: "candidate; no delivery commitment"}     # note optional
retired:
  - {id: "act:Order.gift", reason: "removed in the 2.0 contract", since: "v2.0"}   # since optional
```

- `id` is an id or an id pattern (section 4) of kind `act`, `inv`, `sc`, `tc` or `fm`. A pattern
  gives its status to every id it matches.
- A proposed or retired id yields no obligation. It is not in `obligations.json` (section 7.1);
  stage `trace` asks no claim for it; `verify`, `owed sync`, `proof` and `plan` leave it out; it
  is not a new id of an intake (section 15.7). Nothing may claim it (section 8) and it may not be
  owed: an entry of `owed.yaml` that names it is
  `ERROR  proposed: <id> is in <owed file>; a proposed id is not owed: remove it, or commit it first`
  (`retired: ... a retired id is not owed: remove it, or un-retire it`) wherever the owed file is
  read, as an unknown owed id is.
- The lint stages judge the design as declared, with one exception: `xref-contract` and
  `xref-failure` ask an operation, a failure mode or an abuse case of every action that yields an
  obligation, so a proposed or retired action needs none.
- Committing a proposed id, and un-retiring a retired one, is removing its entry: the id becomes an
  obligation again, owed or required like any other.
- The file is a design source: it is part of the contract hash (section 15.4), and a change to it
  changes `obligations.json`.
- The ratchet (section 11.3) holds the move between statuses: what was owed or required at the base
  is never demoted to proposed, and retiring what was required is reported.

Stage `risk` (section 23) checks the file. Each of these is an ERROR, `<file>: <message>`: a file
that does not parse or has an unknown key; `version must be 1`; `proposed entry <n>: id is
required` (`retired entry <n>`); `retired: <id>: reason is required`; `<list>: <id>: only act,
inv, sc, tc and fm ids take a status`; `<list>: <id> matches no design id`; `<list>: <id> is listed
twice`; `<id> is both proposed and retired`, for an id that entries of both lists match.

## 5. Design sources

### 5.1 Domain model

Modelith YAML, format `v1`, Modelith 0.6.0 or newer. machinery does not reimplement Modelith: it
runs the `modelith` executable for validation and rendering, and reads the YAML itself only to
extract ids, entity attributes, enums and actions.

The committed rendering `<name>.modelith.md` sits beside each model. It is produced by
`modelith render --stdout <file>` with one mechanical change: every em dash (U+2014) is replaced
by a hyphen-minus.

**Who keeps the rendering: `design.rendering`.** A project may pass the Markdown through a filter
of its own (a house-style pass), so that the tool's rendering never equals the committed file. The
key says who keeps it, one of three values; any other is the configuration error
`config: design.rendering must be tool, project or off, got "<value>"`:

- `tool`, the default: the tool compares the rendering (section 6.1) and `machinery gen` writes it
  (section 7), as above.
- `project`: the project produces the file its own way. The tool neither compares it nor writes
  it, whatever it holds, and whether it exists; stage `model` says `rendering: kept by the
  project` (section 6.1). `machinery gen` does not write it, `machinery adopt` neither lists it
  as stale or missing nor notes it in a rehearsal (section 17.2), and nothing else reads it.
- `off`: no rendering is kept. The tool neither compares nor writes it, and says nothing.

The model itself is linted whatever the value. The ratchet reports a change from `tool` to
`project` or `off` (section 11.3).

### 5.2 Machines

One file per machine, `<Name>.machine.json`, in the machines directory. The format is the XState
v5 JSON-serializable subset documented in `docs/machine-format.md`: guards, actions and actors are
named by string and implemented in code.

Every machine binds to the model, as one of:

- a **lifecycle machine** of a model entity: the root key `_lifecycle_of: "<Entity>"`, or a file
  base name equal to an entity name (`Order.machine.json` for entity `Order`);
- an **operational machine**: the root key `_role: "operational"` and the root `_serves`, a
  non-empty list of the model ids it exists for, each `entity:<Name>` or `act:<Entity>.<action>`
  (a command-execution envelope serves the actions it runs, a notifier the entity it reports on).

A machine that binds to nothing is a finding of stage `xref-model-machine` (section 6.4): no
cross-check is skipped because nothing says what a machine is for.

An entity has one lifecycle machine, or several that are **aspects** of one lifecycle: each
declares the root `_aspect: "<name>"`, a short name unique among the lifecycle machines of that
entity, and holds the states of a state attribute of its own (an order's payment and its
delivery, a parcel and its customs check). A second lifecycle machine without `_aspect` is a
finding, never accepted silently.

In a lifecycle machine, top-level states whose name starts with an uppercase letter are **domain
states**. States whose name starts with a lowercase letter are transient overlay states.

A machine also declares, with annotations XState ignores and a tag XState carries:

- **entry states**: the root `_entries` lists top-level states, besides `initial`, in which an
  instance may be created directly (an imported or migrated instance);
- **terminal states**: a non-final leaf state with `_terminal: "<reason>"` is never left by design
  but still answers events (a durable resource keeps refusing after its end);
- **failure states**: a state with the XState tag `failure` records that something went wrong;
- **failure events**: the root `_failure_events` lists the events that report a failure arriving
  from outside (a dependency failed, a crash was detected, a lease was lost);
- **external events**: the root `_external_events` lists the events that arrive from outside the
  caller (a timer, a callback, another machine) and are no model action;
- **aliases**: the root `_aliases` maps an event to the model action it is under another name
  (`{"handed_back": "giveBack"}`), so the cross-reference rules of section 6.4 read the event
  as that action;
- **refusal events**: the root `_refusal_events` maps an event by which the machine itself writes
  that it refused a caller's command to the model action it refuses and the reason it is a
  refusal and no failure
  (`{"cancel_refused": {"action": "cancel", "reason": "a paid order is not cancelled"}}`, for a
  machine that handles `cancel` and, where it does not accept it, records `cancel_refused`).
  The event is no action, no event from outside and no failure: it is declared, with its
  reason, and printed (section 6.4);
- **dismissed hints**: the root `_not_failures` maps an event name or the dotted path of a state
  to the reason its name only looks like a failure (section 6.2);
- **callers**: a transition branch with `_requires` names who may cause it, an actor or role, or
  `system/<name>` for an internal caller.

`docs/machine-format.md` has their rules; stage `machines` (section 6.2) holds them.

#### 5.2.1 Machines in a project's own format

A project that already keeps state machines in a JSON dialect of its own names them in
`import.machines` instead of `design.machines` (section 2). machinery translates each file in
memory, the same way every time, and never writes it. Every stage (`machines`, the
cross-reference stages, `xstate`, `gen`, `formal gen`, `trace`, `verify`) reads the translated
machine exactly as if it were a native file, and every finding names the source file, so the
team sees where to look.

Each file the `files` globs match is translated, in path order, once whatever glob matches it.
The globs may name files anywhere in the project: machines kept beside the code they drive (a
`states.json` in each service directory) are read with the rest. A file under the gen
directory is generated, never a source, and is not read, and neither is the register file
below, even when a glob matches it:

1. **Parsing.** A file that is not valid JSON is `ERROR  <file>: invalid JSON in <file>: <error>`,
   and one whose top level is not an object is `ERROR  <file>: machine must be a JSON object`.
2. **Keys.** The keys of the root object, of every state object (under `states`, at any depth)
   and of every transition branch (under `on`, `after`, `always`, a state's `onDone`, and an
   invoke's `onDone` and `onError`) are renamed by the `rename` map of their level (`root`,
   `state`, `transition`); every other key is kept as written. Then:
   - A value that lands on `_comment` from a renamed key is prefixed `<source key>: ` (a value
     that is not a string is written as compact JSON). When several values land on `_comment` at
     one node, they are joined with ` | ` in key order; a native `_comment` joins unprefixed.
   - A transition key renamed to `_refusal` is removed from the branch and added to its state's
     `_refusal`, keyed by the handler name of `docs/machine-format.md` ("Guard-false
     dispositions"): the event for an `on` branch, `after:<delay>`, `onDone` for a state's own
     completion, `<src>.onDone` and `<src>.onError` for an invoke, and `always` for an
     `always` branch, which the lint then reports as a stale disposition. Dispositions that land
     on one handler are joined with ` | ` in document order.
   - Two keys of one node that land on the same other key are
     `ERROR  <file>: <node>: keys <a> and <b> both become <key>`, and the first is kept. The node is `root`,
     `state <path>`, or `state <path> <trigger>` (the trigger of section 7.2) with ` branch <n>`
     for a branch of a list; paths are in source names and `<n>` counts from 1.
3. **States.** `states` says how every state name is written, so that the project's names
   become domain states (section 5.2):
   - `capitalize` upper-cases the first letter of the name and keeps the rest as written:
     `on_hold` becomes `On_hold`, `inReview` becomes `InReview`;
   - `pascal` reads the name as words separated by `_` or `-`, upper-cases the first letter of
     each word, keeps its other letters as written and drops the separators: `on_hold` and
     `on-hold` become `OnHold`, `in_review` becomes `InReview`, `v2_draft` becomes `V2Draft`
     (a name made of separators only is kept as written);
   - `keep` (the default) changes nothing.

   The change applies to the keys under every `states`, every `initial`, every target (a bare
   name, and each path segment after the head of a `#<id>.<path>` target), and the values of
   `_entries`, native or renamed. Two sibling states that become one name are
   `ERROR  <file>: states <a> and <b> both become <name> with states: <value>`, and the first is
   kept.
4. **Terminal states.** A project may say once, at the root, that a machine never ends: with
   `terminal: {from_root: <key>}`, the value of that root key is the reason (a value that is not
   a string is written as compact JSON). The key is taken out of the root, and the reason becomes
   `_terminal` on every absorbing state of the translated machine: a non-final leaf state with
   no `_terminal` of its own that has transitions and none that leaves it, on itself or on an
   ancestor (`docs/machine-format.md`, "Reachability"). A machine that has the key and no such
   state keeps the reason as `_comment`, exactly as `rename.root: {<key>: _comment}` would. A
   machine without the key is not changed. A state key that `rename.state` maps to `_terminal`
   gives its state the reason directly, as written; stage `machines` holds either to the rules of
   `_terminal` (a non-empty reason on a non-final leaf state that is never left).
5. **Id.** The original id is the root `id`, or the file name without its extension when there
   is none. The machine id is the original id with every character outside `[A-Za-z0-9_]`
   replaced by `_`. It is the translated root `id` (written first when the source has no `id`),
   and a target head `#<original id>` becomes `#<machine id>`. The translated file name is
   `<machine id>.machine.json`, so a lifecycle binding by file name (above) uses the machine id.
   Two files that translate to the same id are
   `ERROR  <second file>: translates to machine id <id>, as <first file> does; give one of them another id`,
   and the second is not read.
6. **Binding.** The translation never invents a binding. A result that has `_lifecycle_of`,
   `_role` or `_serves` binds itself and is kept as it is. Any other is bound by the entry of
   `import.machines.bind` whose key is its machine id or a glob that matches its source file:
   `lifecycle_of: <Entity>` adds `_lifecycle_of` (and `aspect: <name>` adds `_aspect` after it),
   and `serves: [<ids>]` adds `_role: "operational"` and `_serves`. A machine with no binding,
   from its source or from `bind`, is reported by `machine-binding` like any other (section 6.4).
   Then:
   - A machine that binds itself and is matched by an entry is
     `ERROR  <file>: bound in the source and by import.machines.bind <key>; keep one`.
   - An entry with `aspect` for a machine whose source has `_aspect` is
     `ERROR  <file>: _aspect is set in the source and by import.machines.bind <key>; keep one`.
   - A machine matched by two entries is
     `ERROR  <file>: import.machines.bind <a> and <b> both match; keep one` (the first two
     keys, in sorted order), and none is applied.
   - An entry that matches no machine is
     `ERROR  import.machines.bind <key>: matches no machine file and no machine id`.
7. **Annotations.** A dialect may have no key that says which events are not caller actions.
   Every entry of `import.machines.annotate` whose key is the machine id or a glob that matches
   the source file applies to the machine, in key order, and what the entries say adds up:
   - `external_events` and `failure_events` hold event names and patterns, in which `*` stands
     for any run of characters and every other character for itself (`*_refused`, `due_*`). The
     events of the machine are the ones a state handles under `on` or lists in `_ignores`. Every
     event a pattern matches is added to the root `_external_events` or `_failure_events`, after
     the names the source lists there, in sorted order, each once.
   - `failure_states` holds state names and patterns. A pattern matches a state by its name or
     by its dotted path, in the names the source writes or in the translated ones (`*_failed`
     and `ScanFailed` both name the state `scan_failed` under `states: pascal`). Every state it
     matches, at any depth, gets the tag `failure`, added to the tags it has.
   - `aliases` maps an event of the machine, by its exact name, to an action name. Each is added
     to the root `_aliases` (section 5.2), after the ones the source has, in event order.
   - `refusal_events` maps an event of the machine, by its exact name, to `{action, reason}`:
     the name of the action it refuses and the reason. Each is added to the root
     `_refusal_events` (section 5.2), after the ones the source has, in event order. When
     several entries name one event with the same action, the reason is that of the first.
   - `not_failures` maps an exact name to a reason: an event of the machine, or a state by its
     dotted path or by its name, in source or translated names. A dotted path names its state; a
     bare name names the one state that carries it, and is refused when several do. Each is
     added to the root `_not_failures` (section 5.2), an event under its name and a state under
     its translated dotted path, after the ones the source has. A name that is both an event
     and a state of the machine dismisses both. A name with no failure word in it (section 6.2)
     has no hint, so dismissing it is refused.

   The translated machine then carries the annotations of a native file, and every rule about
   them is the native one: an event in both lists, an aliased event in `_external_events`, a
   refusal event that is also listed or aliased (section 6.2), an alias or a refusal that names
   no action, and an event listed as external or as a failure that is an action of the model
   (section 6.4), whose finding names the entry and the pattern that listed it. An event may be
   given an alias and be matched by `failure_events` at once: the action it stands for is then
   itself the failing outcome (section 6.4). No entry hides a caller's command: an event that is
   an action of the model is neither
   listed nor aliased nor declared a refusal, every alias and every refusal event in effect is
   printed and counted by `xref-model-machine` (section 6.4), and neither listing an event as
   external nor giving it an alias stops its name hint (section 6.2); a declared refusal has
   none. Nothing is a silent no-op:
   - A pattern that matches no event of a machine it is applied to is
     `ERROR  <file>: import.machines.annotate <key>: <list> pattern <pattern> matches no event of the machine; correct the pattern or remove it`
     (`<list>` is `external_events` or `failure_events`), and one that matches no state is
     `ERROR  <file>: import.machines.annotate <key>: failure_states pattern <pattern> matches no state of the machine; correct the pattern or remove it`.
     A glob entry holds its patterns to every machine it matches.
   - An alias for an event the machine does not have is
     `ERROR  <file>: import.machines.annotate <key>: aliases names event <event>, which no state of the machine handles or ignores; correct the name or remove the alias`.
   - Two entries that give one event different actions are
     `ERROR  <file>: import.machines.annotate <a> and <b> give event <event> different actions (<x>, <y>); keep one`
     (the first is kept), and an entry that gives an event another action than the source's own
     `_aliases` is
     `ERROR  <file>: import.machines.annotate <key> gives event <event> the action <x>, and the source gives it <y>; keep one`
     (the source's is kept).
   - The same three hold for `refusal_events`:
     `ERROR  <file>: import.machines.annotate <key>: refusal_events names event <event>, which no state of the machine handles or ignores; correct the name or remove the refusal`,
     `ERROR  <file>: import.machines.annotate <a> and <b> give event <event> different refused actions (<x>, <y>); keep one`
     and
     `ERROR  <file>: import.machines.annotate <key> gives event <event> the refused action <x>, and the source gives it <y>; keep one`.
   - A refusal the config declares for an event that is also listed or aliased names the entry
     to change, and what lists the event, since the source file has none of these keys:
     `ERROR  <file>: import.machines.annotate <key>: refusal_events names <event>, which is also in _external_events (<by>); the machine writes a refusal itself, so it does not arrive from outside: keep one`,
     `ERROR  <file>: import.machines.annotate <key>: refusal_events names <event>, which is also in _failure_events (<by>); a refusal is declared, not a failure: keep one`
     and
     `ERROR  <file>: import.machines.annotate <key>: refusal_events names <event>, which also has an alias (<by>); an event refuses an action or is one under another name: keep one`.
     `<by>` is `import.machines.annotate <key> lists it for <file> (<list> pattern <pattern>)`
     or `the source lists it`, and for an alias `import.machines.annotate <key> gives it` or
     `the source gives it`. Such a refusal is not written to the translated machine, so it is
     the only finding. A source entry that is no `{action, reason}` is the finding of the
     lint alone (section 6.2), whatever the config says about the event. A refusal the source itself declares is held by the native rule
     (section 6.2), which names the source file.
   - A dismissal that names nothing is
     `ERROR  <file>: import.machines.annotate <key>: not_failures names <name>, which is no event and no state of the machine; correct the name or remove it`;
     one name dismissed by two entries is
     `ERROR  <file>: import.machines.annotate <a> and <b> both dismiss <name>; keep one`, and one
     the source dismisses already is
     `ERROR  <file>: import.machines.annotate <key> dismisses <name>, which the source dismisses already; keep one`.
     A bare name that several states carry is
     `ERROR  <file>: import.machines.annotate <key>: not_failures names <name>, which is the name of several states (<paths>); name one by its dotted path`
     (translated paths, in document order), and a name that has no hint to dismiss is
     `ERROR  <file>: import.machines.annotate <key>: not_failures names <name>, which does not look like a failure (no fail, error, abort, crash or timeout in the name), so there is no hint to dismiss; remove it`.
     Neither is written to the translated machine.
     One entry that names one state in two ways is
     `ERROR  <file>: import.machines.annotate <key>: not_failures names <a> and <b>, which are one state (<path>); keep one`
     (the first is kept).
   - A declared failure is not dismissed, whether the source or an entry declares it:
     `ERROR  <file>: import.machines.annotate <key>: not_failures names <name>, which is a failure event of the machine; a declared failure is not dismissed (keep one)`,
     and for a state
     `ERROR  <file>: import.machines.annotate <key>: not_failures names <name>, which is the state <path>, tagged failure; a declared failure is not dismissed (keep one)`.
     Such a dismissal is not written to the translated machine. Neither is one of a refusal
     event, which is never hinted:
     `ERROR  <file>: import.machines.annotate <key>: not_failures names <name>, which is a refusal event of the machine; a refusal is never hinted, so there is no hint to dismiss (remove it)`.
   - An entry that matches no machine is
     `ERROR  import.machines.annotate <key>: matches no machine file and no machine id; correct the key or remove the entry`.
8. **Tag.** `_oracle_tag` is added when the result has none: the first four letters or digits of
   the machine id, upper-cased, followed by the first four hex digits, upper-cased, of the SHA-256
   of the original id. Dozens of machines whose ids share a prefix get different tags, and a tag
   does not change while the id does not.

**The register.** A project may keep a register that ties each machine to the tables and code
that hold its state and lists the transitions the code is seen to make. `import.machines.register`
reads it as a checked source. `file` is a JSON or YAML document whose top level is a list of
entries; `machine` names the key of an entry that holds its machine (the original id or the
machine id), and `observed` the key that holds a list of objects with the strings `from`,
`event` and `to`: state paths in source names, written with the `states` setting (each dotted
segment), and an event name. Other keys of an entry are not read. Stage `machines` then holds:

- `register-undeclared`: every observed transition is a declared transition of its machine, an
  `on` row of the runtime table (section 7.3) whose event is `event`, whose source is `from`
  or an ancestor of it, and whose target, or the leaf that target enters, is `to` (`from` for
  an internal row):
  `ERROR  register-undeclared: <machine id>: <register> observes <from> -> <to> on <event>, which the machine does not declare; declare it in <source file>, or correct the register`,
  with `<from>`, `<to>` as the register writes them.
- `register-unobserved`: every `on` row of every imported machine is observed by its entry:
  `ERROR  register-unobserved: <machine id>: <source> -> <target> on <event> is declared and not observed in <register>; add it to the register, or remove the transition from <source file>`,
  with ` [<guard>]` after the event for a guarded row and `<source> (internal)` as the target of
  an internal one. A machine with `on` rows that no entry names is one finding, not one per row:
  `ERROR  register-unobserved: <machine id>: no entry of <register> names the machine, so none of its <n> transition(s) is observed; add an entry for it (<machine key>: <original id>)`.
- The register itself: a file that cannot be read or parsed, or whose top level is not a list,
  is `ERROR  <register>: <what is wrong>`. An entry that is not an object, has no string under
  the machine key, or whose observed key is not a list of such objects is
  `ERROR  <register>: entry <n>: <what is wrong>` and is not read. An entry that names a machine
  that was not imported is
  `ERROR  <register>: entry <n>: <machine key> <name> names no imported machine; add its file to import.machines.files, or correct the entry`,
  and a second entry for one machine is
  `ERROR  <register>: entry <n>: machine <name> is also named by entry <m>; keep one`.

`<n>` counts entries from 1. With a register, `checked:` of stage `machines` adds the entries
and the observed transitions read:
`checked: 3 machines, 9 states, 8 transitions, 3 register entries, 7 observed transitions`. The
register is a design source: it is part of the contract hash (section 15.4).

The keys a binding adds, then an added `_external_events`, `_failure_events`, `_aliases` and
`_not_failures`, then an added `_oracle_tag`, come last in the root; every other key keeps its
place, and so does a list the source has and an entry adds to. An added `tags` comes last in its
state. A key that is still unknown after renaming is a finding of stage `machines`, as in a
native file: nothing is dropped silently. The runtime table of an imported machine names the
source file in `source`, and its
`source_sha256` is the SHA-256 of the source bytes (section 7.3). The translated bytes are what
`machinery gen` writes under `<gen>/imported/machines/` (section 7) and what stage `xstate`
loads.

### 5.3 Contracts

- `kind: openapi`: an OpenAPI 3.x document in YAML or JSON. An operation binds to a model action
  with the extension `x-machinery-action: "<Entity>.<action>"` (a string or a list of strings).
- `kind: proto`: a `.proto` file. An rpc binds to a model action with a comment line
  `// machinery:action <Entity>.<action>` directly above the `rpc` line. Such a comment anywhere
  else is an ERROR: a binding is never dropped silently.

### 5.4 Failure modes

`failure-modes.yaml` holds everything that can go wrong and what the system must then do. That
includes abuse: an adversary's attempt is a failure mode of kind `abuse`. There is no separate
threat document.

```yaml
version: 1
failure_modes:
  - id: payment-provider-down            # ^[a-z][a-z0-9-]+$
    kind: fault                          # fault | abuse; optional, default fault
    subject: invoke:order.chargePayment  # see the subject forms below
    failure: "The payment provider does not answer."
    required: retry-bounded              # fail-closed | retry-bounded | surface | refuse
    behavior: "The order returns to Pending and the caller sees PAYMENT_UNAVAILABLE."
  - id: ship-by-non-clerk
    kind: abuse
    subject: act:Order.ship
    failure: "A caller who is not a Clerk asks to ship an order."
    required: refuse
    behavior: "The request is refused with FORBIDDEN and the order does not change."
```

`id`, `subject`, `failure`, `required` and `behavior` are required. Unknown keys are an ERROR. In
this file a missing `required` is an ERROR of stage `failure-modes`; only an entry of the links
file of an imported catalog may leave it out (section 5.4.1).

Subject forms: `invoke:<machine id>.<src>`, `dependency:<name>`, `act:<Entity>.<action>`,
`entity:<Name>`, `state:<machine id>.<State>` (a failure state, a nested one by its dotted path),
`event:<machine id>.<event>` (a failure event, or a refusal event, section 5.2),
`machine:<id>` (a machine as a whole) and `system:<name>` (the system as a whole or a
named part of it, declared under `systems`, section 2). `required: refuse` is only valid with
`kind: abuse`, and `kind: abuse` needs an `act` or `entity` subject. A subject of another form
is `ERROR  <file>: <id>: subject "<subject>" is not invoke:<machine id>.<src>, dependency:<name>, act:<Entity>.<action>, entity:<Name>, state:<machine id>.<State>, event:<machine id>.<event>, machine:<id> or system:<name>`.

A `machine:` subject is for a failure mode about a machine as a whole, not about one of its
states, events or invokes: a queue that stops taking work, a flow that stalls. The id is the id
of any machine of the design, a lifecycle machine, an operational one, or one that binds to
nothing. Rule `subject-resolves` holds it to that (section 6.6), and that is the only rule it
takes part in: it covers no failure state, no failure event and no invoke of the machine, each
of which still asks for a failure mode of its own, and it is no subject for `kind: abuse`.

A `system:` subject is for a failure mode about nothing the model, the machines or the
dependencies hold: a release built without a signature, clocks that disagree. Its name must be
declared: an unknown one is the ERROR `unknown-system` of section 6.6, which no waiver covers.
That is the only check it takes part in: it is compared with no entity, action, state or event,
and no rule asks for a failure mode per declared system. `required`, `failure` and `behavior` are as mandatory as for
any failure mode.

A failure mode that names no subject at all says so, with the reason, in place of `subject`:

```yaml
  - id: audit-log-full
    no_subject: "the audit log is written by the host, which the design does not model"
    failure: "The audit log cannot take another line."
    required: fail-closed
    behavior: "The shop stops taking orders until there is room."
```

It is an obligation like any other and takes part in no subject rule of `xref-failure`. Both
keys together are `ERROR  <file>: <id>: subject and no_subject are both set; name the subject or say why there is none`,
a blank reason is `ERROR  <file>: <id>: no_subject needs a reason`, a value that is not a YAML
string (a boolean, a number, a list) is
`ERROR  <file>: line <n>: no_subject must be a string that gives the reason` and the file is then
not read, in the links file too, and `kind: abuse` is refused
as for any failure mode without an `act` or `entity` subject.

#### 5.4.1 Failure modes kept as Markdown tables

A project that already keeps its failure modes as tables in a Markdown document names it in
`import.failure_modes` (section 2). machinery reads the tables and never writes the document.

- **Tables.** A table is a header row, a delimiter row (cells of `-`, with an optional `:` at
  either end) and the rows after it, up to the first line that is not a table row. Leading and
  trailing pipes are optional, and `\|` is a pipe inside a cell. A table inside a fenced code
  block is not read. A row line outside every table whose first cell matches `id` (a blank line
  ended its table, or it never had a header) is
  `ERROR  <file>:<line>: <cell>: the row is in no table (a table needs a header row and a delimiter row above its rows, and a blank line ends it)`,
  and it is not read. Consecutive row lines outside every table have one missing header between
  them, so they are one finding, at the first matching row, when more than one of them matches:
  `ERROR  <file>:<line>: <cell>: the row and the <n> after it, to <last cell> on line <m>, are in no table (a table needs a header row and a delimiter row above its rows, and a blank line ends it)`.
- **Rows.** A row whose first cell, trimmed, matches `id` in full is a failure mode. A row whose
  first cell does not match is ignored, and so is a table with no such row.
- **Columns.** The header row of a row's own table decides its columns, by name and never by
  position: for each of `failure` and `behavior`, the first name of the list that is a header
  cell (compared trimmed and case-insensitively) is the column. A failure-mode row in a table
  whose header has no failure column is
  `ERROR  <file>:<line>: <cell>: the table header has no failure column (<names>)`, and the same
  for behavior. An empty failure or behavior cell is
  `ERROR  <file>:<line>: <cell>: the failure cell is empty`: section 5.4 requires both.
- **The required column.** With `columns.required`, the column is found the same way, per
  table, and a cell that holds one of the four values of section 5.4, compared trimmed and
  case-insensitively, is the row's `required` value. An empty cell, and a table whose header has
  no such column, give the row no value and are no finding. Any other cell is
  `ERROR  <file>:<line>: <cell>: the required cell "<value>" must be fail-closed, retry-bounded, surface or refuse`,
  and gives the row no value.
- **Ids.** The machinery id is the cell lower-cased (`RISK-12` is `risk-12`, obligation
  `fm:risk-12`). It must match the pattern of section 5.4:
  `ERROR  <file>:<line>: <cell>: the id lower-cased, <id>, must match ^[a-z][a-z0-9-]+$`. A
  duplicate is `ERROR  <file>:<line>: <cell>: duplicate id, first on line <n>`, and the later row
  is not read. An id that `design.failure_modes` also declares is
  `ERROR  <file>:<line>: <cell>: fm:<id> is also declared in <native file>`, and the row is not
  read.
- **Text.** The failure cell is the failure mode's `failure`, and so the obligation title; the
  behavior cell is its `behavior`. Both are kept as written, trimmed.

An imported row has no subject until it is linked, and no required value either unless a cell of
its own gives one (`columns.required`). The links file gives them:

```yaml
version: 1
links:
  - {id: RISK-3, subject: "invoke:loan_desk.reserveCopy", required: retry-bounded}
  - {id: RISK-7, kind: abuse, subject: "act:Loan.renew", required: refuse}
  - {ids: [RISK-10..RISK-24, RISK-31], subject: "system:build", required: fail-closed}
  - {id: RISK-40, no_subject: "the shelf list is kept on paper, outside the system"}
```

An entry names one row with `id` or many with `ids`, never both
(`ERROR  <links file>: link <n>: id and ids are both set; keep one`,
`ERROR  <links file>: link <n>: id or ids is required`; `<n>` counts the entries from 1). An id is
the catalog id, compared case-insensitively.

- **`ids`** is a list of ids and of inclusive ranges `<first>..<last>`. The two ends of a range
  share everything before their trailing digits, compared case-insensitively, and the range
  names that prefix followed by every number from the first to the last, each written with at
  least as many digits as the first end has: `FM-01..FM-23` is `FM-01`, `FM-02` to `FM-23`, and
  `FM-08..FM-101` is `FM-08` to `FM-99`, then `FM-100` and `FM-101`. A range holds at most 10000
  ids.
- **Values.** `subject` is required; `required` and `kind` are optional (default `fault`),
  with the value rules of section 5.4 and its messages. An entry that names a subject and gives
  no `required`, for a row whose own cell gives none either, is no finding: the row **names a
  subject and no required value** (section 6.6). It counts as unlinked in stages
  `xref-failure` and `failure-modes`, and it stops neither
  `machinery gen` nor `machinery adopt` (sections 7 and 17.2): it is owed and generated like
  any row. A `required` that is given and is none of the four stays an ERROR, with the message
  of section 5.4. `no_subject: "<reason>"` in place of `subject` declares the rows subject-less
  (section 5.4). Every row an entry names takes its values. The value rules are checked once
  per entry.
- **`required` beside a required column.** With `columns.required`, an entry may leave
  `required` out: each row keeps the value of its own cell. A row whose cell is empty, or whose
  table has no such column, then has no value and is no finding: it names a subject and no
  required value, as above. One finding per entry, each naming the rows as the entry writes them
  (the first five and `and <n> more`): a row whose cell holds something that is no value has the
  finding of its cell and no second one;
  an entry whose `required` is another value than a row's cell is
  `ERROR  <links file>: <entry>: required <value> differs from the required cell of <ids>; keep one`,
  and the row keeps the value of its cell; and a cell that says `refuse` for a row whose entry
  is not `kind: abuse` is
  `ERROR  <links file>: <entry>: required: refuse (the required cell of <ids>) is only valid with kind: abuse`.
- **Messages** are prefixed `<links file>: <entry>`, where `<entry>` is the `id`, or the items of
  `ids` as written, joined by `, ` (the first three and `, ...` when there are more). A
  malformed item is `<item> is not an id or a range <first>..<last>`,
  `the ends of the range <item> must end in a number`,
  `the ends of the range <item> do not share a prefix`, `the range <item> runs backwards` or
  `the range <item> names <n> ids; a range holds at most 10000`, and the entry is then not read.
  An id an entry names twice is `<id> is listed twice`.
- **Every id must be a row.** For `id`:
  `ERROR  <links file>: <id>: no failure-mode row of <file> has this id`. For `ids`, one finding
  per entry: `no failure-mode row of <file> has the id <id>`, or
  `has the ids <id>, <id>` with the first five and `and <n> more`. The rows that do exist take the
  entry's values.
- **Overlap.** A row two entries name is one finding per pair of entries, naming both:
  `ERROR  <links file>: links <n> (<entry>) and <m> (<entry>) overlap: <ids>` (the first five ids
  as the later entry writes them, and `and <n> more`). The row keeps the values of the first.
- An unknown key is an ERROR.

Every imported row is then one of three:

- A **linked** row: an entry gives it a subject of one of the forms of section 5.4 and a
  `required` value, and the subject resolves in the design (section 6.6). It is a failure mode
  like a native one, and takes part in every rule of stage `xref-failure`.
- A **subject-less** row (an entry declares it `no_subject`, with the reason) is an obligation
  like any failure mode and takes part in no subject rule.
- An **unlinked** row is every other one: no entry names it, or the entry that names it gives
  no subject, a malformed one, one that resolves to nothing, or no valid `required` value
  (neither the entry nor a cell of the row gives one). A row that names a subject which
  resolves and only lacks the value is counted on its own by stages `failure-modes` and
  `xref-failure` (sections 6.3 and 6.6), and is unlinked all the same. An
  entry is never a link by being there. It is an obligation all the same: `fm:<id>` is owed,
  claimed and traced like any failure mode. It names nothing, so it takes part in no subject
  rule of `xref-failure`: it neither resolves nor covers an invoke, a dependency, an action, a
  failure state or a failure event. While one unlinked row has no `unlinked` waiver, stage
  `xref-failure` is not demonstrated unless it fails on a finding (section 6.6).

### 5.5 Risk file

`risk.yaml` assigns risk tiers to areas of the design. See section 23.

## 6. Lint stages

### 6.1 `model`

For each configured model file:

- Run `<modelith> --version`. The output is `modelith version X.Y.Z` (an optional leading `v` on
  the number is accepted). Older than 0.6.0, or not runnable, makes the stage
  `not demonstrated: modelith 0.6.0 or newer not found (go install
  github.com/stacklok/modelith/cmd/modelith@v<selected-version>)`.
- Run `<modelith> lint --format json <file>`. Each Modelith error becomes an ERROR, each warning a
  warn, both prefixed with the model path.
- With `design.rendering: tool` (section 5.1), compare the committed `<name>.modelith.md` with a
  fresh rendering. Missing or different is a DRIFT. With `project` it compares nothing and the
  stage prints one `warn   rendering: kept by the project`, once for the stage whatever the
  number of models; with `off` it compares nothing and prints nothing.
- Extract ids (section 4). A duplicate id is an ERROR.

`checked:` counts models, entities, actions, invariants and scenarios.

### 6.2 `machines`

Lints every `*.machine.json` in the machines directory, or every imported machine
(section 5.2.1), with the rules in `docs/machine-format.md`: subset conformance, name patterns, strict target resolution, declared
delays, reachability from the initial state and from every entry state (`_entries`), dead ends,
absorbing states unless declared `_terminal`, every invoke has `onError` and a timeout, event
completeness on resting states (`_ignores`), guard-false dispositions (`_refusal`, `_exhaustive`),
fail-closed tags, no state tagged both `failure` and `accepting`, and the shape of `_requires`,
`_entries`, `_terminal`, `_external_events`, `_failure_events`, `_aliases` (an object that maps
an event some state handles or ignores to a non-empty action name, no event of it also in
`_external_events`; one may be in `_failure_events`, section 6.4), `_refusal_events` (an object
that maps an event some state handles or ignores to an object with a non-empty `action` and a
non-empty `reason`, no event of it
also in `_external_events`, in `_failure_events` or in `_aliases`), `_not_failures` (an object
that maps an event some
state handles or ignores, or the dotted path of a state, to a non-empty reason; none of them in
`_failure_events` or a state tagged `failure`, and none without a hint to dismiss: a name with
no failure word in it, an action of the machine's lifecycle entity, or an event in
`_refusal_events`), `_serves` (a non-empty list of
distinct `entity:<Name>` and `act:<Entity>.<action>` ids; whether they exist is section 6.4) and
`_aspect` (a short name matching `^[A-Za-z][A-Za-z0-9_-]*$`; which machines may declare it is
section 6.4). Two machines whose id tags
collide (section 7.2), or that share a machine `id`, are an ERROR.

An unsupported key at the root, in a state, or in a transition branch ends its ERROR line
with `; read the machines through import.machines with rename (docs/formats.md section 5.2.1)`.
Use the `rename` map for the level of the key. An unsupported key inside an invoke or action
object follows the subset rules of `docs/machine-format.md`.

What the tool prints from an annotation is one line. An action of `_aliases`, an action or a
reason of `_refusal_events` and a reason of `_not_failures` that holds a line break or another
control character is
`ERROR  <file>: _aliases['<event>'] must be one line without control characters` (and
`_refusal_events['<event>'].action`, `.reason`, `_not_failures['<name>']`), and such an entry is
in effect nowhere: no stage prints it.

The findings of `_refusal_events`:
`ERROR  <file>: _refusal_events must be an object that maps an event name to {action, reason}: the model action it refuses and why it is a refusal and no failure`,
`ERROR  <file>: _refusal_events['<event>'] must be an object with action and reason, and nothing else`,
`ERROR  <file>: _refusal_events['<event>'].action must be a non-empty action name`,
`ERROR  <file>: _refusal_events['<event>'].reason must be a non-empty reason: say why the event is a refusal and no failure`,
`ERROR  <file>: _refusal_events['<event>'].action must be one line without control characters`
(and the same for `.reason`),
`ERROR  <file>: _refusal_events names '<event>' but no state handles or ignores it; the marker is stale (remove it, or wire the event)`,
and, for an event another annotation also holds,
`ERROR  <file>: event '<event>' is in both _refusal_events and <other> (keep one)`, where `<other>` is
`_external_events; the machine writes a refusal itself, so it does not arrive from outside`,
`_failure_events; a refusal is declared, not a failure` or
`_aliases; an event refuses an action or is one under another name`.

Name hints are warnings and never fail the stage. A state whose name contains, case-insensitively,
`fail`, `error`, `abort`, `crash` or `timeout` and that is not tagged `failure` prints
`warn   <file>: state <S> looks like a failure state and is not tagged failure` (`<S>` is the
dotted path). An event the machine handles or ignores whose name contains one of those words, and
that is neither in `_failure_events`, nor in `_refusal_events`, nor an action of the machine's
lifecycle entity, prints
`warn   <file>: event <e> looks like a failure event and is not in _failure_events`. An event in
`_external_events` or with an entry in `_aliases` is still hinted: what arrives from outside, or
under another name, may report a failure. A refusal event is not: a refusal is declared, not a
failure. A hint is dismissed by name, with the reason, in the
root `_not_failures`: the event name, or the dotted path of the state. An entry there that
dismisses no hint is an ERROR, as a stale marker is:
`ERROR  <file>: _not_failures names '<name>', which does not look like a failure (no fail, error, abort, crash or timeout in the name), so there is no hint to dismiss (remove it)`
(for a state, the last segment of its path is its name), and
`ERROR  <file>: _not_failures names '<name>', which is an action of <E> and is never hinted, so there is no hint to dismiss (remove it)`,
and
`ERROR  <file>: _not_failures names '<name>', which is in _refusal_events and is never hinted, so there is no hint to dismiss (remove it)`.

`checked:` counts machines, states and transitions. Not applicable when neither `design.machines`
nor `import.machines` is configured. With `import.machines` the translation findings of section
5.2.1 are findings of this stage, and so are the rules of its register (`register-undeclared`,
`register-unobserved`), whose entries and observed transitions `checked:` then counts.

### 6.3 `failure-modes`

Parses the file against section 5.4, and the catalog and its links file against section 5.4.1.
Unique ids, valid `kind` and `required` values, well-formed `subject`. `checked:` counts failure
modes, native and imported, and, of those, abuse cases, and, when `import.failure_modes` is
configured, the imported rows. Then it prints the account of the failure modes of section 6.6,
the one stage `xref-failure` prints: the same definition of linked, unlinked, naming a subject
and no required value, and subject-less, computed once per command, so that both stages print
the same numbers for the same failure modes. As there, `linked` and `unlinked` are printed when
`import.failure_modes` is configured or a failure mode is unaccounted for, and the two others
when they count one:
`checked: 9 failure modes, 1 abuse cases, 7 imported, 2 linked, 4 unlinked, 1 name a subject and no required value, 3 subject-less`.
The account decides no outcome of this stage: an unlinked failure mode is the verdict of stage
`xref-failure`, and a links entry that names a subject and no required value is no finding here
(section 5.4.1). Not applicable when neither `design.failure_modes` nor `import.failure_modes` is
configured.

### 6.4 `xref-model-machine`

For every machine, and every entity of the models:

| Rule | Check |
|---|---|
| `machine-binding` | The machine binds to the model (section 5.2): it is the lifecycle machine of an existing entity, or an operational machine whose `_serves` names only entities and actions of the model. An entity has one lifecycle machine, or several that each declare a different `_aspect`. |
| `state-enum` | Lifecycle machine of entity E: let D be its domain states. Among the enums used as the `type` of an attribute of E, exactly one must have a value-name set equal to D. Otherwise ERROR, naming the missing and extra names against the candidate enum with the largest overlap (ties broken by enum name). When no candidate has a value in D, the finding says that E has no state enum for the machine and names no enum. An entity with no enum-typed attribute at all is one finding for the entity, whatever the number of its lifecycle machines. With aspects, each aspect machine is matched against an enum of its own: an enum that exactly matches one machine is that machine's, and no enum is the state enum of two machines (a machine that matches only an enum another one holds is a finding, and the enums other aspects hold are left out of its candidates). |
| `event-action` | Lifecycle machine of E: every event name under any `on` must be the name of an action of E, be an alias of one (the root `_aliases` maps it to an action of E), be a declared refusal of one (the root `_refusal_events` maps it to an action of E that has an `on` event of its own name in the machine), or be listed in the root `_external_events` or `_failure_events` (a failure event arrives from outside). An aliased event may also be listed in `_failure_events`, when the action it stands for is itself the failing outcome (model action `fail`, machine events `send_failed` and `verify_failed`): it is then that action for this rule and for `action-event`, and a failure event for section 6.6; every other rule about an alias holds for it. An action is a caller's command: an event in either list that is the name of an action of E is a finding, and so is an alias for an event that is itself an action of E. Several events may be aliases of one action, but an action that has an `on` event of its own name in a lifecycle machine of E is the action of no alias: it would absorb any other event. When E declares no action, the events that are not listed are one finding for the entity, not one per event: the one missing declaration causes them all. Operational machine that binds to the model (no `machine-binding` finding): every event name under any `on` must be the name of an action of an entity it serves, the action of an `act:` id it serves, an alias of one of those actions, a declared refusal, or be listed in `_external_events` or `_failure_events`. An alias names an action the machine serves, one that has no `on` event of its own name in the machine. A refusal names an action of an entity behind `_serves`, the entity of an `act:` id too, that has an `on` event of its own name in the machine. A listed, aliased or refusal event is held to more: it is a finding when it is the name of any action of any entity behind `_serves`, the entity of an `act:` id too, served or not, so no list, no alias and no refusal hides a command of an entity the machine works for. When it serves only entities that declare no action, the events that are not listed are one finding for the machine: nothing was compared with the model. |
| `action-event` | Every action of an entity that has a lifecycle machine must appear as an `on` event somewhere in that machine, under its own name or under an alias (`_aliases`) that holds, or, with aspects, in at least one of them. |
| `entity-machine` | Every entity that declares at least one action has a lifecycle machine. An entity that has no state of its own is waived, with the reason. |

The findings of `machine-binding`:

- `machine-binding: <id>: not a lifecycle machine of a model entity and not operational; set _lifecycle_of or name the file after an entity, or set _role: operational and name what it serves in _serves`
- `machine-binding: <id>: _lifecycle_of names entity <E>, which is not in the model`
- `machine-binding: <id>: _lifecycle_of and _role: operational are both set; a machine is one or the other`
- `machine-binding: <id>: operational and serves nothing in the model; bind it to an entity as its lifecycle (_lifecycle_of), or name what it serves in _serves (entity:<Name> or act:<Entity>.<action>)`:
  `_serves` is absent, empty or not a list.
- `machine-binding: <id>: _serves names <x>, which is not an entity or an action of the model`, once
  per such entry.
- `machine-binding: <id>: _serves is set on the lifecycle machine of <E>; a lifecycle machine serves its entity: remove _serves, or set _role: operational`
- `machine-binding: <id>: a second lifecycle machine of <E>, beside <first>; several lifecycle machines of one entity are aspects of its lifecycle: set _aspect on each, a short name unique for <E>`:
  an entity has more than one lifecycle machine and not every one declares `_aspect`. Every
  machine after the first, in machine order, is reported, naming the first.
- `machine-binding: <id>: _aspect <name> is also the aspect of <other>; the aspects of <E> need different names`
- `machine-binding: <id>: _aspect is set on an operational machine; an aspect is part of an entity's lifecycle: remove _aspect, or bind the machine with _lifecycle_of`

and of `entity-machine`:
`entity-machine: entity:<E>: declares <n> action(s) and no machine is its lifecycle; write its lifecycle machine (_lifecycle_of: <E>), or waive the rule with the reason it has no state`.

The findings of `state-enum` and `event-action` that stand for a whole entity or machine:

- `state-enum: entity:<E>: has no state enum (no attribute of <E> has an enum type); the domain states of <id> (<states>) need one`;
- `state-enum: <id>: entity <E> has no state enum for this machine: no enum of its attributes (<enums>) has a value among the domain states (<states>); add an enum attribute with these values`;
- `state-enum: <id>: enum <X> is already the state enum of <other>; each aspect of <E> needs an enum attribute of its own`, and
  `state-enum: <id>: entity <E> has no state enum for this machine: every enum of its attributes is the state enum of another aspect; add an enum attribute with the domain states (<states>)`;
- `event-action: entity:<E>: declares no actions, so none of the <n> event(s) of <id> is one of its actions (<events>); add the actions to the model, or list the events in _external_events (or in _failure_events when one reports a failure)`;
- `event-action: <id>.<event>: event is not an action of what the machine serves (<serves>); serve the action (act:<Entity>.<action>), or list the event in _external_events (or in _failure_events when it reports a failure)`, for an operational machine, `<serves>` its `_serves` as written;
- `event-action: <id>: serves only entities that declare no actions (<entities>), so none of its <n> event(s) was compared with the model (<events>); add the actions to the model, serve the actions the machine runs (act:<Entity>.<action>), or list the events in _external_events (or in _failure_events when one reports a failure)`.

The findings of `event-action` about an action that is listed or aliased, where `<of>` is `<E>`
for a lifecycle machine and `what the machine serves (<serves>)` for an operational one:

- `event-action: <id>.<event>: listed in <list> and an action of <E>; an action is a caller's command, not an event from outside: remove it from <list> in <file>`,
  `<list>` being `_external_events` or `_failure_events` and `<E>` the entity that declares the
  action. When an entry of `import.machines.annotate` listed the event (section 5.2.1), the
  finding ends instead with
  `import.machines.annotate <key> lists it for <file> (<list> pattern <pattern>); narrow the pattern or remove it`,
  `<list>` there being `external_events` or `failure_events` and the pattern the first that
  matched;
- `event-action: <id>.<event>: _aliases gives the event the action <action>, and <event> is itself an action of <E>; an action is not hidden behind another: <where>`;
- `event-action: <id>.<event>: _aliases names action <action>, which is not an action of <E>; name an action of <E>, or <where>`, and for an operational machine
  `event-action: <id>.<event>: _aliases names action <action>, which is not an action of what the machine serves (<serves>); serve the action (act:<Entity>.<action>), or <where>`;
- `event-action: <id>.<event>: _aliases gives the event the action <action>, and no state handles <event> under on; an event that is only ignored stands for no action: <where>`:
  rule `action-event` asks for an `on` event, so an alias for an event that states only ignore
  would satisfy nothing, and it is neither printed nor counted;
- `event-action: <id>.<event>: _aliases gives the event the action <action>, and <action> has an event of its own name in <machine id>; an action has its own event or stands behind aliases, not both: <where>`.

`<where>` is `remove it from _aliases in <file>`, or, when an entry of
`import.machines.annotate` gave the alias,
`remove the alias from import.machines.annotate <key> (for <file>)`.

An alias that does not hold makes its event neither an action nor a second finding: the action it
should have been is then reported by `action-event`. These findings are about every entry of the
lists and of `_aliases`, whether a state handles the event under `on` or only ignores it.

A **refusal event** is the event by which a machine itself writes that it refused a caller's
command: the machine handles `cancel` and, where it does not accept it, records
`cancel_refused`. The caller sent the command, so the event is not external, and the action
has its own event, so the event is no alias. `_refusal_events` declares it, and a declaration
holds when the event is no action, the action it names is one of the machine's entity (for an
operational machine, of an entity behind what it serves), that action has an `on` event of its
own name in the same machine, and no transition on the event moves the machine into a state
tagged `failure` that it was not in already.
The findings of `event-action` about one that does not hold:

- `event-action: <id>.<event>: _refusal_events gives the event the action <action>, and <event> is itself an action of <E>; an action is a caller's command, not the refusal of one: <where>`;
- `event-action: <id>.<event>: _refusal_events names action <action>, which is not an action of <E>; name an action of <E>, or <where>`, and for an operational machine
  `event-action: <id>.<event>: _refusal_events names action <action>, which is not an action of an entity behind what the machine serves (<serves>); name one, or <where>`;
- `event-action: <id>.<event>: _refusal_events gives the event the action <action>, and <action> has no event of its own name in <machine id>; a refusal is of a command the machine handles: <where>`;
- `event-action: <id>.<event>: _refusal_events declares the event, and on it the machine can come to <state>, a state tagged failure; an event that records a failure is a failure event and asks for a failure mode: list it in _failure_events instead, or <where>`:
  `<state>` is the first state tagged `failure`, in document order, that an `on` transition of
  the event moves the machine into. The states it enters are followed until it comes to rest: the target and the
  states the target is inside; for a compound target, its initial child, and that child's, down
  to a leaf (a failure state beside the initial child is not entered and is no ground); and
  from the leaf reached, the target of every `always` branch of it or of a state it is inside,
  and of the `onDone` of its parent when the leaf is final, each followed the same way, guarded
  or not. A delay (`after`), an invoke's outcome and a later event are not followed: they are
  another cause. A state tagged `failure` among those is no ground when the state whose `on`
  holds the transition is that state or a state inside it: the machine was in it already, and
  the event leaves it there (`failed: {tags: [failure], on: {cancel_refused: failed}}`, or a
  transition between two states inside it that are not tagged `failure` themselves). Every
  other one is: a move from a state that is not tagged `failure`, and a move from one state
  tagged `failure` into a different one, directly or by a branch followed after the event,
  because the event then records a new failure. A state tagged `failure` nested inside the one
  the machine is in is such a different one: in `held`, tagged `failure`, a transition on the
  event from `held.waiting` into `held.stuck`, tagged `failure` too, comes to `held.stuck`,
  which is a ground, while `held`, which the machine was in, is none. The rule is held per
  transition: a transition that stays in its failure state does not excuse another one on the
  same event that moves into it from elsewhere.

`<where>` is `remove it from _refusal_events in <file>`, or
`remove the refusal from import.machines.annotate <key> (for <file>)`. As for an alias, a
declaration that does not hold makes its event no second finding. A refusal event satisfies
nothing else: rule `action-event` still asks for the action's own event.

**What a declaration takes away, and why that is sound.** Declaring an event a refusal removes
what a failure event would owe: its name hint (section 6.2) and the failure mode that rule
`failure-event-mode` asks for (section 6.6); a failure mode may still name it. That is sound
for a refusal and for nothing else: the caller's command was refused and nothing failed, so
there is no failure whose required behavior could be missing, and the refused command is
already an obligation of its own (the action, and the transition and ignore cases of its
event). The tool cannot read that meaning from a name, so the declaration is held to what can
be checked and is otherwise put in front of a reviewer:

- it carries a reason, non-blank, for every event (section 6.2);
- the event is in neither `_failure_events` nor `_external_events` and has no alias, so a
  declared failure is never declared away (section 6.2);
- the event moves the machine into no state tagged `failure` that it was not in already,
  directly or through eventless transitions (the finding above), so an event the machine itself
  records as a failure stays one, whatever it is called;
- the reason is one line, so the printed line is one declaration and nothing else;
- every declaration that holds is printed with its reason and counted, on every run.

These lines and the reasons in them are the guard against a failure renamed a refusal: no rule
can tell a true refusal such as `payment_refused` from a `provider_timeout` that changes no state
and is
declared a refusal. A review of a design reads them.

No alias and no refusal event is silent. Every alias that holds is one line of the stage, a
warning that never fails it, `warn   alias: <machine id>: <event> stands for <action>`, and so
is every refusal event that holds, `warn   refusal: <machine id>: <event> refuses <action> (<reason>)`;
both are counted in `checked:` (below).

`<states>` and `<events>` are sorted and comma-separated.

A machine is **bound** when it has no `machine-binding` finding, waived or not; a waiver accepts
an unbound machine, it does not bind it. When no machine is the lifecycle machine of an existing
entity, the stage compared no state, event or action, and its result is
`not demonstrated: no machine is bound to a model entity; bind a lifecycle machine to a model entity (docs/formats.md section 6.4)`
(`nothing to check` when there is no machine file at all), never passed; with findings it is
failed (section 3.2).

`checked:` counts machines, lifecycle machines (of an existing entity), operational machines,
domain states, events (of the lifecycle machines and of the operational machines that bind),
actions (of the entities that have a lifecycle machine, each once) and entities with actions:
`checked: 2 machines, 1 lifecycle machines, 1 operational machines, 3 domain states, 2 events, 2 actions, 1 entities with actions`.
With at least one alias in effect it adds their number, and then that of the refusal events in
effect: `..., 1 entities with actions, 2 aliases, 1 refusal events`.

### 6.5 `xref-contract`

For every configured contract:

| Rule | Check |
|---|---|
| `operation-id` | Every OpenAPI operation has an `operationId`; every bound rpc has a name. |
| `operation-action` | Every action named by `x-machinery-action` (or `machinery:action`) exists in the model. |
| `action-operation` | Every model action is named by at least one operation. |

Operations without a binding are counted and are not an error (reads and queries).
`checked:` counts contracts, operations, bound operations and actions. Not applicable when
`contracts:` is absent.

### 6.6 `xref-failure`

| Rule | Check |
|---|---|
| `subject-resolves` | Every failure-mode subject names an existing invoke, a configured dependency, a model action, a model entity, a state of the named machine that is tagged `failure`, an event in the named machine's `_failure_events` or `_refusal_events`, or, for `machine:<id>`, a machine of the design, bound to the model or not. |
| `invoke-failure-mode` | Every `invoke` `src` of every machine is the subject of at least one failure mode. |
| `dependency-failure-mode` | Every configured dependency is the subject of at least one failure mode. |
| `tiered-action-abuse` | Every action that yields an obligation (section 4.1) and belongs to a consequential, critical or vital area (section 23) is the subject of at least one failure mode of kind `abuse`. |
| `failure-state-mode` | Every state tagged `failure` of every machine is the subject (`state:<machine id>.<State>`) of at least one failure mode. |
| `failure-event-mode` | Every `_failure_events` entry of every machine is the subject (`event:<machine id>.<event>`) of at least one failure mode. |

The stage applies when `design.failure_modes` or `import.failure_modes` is configured, when any
machine declares a failure state or a failure event (section 5.2), or when an action that yields
an obligation belongs to a consequential, critical or vital area (section 23). An imported row that is
not linked (section 5.4.1) and a failure mode declared subject-less (`no_subject`, section 5.4)
are counted among the failure modes and take part in no rule. A `machine:` subject takes part in
`subject-resolves` alone: naming a machine covers none of its invokes, failure states and
failure events, so `invoke-failure-mode`, `failure-state-mode` and `failure-event-mode` still
ask for a failure mode per invoke, state and event. An `event:` subject that names a refusal
event resolves, and no rule asks for one: a refusal is declared, not a failure. An event that
is neither is
`subject-resolves: event:<machine id>.<event>: failure mode <id>: <event> is not in the _failure_events of machine <machine id> (nor in its _refusal_events)`.
A `system:` subject takes part in none of the rules of the table. Its name must be one of
`systems` (section 2):
`ERROR  unknown-system: system:<name>: failure mode <id>: <name> is not a configured system; declare it under systems in machinery.yaml (no waiver covers an unknown system)`.
`unknown-system` is not a rule a waiver may name (section 6.7), and a waiver of
`subject-resolves` for a `system:` subject matches no finding and is stale. A
finding that asks for a failure mode for an invoke, dependency, failure state or failure event
says where to declare it: in the file of
`design.failure_modes` when there is one, else in the links file of `import.failure_modes`
(`a links file (import.failure_modes.links)` when none is configured). When every failure mode
that names the subject of such a finding of `invoke-failure-mode`, `dependency-failure-mode`,
`failure-state-mode` or `failure-event-mode` names it and no required value (below), the finding
names those in place of `no failure mode names this <what>; ...`:
`failure mode <id> names this <what> and has no required value: add required to it in <file>`, or
`failure modes <id>, <id> name this <what> and have no required value: add required to each in <file>`;
when a required value is written and is none of the four, the finding says so:
`failure mode <id> names this <what> and its required value "<value>" is not one of fail-closed, retry-bounded, surface or refuse: correct it in <file>`,
or for several rows
`failure modes <id>, <id> name this <what> and none has a valid required value (<id> has "<value>", <id> has none): required is one of fail-closed, retry-bounded, surface or refuse; set it in <file>`;
`<what>` being `invoke`, `dependency`, `failure state` or `failure event` and `<file>` the links
file for an imported row and the failure-mode file for a native one, the two joined by ` and `
when the rows are of both. `checked:` counts
failure modes, invokes,
dependencies, tiered actions, failure states and failure events. When `import.failure_modes` is
configured, or a failure mode is unaccounted for (below), it counts, right after the failure
modes, those that are linked (`linked`, native ones included) and those unaccounted for
(`unlinked`); when at least one failure mode is declared subject-less it counts those next:
`checked: 48 failure modes, 30 linked, 4 unlinked, 14 subject-less, 9 invokes, 2 dependencies, 0 tiered actions, 4 failure states, 1 failure events`.
When at least one of the unlinked ones names a subject that resolves and only lacks a valid
`required` value (below), their number follows `unlinked`:
`..., 4 unlinked, 3 name a subject and no required value, ...`. Stage `failure-modes` prints the
same counts from the same account (section 6.3). `machinery assess` carries the line as it is
(section 18).
A tiered action without abuse coverage prints this finding:
`ERROR  tiered-action-abuse: <action id>: <tier> action (area <area names>) has no failure mode of kind abuse; add one with subject <action id> or waive this rule for the action with a reason (docs/formats.md section 6.7)`.
The finding uses the highest tier and lists the area names in sorted order, separated by commas
and spaces. With no failure-mode file configured, only `tiered-action-abuse`, `failure-state-mode`
and `failure-event-mode` check subjects. Each failure state and failure event has a finding that
says to configure `design.failure_modes`. The `checked:` line counts tiered actions when there
are any, followed by failure states and failure events. With no failure-mode file, tiered action,
failure state or failure event, the stage is `not applicable: no design.failure_modes configured`.

A failure mode, native or imported, is **linked** when all of this holds: its subject has one of
the forms of section 5.4, its `required` value is one of the four, it has no `no_subject` key,
and the subject resolves: rule `subject-resolves` has no finding for it, waived or not, and a
`system:` subject names a configured system. It is **subject-less** when `no_subject` gives a
reason and there is no `subject`. Every other failure mode is **unaccounted for** and counts as
`unlinked`: an imported row no links entry names (section 5.4.1); a subject that is missing,
empty or malformed; a subject that resolves to nothing; a missing or invalid `required`; a
`no_subject` with a blank reason or beside a `subject`. Only a linked failure mode covers an
invoke, a dependency, an action, a failure state or a failure event. Stage `failure-modes` has
the ERROR of a malformed entry; this stage counts it as `unlinked` all the same. A failure mode
that **names a subject and no required value** is an unaccounted one that somebody did look at:
its subject has one of the forms of section 5.4 and resolves, it has no `no_subject` key, and its
`required` is missing or not one of the four. It is counted on its own, as a part of
`unlinked`, so that the rows that only wait for the value are told apart from the rows nobody
linked. It stays unlinked for every rule. In the links file a missing value
is no finding of stage `failure-modes` and stops neither generation nor adoption (section
5.4.1); a value that is given and is none of the four is an ERROR there, and in the failure-mode
file a missing one is too (section 5.4). A subject of one of the forms of section 5.4 that names
nothing is a `subject-resolves` finding (or `unknown-system`) whatever its `required` value:
such a failure mode is unlinked, and is not counted as naming a subject. While one unlinked
failure mode has no `unlinked` waiver, one linked row among many is no pass. Its result is
`not demonstrated: <n> of <m> failure modes name no subject; link each in <links file> or declare it there with no_subject and a reason`,
where `<n>` counts unlinked rows without that waiver, `<m>` every failure mode, and `<links file>` is
`a links file (import.failure_modes.links)` when none is configured; when none of them is an
imported row the middle part is `give each a subject in <failure-mode file>`. When some of them
name a subject and no required value the result ends
`; <k> of them name a subject and no required value: add required to each`. When every unlinked
row is waived and there is at least one linked row, the stage passes unless it has a blocking
finding (section 3.2). When every unlinked row is waived and no row is linked, the stage
compared none and is
`not demonstrated: no failure mode names a subject; link a failure mode to a subject (docs/formats.md section 6.6)`
(`nothing to check` when there is nothing at all to compare). Blocking findings still fail the stage.
A waiver does not link a row. An `unlinked` waiver prints
`warn   waived: unlinked: fm:<id>: <failure> (<reason>)` using the row's own failure text, and
the row still counts as unlinked in `checked:` and covers no subject. In a project that is not
adopted the waiver takes no effect and is an ERROR (section 6.7). A waived
`subject-resolves` finding prints as a warning and leaves the row unlinked. Line breaks in an
`unlinked` warning print as `\n` or `\r`.

### 6.7 Waivers

A cross-reference finding (sections 6.4 to 6.6) can be waived in `machinery.yaml`, or in
`design/adoption.yaml`, where `machinery adopt` writes the waivers it adds to an existing project
(section 2.1); the waivers of the two files are one list:

```yaml
waivers:
  - {rule: action-event, id: "act:Order.place", reason: "creation enters the initial state"}
```

`rule` is a rule name from the tables above or `unlinked`. `id` is the subject the finding names: an `act:` id;
`<machine id>.<event>` for `event-action` (`entity:<Name>` for an entity that declares no
action, the machine id for an operational machine that serves only such entities); the machine id for `machine-binding` and `state-enum` (`entity:<Name>` for an entity
with no enum-typed attribute); `entity:<Name>` for `entity-machine`;
`<METHOD> <path>` or `RPC <Service>/<Rpc>` for `operation-id`; the failure-mode subject for
`subject-resolves`; `invoke:<machine id>.<src>`, `dependency:<name>`, `state:<machine id>.<State>`
or `event:<machine id>.<event>` for the failure rules; the obligation id `fm:<id>` for `unlinked`,
which matches only an unlinked row (section 6.6). The rule `unlinked` is only for projects
brought in by `machinery adopt`, using the definition of adopted in section 14. In any other
project a waiver of it takes no effect: the row stays unlinked and counts toward `not demonstrated`
as if the waiver were absent, and stage `xref-failure` prints one `ERROR  unlinked: fm:<id>: this rule is for a project brought in by machinery adopt; link the row or declare it with no_subject and a reason`
per such waiver (no `stale waiver` besides), so the stage fails. Configuration loading accepts the rule
and holds the id of each of its waivers to the form `machinery check` prints: `fm:` followed by a
failure-mode id, which matches `^[a-z][a-z0-9-]+$` (section 5.4; an imported row's id is its cell
lower-cased, section 5.4.1). Any other id, one with a line break, a space or an upper-case letter,
another prefix such as `inv:`, no prefix, or an empty one, is a config error (exit 2) before any
stage runs: `config: waivers: unlinked <id>: the id of an unlinked waiver is fm:<failure mode id>, as machinery check prints it`,
`<id>` quoted with its escapes (`"fm:RISK-4"`, a line break as `\n`), so the message is one line.
This check is made before the one for a missing id or reason, and for the rule `unlinked` only.
A finding prints as `<rule>: <subject>: <what is wrong>`. `reason` is
required. A waived finding prints as `warn   waived: <message> (<reason>)`. A waiver that matches
no finding prints `ERROR  stale waiver: <rule> <id>; remove the entry from waivers (docs/formats.md section 6.7)`,
so the list only shrinks. Only cross-reference rules can be waived. A waiver of rule `trace` is
refused with what to do instead (section 8, "Symbolic links").
The ratchet reports added waivers under `waiver-added` (section 11.3).
First adoption records waivers for uncovered cross-reference errors and unlinked failure modes
as described in section 17.2, steps 4 to 6.

### 6.8 `xstate`

Applies when `tools.xstate` is true. The stage runs an embedded script with `tools.node` against
the real `xstate` package found at `<tools dir>/xstate/node_modules/xstate` (version 5.33.4 or
newer, below 6). For each machine it calls `createMachine` with the machine file as written, and
for every transition case of kind `on` in the generated table (section 7.3) it asks XState for
the next snapshot and the actions it would execute from the case's source state (the initial leaf
of a compound source) with the case's guard true and every other guard false, then compares:

| Rule | Check |
|---|---|
| `target` | The leaf XState enters is the case's `target`, or its initial leaf when the target is compound, or the source's initial leaf for an internal transition. XState then settles in the same step: it takes an eventless (`always`) row of the active leaf or of an ancestor, innermost first, and the state `onDone` row of a compound state whose final child was entered. The comparison follows the same rows in the table, taking the first row of a state whose guard is empty or is the case's guard, and uses the leaf where they stop. |
| `actions` | The named actions XState would execute, in order and deduplicated, equal the case's `effects` followed by the `effects` of the rows the `target` rule followed, deduplicated. Built-in `xstate.*` actions (spawning an invoke, scheduling and cancelling an `after`) are left out. |
| `initial` | XState's initial leaf is the table's `initial`, followed down its initial children and settled as in the `target` rule with every guard false. |

A disagreement is `ERROR  xstate: <machine id> <case id>: <what differs>`; for the `initial` rule
the case id is the word `initial`, and a machine XState refuses to load is
`ERROR  xstate: <machine id>: XState rejects the machine: <error>`. Node or the package
missing, or a version outside the range, is `not demonstrated` with the reason. `checked:` counts
machines and cases compared. Not applicable when `tools.xstate` is false or absent.

## 7. Generation

`machinery gen` writes, under the gen directory:

- `obligations.json` (section 7.1);
- `projection.json` (section 22.3), only when `checkers:` or `design.facts` is configured;
- `tables/<machine id>.table.json` for each machine (section 7.3);
- `tables/<machine id>.table.md`, a readable rendering of the same table;
- `imported/machines/<machine id>.machine.json` for each imported machine (section 5.2.1): the
  translated machine, so that people and XState tooling can read it. It is generated like every
  file here; the source file stays the one to change;
- `vital/<area>.json` for each vital area of the risk file: the property record (section 23.4);

and beside each model its `<name>.modelith.md`, with `design.rendering: tool` only (section 5.1).
`machinery adopt` runs this generation but writes a rendering beside a model only under `design/`,
and names the others (section 17.2).

All generated files are committed and never edited by hand. JSON is written with two-space
indentation, keys in the order given in this document, and a trailing newline. Writes are atomic
(temporary file, then rename). `machinery gen` refuses to write (ERROR) when the `model`,
`machines` or `failure-modes` stage has an ERROR. A links entry that names a subject and no
required value is none (section 5.4.1): its rows are generated like any failure mode.

`machinery gen --check` regenerates in memory and reports `DRIFT  <path>: stale`, `DRIFT  <path>:
missing`, and `ERROR  <path>: unexpected file in gen directory`, the translated machines
included. A project with no design source configured (under `design` or `import`) and an empty
gen directory is `not applicable: no design sources configured`.

### 7.1 `obligations.json`

```json
{
  "version": 1,
  "obligations": [
    {"id": "inv:paid-before-shipped", "kind": "inv", "source": "design/model/shop.modelith.yaml", "title": "An Order reaches Shipped only from Paid."},
    {"id": "tc:ORDE-2e883d", "kind": "tc", "source": "design/machines/Order.machine.json", "title": "Pending on:pay [hasPaymentMethod] -> paying", "effects": ["stampAttempt"]}
  ],
  "served": [
    {"id": "act:Order.pay", "source": "design/model/shop.modelith.yaml"}
  ]
}
```

- `obligations` holds every `inv`, `sc`, `tc`, `fm`, `fv`, `cx` and `ck` id, sorted by id in byte order.
- `title` is the invariant statement, the scenario name, the case title (section 7.2), the
  failure-mode `failure` text, `Formal model of <area>: <why>` for `fv`, and
  `Replay <violated property> (<spec> run <run>)` for `cx`.
- `source` is the file the id comes from: the model, the machine (for an imported machine its
  source file), the failure-mode file or the imported catalog, the risk file for `fv`, the trace
  file for `cx`, the evidence file for `ck`.
- `effects` is present only for `tc` and may be empty.
- `served` holds every `act` id, sorted by id.
- A proposed or retired id (section 4.1) is in neither list.

### 7.2 Transition cases

Each machine yields cases. One case is one thing a test must observe on the running system.

| Case kind | One per | Expected observation |
|---|---|---|
| `transition` | Each transition branch (`on`, `after`, `always`, invoke `onDone` and `onError`, state `onDone`) | The machine moves to `target` (or stays, for an internal transition) and every effect happens. |
| `ignore` | Each `_ignores` entry of each state | The event is refused or absorbed as documented; the state does not change; no effect happens. |
| `refusal` | Each `_refusal` entry of each state | With every guard of the handler false, the state does not change; no effect happens. |
| `clause` | Each declared clause of the guard of each guarded transition | With only that clause false and every other clause true, the guarded branch does not fire. |

**Id.** `tc:<TAG>-<hex>` where:

- `TAG` is the root `_oracle_tag` when present, otherwise the machine `id` uppercased and cut to
  four characters;
- `hex` is the first 6 hex characters of `sha256("<TAG>|<source>|<trigger>|<guard>")`;
- `source` is the dotted state path;
- `trigger` is `on:<event>`, `after:<delay>`, `always`, `onDone:<src>`, `onError:<src>` or
  `stateDone` for transitions, `ignore:<event>` for ignore cases, `refusal:<handler>` for refusal
  cases;
- `guard` is the guard name, or empty when there is none. For a clause case it is
  `<guard>!<clause>` and `source` and `trigger` are those of the guarded transition.

When two different cases of one machine share the 6-character prefix, extend both by two
characters at a time until they differ. Two machines producing the same `TAG` is an ERROR in the
`machines` stage: set `_oracle_tag` on one of them.

This is the v1 stable-id scheme, unchanged, so existing ids survive.

**Title.** `<source> <trigger> [<guard>] -> <target>`, with `[<guard>]` omitted when there is no
guard and `-> (internal)` when there is no target. Ignore and refusal cases use
`<source> <trigger> -> (unchanged)`. Clause cases use
`<source> <trigger> [<guard>!<clause>] -> (branch does not fire)`.

**Guard clauses.** A guard that is a conjunction hides bugs behind its first false clause: a test
that makes the whole guard false proves one clause at most. The machine root may declare the
clauses of a guard:

```json
"_guards": {"canWinDeal": ["callerMayWriteDeal", "amountIsPositive"]}
```

The key is a guard the machine uses; the value lists at least two clause names, each matching
`^[a-z][A-Za-z0-9]*$`, without duplicates. Every guarded transition that uses the guard then
yields one clause case per clause. A test proves a clause case by arranging exactly that clause
to be false and every other clause true, firing the trigger, and observing that the guarded
branch's case did not fire. Declare `_guards` for every guard that checks more than one thing.

**Effects.** Clause cases have no effects. For ignore and refusal cases the list is empty. For a
transition case the effects are the named actions XState 5 executes when the transition fires,
taking the initial leaf of the source as the active state (for a state `onDone`, the source's first
final child):

1. the exit actions of the states left, innermost first;
2. the transition's own actions;
3. the entry actions of the states entered, outermost first, down through the initial children of
   the target;
4. when the target leaf is a top-level final state, its exit actions, because the machine stops.

The states left and entered are the active states and the target's chain below the transition's
domain. The domain is the source itself when the target is the source or one of its descendants
(XState does not exit and re-enter the source; `reenter` is outside the subset); otherwise it is
the nearest ancestor of the target that contains the source, or the machine root. So a transition
with a target exits the active leaf and every ancestor up to the domain and enters the target's
ancestors below the domain, the target and its initial children; a self-target on an atomic state
exits and enters nothing; a self-target on a compound state exits and re-enters only its children;
an internal transition (no target) runs only its own actions. Names are deduplicated, first
occurrence wins. Effects stop at the row: the `always` and `onDone` rows XState may take next are
their own cases.

### 7.3 Runtime tables

`tables/<machine id>.table.json` is what a service embeds to drive the machine. The service looks
transitions up in this table; it does not hard-code them.

```json
{
  "version": 1,
  "machine": "order",
  "tag": "ORDE",
  "source": "design/machines/Order.machine.json",
  "source_sha256": "<sha256 of the machine file bytes>",
  "initial": "Pending",
  "states": [
    {"path": "Pending", "kind": "atomic", "resting": true, "entry": [], "exit": [], "invoke": []}
  ],
  "transitions": [
    {"id": "tc:ORDE-2e883d", "source": "Pending", "kind": "on", "event": "pay", "guard": "hasPaymentMethod", "target": "paying", "actions": ["stampAttempt"], "effects": ["stampAttempt"]}
  ],
  "ignores": [
    {"id": "tc:ORDE-2fa2af", "state": "Pending", "event": "ship", "reason": "an unpaid order cannot ship; the API refuses with ORDER_NOT_PAID"}
  ],
  "refusals": [],
  "clauses": [
    {"id": "tc:DEAL-346352", "transition": "tc:DEAL-d09c4d", "guard": "canWinDeal", "clause": "callerMayWriteDeal"}
  ],
  "units": {"guards": ["hasPaymentMethod"], "actions": ["recordCancellation"], "actors": ["chargePayment"]},
  "delays": {"payTimeout": 5000}
}
```

- For an imported machine (section 5.2.1) `source` is the source file and `source_sha256` the
  SHA-256 of its bytes.
- `entries`, the key after `initial`, lists the `_entries` states, sorted. It is present only
  when the machine declares `_entries`.
- `states` lists every state in document order, nested states by dotted path. `kind` is `atomic`,
  `compound` or `final`. `resting` is true for a top-level, non-final state with no `invoke` and
  no `always`.
- `transitions` keeps document order, because branch order is evaluation order: the first branch
  whose guard holds wins. `event` is the event name, the delay name, or the invoke `src`; it is
  `""` for `always` and `stateDone`. `guard` and `target` are `""` when absent. `target` is the
  resolved dotted path. `requires`, the last key of a row, lists the branch's `_requires`,
  sorted; it is present only when the branch declares `_requires`.
- `clauses` lists the clause cases in the order of their transitions, then of the declaration. It
  is an empty list when the machine declares no `_guards`. (The example line comes from another
  machine; the fixture machine has none.)
- `units` lists every guard, action and actor name the machine uses, each sorted.
- `delays` maps each `_delays` name to its bound in milliseconds (the leading integer of the
  declaration).

A service loads its tables from the directory named by `MACHINERY_TABLES_DIR` when that variable
is set, and from its own configured location otherwise. Section 20 depends on this.

## 8. Trace

Code and tests point at the design with comment tags. The tag syntax is the same in every
language because it lives in a comment:

```
machinery:serves act:Order.pay act:Order.cancel
machinery:verifies tc:ORDE-2e883d sc:customer-pays-and-the-order-ships
machinery:verifies tc:ORDE-*
```

- A tag is the literal `machinery:serves` or `machinery:verifies`, then one or more ids separated
  by spaces, to the end of the line. An id token matches `[A-Za-z0-9_.:*-]+`; parsing stops at
  the first token that does not.
- A token may end with `*` and then matches every id with that prefix (`tc:ORDE-*`).
- `machinery:serves` is read from files matched by `trace.code`. `machinery:verifies` is read
  from files matched by `trace.tests` and counts only under the e2e roots in a file with no
  `test-double` finding (section 9.4).
  A file matched by both lists is read once, so a finding in it is reported once.
- Only regular files are read. A symbolic link, to a file or to a directory, is never followed to
  read: the markers behind it are not read by stage `trace`, by the claimants of section 10.3 or
  by any other command ("Symbolic links", below).

Stage `trace` rules:

| Rule | Check |
|---|---|
| `unknown-id` | Every tagged id exists in the design; every `*` prefix matches at least one id. |
| `outside-e2e` | A test claim outside the e2e roots does not count. For each file and resolved id it could otherwise claim, including ids matched by a `*` prefix: `ERROR  outside-e2e: <file> claims <id>; a claim counts only from a file under the e2e roots (tests.e2e): move the test there or remove the tag (docs/formats.md section 9.4)`. |
| `test-double` | A test claim in a file with a `test-double` finding does not count, even if the finding is baselined. For each file and resolved id it could otherwise claim, including ids matched by a `*` prefix: `ERROR  test-double: <file> claims <id>; the file uses a test double: remove the double or move the claim to a test that runs against the real dependency (docs/formats.md section 9.4)`. |
| `unserved` | Every `act` id has at least one `machinery:serves`, or is listed in `owed.yaml`. Otherwise: `ERROR  unserved: <id>; tag the serving code with machinery:serves (docs/formats.md section 8)`. |
| `unverified` | Every obligation of kind `inv`, `sc`, `tc`, `fm`, `cx` and `ck` has at least one `machinery:verifies`, or is listed in `owed.yaml`. Otherwise: `ERROR  unverified: <id>; tag a test with machinery:verifies (docs/formats.md section 8)`. `fv` ids are proven by the formal stage and are not claimed by tests. |
| `proposed` | No tag or marker names a proposed id (section 4.1): `ERROR  proposed: <id> is claimed by <file>; commit it first`, once per id and file. |
| `retired` | No tag or marker names a retired id: `ERROR  retired: <id> is claimed by <file>; remove the claim, or un-retire it`. |
| `proof` | No tag or marker names a proof obligation (section 23.2): `ERROR  proof: <id> is claimed by <file>; tests do not discharge a proof obligation: it awaits a machine-checked proof`, once per id and file. A `pf:` token that names no proof obligation is `unknown-id`. |
| `trace` | No symbolic link is under `trace.tests` or `trace.code` ("Symbolic links", below): `ERROR  trace: <path> is a symbolic link; markers behind it are not read: replace it with the files, or leave it out of trace.tests`, with `trace.code`, or `trace.code and trace.tests`, for the list or lists that reach the link. One finding per link path, sorted by path. No waiver covers it. |
| `adapter` | Only in a project that configures `evidence.adapter`, and when a `_test.go` file under `trace.tests` claims an id of kind `inv`, `sc`, `fm` or `ck`: the layout of the Go modules is one the adapter can attribute by import path (section 10.3, "The layout of the modules", with the files it reads): `ERROR  adapter: module <path> is declared by <a> and <b>: give each module its own path, or move the copy under a testdata directory` for every module path two tracked `go.mod` files declare, and `ERROR  adapter: <workspace> does not use the module of <file> (<go.mod>): add the module to the workspace, or set GOWORK=off` for every module of a claiming file the workspace leaves out, naming its first claiming file. |

**Symbolic links.** The scan does not follow a symbolic link, while a test runner may build what
the link points to: a failing test in a linked directory is a verdict that no file under
`trace.tests` owns (section 10.3, "Whose verdict"), and the project would still pass. So every link
that a list reaches is a finding of stage `trace`, and the stage fails with `check`.

- Links are found at any depth. The stage walks the tree as the scan does and, to find links and
  for nothing else, also the directory a link leads to, naming what is there below the link, as
  the runner sees it: a link `inner` in the directory that `e2e/linked` leads to is
  `e2e/linked/inner`, found like any other. A link that leads to a directory the walk is already
  inside (a cycle) is not walked again, so the walk ends. Each path is reported once.
- Nothing under a directory named `.git`, `node_modules`, `.machinery`, `.beads`, `.worktrees`
  or `.bin` is walked, in the tree or behind a link (the scan lists no file there), and a link
  with one of these names is no finding.
- A list reaches a link when one of its globs matches the path of the link, whatever the link
  points to (a file, a directory, a path that is not there, a place outside the project). It also
  reaches a link to a directory when a glob matches `<link>/<path>` for a file found below the
  link, through the links inside it too; below a link that closes a cycle, the files are those
  found below the directory it leads back to.
- `trace.code` reaches only links inside `scope`.
- A link that no glob reaches (a link to a README, when `trace.tests` names test files only) is no
  finding. A project without `trace:` has none.
- No waiver covers it (section 6.7: only cross-reference rules are waived). A waiver that names
  rule `trace` is refused when the configuration loads, with
  `config: waivers: trace: <id>: no waiver covers a symbolic link under trace.tests or trace.code: replace it with the files, or leave it out of the globs`.
  The fix is the one the line says: put the files where the link is, or leave the link out of
  the globs.
- `machinery trace --non-action-serves` lists the tags that are read, so it lists none behind a
  link, and says so: one line on stderr for each link the stage reports,
  `machinery: trace --non-action-serves: <path> is a symbolic link; tags behind it are not listed`.

A serves tag credits only actions. A `machinery:serves` tag or a serves marker that names an id
which is not an `act` id is no ERROR and no credit. The stage says so once per run, in one
counted line, whatever the number of tags (a project whose convention is to mark the code that
holds an invariant has hundreds):
`warn   serves: <n> tag(s) name <m> id(s) that are not actions; machinery trace --non-action-serves lists them`,
where `<n>` counts the tags (a file and a line) that name at least one such id and `<m>` the
distinct ids. Each id still needs what its kind needs, a test that claims it.

`machinery trace --non-action-serves` prints the list and nothing else on stdout, one line per tag
and id, `<file>:<line>: <id>`, sorted by file, line and id. It runs no check and is a report,
never a gate: exit 0, with no output when there is none; the stderr line of a symbolic link
(above) changes neither. When the code or test files cannot be listed
or read, the list is not known and none is printed: one line per cause on stderr,
`machinery: trace --non-action-serves: <what stage trace reports>; the list is not known`, and
exit 1. Without `trace:` it is
`config: no trace configured: machinery trace --non-action-serves lists serves tags, and trace says where they are`
and exit 2.

A proposed or retired id counts as an id of the design for rule `unknown-id`. A `*` token claims
only the ids among its matches that yield an obligation, so a pattern that also matches a
proposed or retired id is not a finding. A `pf:` token is matched against the proof obligations
alone, and a pattern among them (`pf:*`) is a claim of each one it matches; a bare marker token
is never read as a `pf` id. `unserved` and `unverified` ask only for ids that yield
an obligation, and the owed list is checked as in section 4.1.

`checked:` counts code files, test files, `act` ids and obligations and, when a serves tag names
one, the distinct ids that are served and are not actions (`2 non-action serves`). Only files inside `scope`
are read. Zero files matched by a configured glob list is an ERROR. Not applicable when `trace:`
is absent.

Trace is static and cheap. It proves that a test claims an id, not that the test passed. Only
`verify` proves that. The claim is also what lets a receipt prove: `verify` takes a `pass` only
from a test whose file claims the id (section 10.2).

### 8.1 A project's own markers

A project that already points its code and tests at its design in its own words names those
markers in `trace.markers`, as literal prefixes. `machinery:serves` and `machinery:verifies` keep
working beside them, unchanged. A marker claims what the tag of the same kind claims, wherever
tags are read: stage `trace`, `machinery affected` (section 12.1) and the served ids of
`machinery adopt` (section 17.2).

- **Where.** A `serves` marker is read in the files of `trace.code` inside `scope`, a `verifies`,
  `scenarios` or `scenarios_exact` marker in the files of `trace.tests`. A marker counts only where it follows
  nothing but whitespace and comment characters (`/`, `#`, `*`, `-`, `;`, `%`, `!`, `<`) at the
  start of its line: `// Checks: RISK-3` and ` * Checks: RISK-3` count, `log("Checks: RISK-3")`
  does not. When several markers match one line, the longest wins.
- **Ids.** After a `serves` or `verifies` marker come ids, separated by commas, spaces or both.
  Reading stops at the first token that is not an id token (section 8), and a period that ends
  the list is ignored (`/* Implements: Order.cancel. */` serves `act:Order.cancel`). When
  every token of a line is an id and the line ends with a comma, the list goes on with the next
  line, read after its leading whitespace and comment characters, and so on while each line ends
  with a comma; a line that carries a marker of its own starts its own list instead.
- **Resolution.** A token with a kind prefix (`inv:`, `act:`, `sc:`, `tc:`, `fm:`, `fv:`, `cx:`,
  `ck:`) is taken as written, a `*` prefix included. A bare token is tried, in order, as
  `inv:<token>`, `act:<token>`, `fm:<token lower-cased>` and `sc:<token>`, and the first that
  names an id of the design is taken (a bare token ending in `*` is tried the same way, as a
  prefix). A token that resolves to nothing is `ERROR  unknown-id: <file>:<line>: <token>`, with
  the line the token is on.
- **Scenarios.** After a `scenarios` marker the rest of the line, trimmed, is the name of a model
  scenario, and the marker claims (verifies) the `sc` id of the scenario with exactly that name.
  No scenario of that name is `ERROR  unknown-id: <file>:<line>: scenario "<name>"`.
- **Scenarios, exact.** A `scenarios_exact` marker is for a marker the project also uses for
  other text, such as the objective of a test. It claims the same way when the rest of the line,
  trimmed, is exactly the name of a model scenario, upper and lower case included. Any other text
  claims nothing and is no finding. The longest marker of both lists decides a line, with its own
  mode.

The rules of stage `trace` apply to these markers as they do to `machinery:serves` and
`machinery:verifies`.

## 9. Architecture constraints

Stage `arch` enforces the `constraints:` block.

**Layers.** Layers are ordered from lowest to highest. A source file belongs to the first layer
whose globs match it. A file in a lower layer must not import a package that belongs to a higher
layer: `ERROR  layer: <file> (<layer>) imports <package> (<higher layer>)`. Files in no layer are
counted and not checked. Go is supported first: imports come from the Go parser, and an import
path is mapped to a project path through the module path in the project's `go.mod`.

**Size.** For files matched by `constraints.size.paths`: a file longer than `max_file_lines` is
`ERROR  file-size: <file> has <n> lines (max <m>)`; a Go function longer than `max_func_lines` is
`ERROR  func-size: <file>:<func> has <n> lines (max <m>)`.

**Cores.** The core of a vital area (section 23.1) is where the code of a path that must not fail
lives: the files its `core.paths` globs match. A later version will hand these files to a
machine-checked proof, so they are held to a shape a proof can work with. `constraints.cores`
gives the limits, and the core of every vital area is held to them:

| Rule | Finding |
|---|---|
| `core-missing` | A `core.paths` glob matches no file: `ERROR  core-missing: <area>: <glob> matches no file`. |
| `core-scope` | A core file lies outside scope: `ERROR  core-scope: <area>: <file> is outside scope; widen the scope or move the core`. It is not read. |
| `core-file-size` | A core file is longer than `max_file_lines`: `ERROR  core-file-size: <file> has <n> lines (max <m> for a core)`. |
| `core-func-size` | A Go function of a core file is longer than `max_func_lines`: `ERROR  core-func-size: <file>:<func> has <n> lines (max <m> for a core)`. |
| `core-entry` | Each `core.entry` names a core file and a symbol in it, found by the Go parser: a function, a method (`Type.Method`) or a type. Otherwise `ERROR  core-entry: <area>: <file>#<symbol>: <what is wrong>`, one of `no such file`, `<file> is not matched by core.paths` and `no function, method or type <symbol> in <file>`. |
| `core-impure` | A core file imports a package that `deny_imports` names, or one below it (`os` denies `os/exec`): `ERROR  core-impure: <file> imports <package>, which constraints.cores.deny_imports denies`. |
| `core-bypass` | A file that serves (section 8) an `act` id a property of the area is over, is not a core file of the area and does not import one: `ERROR  core-bypass: <file> serves <act id> outside the core of <area> and does not import it: the path that must not fail has a second implementation`. A Go file imports a core file when one of its imports is the directory of a core file; a file in another language when one of its imports resolves to a core file. |

- A core file obeys the layer rule like any other file: a core never imports a higher layer.
- What cannot be read is not demonstrated, never passed. Denied imports, function sizes and entry
  symbols are read in Go files only. For a core file in another language the stage prints
  `warn   core <area>: <file>: <what> is checked in Go files only`, `<what>` being
  `deny_imports` (when the list is not empty) and `max_func_lines`, and
  `warn   core <area>: entry <file>#<symbol>: symbols are found in Go files only` for an entry
  there. `core-bypass` reads the serves tags of `trace.code`: without `trace:` it is
  `warn   core <area>: core-bypass reads serves tags and trace is not configured` when a
  property of the area is over an `act` id, and a serving file in a language whose imports are
  not read (section 9, below) is `warn   core <area>: <file>: imports are not read for this
  language`. With any of these warnings the stage is `not demonstrated: <the first of them,
  sorted>`.
- A vital area while `constraints.cores` is absent is
  `ERROR  cores: <area> is vital and constraints.cores is not set; set max_file_lines and max_func_lines for its core`.
- Baseline subjects: `<area>: <glob>` for `core-missing`, `<file>` for `core-scope` and
  `core-file-size`, `<file>:<func>` for `core-func-size`, `<file>#<symbol>` for `core-entry`,
  `<file> -> <package>` for `core-impure` and `<file> -> <act id>` for `core-bypass`.
- `checked:` adds, per vital area in name order, its core files, their lines and its entry
  points: `checked: 3 files, 1 imports, 2 functions, 1 core files of order-payment, 9 core lines
  of order-payment, 1 entry points of order-payment`.

**Baseline.** Existing violations may be listed in the baseline file:

```yaml
version: 1
baseline:
  - {rule: layer, subject: "internal/domain/order.go -> internal/api"}
  - {rule: file-size, subject: "internal/api/server.go"}
  - {rule: func-size, subject: "internal/api/server.go:Serve"}
```

A violation listed in the baseline prints as `warn   baselined: <message>`. A baseline entry with
no matching violation is `ERROR  stale baseline entry: <rule> <subject>`. The baseline only
shrinks. `machinery arch --write-baseline` writes the current violations (sorted by rule, then
subject), prints `arch: wrote <n> baseline entries to <file>` and then runs the stage; it is a
deliberate act, and a config error when no baseline path is configured.

Subjects: a layer violation is `<file> -> <package directory or file>`; a function is
`<file>:<Func>` or `<file>:<Type>.<Method>`. A Go file that does not parse is
`ERROR  parse: <file>: <error>`, and a layered Go file with no `go.mod` above it is
`ERROR  go-mod: <file>: no go.mod found`.

`checked:` counts files, imports and functions. Only files inside `scope` are read. Not applicable
when `constraints:` is absent and the risk file has no vital area.

Other languages: imports are read by pattern from Python (`import`, `from`), TypeScript and
JavaScript (`import`, `require`), Elixir (`alias`, `import`, `use`) and Rust (`use crate::`,
`mod`). A relative or project-rooted import is mapped to a project path; anything else is
external and ignored. Function size is checked for Go only.

### 9.4 Stage `tests`: end-to-end roots and unit test policy

An end-to-end test exercises the system with real dependencies and no test doubles. It may
exercise the application's action layer in process. **Outer-layer limit.** A test can only
evidence a property enforced solely by an outer layer, such as routing, sessions or
authorization middleware, if it exercises that layer. The project claims those ids from tests
that pass through the layer. machinery cannot tell which layer a test exercises.

A regular file is under an e2e root if its project-relative path matches a glob in
`tests.e2e`, or if it matches a `paths` glob of a `tests.e2e_marked` entry and contains
at least one of that entry's `contains` texts. These are literal, case-sensitive substrings
anywhere in the file.
Membership applies to the whole file. Each entry must match a file by both path and text,
even when that file also matches a path root or another entry. `tests.e2e_marked` belongs in
`machinery.yaml` and `machinery config` prints it in the effective configuration.
When `tests.e2e` is omitted, the path roots default to `trace.tests`, even without a
`tests` block. An explicit `tests.e2e: []` sets zero path roots, so a file must match a
marked entry. `machinery config` prints that empty list as `e2e: []` under `tests`.

Each entry requires at least one glob in `paths` and one text in `contains`. Number entries
from 1. Missing or empty lists are config errors: `config: tests.e2e_marked: entry <n>: paths is required`
and `config: tests.e2e_marked: entry <n>: contains is required: the text that marks a file as end to end`.
The path rules of section 2 apply with key `tests.e2e_marked: entry <n>: paths`. An empty or
malformed glob gives `config: tests.e2e_marked: entry <n>: paths: "<glob>" must be a glob`.
An empty text gives `config: tests.e2e_marked: entry <n>: contains: text <n> must not be empty`.

The stage enforces rules on test files. A file is a test file if a marked entry matches it or
if it matches a test-file pattern and is inside `scope` or under an e2e root.

Regular files matching a test-file pattern outside `scope` and every e2e root are counted
once each. They are excluded from the checks and from `checked:`. Directories skipped by the
project scan (`.git`, `node_modules`, `.machinery`, `.beads`, `.worktrees`, `.bin`, and
`.claude/worktrees` at the project root, where linked Git worktrees are kept) are excluded from
the count. The scan lists no file under them, so no stage judges a test file there. When the stage applies and the count is positive, it prints one line:
`warn   test files outside scope: <n>; add their directories to scope so they are judged`.
The line leaves the stage result unchanged.

| Rule | Check |
|---|---|
| `unit-test` | A test file outside the e2e roots is a unit test. If the project's `tests.unit.paths` allows it, it has no finding. An unbaselined violation in an adopted project prints `ERROR  unit-test: <file>; move it under an e2e root (tests.e2e) or under a path of tests.unit (docs/formats.md section 9.4)`. In a project that was not adopted (section 14), it prints `ERROR  unit-test: <file>; tests are end to end: move it under an e2e root (tests.e2e) or delete it (docs/formats.md section 9.4)`. |
| `test-double` | A test file under the e2e roots must not contain a test-double marker: `ERROR  test-double: <file>: <marker>`. |
| `tests.e2e_marked` | An entry that matches no file by both path and text gives `ERROR  tests.e2e_marked: entry <n> marks no file; remove it`. |
| `tests.unit` | With supplementary tests enabled or in an adopted project, each declared glob must match a unit test file: `ERROR  tests.unit: "<glob>" matches no unit test file; remove the glob (docs/formats.md section 9.4)`. Without either condition the setting takes no effect: `ERROR  tests.unit: set tests.unit.supplementary to true to opt in, or remove tests.unit and exercise the real system`. |

With at least one `tests.e2e_marked` entry, the `unit-test` and `outside-e2e` remedies show
`(tests.e2e or tests.e2e_marked)` in place of `(tests.e2e)`.

Any project may set `tests.unit.supplementary: true`. This allows fast, isolated checks in
the declared paths. It grants no receipt or adapter credit and changes no end-to-end root.
A unit path never turns a test into a claimant. Leave the setting absent or false to retain
the adopted-only policy. A project may still choose to run only end-to-end tests.

`tests.unit` belongs in `machinery.yaml` only. It requires at least one project-relative glob
in `paths` (`config: tests.unit.paths is required: list the globs where unit tests are allowed`)
and a nonblank, single-line string in `reason` (`config: tests.unit.reason is required: say why
this project keeps unit tests` when missing or blank, `config: tests.unit.reason must be one line`
when it contains a line break or a control character). The path rules of section 2 apply. An
empty or malformed glob is `config: tests.unit.paths: "<glob>" must be a glob`.
`**` is allowed. List named directories when the project's unit tests are confined to them.
A file that matches both a unit path and an e2e root is an e2e file and is checked for test
doubles. Unit tests may use test doubles.

A test claim outside the e2e roots is a finding of stage `trace` (section 8), even when its
file is baselined or allowed by `tests.unit`. It does not satisfy `unverified`, supply a claimant
or earn an adapter receipt (section 10.3). The check applies to tags and markers, regardless of
the file's name.

A file with a `test-double` finding stays under its e2e root. Its claims are errors in stage
`trace` and the file supplies no claimant, counted receipt or adapter receipt (sections 8, 10.2
and 10.3). A baseline entry changes only the finding in stage `tests` to a warning.

Default test-file patterns: `**/*_test.go`, `**/*.{test,spec}.{js,jsx,ts,tsx,mjs,cjs}`,
`**/test_*.py`, `**/*_test.py`, `**/*_test.exs`, `**/*_test.rs`. Default markers (plain
substrings): `gomock`, `testify/mock`, `sqlmock`, `httpmock`, `unittest.mock`, `MagicMock`,
`jest.mock(`, `vi.mock(`, `sinon`, `nock(`, `Mox.`, `mockall`. `tests.files` and `tests.doubles`
replace the defaults.

An existing project lists what it already has in the baseline, with the same rules as the
architecture baseline: a listed violation prints as `warn   baselined: <message>`, a stale entry
is an ERROR, the file only shrinks, and `machinery tests --write-baseline` writes it. A listed unit
test prints `warn   baselined: unit-test: <file>`. An entry
for a unit test now allowed by `tests.unit.paths` is stale. Rewriting the baseline drops that
entry and keeps the `tests.baseline` setting.

```yaml
version: 1
baseline:
  - {rule: unit-test, subject: "internal/billing/calc_test.go"}
  - {rule: test-double, subject: "e2e/api_test.go: gomock"}
```

`checked:` counts test files, files under e2e roots and test-double markers looked for. With at
least one `tests.e2e_marked` entry, it prints
`checked: <n> test files, <n> files under e2e roots (<n> by path, <n> by marker), <n> markers`.
A file that matches both kinds is counted by path. When `tests.unit`
is set it ends with `, <n> allowed unit test files`, counting each allowed file once. The stage is
not applicable when neither `tests:` nor `trace.tests` is configured. A project with nothing under
its e2e roots and no test file at all is `not demonstrated: nothing to check`. A path root also
counts files whose names the test-file patterns do not know. Name those tests with
`tests.files` or mark them with `tests.e2e_marked` to have them scanned for test doubles.

## 10. Runs and receipts

Evidence is produced by the project's own end-to-end tests, in any language, run through
`machinery run`:

```
machinery run [--stack "<description>"] -- <command> [args...]
```

With `--adapter go-test-json` before the `--`, machinery also reads the event stream of an
existing Go suite and writes receipts itself (section 10.3), and with `--adapter junit-xml` it reads the
JUnit XML reports a suite in any language leaves (section 10.6). Everything in this section holds
for such a run too.

`machinery run`:

1. reads the current commit (`git rev-parse HEAD`) and whether the tree is dirty
   (`git status --porcelain=v2` not empty, read as section 10.1 says: a rename by both of its
   paths, a submodule checked out at another commit or with changed files included), ignoring
   the owed file, the receipts files (the `.jsonl` files directly in the receipts directory, and
   nothing else in it) and the property records `<gen>/vital/*.json`, whose statuses render the
   owed file (section 23.4));
2. deletes receipt files in the receipts directory that are not valid for the current commit
   (section 10.1), and the entries of this receipts directory in the run ledger whose commit is
   not valid for the current commit: an entry of a commit valid for it stays, whether its file is
   there or not (a missing run, section 10.2);
3. creates `<receipts dir>/<UTC timestamp>-<short sha>.jsonl` (timestamp
   `20060102T150405.000Z`), writes the header line and enters the file in the run ledger;
4. runs the command with extra environment variables: `MACHINERY_RECEIPTS` (absolute path of
   the file), `MACHINERY_COMMIT` (the full commit sha) and, for a targeted run (section 12.1),
   `MACHINERY_ONLY` (the ids to exercise, comma separated);
5. appends the end line when the command exits, and records the digest of the finished file in
   the run ledger;
6. exits with the command's exit code, after printing `machinery run: <file> (exit <n>)` on
   stderr (an adapter run through `--streams` that reads no stream exits 1 instead of 0,
   section 10.3). A command that cannot be started exits 127 and leaves no file and no ledger entry; a
   command killed by a signal exits 128 plus the signal number.

The command runs in the project root. The variables machinery sets for a run
(`MACHINERY_RECEIPTS`, `MACHINERY_COMMIT`, `MACHINERY_ONLY`, `MACHINERY_TABLES_DIR`,
`MACHINERY_PROBE_CASE`, `MACHINERY_GO_TEST_JSON`, `MACHINERY_JUNIT_XML`) are never inherited from the
caller.

The file is JSON Lines. Three line types:

```json
{"v":1,"type":"run","commit":"<40 hex>","tool":{"version":"dev","commit":"<machinery build revision>"},"platform":"linux/amd64","dirty":false,"command":["go","test","./e2e/..."],"stack":"postgres 17 in docker","started":"2026-01-02T03:04:05Z"}
{"v":1,"type":"receipt","id":"tc:ORDE-2e883d","outcome":"pass","test":"order_test.go::TestOrder/ORDE-2e883d","effects":["stampAttempt"],"observed":"Pending -> paying; attempt row written"}
{"v":1,"type":"end","exit":0,"finished":"2026-01-02T03:04:09Z"}
```

The header's `tool` object records the machinery build's `version` and `commit` exactly as
`machinery version` prints them (section 3.1). The top-level `commit` identifies the project
under test. Older receipts files without `tool` remain valid.

The header's `platform` says where the run ran, as `<os>/<arch>` in the names
`go tool dist list` prints (`linux/amd64`, `darwin/arm64`): the operating system and the
architecture the machinery binary that ran the command was built for. A named limit: that is the
binary's own platform, not the machine's, so a binary run under emulation (an amd64 build run on
an arm64 machine through a translation layer, say) records amd64. A run of the adapter in
direct mode (section 10.3), where machinery runs `go test` itself, records instead the
`GOOS`/`GOARCH` that `go env` gives, which the adapter holds to the host's; a `MACHINERY_PLATFORM`
that states another platform is refused there (section 10.3), so the header of a direct-mode run
never records a platform other than the `GOOS`/`GOARCH` of its `environment`, and such a mismatch
never counts as a pass on the platform stated. A named limit: when `go env` gives a
`GOOS`/`GOARCH` other than the host's (a cross-compile environment) and `MACHINERY_PLATFORM` states
yet another platform, the refusal printed is the one of a test binary built for another system
(`go env GOOS/GOARCH is ..., not the host's ...`): the refusals are checked in the order of their
table, that one comes first, and the stated platform is compared only with a `GOOS`/`GOARCH` that
is the host's. A command that runs the tests elsewhere (in a container, a virtual machine, on
another host) runs them on a platform machinery does not see. Its caller
states that platform in the environment variable `MACHINERY_PLATFORM`, and the header records
the value stated and `"platform_stated":true`. A stated platform is a claim by whoever runs the
tool, like every receipt: machinery records it as stated and checks nothing of it. An unset or
empty `MACHINERY_PLATFORM` states nothing. `machinery run`, `machinery landing` and
`machinery probe` refuse a value that is not a platform before anything runs, with no file
written and exit 2:
`usage: MACHINERY_PLATFORM <reason>; write os/arch as go tool dist list prints it, such as linux/amd64 or darwin/arm64, or unset it`,
`<reason>` one of the first four of `evidence.platforms` (section 2), for example
`usage: MACHINERY_PLATFORM "macos/arm64": unknown os "macos"; ...`. It is not one of the
variables machinery sets for a run: the command inherits it from the caller, like any other
variable. Older receipts files without `platform` remain valid; their runs are on the platform
`unknown` (section 10.4).

A test emits one `receipt` line per obligation it checked, by appending to the file named by
`MACHINERY_RECEIPTS`:

- `id`: an obligation id.
- `outcome`: `pass`, `fail` or `skip`.
- `test`: the test that made the observation, required, written as `<file>` or
  `<file>::<name>`: the test file by its path or its base name, then optionally the name of the
  test in it (section 10.2).
- `effects`: for `tc` ids, the effects the test actually observed. Omitted or empty means none.
- `observed`: one short sentence, at most 300 characters, saying what was seen.
- `replay`: for `cx` ids only, what the real system did when the counterexample was replayed:
  `reproduced` or `refuted` (section 16.10).
- `source`, `granularity`, `tags`, `subtests`: only on a receipt a run adapter wrote (section
  10.3 and 10.6). A receipt a test writes with any of them is refused (section 12).

A test writes each line with a single append so that parallel tests do not interleave. When
`MACHINERY_RECEIPTS` is not set, the test emits nothing and still runs. When `MACHINERY_ONLY` is
set, a suite may run only the tests for those ids; a suite that ignores it is still correct.
The Go helper `pkg/receipt` implements all of this for Go suites (`receipt.Test` builds the
`test` of the calling file); other languages append the JSON line themselves.

A receipt is a claim made by a test. A test asserts first and emits afterwards: it emits `pass`
only after its assertions held. Section 10.2 says which receipts are read at all.

### 10.1 When evidence is valid

Evidence is bound to a commit. A receipts file is **valid for the current commit** when its header
commit is the current commit, or when its header commit is an ancestor of the current commit and
every path that differs between the two is **exempt**. The paths are those of
`git diff-tree -r --relative <receipt commit> HEAD -- .`, run in the project directory and read
as "How machinery reads git" below says: only paths inside the project directory are compared,
and a file renamed since counts by both of its paths, so a file moved into an exempt directory
from anywhere else voids the run. A copy counts by its new path only: its source did not change,
so it is no changed path, and a copy into an exempt directory keeps the run valid. A path is
exempt when it is:

- **a file of the tool**: the owed file, `design/adoption.yaml` (section 2.1),
  `design/excused.yaml` (section 2.2), a receipts file (a `.jsonl` file directly in the receipts
  directory) or a property record `<gen>/vital/*.json`; or
- **a path a glob of `evidence.exempt` matches** (section 2), unless it is a file whose change can
  change what a test checks or what a verdict is: a file under `trace.tests` or `trace.code`, a
  design source (a file the contract hash covers, section 15.4, every file of the directory
  `design.machines` and every file `import.machines.files` matches), `machinery.yaml`, or a
  build manifest. A build manifest is a file named `go.mod`, `go.sum`, `go.work`,
  `go.work.sum`, `package.json`, `npm-shrinkwrap.json`, `Makefile`, `makefile` or
  `GNUmakefile`, or whose name ends in `.lock`, `.lockb`, `-lock.json`, `-lock.yaml` or
  `.mk`, in any directory. A glob that matches such a file of the project is a config error
  (section 2); such a path that only the diff names (a file deleted since) is not exempt either.

A path that is a **submodule pointer** (a gitlink, mode `160000`) in either commit is never
exempt, whatever a glob says, also at the path of a file of the tool:
`<path> is a submodule pointer: a change of it voids earlier runs`.
machinery sees the pointer and none of the files of the submodule, and a new pointer can change
the build (a `replace` directive to the submodule, a vendored library) and what the tests read.
A glob that matches a submodule pointer, or can match a path below a submodule, is a config
error (section 2), so that no glob seems to exempt files machinery cannot see.

A run whose commit is **not an ancestor** of the current commit is never valid, even when the two
trees are the same: an amended or rebased commit is another commit, and a run of a commit outside
the history of HEAD says nothing about it. Evidence from any other commit says nothing about the
current one. The same rule binds the proof, the prediction and the verdict of a story to the
commit each was made at (section 15.6).

**How machinery reads git.** Every git command machinery runs starts in one place. It reads
with plumbing (`rev-parse`, `symbolic-ref`, `diff-tree`, `diff-index`, `ls-files`, `ls-tree`,
`cat-file`, `rev-list`, `merge-base`, `for-each-ref`, `check-ignore`, `config`), with
`git status` only as `--porcelain=v2`, and every list NUL-separated (`-z`), so no path is
quoted and a name that is not ASCII reads as it is. These are fixed on the command line, whatever
the user's, the system's or the repository's configuration says: optional locks are off (a read
never rewrites the index); `-c core.quotepath=off`, `-c core.fsmonitor=false`,
`-c diff.ignoreSubmodules=none`, `-c diff.renames=false`, `-c status.renames=false`,
`-c color.ui=never` and `-c submodule.recurse=false` are set; git's messages are in the C
locale; and every comparison passes `--ignore-submodules=none`, `--no-renames`, `--no-ext-diff`,
`--no-textconv` and `--no-color`. So a submodule pointer is compared even when
`submodule.<name>.ignore` (in `.gitmodules` or `.git/config`) or `diff.ignoreSubmodules` says to
hide it, and a submodule checked out at another commit than its pointer, or with changed or
untracked files, makes the tree dirty. No rename or copy is detected, on purpose: a renamed file
is its old path deleted and its new path added, both read, and no threshold or setting can pair
them or leave one out; a copy is its new path added, and its source, which did not change, is no
changed path. Every other setting is kept, so `safe.directory` (a repository another user owns),
`user.name`, worktrees, the ignore rules, and line-ending conversion and filters
(`core.autocrlf`, `.gitattributes`) work as they do for git: the work tree is compared as
`git status` compares it.

One kept setting hides a change: **`core.fileMode`**. machinery honours it and does not fix it,
because `true` would make every file dirty on a filesystem without executable bits, where git
sets it to `false`. Where it is `false`, git compares no executable bit between the index and
the work tree: a change of only a file's mode in the work tree is not seen as dirty, and a run
there records the tree as clean (`"dirty":false`), although a checkout of its commit has the
committed mode. A change of mode that is committed is compared as any other change. Where it is
`true`, git's default where the filesystem has executable bits, a change of a file's mode in
the work tree makes the tree dirty.

A git command that fails stops the command with one line that names the command with its
arguments, the directory it ran in, what git said, and what to do:
`git <arguments> failed in <directory>: <what git said>; the repository may be shallow or damaged: run git fsck there, and git fetch --unshallow if it is a shallow clone`
(`git <arguments> could not start in <directory>: <why>` when git cannot be started). Only the
"no" a yes-or-no query documents (`merge-base --is-ancestor`, `merge-base` of histories with no
common commit, `check-ignore`, `symbolic-ref` of a detached HEAD, `rev-parse --verify --quiet`,
`config --get` of an unset key, `rev-parse` outside a work tree) is read as an answer: no
failure is read as "nothing changed".

A property record changes on its own only when the owed file does: any other change to it comes
from a risk file, a design source or a core file, which are not exempt. Receipts are not meant to
be committed; when they are, by a broad `git add`, the evidence stays valid. The owed file is
bookkeeping about evidence, not part of the system under test, so pruning it and committing does
not invalidate the run that justified the pruning. The adoption file and the excused file change
how evidence is judged and never what a test does, and they are judged as they are at the
current commit; `machinery.yaml` is not exempt, and a change to it voids every run, whatever it
changes, an `evidence.exempt` glob or an excused entry written there included.

`verify` (section 12) and `status` (section 14) say of every run they use that was made at an
earlier commit how it reaches the current one:
`run: <file>: made at <short sha>, valid at HEAD through <n> commit(s)`, `<n>` the commits from
its commit to HEAD (`git rev-list --count <receipt commit>..HEAD`), whatever each of them changed:
the rule compares the run's commit with HEAD, not the commits between, so a commit that changes
the code and a later commit that reverts it keep the run valid and count among the `<n>`, which
are therefore not called exempt. `verify` follows that
line with one line for every glob of `evidence.exempt` in effect, in the order written,
`run: <file>: evidence.exempt "<glob>" exempted <k> path(s) changed since <short sha>`, `<k>` the
paths changed between the run's commit and HEAD that the glob matches, `0` included; a file of
the tool is counted by no glob.

The rule of section 10 for a dirty tree does not change: an uncommitted change to an exempt path
still makes the tree dirty, and a run made then records `"dirty":true`. Commit the change, and
the run of the commit before it stays valid.

**What exempt can and cannot protect.** A run is used at a later commit only when every path
changed since is a file of the tool or a path a glob of `evidence.exempt` matches. The tool
refuses a glob over what it knows can change a verdict: the tests (`trace.tests`), the code
(`trace.code`), the design sources, the configuration (`machinery.yaml`), a submodule and its
pointer, and the build manifests, which it knows by these names only: `go.mod`, `go.sum`,
`go.work`, `go.work.sum`, `package.json`, `npm-shrinkwrap.json`, `Makefile`, `makefile`,
`GNUmakefile`, and a name that ends in `.lock`, `.lockb`, `-lock.json`, `-lock.yaml` or `.mk`.
It **cannot know which other files a test reads**: fixtures, golden files, scripts, data, a file
the code embeds, a toolchain file, the manifest of another ecosystem (`pyproject.toml`,
`Cargo.toml`, `requirements.txt`). Exempting such a path keeps the runs valid although their
outcomes may change: a fixture changed so that its test fails keeps the earlier pass. A glob of
`evidence.exempt` is the project's statement that what it matches cannot change a verdict;
machinery holds it to the files above and to nothing more. `verify` prints every exempt glob in
effect with the count of paths it exempted between each run and HEAD (above), and the ratchet
reports every glob added or widened (section 11.3). Only paths inside the project directory are
compared: in a repository that holds the project in a subdirectory, a change outside that
directory never voids a run. The rule defends against a mistake (a test edited after the run, a
dependency bumped, a run copied from another branch, a rebase), not against a glob written too
wide.

### 10.2 Which receipts count

Two conditions hold before a receipt is read as proof. Neither is about what the line says; both
are about where it came from.

**The file was written by `machinery run`.** `machinery run` keeps a run ledger outside the
working tree, one entry per receipts file, at
`<git common dir>/machinery/runs/<name of the receipts file>`. An entry is one JSON line:

```json
{"v":1,"commit":"<40 hex>","worktree":".","project":".","receipts":".machinery/receipts","platform":"linux/amd64","file":"<sha256 of the finished file>","failed":{"e2e/orders.sh":["tc:ORDE-2e883d"]}}
```

The entry is written without `file` when the run starts: the commit of the run, where its
receipts directory is, and the platform its header records (section 10). Where is three names that
move with the repository, and no absolute path: `worktree`, the git directory of the work tree
relative to the git common directory, as git names it (`.` for the main work tree,
`worktrees/<name>` for a linked one); `project`, the project directory relative to the top of its
work tree, the output of `git rev-parse --show-prefix` without its trailing slash (`.` at the top); and `receipts`, the
receipts directory relative to the project. An entry **names this receipts directory** when the
three are those of the project that reads it. Reaching the repository by another path (a symlink,
another letter case on a filesystem that ignores case), moving it, or copying it with its `.git`
changes none of them: a copy holds the same ledger and judges as the original. An entry written
before these names existed (one with an absolute `dir`) cannot be compared, and it is never dropped
unseen: while its commit is valid for the current one and no file of its name is in this receipts
directory, it is a missing run of **unknown place** (below), which may be a run of another work
tree or project, named by the name of its file alone, and `machinery run` never deletes it.
`file`, the digest of the whole file with its header and its end line, and `failed`, are added
when the command has exited. `failed` holds, for each test a receipt of the finished file failed
(outcome `fail`), the test as the receipt names it (for an adapter receipt at file granularity,
its file) and the ids it failed, sorted, the tests in their order; `{}` for a run that failed
nothing. A named limit: a `cx` replay that fails its trace without the outcome `fail` is not in it. Every command that reads evidence asks the ledger before it believes a header, for
every `.jsonl` file of the receipts directory and for every entry that names this receipts
directory:
| Finding | When |
|---|---|
| `ERROR  receipts: <file>: not produced by machinery run; delete the file and run the tests through machinery run` | The file has a run header whose commit is valid for the current commit (section 10.1) and the ledger has no entry of its name. |
| `ERROR  receipts: <file>: changed after the run; delete the file and run the tests again through machinery run` | The entry has a digest and the file does not have it, whatever its header says now, or whether it still has one. Or the entry has no digest (the run never ended), its commit is valid for the current commit, and the file has an end line, no header, or a header of another commit. |
| `ERROR  receipts: <file>: recorded by machinery run and no longer present; run the tests again through machinery run` | An entry names this receipts directory by its place, its commit is valid for the current commit, and no file of that name is in the directory. |
| `ERROR  receipts: <name>: recorded by machinery run in an entry of unknown place, and not in this receipts directory; run the tests again through machinery run` | An entry without a place, its commit valid for the current commit, and no file of its name, `<name>`, in the directory. |

Nothing in a refused file counts: it is not a run, none of its receipts is read, a failure in it
included, and nothing else about it is reported. An untouched run of another commit matches its
entry and is passed over without a finding, as before. A file with no end line whose entry has
no digest, and whose header still carries the commit of the entry, is the incomplete run of
section 12. An entry that is not such a line is no entry.

A failing run does not vanish when its file is edited, cut or deleted. A file `machinery run` did
not produce and an incomplete run are refused whatever runs follow; a file the ledger bound that
is gone or changed is refused until a complete run follows it, and is then a missing run that
holds back what it may have failed until it is outweighed (below). While a file is refused, its
finding is carried everywhere a result is given: `verify`, `verify --story` and the tier gates
print the ERROR (section 15.6), `machinery status` prints a `refused` line (section 14),
`machinery proof` gives the number of refused files in place of counts (section 13), and
`machinery owed sync` prunes nothing (section 11.2). A file `machinery run` did not
produce is cleared by deleting it; a run the ledger holds is never forgotten while its commit is
valid for the current one, below.

**A missing run.** A **missing run** is an entry of the ledger that names this receipts directory,
whose commit is valid for the current commit (section 10.1), and whose receipts file is gone or no
longer matches what the entry bound: the digest of the finished file, or, for a run that never
ended, a header of the entry's commit and no end line. These are the files the findings
`changed after the run`, `recorded by machinery run and no longer present` and
`recorded by machinery run in an entry of unknown place` name. Its
verdicts are unknown, and a fail may have been removed with it. `machinery run` deletes an entry
only once its commit is no longer valid for the current one (step 2 of section 10): a commit that
can change a verdict is what removes it, and nothing else. While the ledger holds a missing run
that is not outweighed (below), `verify`, `status` and `proof` print one line:

```
ledger: <n> run(s) at a commit valid at HEAD have no receipts file that matches what machinery run recorded: <file>, ...; their verdicts are unknown, and a fail may have been removed: run the tests again at this commit through machinery run
```

`<file>` the receipts files of the missing runs not outweighed, a missing run of unknown place by
the name of its file alone, sorted, the first five and then `and <k> more`. `verify` prints it as
a warn.

A missing run that no complete run `verify` uses (section 12) follows in ledger order, the order
of the names of the receipts files, which begin with the UTC time each run started, is refused
with its finding above, as before. Once a complete run follows every missing run, they are refused
no more and hold back what they may have failed. The ledger records the commit of a run, where it
was written, its platform and, once it ended, the ids each test failed (`failed`). A missing run
with that record holds back the ids it failed, and only those: such an id that the runs used
prove is **run missing**, neither proven nor failed, while fewer runs after the missing run pass it
than it needs, a run counting only when it passes the id with every test that failed it there (the
rule of section 10.5, "Which pass counts"). A missing run without the record, an entry written
before entries held it or a run that never ended, holds back every id the runs used prove, and
after it any complete run that passes the id counts: it names no test that must pass again. It needs 1
without `evidence.settle`, the trust a fresh clone gives its first complete run, and with
`evidence.settle` what a fail needs: the value, at least 3 for an id of a critical or vital area.
Without `evidence.platforms` a pass on any platform counts. With it, a missing run
holds back its own platform: only passes on the platform its entry records count after it, and an
entry that records none holds back every listed platform, each needing its passes. An `fv` id,
which no run proves, is not held back. `verify` prints

```
ERROR  run missing: <id>: <k> of <N> passes since the last missing run: run its tests again at this commit through machinery run
```

`<k>` the fewest over the missing runs and their platforms, for one that is not owed, and the same
line as a `warn` for one that is owed; it is the only line of the id about why it is not proven.
`checked:` counts them after the settling ids, `1 run missing`; `status` counts them (section 14),
`proof` lists each as `<id> (run missing: <k> of <N> passes since the last missing run)` (section
13), `owed sync` does not prune one (section 11.2), and the story gate fails one with the line
`verify` prints (section 15.6). Running its tests again through `machinery run` is what clears it.
Deleting files clears nothing.

**Outweighed.** A missing run is **outweighed** once a complete run follows it and it holds back
no id: every id the runs used prove has after it the passing runs it needs, on its platform. That
is a resolved state, and as every resolved state of this contract (a refused file replaced by a
run, a stale owed entry pruned, the red marker of a landing that passed) it prints nothing: the
`ledger` line names only the missing runs that are not outweighed, and does not print when none
is left. The entry stays in the ledger, a few bytes, until a commit voids it. A project that
deletes its receipts directory before every run is clean again after each complete run that
passes what the earlier runs proved, without `evidence.settle`, and no line grows. With
`evidence.settle: <N>` the line stays until `<N>` such runs follow.

**What the ledger sees, and what it does not.** The ledger is in the git directory,
`<git common dir>/machinery/runs`, and not in the receipts directory: removing the receipts
directory, `.machinery` included, leaves every entry, and each of its runs valid at HEAD is
missing. A fresh clone and a CI machine have no ledger and no receipts: nothing is proven there
and nothing is missing, as before. **A named limit: what removes an entry with its file is not
seen.** Deleting `<git common dir>/machinery` together with the receipts, deleting an entry by
hand, or judging in another clone leaves the state of a fresh clone, and no line says that a run
was there.

- The entry goes by the name of the file, so a copy of a real run under another name has no
  entry. `machinery run` deletes an entry that names its receipts directory once the entry's
  commit is no longer valid for the current one (step 2 of section 10), and no sooner.
- The ledger is shared by the worktrees of a repository and is in none of them: it is never
  dirty, never committed and never cloned (a copy of the repository with its `.git` holds it). An
  entry of another worktree or project names another receipts directory and is never reported as
  gone here. Evidence is produced in the repository
  where it is judged.
- Everything that appends receipts finishes before the command exits. A process that outlives
  the command and appends later changes the file after the run.

**The test names a test file that claims the id.** The `test` of a receipt is `<file>` or
`<file>::<name>`, where `<name>` is free text (the test function, a case). `<file>` is:

1. the project-relative path of a file matched by `trace.tests` (`e2e/orders.sh`,
   `e2e/order_test.go::TestOrder/ORDE-2e883d`); or
2. a base name that exactly one file matched by `trace.tests` has (`orders.sh`,
   `order_test.go::TestOrder`).

That file must be under the e2e roots, have no `test-double` finding, and statically claim the
receipt's id by a `machinery:verifies` tag, a `verifies` marker or a `scenarios` marker, read and
resolved exactly as stage `trace` reads them (sections 8 and 8.1), `*` patterns included. The
text of the test files is not searched for the test's name. Otherwise the finding is
`ERROR  receipt: <id>: <test> does not claim it; <what to do>`, once per id and test, where
`<what to do>` is one of:

| `<what to do>` | When |
|---|---|
| `trace.tests is not set: list the test files there in machinery.yaml` | The project has no `trace.tests`. |
| `no file under trace.tests is named <file>: write test as <path of the test file> or <path>::<name>` | `<file>` is neither such a path nor such a base name. |
| `<n> files under trace.tests are named <file>: write the path in test` | Several test files have that base name. |
| `add machinery:verifies <id> to <path>, or emit the receipt from the test that claims it` | The file is found and does not claim the id. |

Such a receipt cannot prove. A `pass` among them is not used, so it proves nothing and prunes
nothing; a replay `pass` that would prove its `cx` id is not used either. What it reports
against the system is kept: a `fail` still fails its obligation, and a replay that fails its
trace is still reported, in `verify`, in the tier gates, in `proof` and in `status`, exactly as
if the test claimed the id, and the ERROR above is printed as well. A receipt whose id is not an
obligation gets the finding section 12 has for it instead.

If the receipt's test resolves to a file with a `test-double` finding (section 9.4), none of its
receipts for known obligations are used, whatever their verdict. In place of the per-id receipt
finding above, `verify` prints one line per such file, sorted by path, counting distinct ids
whose receipts were ignored:
`ERROR  receipt test-double: <file>: ignored receipts for <n> id(s); the file uses a test double: remove the double or emit the receipts from a test that runs against the real dependency (docs/formats.md section 9.4)`.

**What this defends against, and what it does not.** It defends against mistakes and casual
edits:

- a receipts file written or pasted by hand, or copied from another run or another project;
- a receipt added, removed or reworded after the run, a header edited to another commit or to
  `"dirty":false`, an end line added to a run that never finished;
- a `pass` emitted for an id that the file of its test does not say it verifies: a mistyped id,
  a helper that emits for every id it is given, an emitter left behind when the claim moved, a
  test name that points at no test file.

It does not defend against a party who can run commands as the tool:

- Whoever can run `machinery run` can run a command that appends any line to
  `MACHINERY_RECEIPTS`, and the ledger binds that file like any other. The ledger says that
  machinery ran a command and that the file is what the command left. It does not say that the
  command ran tests, that the test a receipt names ran, or that its assertions held.
- Deleting the file of a failing run does not forget it: it is a missing run, which the `ledger`
  line names until a commit voids it and which holds back the ids it failed, or every id when its
  entry has no record of them (an old entry or a run that never ended), until runs after it pass
  each (above). With the default of 1, one such passing run after the deletion proves the id
  again, as the first run of a fresh clone does, and once every held id has passed again the run
  is outweighed and the line goes. Deleting the entry too forgets the run.
- Whoever can write the git directory can write a ledger entry. The digest is not secret and
  nothing is signed.
- The claim rule compares two things the emitter chooses: the file name in `test` and the
  claims in that file. A line that names any test file claiming the id passes it, whether or not
  that file emitted the line, and the party who writes the receipts usually writes the test
  files too.

A receipt therefore stays what section 10 says: a claim made by a test. What checks the tests
themselves is the probe (section 20), the verifier's fresh context (section 15.6) and a reader
of the test file; the claim rule tells that reader which file to open.

### 10.3 Evidence from an existing Go suite: the adapter `go-test-json`

A project that already has a Go suite whose tests say in comments which ids they verify can
have its passing tests credited without changing one of them:

```
machinery run --adapter go-test-json [--stack "<description>"] -- go test [flags] [packages]
```

The run is a run of section 10 in every respect: the same file, the same header and end line,
the same ledger entry (section 10.2), the same environment for the command, the same exit code.
Two things differ. machinery reads the event stream of `go test -json` from the command's
standard output, and after the command has exited it writes receipts itself, before the end
line. A test that appends receipts of its own to `MACHINERY_RECEIPTS` during such a run keeps
doing so, and both kinds are in the file.
The adapter writes receipts only for claims under the e2e roots, by path or marker
(sections 8 and 9.4). A test that emits a receipt supplies the `test` name (section 10.2).

**What the adapter defends against, and what it does not.** Adapter evidence is exactly as
trustworthy as the project's test code and the command that ran it, the same as a receipt a test
emits itself: a test can emit a `pass` without checking anything (section 10.2), and a test the
adapter credits can pass without checking anything. The adapter defends against mistakes and
accidents: a pass replayed from a stale cache, a function of the same name in another file, a
claiming file the run did not build, a run in the wrong directory or of the wrong module, a fail
that would go unnoticed (a test that fails, hangs, exits or crashes, a subtest that skipped or
was filtered out, a stream cut short). It does not defend against a party who adds decoy code or decoy modules
to the project, or who controls the environment of the run (the `go` it finds, the variables of
`go`, the toolchain, the machine). What such a party plants is the business of review, of the
ratchet (section 11.3), and of the rule that by default an id of a critical or vital area never
accepts adapter evidence (below). The rules of this section are aimed at mistakes, and a party
who plants content can get around them; what a run used is recorded in its header so that a
reader sees it.

**What adapter evidence is, and what it is not.** An adapter receipt says that a test which
names the id passed in this run. It does not say that the test checked the id. A receipt a test
emits follows that test's own assertions about that id (section 10); an adapter receipt follows
only the verdict of `go test` on a function whose file, or whose own comment, carries the id.
A marker above a test that asserts something else, a marker at the top of a file whose tests
have drifted away from it, and a test that asserts nothing all yield a `pass`. That is why
adapter evidence is counted as a class of its own wherever a result is given (sections 12, 13
and 14), why its granularity is recorded, and why by default it never satisfies an id of a
critical or vital area.

**The command: direct mode is deliberately narrow.** The adapter attributes a verdict by the
directories of the project's module as they are on disk ("Whose verdict", below), so direct mode
accepts only a short list of flags and relative patterns, in a layout of modules it can read
("The layout of the modules", below), for a test binary built for the machine that runs it. The
list keeps a habit or a slip (`-C`, `-modfile`, `-exec`, an import path) from crediting other
files; it is no fence against a party who controls the environment (above). Every suite the list
refuses runs through `--streams` (below), which trusts the wrapper and its entries of
`evidence.adapter.sources` instead.

The command must be `go test`: `go`, found on `PATH`, or a path whose base name is `go`, then
`test`. A `go` that is a file inside the project, by the path the command names or the one
found on `PATH`, links not followed, is refused. Then
only these words, flags with one dash or two, a flag that takes a value as one word
(`-run=X`) or two (`-run X`):

- the flags `-run`, `-skip`, `-tags`, `-race`, `-count`, `-timeout`, `-v`, `-json`, `-p`,
  `-parallel`, `-short`, `-failfast`, `-shuffle`, `-cpu`, `-cover`, `-coverprofile`,
  `-covermode` and `-coverpkg`, and the spellings `-test.run`, `-test.skip`, `-test.count`,
  `-test.timeout`, `-test.v`, `-test.parallel`, `-test.short`, `-test.failfast`,
  `-test.shuffle`, `-test.cpu` and `-test.coverprofile`;
- package patterns relative to the project root, where the command runs: `.`, or a word that
  begins with `./` and has no `..` element (`./...`, `./e2e/suite`);
- `-args`, as the last word: nothing may follow it.

A `-run` or `-skip` value (any spelling) that contains `/` selects subtests, and a parent
whose subtests a filter left out passes with nothing checked: it is refused too, printed as
`-<flag>=<value>` on the command line and as written in `GOFLAGS`, with the message of every
other refused word. Every other word is refused: another flag (`-C`, `-exec`, `-mod`, `-modfile`, `-overlay`,
`-vet` and the rest), an absolute pattern, a module or import path (`example.test/shop/...`,
`all`), a file name that does not begin with `./`, a word after `-args`. The environment is
held to the same rules, as `go env` reads it in the project root (the variables and the go
environment file): every word of `GOFLAGS` must be on the list above (`-json=false` there is
harmless: the `-json` of the command overrides it), `GOMOD` must be the `go.mod` of the
project root, and `GOOS` and `GOARCH` must be `GOHOSTOS` and `GOHOSTARCH`: `go` runs a test
binary built for another system through a program `go_<GOOS>_<GOARCH>_exec` it finds on `PATH`,
and what that program prints is not `go test`. A workspace in effect (`GOWORK`: a file the
variable names, or the `go.work` of the project root or of a directory above it) must use the
modules of the claiming files ("The layout of the modules", below). Then:

- `-json` is added when it is absent, right after `test`.
- `-count=1` is added when no count is given, after `-json`, so that `go test` never answers
  from its cache. Every spelling that sets another count is refused: `-count` and `-test.count`,
  each as one word or two, and the same words in `GOFLAGS`. With `--streams`, `GOFLAGS` is read
  from the environment of machinery; it is all machinery can see of the count, and a count
  other than 1 or an `-overlay` there is refused too.
- `-tags` gives the tags recorded in the receipts, in the order written (separated by commas or
  spaces); without the flag they are read from a `-tags=` word of `GOFLAGS`. They are a record
  of the command and decide nothing: `-race`, `GOOS` and the like set tags of their own, which
  are not recorded, and no build constraint is ever evaluated ("Whose verdict", below). With
  `--streams` the tags are not known (below).

The header records the command as it ran, `-json` and `-count=1` included,
`"adapter":"go-test-json"` and, in direct mode, what `go env` gave in the project root right
before the run:

```json
"environment":{"go_version":"go1.27.5","go_binary":"/usr/local/go/bin/go","GOFLAGS":"","GOWORK":"","GOOS":"linux","GOARCH":"amd64","go_mod_sha256":"<64 hex>","go_work_sha256":""}
```

`go_version` is `GOVERSION`; `go_binary` is the `go` of the command, as found on `PATH` or as
written (from the project root), links not followed; `GOFLAGS`, `GOWORK`, `GOOS` and `GOARCH`
are what `go env` gave; `go_mod_sha256` is the SHA-256 of the file `GOMOD` names and
`go_work_sha256` that of the file `GOWORK` names, `""` when there is none. It is a record and
decides nothing: two runs at the same commit in different environments are both evidence, and
the difference is no finding. `verify` and `proof` print it, one line per adapter run they use
(sections 12 and 13):
`adapter environment: <file>: <go_version> <go_binary>, GOOS/GOARCH <GOOS>/<GOARCH>, GOFLAGS "<GOFLAGS>", GOWORK "<GOWORK>", go.mod <hex>, go.work <hex>`,
where `<hex>` is the first 12 characters of the digest and `go.work none` stands for a run
without a workspace. A run through `--streams` records no environment, since machinery did not
run `go`; its line is `adapter environment: <file>: not recorded: the command ran through --streams`.

**The layout of the modules.** Direct mode attributes a verdict by import path, so before
anything runs it reads the `go.mod` files of the project and the workspace in effect, as files,
and refuses two layouts under which `go` builds a package of a project's import path from
files the adapter does not attribute it to:

- a module path declared by two `go.mod` files of the project:
  `module <path> is declared by <a> and <b>: give each module its own path, or move the copy under a testdata directory`,
  the files sorted (`<a>, <b> and <c>` for three). Only the `go.mod` files git tracks in the
  project count, and none whose path has an element `testdata` or `vendor`: a fixture module,
  a vendored copy or a module cache kept in the project (untracked) is no module of the project;
- a workspace that does not use the module of every claiming file:
  `<workspace> does not use the module of <file> (<go.mod>): add the module to the workspace, or set GOWORK=off`,
  naming the module by its `go.mod` and by the first claiming file it holds. A claiming file is
  a `_test.go` file under `trace.tests` that claims an id of kind `inv`, `sc`, `fm` or `ck`;
  its module is the directory of the nearest `go.mod` at or above it; a workspace uses it when
  one of its `use` directives, read from the directory of the workspace file, names that
  directory. The workspace is the one in effect (`go env GOWORK`; none with `GOWORK=off`), and
  it is read only when it is a file git tracks in the project, outside `testdata` and
  `vendor`; `<workspace>` is its project-relative path.

A run in direct mode is refused for the first of them, module paths and files in sorted order
(the table below), whatever the project configures. Stage `trace` reports every one, from the
files alone, only for a project that configures `evidence.adapter` (section 8); a project
without that block sees nothing of these rules there. In stage `trace` the workspace is the
file the variable `GOWORK` names, or else the `go.work` of the project root, under the same
conditions, and none when `GOWORK` is `off`. With `--streams` the run does not read them: the
entries of `evidence.adapter.sources` decide which files a package has. A decoy that git does
not track makes the tree dirty (section 10), and its run counts only with `--allow-dirty`;
one that git ignores is planted content (the threat model, above).

machinery prints the `Output` text of every event on its standard output, and a line of the
stream that is no event as it is.

Refusals, each `usage: <message>` with exit 2, before anything runs and with no file written,
checked in the order of the table and the words of the command in the order written. With
`--streams` the command and `go env` are not read: there only the rows on `GOFLAGS` that say so,
`--streams` alone, `trace.tests` and the entries of `evidence.adapter.sources` apply. Each says
what to do:

| Message | When |
|---|---|
| `--adapter: unknown adapter "<name>": write --adapter go-test-json or --adapter junit-xml` | Another name. |
| `--adapter go-test-json: the command must be go test, got <first two words>: run go test itself, or add --streams and have the command leave its go test -json output in MACHINERY_GO_TEST_JSON` | The command is not `go test`: a wrapper cannot be given `-json` and its output is not known to be the event stream. |
| `--adapter go-test-json: <path>: a go inside the project is not accepted by the adapter in direct mode; run the command through --streams` | The `go` of the command is a file inside the project. |
| `--adapter go-test-json: -count=<value> is refused: write -count=1` | A count other than 1 on the command line; the flag is printed as it was written (`-test.count=<value>`). |
| `--adapter go-test-json: -json=false is refused: the adapter reads the event stream; leave it out` | `-json` switched off. |
| `--adapter go-test-json: <word>: not accepted by the adapter in direct mode; run the command through --streams` | A word of the command outside the list above, as written. |
| `--adapter go-test-json: go env failed (<first line it printed>): the adapter reads GOFLAGS, GOMOD and GOWORK from it; fix the environment of go, or run the command through --streams` | `go env` cannot answer. |
| `--adapter go-test-json: GOFLAGS has -count=<value>, which is refused: take it out of GOFLAGS` | A count other than 1 in `GOFLAGS`, with or without `--streams`. |
| `--adapter go-test-json: GOFLAGS has -overlay, which is refused: take it out of GOFLAGS` | With `--streams`, `-overlay` in `GOFLAGS`. |
| `--adapter go-test-json: <word> in GOFLAGS: not accepted by the adapter in direct mode; run the command through --streams` | A word of `GOFLAGS` outside the list, a count other than 1 excepted (above). |
| `--adapter go-test-json: go env GOMOD is "<value>", not the go.mod of the project root: run the command through --streams` | Another module, or none. |
| `--adapter go-test-json: go env GOOS/GOARCH is <GOOS>/<GOARCH>, not the host's <GOHOSTOS>/<GOHOSTARCH>: go would run the test binary through go_<GOOS>_<GOARCH>_exec; unset GOOS and GOARCH, or run the command through --streams` | A test binary built for another system. |
| `--adapter go-test-json: MACHINERY_PLATFORM states <platform>, and go env GOOS/GOARCH is <GOOS>/<GOARCH>: in direct mode machinery runs go test here, for that platform; unset MACHINERY_PLATFORM, or run the command through --streams` | A stated platform (section 10) other than the one `go test` builds for in direct mode. |
| `--streams needs --adapter go-test-json: add it before --streams` | `--streams` alone. |
| `--adapter go-test-json: trace.tests is not set: the adapter joins the run to the claims of the test files; list them in machinery.yaml` | No `trace.tests`. |
| `--adapter go-test-json: evidence.adapter.sources: entry <n> (package <glob>) matches <import path>, the package of <directory>: entries are read only with --streams; remove the entry, or run the suite through --streams` | Without `--streams`, an entry whose `package` matches the import path of a directory that holds files under `trace.tests` ("Whose verdict", below). The first such entry, and for it the first such import path in sorted order. An entry with `dir: true` is named `entry <n> (package <pattern>, dir: true)` here and below, and its pattern is matched as `go` matches one. |
| `--adapter go-test-json: module <path> is declared by <a> and <b>: give each module its own path, or move the copy under a testdata directory` | Without `--streams`, a module path declared twice (above). |
| `--adapter go-test-json: <workspace> does not use the module of <file> (<go.mod>): add the module to the workspace, or set GOWORK=off` | Without `--streams`, a workspace that leaves out the module of a claiming file (above). |
| `--adapter go-test-json: evidence.adapter.sources: entry <n> (package <glob>): files <globs> match no Go file under trace.tests (a file whose name ends in .go): correct the globs, or list the files in trace.tests` | With `--streams`, an entry with `files` that maps onto nothing; `<globs>` as written, separated by `, `. |
| `--adapter go-test-json: evidence.adapter.sources: entry <n> (package <pattern>, dir: true): the pattern matches the import path of no directory that holds a _test.go file under trace.tests: correct the pattern, or list the files in trace.tests` | With `--streams`, an entry with `dir: true` that maps onto nothing. |

**Cached results never count.** Without `-count=1`, `go test` may
answer for a package from its cache and replay the events of an earlier run. machinery adds the
flag to a command it runs itself; it cannot add it to the `go test` a wrapper starts
(`--streams`, below), and there this rule is the whole protection. `go test` marks a cached
answer in the stream: a package-level `output` event (one with no `Test`) whose text begins
with `ok` and has the field `(cached)`, `ok  \t<package>\t(cached)`. In a run of a package
that has that mark (a stream may hold several runs of one package, "A package that failed",
below), no pass of the package is read: a replayed pass checked nothing in this run, it counts
for nothing, and the summary names the package. Its fails and skips are read like those of any
run. Each run is judged on its own: a package answered from the cache in one run and run in
another, of the same stream or of another, has the verdicts of the run that ran it, and no
verdict of any run is dropped because the package was cached somewhere else.

**A package that failed.** A stream holds one run of a package for each package-level end event
of the package (an event with no `Test` whose action is `pass`, `fail` or `skip`), as when
a wrapper appends the output of two `go test -json` commands to one file: the events of the
package up to and including its first end event are its first run, the events after that up to
and including the next end event its second, and so on. `go test -json` and `go tool test2json`
begin each run of a package with a package-level `start` event; a `start` event of a package
whose current run in the stream has events and no end event yet (a run that was killed and then
started again, two runs of the package writing into one file at the same time) leaves the run
incomplete (below), since the events of the two runs can no longer be told apart. A stream
without `start` events (lines typed by hand) is split at its end events alone. Each run is judged by the rules of this
section exactly as the runs of several streams are ("One package in several runs", below), so
a fail, a crash or a missing verdict in any run of the package is a fail of the function,
whatever another run gave it. A package fails in a run when the run's end event is `fail`: a
test failed, the test binary did not finish (a `-timeout`, `os.Exit` or `log.Fatal`, a panic
in any goroutine, a crash), or the package did not build. What it fails:

- in that run, a test function of the package that has more `run` events than verdicts failed,
  started and given no verdict: whatever stopped the binary stopped it, also when it has a
  verdict from an earlier iteration of the same run (`-count=2`, `-cpu 1,2`) or from another
  run (its verdicts differ, "Which verdict", below). Its receipt says
  `started, no verdict; the package failed`;
- a test function with no `run` event in a run where a test function of the package has one
  was not selected (`-run`, `-skip`) or not reached (the binary stopped before it started
  it): it did not run in that run, and that run gives it nothing, as it gives nothing to a
  function of a file the build left out. One failing test under a `-run` filter fails that
  test and no function the filter left out;
- when no test function of the package has a `run` event in that run, the package did not run
  its tests: it did not build, or `TestMain` stopped before `m.Run`. Then every test function
  of a candidate file under `trace.tests` of the package ("Whose verdict", below) failed,
  whatever another run gave it, a function of a file the build left out included (machinery
  never decides which files were built): a false fail rather than a lost one. Its receipt
  says `the package did not run its tests`;
- no pass of the package counts, in any run of it: the failure may be that of a function that
  passed (a goroutine it left running, a check of `TestMain` after `m.Run`), so in a package
  that did not end with pass a `pass` event counts for nothing, while a `fail` or a `skip`
  is read as it is. A function that passed there gets no receipt from this run, and a pass of
  an earlier run at the same commit still counts for it; every function the run read as failed
  has a `fail` receipt, and a fail of any run fails its id, whatever an earlier run passed
  (section 12).

A stream in which a package has events and no package-level end event (`go test` was killed,
the stream was cut short), or events after its last one with no end event of their own (a
second run of the package cut short), is no complete run: machinery writes no receipt and no
end line and exits with the command's exit code, or 1 when that was 0. It prints
`machinery: run: go test -json: package <import path> has no end event; the run is left incomplete: find what stopped go test, delete <receipts> and run again`,
and with `--streams` `machinery: run: stream <file>: package <import path> has no end event; the run is left incomplete: fix what writes the stream, delete <receipts> and run again`,
where `<receipts>` is the receipts file of the run by its project-relative path; for events
after the last end event the message says `has events after its last end event` instead of
`has no end event`. A `start` event before the end of the run it would interrupt is read where
it stands, before the lines after it, and only with `--streams` (one `go test -json` run gives
each package one `start` event):
`machinery: run: stream <file>: line <n>: package <import path> starts again before its run ended; the run is left incomplete: find what stopped go test or give each go test run a file of its own, delete <receipts> and run again`.
`verify` reports the file as an incomplete run (section 12). So within
the threat model no fail is lost: a failed function, a function a failure stopped after it
started (in any iteration of the run) and the claims of a package that did not run its tests
all write fails, in whichever run of the package they happened; a function a filter left out or a failure never reached writes nothing and
keeps its id without evidence from that run, while no pass of the package counts; and a stream
that does not say how its packages ended, or that mixes two runs of one, counts for nothing. A fail of any run,
of any stream and of any package writes a fail receipt for every id its function's claims name
("Which receipt", below). With `--streams` a fail needs no package: it goes by name to every
file of `evidence.adapter.sources` that defines a test function of its name, also a fail in
events that name no package ("A fail goes by name", below).

**Test functions.** The adapter counts as a test function every top-level function without a
receiver whose name begins with `Test` and that has exactly one parameter, whatever its type is
written as: `*testing.T`, `*T` through an alias or a dot import of `testing`, or anything else.
That is more than `go test` runs, on purpose: it also counts `Testfoo`, which `go` does not run,
and signatures `go` refuses. A function with no parameter or with two (`TestdataDir()`,
`TestdataJoin(dir, name string)`) is none. It is what makes a name ambiguous ("Whose
verdict", below) and what a claim of a whole file waits for ("Whose claim"). The one exception
is a `TestMain` whose parameter is written as a pointer to a type named `M` (`*testing.M`,
`*M`): it is the test main. A `TestMain` with another parameter, `TestMain(t *testing.T)`
for one, is a test function, and `go test` runs it as a test. Benchmarks, fuzz tests and
examples are not test functions. Files are parsed as Go source and never compiled, and their build
constraints are never evaluated: a file left out of the build is read like any other, and
machinery never decides which files a run built (below). It only notes whether a file carries
one, for the rule of a file with no test function (below).

**Whose claim.** The claims of a file under `trace.tests` are read exactly as stage `trace`
reads them (sections 8 and 8.1). Each is attributed:

- a tag or marker on a line of the comment directly above a test function (its doc comment: the
  comment group that ends on the line before `func`) belongs to that function. The receipt has
  `granularity: function`;
- a tag or marker on a line of the comment directly above a fuzz test, a benchmark or an example
  (a top-level function without a receiver named `Fuzz`, `Benchmark` or `Example`, or one of
  them followed by a character that is not a lower-case letter, as `go test` names them)
  belongs to that function, which the adapter does not judge. The claim gives no receipt and is
  counted neither as `claimed, not run` nor as `claimed, verdict not counted`; the summary
  names it once if its file is a candidate of a package seen in the run,
  `adapter: <file>: <id>: the adapter does not judge <function>; put the marker above a Test function or at file level`.
  It never falls back to the file: a test function of the file that passed says nothing of a
  fuzz test whose seeds were skipped or not selected, or of a benchmark, which direct mode never
  runs. For the rule of every claimant (below) such a claim makes its file a claimant of the
  id, and this marker brings the file no verdict;
- a tag or marker anywhere else in the file belongs to every test function of the file: above no
  function, or in the comment directly above any other function (a helper, a method,
  `TestMain`), which is read as text of its file and never as a claim of that function. The
  receipt has `granularity: file`, and it needs a verdict of every one of them ("Which receipt",
  below): a function of the file that has none in the run, because it was not built, not
  selected or not reached, leaves the id without a receipt, unless its package did not run its
  tests or a failure stopped it after it started (above). A file with such a claim and no test
  function of its own is judged by its set (below).

**A file with no test function: judged by its set.** A helper staged with a set of tests, or a
`_test.go` file of helpers, claims ids for the tests it serves and has no test function of its
own. When such a file (one the adapter reads, that parses, with a claim of the whole file, and
that carries no build constraint) is a candidate of a package the run saw ("Whose verdict",
below), the functions its claims belong to are **its set**: for every such package, every test function defined in that package's candidate
files, each judged by its verdict in that package and by the state of its own file (a fail that
went to the file by name or from another package included). The table of "Which receipt" applies
to them as to the functions of a file, but for a skip: the file gets a `pass` only when, in this
one run, every test function of the set passed and the package ended every run of it with
`pass`; a `fail` when one of them failed, a function that claims nothing included (a false fail
rather than a lost one), whether or not the set ran in full; a `skip` when every one of them has
a verdict in that package, none failed and one skipped; and nothing when one of them has no
verdict in that package (a `-run` or `-skip` filter, a build constraint that left a file out, a
binary stopped before it) and none failed, even when another one skipped (where the functions of
a file give a `skip`). So a set that did not run in full never credits the file and never gives
it a `skip`. A candidate that does not parse leaves the set ambiguous, and a
candidate outside `trace.tests`, whose verdicts count nothing, leaves it without a pass. A
package whose candidate files have no test function gives the file no set. The receipt names
the file at `granularity: file`, and its `observed` says so:
`go test: all <n> test function(s) of its set passed (package <import path>)`
(`packages <a>, <b>` for several), and `go test: <functions> of its set failed` (`skipped`,
`: started, no verdict; the package failed`, `: started, no verdict, in events that name no package`,
`: the package did not run its tests`). The end line
of the run says of every such file whether its set passed, skipped, failed or did not run in full
(below). A file with no test function that is
a candidate of no package of a run, or only of packages with no test function, is judged by no
set in that run.

A file **carries a build constraint** when a line before its package clause is a `//go:build` or
`// +build` line, whatever its expression, or when its name alone keeps it out of some builds:
a `_GOOS`, `_GOARCH` or `_GOOS_GOARCH` suffix before `_test.go` or `.go`, by the lists of
known systems of `go/build` (`helper_windows_test.go`, `wire_arm64.go`,
`helper_linux_amd64_test.go`), or a name that begins with `_` or `.`, which go never builds, or
when it imports `C` (cgo), however the path is written (`"C"` or `` `C` ``, alone or in a grouped
import), which go leaves out of a build with cgo off. Such a file with no test function is
judged by no set, in any run and whatever the run's system or tags: `go test` may not have built
it, and the pass of its set says nothing of a file outside the build. It stays a
claimant the adapter cannot judge ("A file the adapter cannot judge", below).

**Which verdict.** The verdict of a function is its `pass`, `fail` or `skip` event, read with
those of its subtests (a `Test` that begins with the function's name and a `/`, at any depth)
in the same run of its package: the function failed when it or a subtest failed, it was skipped when it or
a subtest was skipped, and it passed only when it passed and no subtest of it failed or was
skipped. `go test` passes a parent whose subtests all skipped; for the adapter that parent is a
skip, as one whose own body calls `t.Skip` is. A filter that leaves subtests out is refused in
direct mode (above); with `--streams` the command is not read, and a parent whose subtests the
wrapper's filter left out reads as a pass. A function with no verdict did not run, whatever
other events name it, except one that started and gave no verdict in a run where its package
failed (more `run` events than verdicts there) and every function of a package that did not
run its tests (above). A pass of a package answered
from the cache is not read (above). A
function with several verdicts that are not all the same failed, whichever they are: in one
run, across the runs of one stream or of several ("A package that failed", above, and
`--streams`, below), or for one file whose function ran in several packages. The summary names it:
`adapter: <import path>.<function>: <verdict>, <verdict>: verdicts differ, read as fail`, each
verdict followed by ` in <file>` when it comes from a stream file, and
`adapter: <file>::<function>: <verdict> in package <import path>, <verdict> in package <import path>: verdicts differ, read as fail`
for one file in several packages. With equal verdicts in several packages, the function has the
worst of what each gives it, in the order of the table below.

**Whose verdict.** The stream names a package and a function, never a file, and it does not say
which files were built. machinery does not try to find out: build constraints, tags, `-race`
and `go list` play no part. A verdict goes to a file only when no other file could have given
it.

1. **The candidates of a package.** Without `--streams` they are the `_test.go` files under
   `trace.tests` in the package's own directory. The import path of a directory is the module
   path of the nearest `go.mod` at or above it (its `module` line), followed by the path of the
   directory below that `go.mod`. That is how `go` reads it for a command of direct mode in a
   layout of modules the rules above accept; nothing more is checked (the threat model, above).
   A package whose import path is not that of a
   directory holding files under `trace.tests` has no candidate. `evidence.adapter.sources` is
   not read in this mode, and an entry whose `package` matches the import path of such a
   directory is refused (above), so that no entry seems to narrow or widen what it cannot. With
   `--streams` the candidates of a package are only the files the entries of
   `evidence.adapter.sources` map to that package (section 2), under `trace.tests` or not:
   - an entry with `files` whose `package` glob matches the package maps to it the files its
     `files` globs match in the project whose name ends in `.go`. When the `package` glob has a
     wildcard (`*`, `?`, `[` or `{`) and some of those files are in the package's own
     directory (the directory whose import path, by the rule above, is the package), it maps to
     the package only those: one entry over many directories does not make every file a
     candidate of every package. A package whose own directory holds none of them, a package
     built from copies staged elsewhere, gets every one. An entry whose `package` has no
     wildcard names one package and maps every file to it. This mapping is what a pass
     needs; a fail goes further ("A fail goes by name", below);
   - an entry with `dir: true` whose pattern matches the package (`...` matches any string,
     slashes included, and `x/...` matches `x` too) maps to it the `_test.go` files under
     `trace.tests` in the package's own directory, the candidates direct mode gives it; the
     other Go files of that directory could have given a verdict all the same (item 2).

   A package that no entry matches has no candidate, also one tested in its own directory. A
   Go file (a name that ends in `.go`) that an entry with `files` names under `trace.tests` is
   a test source whatever the rest of its name: a project may keep test sources that are not
   named `*_test.go` (under a `testdata` directory, say) and copy them into place before
   `go test`. Its claims, its test functions
   and the names it defines are read exactly as those of a `_test.go` file, for every rule of
   this section. Without `--streams` only `_test.go` files are read.
2. **The files that could have given the verdict** are the candidates and every other Go file of
   a directory that holds a candidate, test file or not, whatever its build constraints. All of
   them are parsed; a file that does not parse may define any name.
3. Of those, when exactly one defines the function as a test function, the verdict is that
   file's, and it counts when that file is a candidate under `trace.tests`. When two or more
   define it, or a file that does not parse is among them, the name is **ambiguous**: a pass or a
   skip counts for none of them, a fail fails each of them that is under `trace.tests`, and the
   summary names the function, the files and what to do. When no file defines it, or only a
   file that is not a candidate under `trace.tests`, the verdict is in no file under
   `trace.tests`: it is counted in the summary, with its package, and used for nothing. With
   `--streams` a fail then still goes by name (below), and is counted there only when that
   finds no file either.

So a test function of the same name in another file of the directory, under any build
constraint and whatever its parameter is written as, never lends its pass to the file that
claims: a claiming file the run did not build has no verdict of
its own, and its claims either meet a function that did not run or an ambiguous name. Renaming
one of the two functions is what makes the claim count. An entry of `evidence.adapter.sources`
is the project's statement that the package is built from its files and from no Go file outside
their directories; machinery cannot check that, and a same-named function copied into the
package from another directory is not seen.

**A fail goes by name (`--streams`).** A pass needs a package and the exact mapping above. A
fail needs neither: it is matched by the name of its function, so that it never falls through
the mapping (a copy staged into a directory that holds files of a wildcard entry, or into a
package that no entry matches, would otherwise lose it) and never waits for the name of a
package (a test binary run under `go tool test2json` without `-p`, whose events name none).
A function read as failed anywhere in the run fails in every file under `trace.tests` that an
entry names and that defines a test function of that name: a Go file the `files` of an entry
match, or a `_test.go` file of a directory whose import path the pattern of an entry with
`dir: true` matches. Read as failed means, in a package whether or not an entry maps it, a
`fail` event (its own or a subtest's), verdicts that differ, or a `run` event with no verdict
in a run where its package failed; and in the events of a stream that name no package, a `fail`
event (its own or a subtest's), or more `run` events for the function than verdicts of it
(`pass`, `fail` or `skip`), counted over the whole stream. Those events are not split into
runs, and how a run of them ended is not asked: the counts add up over the runs a file holds,
so a run cut short after it started the function is not hidden by a later run in the same file
that passes it, and nothing of them leaves the run incomplete. The name then gets no pass from any package
in that `machinery run`, and every id that a function of that name claims in those files gets a `fail` receipt
("Which receipt", below). A package that did not run its tests fails the candidates of that
package only (above). When the fail reaches a file the mapping did not give it to, the summary
names the function:
`adapter: <function>: failed in <where>, so read as failed in <files>: a fail goes by name to every file of evidence.adapter.sources that defines it; rename one of the functions if they are unrelated`,
where `<where>` is `package(s) <import paths>`, `events that name no package`, or the two
joined by ` and in `.
This can give a false fail: two unrelated staged sets that share the name of a test fail
together when one of them fails. Renaming one of the two functions is the remedy.

**Which receipt.** For every obligation id of kind `inv`, `sc`, `fm` or `ck` that a test file
claims, and for each attribution of it (a function, or a file), the adapter looks at the
functions the claim belongs to, in this order:

| The functions | The adapter writes |
|---|---|
| One of them failed, an ambiguous name, a function a package failure read as failed and, with `--streams`, one whose name failed elsewhere in the run (in another package, or in events that name no package) included. | A `fail` receipt. |
| One of them has an ambiguous name. | Nothing. |
| One of them was skipped. | A `skip` receipt. |
| One of them did not run. | Nothing: the id stays without evidence. |
| One of them passed only in runs that answered its package from the cache, or its package failed in a run. | Nothing. |
| Every one passed, and each package ended every run of it with a package-level `pass` event. | A `pass` receipt. |

A claim of a whole file that has no test function and no set in the run, and a claim in a file
that does not parse, give no receipt, and the file is named in the summary. Each is still a claimant of the ids it
claims, as is the file of a claim above a function the adapter does not judge ("Every claimant", below). The policy of the project (below) is not applied here: the receipt records what
happened, and `verify` decides what it proves.

An adapter receipt is a receipt line with three more keys:

```json
{"v":1,"type":"receipt","id":"inv:paid-before-shipped","outcome":"pass","test":"e2e/suite/order_test.go::TestShipNeedsPayment","observed":"go test: TestShipNeedsPayment passed","source":"adapter","granularity":"function","tags":["faults"]}
{"v":1,"type":"receipt","id":"sc:customer-pays-and-the-order-ships","outcome":"pass","test":"e2e/suite/scenario_test.go","observed":"go test: all 2 test function(s) of the file passed","source":"adapter","granularity":"file","tags":[]}
{"v":1,"type":"receipt","id":"inv:terminal-is-final","outcome":"pass","test":"e2e/suite/order_test.go::TestCancelIsFinal","observed":"go test: TestCancelIsFinal passed (subtests: 2)","source":"adapter","granularity":"function","tags":[],"subtests":2}
```

- `test` is `<file>::<function>` at function granularity and `<file>` at file granularity,
  the file by its project-relative path, so the claim rule of section 10.2 holds by
  construction.
- `observed` is `go test: <function> passed` (`failed`, `skipped`) at function granularity. At
  file granularity it is `go test: all <n> test function(s) of the file passed`, or
  `go test: <functions> failed` (`skipped`) with the names of those functions, sorted, the
  first five and then `and <n> more`. A fail that is no `fail` event, only a package that
  failed ("A package that failed", above), reads `go test: <functions>: started, no verdict; the package failed`
  for the functions a failure stopped, `go test: <functions>: started, no verdict, in events that name no package`
  for those that only events naming no package started and gave no verdict, where no package
  failed and how their run ended is not asked ("A fail goes by name", above), and
  `go test: <functions>: the package did not run its tests` when there are none, at file
  granularity when no function of the file has a `fail` event. A `pass` whose functions ran
  subtests ends with ` (subtests: <k>)`, `<k>` as in `subtests` (below).
- `source` is `adapter`. A receipt without `source` is one a test emitted.
- `granularity` is `function` or `file`, required with `source: adapter` and refused without.
- `tags` are the tags of `-tags` (above), always present: a list, `[]` when the command gave
  none, or the word `"unknown"` when machinery cannot know them, which is every `--streams` run.
  An event stream of `go test` does not say under which tags it was built, and the flags a
  wrapper passes are not seen: `[]` there would say more than is known.
- `subtests` is on a `pass` whose claim is satisfied through a parent test: `<k>`, the number of
  distinct subtests, at any depth, that gave a verdict under the function in the runs of its
  package that were not answered from the cache, summed over the functions of the file at file
  granularity. It is absent when none ran. A parent whose cases a filter or a variable of the
  environment selects passes with one case as it does with all of them; the count shows how
  many ran, and `verify --partly` names a test whose count differs between runs at the commit
  (section 12). It is a record and decides nothing.

Receipts are written sorted by id, then file, then function, the file-level one first. They and
the end line are written in one append, after the command has exited, and the end line of an
adapter run has one more key, `adapter_receipts`, the number of lines the adapter wrote right
before it, and, when a file with no test function is a candidate of a package it saw (the file
is judged by its set, section 10.3), `adapter_sets`, those files, sorted, whether their sets ran
in full in this run or not:

```json
{"v":1,"type":"end","exit":0,"finished":"2026-01-02T03:04:09Z","adapter_receipts":6,"adapter_sets":["e2e/suite/helpers_test.go"]}
```

Those lines are the only ones that may carry `source`, `granularity`, `tags` or `subtests`. A
receipt line that has any of them and is not one of the lines before the end line of a run whose
header names the adapter, appended by a test during the run for instance, is refused (section 12).

**Suites run through a wrapper: `--streams`.** A project may run its tests through a make
target or a script that stages sources and starts `go test` itself, perhaps several times.
machinery cannot add `-json` to that, so the wrapper hands over the streams:

```
machinery run --adapter go-test-json --streams [--stack "<description>"] -- <command> [args...]
```

The command is any command. machinery creates a new empty directory where the system keeps
temporary files (under `TMPDIR` when it is set, which may be inside the project), exports
its absolute path as `MACHINERY_GO_TEST_JSON` (a variable never inherited from the caller, like
those of section 10), runs the command with its standard output untouched, and when it has
exited reads every regular file directly in that directory whose name ends in `.json` or
`.jsonl`, in the order of their names, each as one stream of `go test -json`. Nothing else in
the directory is read. The directory is removed after reading, whatever was found.
`--streams` without `--adapter` is `usage: --streams needs --adapter go-test-json: add it before --streams`.

**Keeping the streams: `--keep-streams <dir>`.** What a wrapper ran can be read again later:
with `--keep-streams <dir>` machinery copies every file it reads as a stream into
`<dir>/<run id>/` before it reads them and before the directory of the streams is removed.
`<run id>` is the name of the receipts file without `.jsonl`, and `<dir>` is a path from the
current directory. machinery makes `<dir>/<run id>` before the command runs, and the header
records it as `"streams_kept":"<dir>/<run id>"`: by its project-relative path when it is inside
the project (links resolved), and absolute otherwise. A stream that leaves the run incomplete
is kept too; a file of the directory that is no stream is not. A directory inside the project
that git does not ignore makes the tree dirty for the next run (section 10). A copy that fails
leaves the run incomplete, with `machinery: run: --keep-streams: <error>`. Without `--streams`
the flag is `usage: --keep-streams needs --streams: it keeps the streams a wrapper leaves; add --streams or leave it out`,
and an empty value is `usage: --keep-streams needs a directory: --keep-streams <dir>`.

- **Every rule above holds for every stream**: test functions, attribution, verdicts, the cached
  package, the package that must end with pass. `evidence.adapter.sources` is read in this mode
  only, and it is the only way a verdict finds its file: staged tests run as packages of other
  directories, and machinery did not run what built them ("Whose verdict", above). The command
  is not read: the count and `-overlay` are checked in `GOFLAGS` alone, and the tags are
  recorded as `"unknown"`.
- **A stream must be well formed.** Every line that is not blank is a JSON object with an
  `Action`, the file has at least one, and every package it names has a package-level end
  event, with no event of the package after its last one and no `start` event of the package
  before the end of its current run ("A package that failed", above). Otherwise the run is left incomplete: machinery
  writes no receipt and no end line, prints
  `machinery: run: stream <file>: line <n>: not a go test -json event; the run is left incomplete: fix what writes the stream, delete <receipts> and run again`
  (`stream <file>: no event; ...` for a file without one), `<receipts>` as above, and exits with the command's exit
  code, or 1 when that was 0. `verify` reports the file as an incomplete run (section 12).
- **No stream at all** is not a success. A wrapper that writes its stream only when
  `MACHINERY_GO_TEST_JSON` is set, started under `env -i`, runs its `go test` and writes
  nothing, and so does a command that runs no `go test`. The run is complete, its end line
  records the exit of the command, and it has no adapter receipt; the summary begins with
  `adapter go-test-json: no stream was written to MACHINERY_GO_TEST_JSON: the command ran no go test, or it cleared the environment (env -i) before starting one; pass --allow-no-streams if it may run nothing`,
  and machinery exits with the command's exit code, or 1 when that was 0; its last line
  (section 10) names that code. With `--allow-no-streams`, for a wrapper that may run nothing,
  the summary begins with
  `adapter go-test-json: no stream in MACHINERY_GO_TEST_JSON: the command ran nothing the adapter can read, and nothing is proven`
  and machinery exits with the command's exit code. Without `--streams` the flag is
  `usage: --allow-no-streams needs --streams: it is about the streams a wrapper leaves; add --streams or leave it out`.
- **One package in several runs**, in several streams or several times in one ("A package that
  failed", above). A run that answered the package from the cache gives none of its passes; the
  other runs give theirs, and a fail of any run is a fail ("Cached results never count",
  above). A function whose verdicts differ between runs failed ("Which verdict", above), a
  function that started and gave no verdict in a run where the package failed included; each
  verdict of the summary line is followed by the file of its run, the same file for two runs of
  one stream. A pass counts only when the package ended with pass in every run of it. When
  a failed run of a package suppresses passes from a successful, uncached run of the same
  package, the summary lists the package once and counts each suppressed passing function
  once. A function whose combined verdict is a failure or skip is excluded from this count.
- **What a stream is trusted for.** machinery did not start what wrote the files. Lines typed
  into a file of the directory are read like a stream of `go test`: this mode trusts the
  wrapper exactly as section 10.2 trusts a test that appends its own receipts, and no more can
  be checked.
- **A test binary run directly.** A wrapper may build a test binary and run it under
  `go tool test2json`. Such a stream has no `ok` line of `go test`, but with
  `-p <import path>` it names its package on every event and ends with a package-level `pass`
  or `fail` event, and it is never answered from a cache. It is read under the same rules and
  nothing more is asked of it. What it says is weaker in one respect, and no rule can check
  it: the package is the one the wrapper named, not one `go test` resolved and built. Without
  `-p` the events name no package: a pass or a skip of them belongs to no file and counts for
  nothing, a fail of them, or a function they started and gave no verdict, goes by name ("A fail
  goes by name", above), and their verdicts are counted in the summary.
- **Naming a staged set.** `go test` run on files rather than on a package names every such set
  of tests `command-line-arguments`, so several sets of one run cannot be told apart and an
  entry for that name maps every set to every file it names. A wrapper names each set either
  by running its compiled test binary under `go tool test2json -t -p <name>` or by replacing
  the `Package` field of the set's `go test -json` events with `<name>` before writing the
  stream to the streams directory. The adapter uses the same package mapping for both.
  A wrapper using a compiled binary can write the stream like this:

  ```
  go test -c -o <binary> <the staged files>
  go tool test2json -t -p <name> <binary> -test.v=test2json > "$MACHINERY_GO_TEST_JSON/<name>.json"
  ```

  `<name>` is the package of every event of that stream, and what the `package` of an entry
  matches. A set named by the import path of the directory its sources are kept in
  (`example.test/shop/e2e/testdata/sets/orders` for sources kept in
  `e2e/testdata/sets/orders`) lets one entry with a wildcard,
  `{package: "example.test/shop/e2e/testdata/sets/*", files: ["e2e/testdata/sets/*/*.go"]}`, map
  every set to the sources of its own directory and to no other ("Whose verdict", above). When
  `go test -c` fails there is no binary and no stream: the wrapper writes the two lines
  `{"Action":"start","Package":"<name>"}` and `{"Action":"fail","Package":"<name>"}` to the
  set's stream instead, which the adapter reads as a package that did not run its tests.

The first line of the summary then counts the streams as well:
`adapter go-test-json: <n> stream(s), <n> package(s), <n> test function(s) with a verdict: ...`,
a package or a function seen in several streams counted once, a function whose verdicts differ
as failed.

**What the adapter never proves.** A `tc` id needs a receipt whose `effects` the test observed
(section 12), and a `cx` id a receipt with what the replay did (section 16.10). A verdict of
`go test` carries neither. A claim of such an id in a Go test file writes nothing and is
counted in the summary as `needs a receipt with effects` (`with a replay`). An `fv` id is
proven by the formal stage and a `pf` id by nothing yet.

**The summary.** After the command has exited, on standard error, before the last line of
section 10, each line after `machinery run: `:

```
adapter go-test-json: <n> package(s), <n> test function(s) with a verdict: <n> passed, <n> failed, <n> skipped
adapter: receipts written: <n> pass, <n> fail, <n> skip
adapter: claimed, not run: <n> id(s)
adapter: in the whole project: <n> claimed id(s) not run, <n> claiming file(s) with no test function, <n> claim(s) above functions the adapter does not judge
adapter: partly run: <n> id(s): <n> of <n> claimants passed in this run
adapter: claimed, verdict not counted: <n> id(s)
adapter: needs a receipt with effects: <n> tc id(s)
adapter: needs a receipt with a replay: <n> cx id(s)
adapter: <file>: no receipts written; the file uses a test double (docs/formats.md section 9.4)
adapter: <n> test function(s) with a verdict are in package(s) no file under trace.tests belongs to: <import path> (<n>), <import path> (<n>); <what to do>
adapter: <import path>: <function>: defined in no candidate file; <advice>
adapter: <import path>: <function>: defined only in <file>, which is not under trace.tests: its verdict counts nothing; list the file in trace.tests
adapter: <n> verdict(s) name no package and are used for nothing: run the test binary under go tool test2json -p <import path>
adapter: <n> verdict(s) name no package: a pass or a skip of them counts nothing, a fail goes by name; run the test binary under go tool test2json -p <import path>
adapter: package <import path>: answered from the cache; a pass replayed from the cache counts nothing: run go test with -count=1
adapter: package <import path>: did not end with pass; no pass is written from it
adapter: <package>: <n> pass(es) not counted because another run of this package failed; give each run its own package name to keep them apart
adapter: package <import path>: <n> test function(s) started and gave no verdict, read as failed: <functions>
adapter: package <import path>: did not run its tests: <n> test function(s) read as failed: <functions>
adapter: <import path>.<function>: defined in <file>, <file>: ambiguous: a pass or a skip counts for none of them, a fail fails each; rename one of the functions
adapter: <import path>.<function>: <verdict> in <file>, <verdict> in <file>: verdicts differ, read as fail
adapter: <file>::<function>: <verdict> in package <import path>, <verdict> in package <import path>: verdicts differ, read as fail
adapter: <function>: failed in <where>, so read as failed in <files>: a fail goes by name to every file of evidence.adapter.sources that defines it; rename one of the functions if they are unrelated
adapter: <file>: <id>: the adapter does not judge <function>; put the marker above a Test function or at file level
adapter: <file>: no test function; its claims are judged by its set: every test function of package <import path>
adapter: <file>: no test function; <functions> of its set skipped: its claims are skipped
adapter: <file>: no test function; its set failed in this run: its claims fail
adapter: <file>: no test function; its set did not run in full in this run: its claims count nothing
adapter: <file>: no test function; it carries a build constraint, so no set judges it: its claims count nothing
adapter: <file>: no test function; its claims count nothing
adapter: <file>: cannot be read as Go (<first parse error>): its claims count as not passed; fix the file or remove its markers
adapter: streams kept in <dir>/<run id>: <n> file(s)
```

The first four lines always print; the others only when they count or name something, in this
order, the named ones sorted. With `--streams` the first line counts the streams too (below),
and a run that read no stream has the line of "No stream at all" in its place (above). The
`streams kept` line prints with `--keep-streams` (above).

A Go file read by the adapter that would otherwise claim an id and has a `test-double`
finding gets no adapter receipts. Its claims do not contribute to the summary counts of
claims. The summary names each such file once, sorted by path.

A verdict that finds no file under `trace.tests` is in one of three lines. When no file under
`trace.tests` is a candidate of its package ("Whose verdict", above: in direct mode a package
whose directory holds none, with `--streams` one no entry maps to one), it is counted under its
package, and every such package is named, sorted, with the number of its functions. When the
package has candidates under `trace.tests` and none of them defines the function (another file
of the directory defines it, or none does, as for a test staged into the set from another
directory), the function is named with its package, one line each. When only a candidate
outside `trace.tests` defines it (an entry whose `files` reach outside), it is named with that
file. `<what to do>` is
`a package's verdicts go to the files under trace.tests in its own directory, and a package built from copies is run through --streams with an entry in evidence.adapter.sources`,
and with `--streams`
`with --streams a package's verdicts go only to the files of its entry in evidence.adapter.sources: add one`.
`<advice>` is `list its file in trace.tests, or run a package built from copies through --streams`,
and with `--streams` `if it is staged from another directory, give that set its own name`
(section 10.3, "Naming a staged set").
Of the two `name no package` lines the first prints in direct mode and the second with
`--streams`; the events that name no package count in neither the packages nor the functions
of the first line. In the ambiguous line a file that does not parse is followed by ` (does not parse)`.
The `cannot be read as Go` lines name every claiming file the adapter reads that the Go parser
refuses, whatever packages the run saw; `<first parse error>` is the first error the parser
reports, `<line>:<column>: <message>`. A package that did not end with pass is named when it failed in a
run or did not end with pass in one that gives it verdicts. The `pass(es) not counted` line
counts passing functions from a successful run of a package that failed in another run.
Passing functions seen only in failed runs do not count on that line. After those lines, one line per
package names the functions a failure stopped after they started, and then one line per
package that did not run its tests names the functions that failed with it, each list sorted,
the first five and then `and <n> more`; a function a failure stopped is also counted as failed in the first
line, and a function of a package that did not run its tests is not. The packages and files of
the `failed in` line are sorted, the first five and then `and <n> more`. Packages and functions are counted over the whole stream.
`claimed, not run` counts the ids for which no receipt was written and a function of one of
their claims did not run, among the claims of the files of the packages the run saw: their
candidates ("Whose verdict", above) and every file a verdict of the run went to, an ambiguous
name included. A claim in a file of no package of the run does not count there.
`claimed, verdict not counted` counts the other ids without a receipt whose claims met a pass
replayed from the cache, a package that did not end with pass, or an ambiguous name. A claim
above a function the adapter does not judge counts in neither. The `no test function` lines
name only the candidate files of the packages the run saw: `its claims are judged by its set`
for one whose set ran in full in this run and passed (a `pass` was written for it), with the
packages of its set (`packages <a>, <b>` for several), `<functions> of its set skipped` for one
whose set ran in full with a skip and no fail (a `skip` was written for it; `<functions>` as in
its `observed`), `its set failed in this run` for one a function of whose set failed, whether
or not the set ran in full (a `fail` was written for it), `its set did not run in full in this
run` for one whose set a filter, a build tag or a failure cut with no fail (it has no receipt,
a skip of a function that ran included), `it carries a build constraint, so no set judges it`
for one that carries a build constraint, and `its claims count nothing` for the others. `in the whole project` counts the
ids without a receipt with a claim whose function did not run, the claiming files with no
test function, and the distinct file, id and function combinations of claims above functions
the adapter does not judge, across every file the adapter reads. In a run that wrote no receipt
at all (the adapter none and no test either: no stream, every pass replayed from the cache, a
command that ran nothing), its count of ids leaves out every id that a receipt of another run
used at the commit names (section 12): those ids have evidence at the commit, and the line
counts the ones that have none. A run that wrote receipts counts every claimed id it did not
run, as before. `partly run` counts, with `evidence.adapter.claims: all`, the ids that got a
`pass` receipt and no `fail` receipt from the adapter in this run and have a claimant, not
excused, without an adapter `pass` in this run ("Every claimant", below), with the sum of their
claimants that passed here and of their claimants that are not excused. A file the adapter
cannot judge is such a claimant in every run: the receipts tests emitted are not read for this
line, earlier runs at the commit are not read either, and `verify` judges the id over all of them.

**What the evidence proves: `evidence.adapter`.** `verify`, and every command that judges
evidence, reads an adapter receipt under sections 10.1 and 10.2 like any other. A `fail` fails
its obligation and a `skip` counts for nothing, whatever the policy says. A `pass` counts only
when all of these hold, with the defaults of section 2:

| Condition | Default | Otherwise the reason is |
|---|---|---|
| The kind of the id is `inv`, `sc`, `fm` or `ck`. | fixed | `a <kind> id is never proven by the adapter` |
| `evidence.adapter.allow` lists the kind. | `inv`, `sc`, `fm`, `ck` | `evidence.adapter.allow does not list <kind>` |
| `evidence.adapter.tiers` lists the tier of the id (section 23). | `routine`, `consequential` | `it is in a <tier> area (<areas>): it needs a receipt the test emits after its own assertions`, and for an id in no area `evidence.adapter.tiers does not list routine` |
| The granularity of the receipt is at least the one asked of the id: the strictest of `evidence.adapter.min_granularity` (its `default`), of the entry for the kind and of the entry for the tier, `function` being stricter than `file`. | `file` | `evidence.adapter.min_granularity asks for function granularity` |

An adapter pass that does not count proves nothing and prunes nothing. When the id is not
proven by other receipts, and is neither partly run nor an id no claimant of which can run here
(below: the line of that state says why it is not proven), stage `verify` prints, once per id,
`warn   adapter: <id> not counted: a test that names it passed (<granularity> granularity); <reason>`,
for the function-granularity receipt when the id has both; the id is then `unproven` like any
id without evidence. An id that a counted adapter pass proves, and that no receipt emitted by a
test proves on its own, is **proven by adapter**, at function granularity when one of its
counted adapter passes has it and at file granularity otherwise, once the rule of every
claimant (below) holds for it.

**Every claimant (`evidence.adapter.claims`).** An id claimed by several tests is not proven by
one of them once adapter evidence is used for it.

*Who the claimants are.* The claimants of an id are derived from the claims of section 8 and
from nothing else: every regular file under both `trace.tests` and the e2e roots with no
`test-double` finding that carries a tag or a marker for the id, read and resolved exactly as
stage `trace` reads them (sections 8 and 8.1), holds a claimant of the id, whatever its name or
language. A symbolic link is no file here: it is not read, holds no claimant and is a finding of
stage `trace` (section 8,
"Symbolic links"), so a verdict of a test that the runner built through a link is a verdict in no
file under `trace.tests`.

- Where the marker stands directly above a test function ("Test functions" and "Whose claim",
  above) of a file the adapter reads, the claimant is that function, `<file>::<function>`. The
  adapter reads the `_test.go` files under `trace.tests` and the staged sources the entries of
  `evidence.adapter.sources` with `files` name there, whichever mode a run used, when they
  parse as Go.
- Every other claim makes the file the claimant, `<file>`, once per id: a marker above no
  function, a marker above a function the adapter does not judge, and every marker of a file
  the adapter does not read (a shell script, a test in another language, a Go file whose name
  does not end in `_test.go` and that no entry names) or cannot read as Go.

So the files of the claimants of an id are exactly the files that claim it for stage `trace`.
No claim is dropped for the name of its file, for its language, for a syntax error or for the
lack of a test function. The claimants and the claims of stage `trace` are computed from one
reading of the markers and compared for every id of kind `inv`, `sc`, `fm` or `ck`; if they
ever differ, the command stops with
`the claimants of <id> are in <files> and the files that claim it are <files>: a defect of machinery; nothing is judged`.

*When a claimant is satisfied.* A claimant is satisfied at the commit by either of two things
in a run used at the commit:

- (a) **a verdict of the adapter**: an adapter receipt that is a `pass` for the id with the
  claimant as its `test` (`<file>::<function>`, or `<file>` at file granularity, which passes
  when every test function of the file passed, or for a file with no test function when its set
  passed, as above), whether or not the policy lets that pass count;
- (b) **a receipt its own test emitted**: a `pass` receipt for the id that no adapter wrote and
  whose `test` names the claimant's file, by the rule of section 10.2 for the file of a receipt
  (its path, or a base name that only it has). It satisfies every claimant of the id in that
  file: the `<name>` of a `test` is free text.

The rule asks whether every claimant ran and passed; the policy asks whether the passes that
ran are strong enough to prove the id. Only granularity can leave one pass of an id uncounted
while another counts (kind and tier decide for every pass of the id at once): with
`min_granularity: function`, a file claimant that passed has passed, and the id is proven by
the function-granularity passes of its other claimants.

*A file the adapter cannot judge.* The adapter writes a receipt for a file only when it reads
the file, the file parses, a marker for the id claims the whole file, and it has a test function
or a run judges it by its set ("Which receipt", above). A file with no test function is judged
by its set at the commit when a run used at the commit saw its set (it names the file in
`adapter_sets`), ran every test function of the set and every one of them passed: that run wrote
a `pass` for the file, which satisfies it. `verify` says `by its set` (section 12) only of such
a file. A set that ran in full with a function that skipped and none that failed gave the file a
`skip`: `verify` says `skipped: <file>` of it, as of any claimant whose receipt is a `skip`,
never `by its set`. A function of the set that failed gave the file a `fail`, whether or not the
set ran in full, and the id fails. A run that saw the set and cut it (a `-run` or `-skip` filter,
a build tag, a package that failed) with no function of the set failing left the file without a
receipt, even when a function that ran skipped: when no run used at the commit gave the file a
receipt, it is no claimant judged by its set, and `verify` names it with the `<why>` `no test
function; its set did not run in full` (below), never `skipped` or `by its set`. A file
claimant that lacks one of these never has (a):
it is satisfied by (b), or excused (below), and by nothing else. `verify` names it with why
(section 12):

| `<why>` | The file |
|---|---|
| `not a Go file` | Its name does not end in `.go`. |
| `a Go file not named _test.go that no entry of evidence.adapter.sources names` | A Go file the adapter does not read, a test file whose name lacks `_test` included. It is not parsed, so it is the same claimant with a syntax error and without one. |
| `cannot be read as Go: <first parse error>` | A file the adapter reads that the Go parser refuses, `<first parse error>` as in the run summary (above). The line scan of section 8 still finds its markers. It is the threat model's "a claiming file the run did not build", which the command could not have built either. |
| `its marker for the id is above <function>, which is not a test function` | A file the adapter reads whose markers for the id stand above a fuzz test, a benchmark or an example and none at file level; the first such function in the file. |
| `it carries a build constraint: it may not have been built` | A file the adapter reads, with a claim of the whole file for the id and no test function, that carries a build constraint ("A file with no test function: judged by its set", above). No run judges it by its set. |
| `no test function; its set did not run in full` | A file the adapter reads, with a claim of the whole file for the id and no test function, that carries no build constraint, that a run used at the commit saw as a candidate of a package, and that no run used at the commit judged in full: the set was cut. |
| `no test function` | A file the adapter reads, with a claim of the whole file for the id and no test function, that carries no build constraint and that no run used at the commit saw as a candidate of any package. |

The line `verify` prints for such a file (section 12) ends with what to do. For a file that cannot
be read as Go: fix it so that it can be read as Go, or excuse it with a reason. For a file whose set
was cut: run its whole set, every test function of its package, in one run, emit a receipt from its
own test, or excuse it with a reason. For a file that
carries a build constraint: put its marker above a test function, emit a receipt from its own
test, or excuse it with a reason. For any other:
emit a receipt from its own test, name a staged Go source in `evidence.adapter.sources`, or
excuse it with a reason; and for a file that is not a Go file, when it is not a test at all (a
README or a golden file that quotes the marker), remove its marker for the id: it then claims
nothing and is no claimant.

A file under `trace.tests` that cannot be read at all (its permissions, say) is stricter
still: its markers cannot be seen, so every command that reads them (`verify`, `status` and
`proof` among them) fails with
`<file>: cannot be read (<error>): its markers cannot be seen; make the file readable`, and no id
is judged without it.

*The rule.* With `claims: all`, the default, an id **has adapter evidence** when a run used at
the commit holds an adapter `pass` for it that the policy lets count (above). Such an id, when
it is not failed, is proven only when every claimant of it that is not excused (below) is
satisfied. Otherwise it is **partly run**: not proven and not failed, and never proven by
adapter evidence while a claimant of it is neither satisfied nor excused. A claimant with a
`fail` receipt fails the id as before. The rule holds also when a receipt a test emitted
would prove the id on its own: once an adapter pass is used for an id, each claimant answers
for itself, and an emitted receipt satisfies the claimants of its own file and no other.

An id that has no adapter evidence is not under the rule. It is judged as section 12 judges it
without this section: one `pass` receipt a test emitted proves it, whatever its other claimants
did. A project whose tests emit their own receipts and never run through the adapter therefore
behaves exactly as it did before this rule, and so does, in a project that uses both, an id
whose adapter passes the policy does not let count (by default an id of a critical or vital
area). One consequence follows and is meant: for an id several tests claim, a receipt a test
emitted proves it alone, and the same receipt beside a counted adapter pass leaves it partly
run until the other claimants are satisfied. The adapter is the stricter regime, and an id
enters it when its evidence is used.

A partly run id is reported as `partly run: <n> of <m> claimants passed` (`<n>` the claimants
that are satisfied and `<m>` the claimants that are not excused, followed by
` (<k> claimant(s) excused)` when some are) by `verify`,
which also names the claimants that are not satisfied and says what to do (section 12), by `status`
(section 14), by `proof` (section 13), and for the run alone by the run summary (above).
`owed sync` does not remove it (section 11.2) and the story gate fails it (section 15.6).
`verify` reads the claimants, and prints the lines of this rule (those of the excused entries
included), whenever a run used at the commit wrote an adapter pass or the
project has excused entries. With `claims: any` one counted pass proves the id, as before this
rule, and the claimants are not read; the ratchet reports `any` as a widening (section 11.3).

**Excused claimants (`evidence.adapter.excused`).** A claimant that cannot run where the
evidence is made (a test that needs a cluster, a sandbox the CI cannot reach) is left out of the
rule by an entry of `evidence.adapter.excused` with a reason, written in `machinery.yaml` or in
`design/excused.yaml` (section 2.2); every line below names an entry of that file
`design/excused.yaml: entry <n>` in place of `entry <n>`. The advice of a partly run id, and of an
id no claimant of which can run here (section 12), names where entries go: `<excused place>` is
`design/excused.yaml` when the project has that file, whatever it holds, and
`evidence.adapter.excused` otherwise. An entry covers a claimant when
the claimant's file matches one of its `tests` globs and, when the entry has `functions`, the
claimant is a test function whose name matches one of its patterns. A file claimant is
excused by its file, never by a function: only an entry without `functions` covers it, whatever
its functions are called. A file the adapter cannot judge is a file claimant like any other,
and an entry without `functions` covers it. An
id all of whose claimants that are not excused are satisfied is proven, and `verify` says
`warn   excused: <id>: proven (<k> claimant(s) excused)`. An id whose claimants are all
excused is not proven by adapter evidence, whatever an excused claimant gave: no claimant can
run here (sections 12 to 15.6); a receipt a test emitted proves such an id as it proves an id
without adapter evidence. A fail of an excused claimant still fails its id. `verify`
prints every entry once,
`warn   adapter excused: entry <n>: <k> claimant(s) of <j> id(s), <g> glob(s)[, <f> function pattern(s)]: <reason>`,
`<k>` counting distinct claimants, `<j>` the ids they claim, `<g>` the globs of its `tests`
and `<f>` the patterns of its `functions`, printed only when it has some. An entry may hold
many globs, so the line lists them only under `verify --partly`, after the number:
`warn   adapter excused: entry <n> (tests <globs>[; functions <patterns>]): <k> claimant(s) of <j> id(s), <g> glob(s)[, <f> function pattern(s)]: <reason>`,
the globs and the patterns as written, separated by `, `. A glob or a pattern through
which the entry covers no claimant is an ERROR in every case. A glob covers the claimants the
entry covers in the files it matches, and a pattern the test functions the entry covers that it
matches. Each ERROR says why and what to do:

| Message | When |
|---|---|
| `ERROR  adapter excused: entry <n>: tests "<glob>" covers no claimant: correct the glob or remove it` | The glob matches no file that holds a claimant. |
| `ERROR  adapter excused: entry <n>: tests "<glob>" covers no claimant: its functions leave out every claimant of the files it matches: correct the functions or remove the glob` | The glob matches files that hold claimants, and the `functions` of the entry match none of them (a file-level claimant included). |
| `ERROR  adapter excused: entry <n>: functions "<pattern>" covers no claimant of its tests: it matches a function of <file>, whose claim is file-level; a file-level claimant is excused by its file, not by a function: excuse the file in an entry without functions, or move the marker above the function` | The pattern matches a test function of a file-level claimant in the entry's `tests` and no function-level claimant there; the first such file, sorted. |
| `ERROR  adapter excused: entry <n>: functions "<pattern>" covers no claimant of its tests: correct the pattern or remove it` | The pattern matches no test function of a claimant in the entry's `tests`. |

The ratchet reports an entry that is added or widened (section 11.3). The entries are read only with
`claims: all`. An entry is the project's statement about where its tests can run; machinery
does not check it, and a reviewer reads the reason.

The rule defends against a claimant that the evidence left out by accident: a package the
command did not name, a set the wrapper did not stage, a job that did not run at the commit, a
test whose variables selected none of its cases elsewhere, a test file under a name `go test`
does not build as a test, a test in another language that did not run. It says nothing of what
a claimant asserts (above).

**What this does not defend against** is what section 10.2 lists and what the threat model at
the top of this section leaves to review: code or modules planted in the project, a `go` or a
toolchain that does not do what `go test` does, the variables of the run, the build cache, a C
compiler, and a `TestMain` that runs a function of its own under the name of a test. The header
records the go environment of a direct-mode run so that a reader sees what ran; nothing in it is
checked against another run. With `--streams` the adapter trusts the wrapper and the entries of
`evidence.adapter.sources` ("Whose verdict", above): that mode is the way for every suite the
direct mode refuses, and its trust is stated, not checked.

### 10.4 Where a run ran: `evidence.platforms`

A pass on one machine says nothing about another: a test pinned to a number measured on one
architecture, a step that breaks only on one operating system. Every run records its platform
(section 10). Without `evidence.platforms` the platform is a record and decides nothing: a pass
from a run on any platform proves an id as section 12 says, and `verify` and `status` say
where the runs they use were made, in one line:

```
platforms: <platform> (<n> run(s)[, <k> stated]), <platform> (<n> run(s)[, <k> stated])
```

one part per platform among the runs used, sorted, `unknown` last for the runs whose header
records none. `<k> stated` counts the runs whose platform `MACHINERY_PLATFORM` stated and
prints only when it is not 0. `verify` prints the line as a warn (section 12), `status` after
its `evidence` line (section 14). It is a record, not a judgment.

**When a project lists its platforms.** With `evidence.platforms` set, the judgment of
sections 10.3 and 12 is made once for each listed platform, over the runs of that platform only,
and an id is proven only when it is proven on every listed platform. Each of these judgments is
the whole one: which receipts count (sections 10.2 and 10.3), every claimant, the sets, the
excused entries, the granularity the policy asks, fail and skip, all over the runs of that
platform. A run of an earlier commit that is valid at HEAD (section 10.1) counts
for its platform as a run of HEAD does, so the passes on different platforms may come from runs
of different commits. Then the id is:

- `failed` when the judgment over all the runs used, of every platform, listed or not, fails it:
  a fail on any platform fails the id, as without the list (with `evidence.settle`, passes on its
  own platform may outweigh it, section 10.5);
- `proven` when it is proven on every listed platform;
- otherwise in the weakest state it has on a listed platform, `unproven` the weakest, then
  `partial` and `partly run` (no id is both: the adapter never proves a `tc` id). An id whose
  weakest state is `unproven` is **not on every platform** when the judgment over all the runs
  gives it another state, that is when some run holds evidence of it, and `unproven` otherwise,
  as without the list.

An `fv` id is proven by the formal stage (section 16.9), no run is involved, and the list does
not apply to it. A run on a platform the list does not name, and a run on `unknown`, is in the
judgment over all the runs and in the judgment of no listed platform: a fail in it fails the id,
and a pass in it proves the id on no listed platform.

`verify` names an id that this leaves neither proven nor failed, and that has evidence on some
platform, once, with its state on each listed platform (section 12):

```
ERROR  <state>: <id>: <state> on <platform>[ (<n> of <m> claimants passed)], <state> on <platform>: <what to do>
```

the platforms sorted and separated by `, `, a platform on which the id is partly run followed by
` (<n> of <m> claimants passed)`, with ` (<k> claimant(s) excused)` after `passed` when some are.
`<what to do>` names `<platforms>`, the listed platforms on which the id is not proven: for
`not on every platform` it is `run its tests on <platforms> at this commit through machinery run`,
for `partly run`
`run the claimants without a pass on <platforms> at this commit, or excuse those that cannot run there in <excused place>`
(`<excused place>` as in section 10.3), and for `partial`
`observe every effect of the case on <platforms> at this commit`. Two claimants of one id, one
that passed on darwin/arm64 and the other on linux/amd64, give:

```
ERROR  partly run: inv:x: partly run on darwin/arm64 (1 of 2 claimants passed), partly run on linux/amd64 (1 of 2 claimants passed): run the claimants without a pass on darwin/arm64, linux/amd64 at this commit, or excuse those that cannot run there in evidence.adapter.excused
```

For an owed id the line is a warn. It is the only line of the id about why it is not proven:
`unproven: <id>`, `partly run: <id>: <n> of <m> claimants passed: ...` and
`adapter: <id> not counted` do not print for it. Its claimants without a pass on each platform where
it is partly run print as section 12 says, whatever its state (`not on every platform` included),
with `on <platform>: ` before what each lacks:
`warn   partly run: <id>: on <platform>: no verdict: <claimant>`, sampled as for any partly run id
(the first ten ids, three lines each) and every one with `--partly`. The state is decided once, where
`verify` decides every state, and every command reads it from there: `status` counts it (section
14), `proof` lists it (section 13), `owed sync` keeps and adds its entry (section 11.2), the story
gate fails it for every kind of id it judges (section 15.6), and `verify --story` and
`verify --affected` keep its line for their ids only.

**Evidence of another platform.** Receipts are read from the receipts directory only, and a file
there counts only when `machinery run` produced it in this repository and nothing changed it
since (section 10.2). A receipts file copied from a CI job or from another machine has no entry in
this repository's run ledger and is refused, `not produced by machinery run`, whatever its header
says. A CI job that runs machinery on another platform judges its own clone; its runs never reach
this one. A commit may have any number of runs, each in a file of its own, so the evidence of
several platforms is several runs made here: one on this machine, and one whose command runs the
tests on the other platform and leaves what they emit in `MACHINERY_RECEIPTS` (or, through the
adapter, the event streams in `MACHINERY_GO_TEST_JSON`, section 10.3), with `MACHINERY_PLATFORM`
stating where they ran:

```
MACHINERY_PLATFORM=linux/amd64 machinery run -- ./scripts/e2e-in-linux.sh
```

machinery does not see where a command runs its tests. The stated platform is the caller's
claim: the header records it as stated, and the `platforms` line counts it as stated.

**No exception per id.** `evidence.adapter.excused` excuses claimants of adapter evidence that
cannot run where the evidence is made; it says nothing of platforms and does not apply here. An id
that cannot run on a listed platform stays owed, or the platform leaves the list, which the
ratchet reports (section 11.3).

**What this defends against, and what it does not.** It defends against a pass on one machine
read as a pass on every machine: a project that lists the platforms it ships on sees each id that
no run on one of them proved. It does not defend against a stated platform that is false, an
emulator or a container that behaves otherwise than the real machine, or a test that passes on a
platform without exercising what differs there. **A named limit: the ratchet reads the owed reason,
not evidence.** When it lets an id owed for a platform added since the base pass as a warning
(section 11.3), it reads the text of the entry's reason, `no pass on <platforms> at <short sha>`,
and no run: an entry written by hand with a reason of that shape passes as a warning all the same.
The owed list is read in review, like an `evidence.exempt` glob.

### 10.5 Runs that disagree: `evidence.settle`

A test whose stack fails to start on one run in three fails at a commit, and the next run passes
at the same commit with nothing fixed. A rerun after a failure that nothing fixed is the evidence
to distrust: one lucky pass is not a proof, and a failure must not leave the report without a
trace while its run is kept.

**The runs of an id.** The runs `verify` uses (section 12) are read in ledger order: the order of
the names of their receipts files, which begin with the UTC time each run started (section 10). A
run **fails** an id when a receipt of it that the judgment reads (sections 10.2 and 10.3: a
`pass` that the claim rule or the policy `evidence.adapter` does not let count is not read, a
`fail` always is) fails it: a `fail`, or for a `cx` id a replay that differs from the trace's
`expect`. It **passes** the id when it does not fail it and such a receipt passes it: a `pass`,
a `tc` pass that observed only some of the effects included, or for a `cx` id a replay equal to
`expect`. A run with only `skip` receipts of the id, or none, neither fails nor passes it. Every
run used is valid at HEAD by the rule of section 10.1, so no commit between two of them can change
a verdict: for this rule they are runs of one commit, and no other rule says which runs are
compared.

**Inconsistent.** An id that one run used fails and another passes is **inconsistent**. It is a
record, printed whatever the verdict, and it decides nothing by itself. `verify` prints

```
warn   inconsistent: <n> id(s) failed in some runs and passed in others
warn   inconsistent: <id>: <f> failing and <p> passing run(s): <outcome>, <outcome>, ...
```

the first line once, and the second for each of the first ten such ids, sorted, with the outcome,
`fail` or `pass`, of every run that failed or passed the id, in ledger order. When some ids are
left out,
`warn   inconsistent: <k> more id(s): machinery verify --inconsistent lists every one`
follows them; with `--inconsistent` every id prints. With `--story` and `--affected` the lines
are those of the ids they select. `status` prints the count,
`inconsistent: <n> (<kind> <n>, ...): failed in some runs and passed in others` (section 14).

**A fail stands.** Without `evidence.settle`, an id that a run used fails is `failed` (section
12), whatever runs passed it before or after, for as long as that run is valid at HEAD and its file
is kept: until a commit that can change a verdict voids it. Its file deleted, it is a missing run
(section 10.2), which holds back the ids it failed, or every id when its entry has no record of
them (an old entry or a run that never ended), until a later run passes each, and leaves the
`ledger` line as its trace. A pass followed by a fail and a fail followed by a pass are both `failed`.

**Settling: `evidence.settle`.** With `evidence.settle: <N>` (section 2) a project can recover
from a fail without a commit, by `<N>` passing runs after it. For each id, `<k>` being the runs
after its last fail that pass it and count (below):

- with no fail, the judgment of section 12 is unchanged;
- with `<k>` 0 the id is `failed`: a pass followed by a later fail is failed;
- with `<k>` from 1 to `<N>` minus 1 the id is **settling**: neither proven nor failed;
- with `<k>` at least `<N>` the fail no longer counts, and the id is judged by section 12 over
  the receipts of the runs after its last fail alone, so it may be proven, partial or partly run.

A run after the last fail that neither fails nor passes the id (one that did not run its test, a
targeted run of other ids) adds nothing to `<k>` and breaks nothing. **An id of a critical or
vital area (section 23) needs at least 3, whatever `evidence.settle` says**: its `<N>` is the
larger of the value and 3. Without `evidence.settle` its fail stands, like any other.

**Which pass counts.** A run counts toward `<k>` only when it passes the id with every claimant
that failed the id since the id last settled (since `<k>` last reached `<N>`, or since its first
fail): for each receipt that failed it, a passing receipt of the same claimant in that run, a
claimant being the test a receipt names, its `<file>` resolved as section 10.2 resolves it and the
name after `::`. A pass of another test of the id, while the one that failed did not run again,
counts for nothing, and with only such passes after a fail the id is failed. Every receipt names
its test (section 10), so every fail has a claimant; a missing run names none (section 10.2), and
after it any complete run that passes the id counts.

`verify` prints a settling id as

```
ERROR  settling: <id>: <k> of <N> passes since the last fail: run its tests again at this commit through machinery run
```

for one that is not owed, and the same line as a `warn` for one that is owed. It is the only line
of the id about why it is not proven. `failed: <id> (<test>)` does not print for it, nor for an id
whose fails are outweighed: their receipts up to the last fail are not read, and the
`inconsistent` lines are their trace. `checked:` counts the settling ids after the partly run
and the not on every platform, `0 partial, 1 settling, 3 owed`; `status` counts them (section
14), `proof` lists each as `<id> (settling: <k> of <N> passes since the last fail)` (section 13),
`owed sync` keeps the entry of one and adds one that is not listed (section 11.2), and the story
gate fails one with the line `verify` prints (section 15.6).

**Per platform.** With `evidence.platforms` set (section 10.4) the rule applies per platform: the
runs of each platform, `unknown` and the platforms the list does not name included, are read
alone, and a fail is outweighed only by passes on its own platform after it. An id with a fail
that no pass on its platform follows is failed, as section 10.4 says of any fail. Otherwise an id
with a fail that the passes on its platform do not outweigh yet is settling, `<k>` the least
among those platforms. Otherwise the judgment of each listed platform reads the receipts of its
runs after their last fail of the id. Without the list the platform decides nothing, and every
run used is in one sequence.

**The ratchet.** Lowering `evidence.settle`, or setting it where the base had none, lets fewer
passes outweigh a fail, and is reported as a weakening; raising it, or removing it, only warns
that ids may be owed again (section 11.3, rule `settle-changed`).

**What this defends against, and what it does not.** It defends against one green rerun after a
red run at the same commit read as a proof, and against a failure that leaves no trace in the
report while its run is kept. It does not defend against:

- a run that exits non-zero without a `fail` receipt of an id, a stack that never started or a
  suite stopped before the test: it fails nothing for the id, and `run exited <n>: <file>`
  (section 12) is its only trace. A test that emits `fail` when it cannot reach its stack makes
  the failure its id's;
- a deleted run: its `inconsistent` line goes with its file. The ledger still names it, and it
  holds back the ids it failed, or every id when its entry has no record of them (an old entry or
  a run that never ended), until runs after it pass each (a missing run, section 10.2);
- chance: a test that fails one run in three passes three runs in a row about three times in ten.
  `evidence.settle` is a count, not a statistic.

### 10.6 Evidence from a suite in any language: the adapter `junit-xml`

A project whose end-to-end suite is not Go, or runs somewhere machinery cannot read its output,
can have its passing test files credited without changing a test, when its runner writes JUnit XML:

```
machinery run --adapter junit-xml [--allow-no-streams] [--stack "<description>"] -- <command> [args...]
```

The run is a run of section 10 in every respect: the same file, the same header and end line (the
header names `"adapter":"junit-xml"` and records no environment), the same ledger entry (section
10.2), the same environment for the command, the same platform (section 10), the same exit
code. The adapter is read exactly as section 10.3 reads `go-test-json`, and what that section says
of what adapter evidence is, of what it defends against and of what it does not, holds here: a
receipt of this adapter says that a test file with a marker for the id passed in this run, not that
it checked the id. The policy `evidence.adapter` (sections 2 and 10.3), the rule of every
claimant, `evidence.adapter.excused` and `evidence.settle` (section 10.5) apply to its receipts
unchanged.

**The command is any command.** There is no direct mode: machinery cannot add flags to an unknown
runner, so the command, usually a script or a make target, has the runner write its reports where
machinery says. machinery creates a new empty directory where the system keeps temporary files
(under `TMPDIR` when it is set), exports its absolute path as `MACHINERY_JUNIT_XML` (never inherited
from the caller, section 10), runs the command with its standard output untouched, and when it has
exited reads every regular file directly in that directory whose name ends in `.xml`, in the order
of their names, each as one JUnit report. Nothing else in the directory is read. The directory is
removed after reading. Named limit: a command that copies an old report into the directory is trusted,
as a wrapper is trusted with `--streams` (section 10.3); the directory itself always starts empty.

**How a test claims.** As in section 10.3: a `machinery:verifies` tag, or a marker of
`trace.markers` (section 8.1), in a file under `trace.tests` and under the end-to-end roots
(section 9.4). The claimant is the file. A file whose name ends in `.go` is not read by this
adapter and its claims write nothing: a Go test file is judged by `--adapter go-test-json`.

**Which file a test case belongs to.** The first of these that names a file under `trace.tests`:
the `file` attribute of the `testcase`, the `file` attribute of its enclosing `testsuite` (the
innermost first), its `classname` attribute, the `name` attribute of its enclosing `testsuite` (the
innermost first). A value names a file when it is the project-relative path of the file or ends
with `/` and that path (a path a container reports, `/work/e2e/orders_test.py`, needs no
configuration), after `.` and `..` elements are resolved; the longest path wins. A test case that
names no file is counted and belongs to none. The adapter does not attribute a test case to a
function: every receipt has `granularity: file`.

**Which verdict.** A file has one verdict, the worst of its test cases, and it has one only when
the report holds a test case that belongs to it, or a testsuite with an error that names it (below):

- `fail` when a test case of it holds a `failure`, `error`, `flakyFailure`, `flakyError`,
  `rerunFailure` or `rerunError` element (a test that failed once and passed on a rerun failed: the
  adapter does not trust a retry), or when a `testsuite` it is in has a `failure` or `error`
  element of its own (the same for every `testsuite` it is in). A `testsuite` that has such an
  element and whose `file` attribute, or else its `name`, names a file under `trace.tests` fails that
  file, whether or not a test case of it is in the report;
- `skip` when none failed and a test case of it holds a `skipped` element;
- `pass` when at least one test case belongs to it, none failed or skipped, and the floor below holds.

**The floor against a partial run.** A report may list only some of the tests of a file (a runner told
to run one test, or one that stopped early), and every one of them may pass. A `pass` is written for
a file only when the report lists at least as many test cases of it as the file declares. The
declared count is the number of lines of the file, read from the work tree after the command has
exited, that the pattern of an entry of `evidence.junit.declares` (section 2) matches; a file is held
to the greatest count among the entries whose glob matches it. A parametrized test lists more test
cases than it declares, which meets the floor. A claimant file that no entry matches gets no `pass`,
and neither does one whose entries count 0 declared tests: a floor of zero would pass on absence.
A `fail` and a `skip` are not held back by the floor.

A test case listed twice is two test cases: a pass and a fail make the file fail. A `fail` or a
`skip` is written whatever the exit of the command was and whatever else the run holds. No file
passes in a run, and no `pass` is written, when:

- the command exited with anything but 0;
- a test case that failed or skipped names no file under `trace.tests`: it may belong to any file,
  and the summary names it. The same holds for a `testsuite` with a `failure` or an `error` of its
  own that holds no test case and names no file.

**The receipt.** One for every id of kind `inv`, `sc`, `fm` or `ck` claimed in a file that has a
verdict, written sorted by id and then file, with the end line (which carries `adapter_receipts`,
section 10.3) in one append after the command has exited. `outcome` is the verdict, `pass`, `fail` or `skip`:

```json
{"v":1,"type":"receipt","id":"inv:a","outcome":"pass","test":"e2e/orders_test.py","observed":"junit-xml: all 2 test case(s) of the file passed","source":"junit-xml","granularity":"file"}
{"v":1,"type":"receipt","id":"inv:a","outcome":"fail","test":"e2e/orders_test.py","observed":"junit-xml: 1 of 2 test case(s) of the file failed","source":"junit-xml","granularity":"file"}
{"v":1,"type":"receipt","id":"inv:a","outcome":"skip","test":"e2e/orders_test.py","observed":"junit-xml: 1 of 2 test case(s) of the file skipped","source":"junit-xml","granularity":"file"}
```

`observed` of a fail caused only by a `testsuite` that holds no test case of the file is
`junit-xml: a testsuite that names the file has an error`. `source` is `junit-xml` and `granularity` is `file`; the line
has no `tags` and no `subtests`, which are the keys of Go builds. `verify` reads it as an adapter
receipt at file granularity (section 12): a pass never satisfies an id of a critical or vital area, nor
an id that `evidence.adapter.min_granularity` asks function granularity for, and counts apart as
`by adapter at file granularity`; a `fail` fails the id as any fail does (section 10.4), and a `skip`
proves nothing. A `tc` id needs a receipt whose `effects` the test observed and a `cx` id one with a
replay (section 10.3): a claim of either in a file writes nothing and is counted in the summary. A
file with a `test-double` finding (section 9.4) gets no receipt either.

**A report that is not XML.** A file of the directory that is not a complete XML document (cut, or not
well-formed), or whose root element is neither `testsuites` nor `testsuite`, or that is empty,
leaves the run incomplete: machinery writes no receipt and no end line, prints
`machinery: run: report <file>: <what is wrong>; the run is left incomplete: fix what writes the report, delete <receipts> and run again`,
`<file>` the name of the file in the report directory (never an absolute path), `<what is wrong>`
`not a complete JUnit XML document` for XML that is cut or not well-formed, `the file is empty`, or
`the root element is <name>, not testsuites or testsuite`; `<receipts>` is the receipts file by its
project-relative path. It exits with the command's exit code, or 1 when that was 0. `verify` reports
the file as an incomplete run (section 12).

**No report at all.** The command wrote no `.xml` file: no pass is possible. machinery leaves no
receipts file and no ledger entry, prints
`machinery: run: --adapter junit-xml: no report in MACHINERY_JUNIT_XML: have the runner write its JUnit XML there, or pass --allow-no-streams`
and exits with the command's exit code, or 1 when that was 0. With `--allow-no-streams`, for a
command that may run nothing, the run is complete, its end line records the exit of the command and
has no adapter receipt, the summary begins with
`adapter junit-xml: no report in MACHINERY_JUNIT_XML: the command ran nothing the adapter can read, and nothing is proven`,
and machinery exits with the command's exit code.

**Refusals**, each `usage: <message>` with exit 2, before anything runs and with no file written:

| Message | When |
|---|---|
| `--adapter junit-xml: trace.tests is not set: the adapter joins the run to the claims of the test files; list them in machinery.yaml` | No `trace.tests`. |
| `--streams is read only with --adapter go-test-json: --adapter junit-xml always reads MACHINERY_JUNIT_XML; leave --streams out` | `--streams` with `--adapter junit-xml`. |
| `--keep-streams is read only with --adapter go-test-json: --adapter junit-xml does not keep its reports; leave --keep-streams out` | `--keep-streams` with `--adapter junit-xml`. |

**The summary.** After the command has exited, on standard error, before the last line of section
10, each line after `machinery run: `:

```
adapter junit-xml: <n> report(s), <n> test case(s), <n> of them in files under trace.tests
adapter: receipts written: <n> pass, <n> fail, <n> skip
adapter: claimed, not run: <n> id(s)
adapter: the command exited <n>: no pass of this run counts
adapter: <test case or testsuite> did not pass and names no file under trace.tests: no pass of this run counts
adapter: and <n> more that did not pass and name no file under trace.tests: no pass of this run counts
adapter: <file>: fail: <n> of its <m> test case(s) failed
adapter: <file>: fail: a testsuite that names the file has an error
adapter: <file>: skip: <n> of its <m> test case(s) skipped
adapter: <file>: <n> of <m> declared tests reported; no receipt: run the whole file
adapter: <file>: no entry of evidence.junit.declares matches it; add one, or have the test emit its receipt
adapter: <file>: evidence.junit.declares counts 0 declared tests in it; no receipt: correct the pattern, or have the test emit its receipt
adapter: needs a receipt with effects: <n> tc id(s)
adapter: needs a receipt with a replay: <n> cx id(s)
adapter: <file>: no receipts written; the file uses a test double (docs/formats.md section 9.4)
```

The first three lines always print; the others only when they count or name something, in this
order, the named files sorted. A test case that did not pass is named `test case <classname>::<name>`
(`test case <name>` without a `classname`), a testsuite `testsuite <name>`; they print sorted, each
once, the first 10 by name and then the `and <n> more` line. The `fail` and `skip` lines name the files
that claim an id and did not pass. The three lines of the floor name the files that would have a
`pass` and are held back by it (above), sorted, each once, and print only when the command exited 0
and no test case that did not pass is without a file. `claimed, not run` counts the ids claimed in a file under
`trace.tests` with no verdict: no test case of any report belongs to any file that claims them.

## 11. The owed list

### 11.1 `owed.yaml`

The owed file is `design/owed.yaml` by default. Set `design.owed` in `machinery.yaml` to use another path.

```yaml
version: 1
owed:
  - id: tc:ORDE-8bd6e7
    reason: "effect recordCharge is a noop in the skeleton"
    story: bd-123            # optional: tracker id of the story that will discharge it
```

machinery writes entries sorted by id; a hand-edited file may be in any order. `id` and `reason`
are required. An entry names an obligation, or an `act` id that no code serves yet. Unknown
keys, duplicate ids and unknown ids are an ERROR wherever the file is read. A proof obligation is
not owed (section 23.2): an entry that names a `pf` id is
`ERROR  proof: <id> is in <owed file>; a proof obligation is not owed: it awaits a machine-checked proof, which this version cannot give; remove the entry`
wherever the file is read. A missing file is an empty list.

**A file with a problem.** An owed file that cannot be read, is not YAML or has an unknown
key has no entries to trust, and it is never read as an empty list. Every command that works in
the project then prints, on stderr and with nothing on stdout,
`ERROR  <owed file>: <error>; an owed list that does not parse is not read as empty: fix the file`
and exits 1: `status`, `verify`, `check`, `plan`, `landing` and the rest alike. For an empty
file `<error>` is
`the file is empty; write "version: 1" and "owed: []" in it, or delete it (a missing file is an empty list)`.
A file that parses and has a problem of its own (a version other than 1, an entry without an
id or a reason, an id listed twice) is refused the same way, before any stage runs: one
`ERROR  <owed file>: <problem>` line per problem, in file order (`duplicate id <id>`,
`<id>: reason is required`), then
`ERROR  <owed file>: fix the file; an owed list with a problem is not read`, and exit 1. An
entry that names an id the design does not have is not such a problem: it is a finding of the
stages that compare the list with the design, as before. `machinery adopt`
refuses with the same lines before it writes anything (the first after `machinery: `, exit 1),
`machinery assess` reports the problems of the snapshot's owed file as ERRORs of its `design`
section, and the hooks hold the lines, joined by `; `, as their one finding (section 21.1). machinery itself writes
the file through a YAML encoder, every value included, so what it writes always parses back.

`machinery adopt` writes three reasons (section 17.2, step 3), each followed by
` (<short sha>)`: `unproven at adoption`, `claimed at adoption` for an id a test already claimed,
and `planned at adoption` for an id the project had marked planned, with its `story`. The last
two are read back for as long as the entry keeps them: `machinery plan` wires the evidence of an
entry whose reason begins `claimed at adoption` instead of giving it a story of its own
(section 15.2), and `machinery status` counts an entry whose reason begins
`planned at adoption` as planned (section 14). Rewording the reason of an entry ends that for
the entry. `owed sync` treats these entries like any other: one that is proven is removed.

The owed list is the single ratchet of the method. In a new project nearly everything is owed
right after the skeleton; each story proves some ids and removes them. In an existing project the
owed list is the baseline of what was never proven.

### 11.2 `machinery owed sync`

```
machinery owed sync [--prune-only] [--allow-dirty]
```

The owed list records what the committed design, tests and configuration prove, so before it
reads anything `owed sync` refuses, without `--allow-dirty`, while the working tree has an
uncommitted change (`git status --porcelain=v2`, read as section 10.1 says: changed, added,
deleted or untracked, a rename by both of its paths, so a test file moved out of `trace.tests`
counts by its old path) in a file that can change a verdict: `machinery.yaml`,
`design/adoption.yaml` (section 2.1), `design/excused.yaml` (section 2.2), the status file
(section 4.1), a design source (section 10.1) or a file under `trace.tests`. It prints
`ERROR  owed sync: uncommitted changes in files that can change a verdict: <files>: commit them, or pass --allow-dirty to sync against the working tree`,
`<files>` sorted and each once, the first five and then `and <n> more`, writes nothing and exits
1. A change anywhere else, in the code say, does not stop it: the evidence of a run says what it
says whatever the code is now, and the commit that carries the pruned list is held to section 10.1
like any other. With `--allow-dirty` it does not refuse, and it reads the evidence as
`verify --allow-dirty` does: a run whose header says `"dirty":true` is used. Without it such a
run is not evidence, as for `verify` (section 12).

Reads the evidence exactly as `verify` does (section 12). While a receipts file is refused
(section 10.2) or a run is incomplete, it writes nothing, whatever the other runs prove: it
prints the finding `verify` has for each such file as `ERROR  <finding>` and exits 1. A receipt
whose test claims nothing proves nothing here either. Otherwise it rewrites `owed.yaml`:

- removes every entry whose id is proven; a partly run id, and an id no claimant of which can
  run here, are not proven (section 10.3), nor is an id the judgment per platform leaves not
  proven (section 10.4), nor a settling id (section 10.5), nor a run missing id (section 10.2), and their entries
  stay;
- unless `--prune-only`, adds every obligation that is neither proven nor listed, with the reason
  `unproven at <short sha>`, and an id not on every platform (section 10.4) that every other
  listed platform proves with the reason `no pass on <platforms> at <short sha>`, `<platforms>`
  the listed platforms on which it is unproven, sorted and separated by `, `;
- keeps existing reasons and story fields.

It prints `owed: <n> kept, <n> added, <n> removed` and exits 0. It refuses with
`ERROR  no complete run valid for <short sha>: run the tests through machinery run first` (exit 1)
when there is no complete run valid for the current commit, and when the owed file has problems.
An owed file that does not parse stops it first, as it stops every command (section 11.1).
`machinery owed list` prints one line per entry, `<id>  <reason>` followed by two spaces and the
story when there is one, then `owed: <n> entries` (`1 entry`). Because of section 10.1, the sequence
`machinery run`, `machinery owed sync`, commit, `machinery verify` works without running the
tests twice.

### 11.3 Stage `ratchet` (`machinery check --base <git-ref>`)

Compares the current state with the same files at `<git-ref>` (read with `git ls-tree` and
`git cat-file`, section 10.1). An unknown ref is a usage error (section 3.3). Nothing
that was established at the base may quietly stop being established:

| Rule | Finding |
|---|---|
| `proven-to-owed` | An id that was an obligation at the base and was not owed there is owed now: `ERROR  ratchet: <id> was proven at <ref> and is owed now; remove the entry from the owed file (docs/formats.md section 11.1)`. New obligations may be owed. An id whose entry has exactly the reason `owed sync` gives an id not on every platform, `no pass on <platforms> at <short sha>` (section 11.2), lacks only platforms the base did not ask for and is `warn   ratchet: <id> was proven at <ref> and is owed now for a platform added since: <platforms>`. Exactly means: `<platforms>` is one or more platform names separated by `, `, sorted, each once, each listed in `evidence.platforms` now and not at the base, and `<short sha>` is hex that names a commit of this repository; any other reason is the ERROR. A base without `evidence.platforms` listed none. The ratchet reads the reason, not evidence: an entry written by hand with a reason of that shape passes as a warning too (a named limit, section 10.4). |
| `scope-narrowed` | A scope glob of the base is missing now: `ERROR  ratchet: scope narrowed: <glob>`. |
| `stage-disabled` | A stage that applied at the base no longer applies because its config key is gone: `ERROR  ratchet: stage disabled: <stage> applied at <ref> and <key> is gone now`. Deleting a block of `machinery.yaml` or of `design/adoption.yaml`, or that file, does not switch a gate off. Stage `machines` applies with `design.machines` or `import.machines`, and stage `failure-modes` with `design.failure_modes` or `import.failure_modes`: moving from one to the other keeps it on. |
| `obligation-removed` | An obligation of the base the design no longer declares: `warn   ratchet: obligation removed since <ref>: <id>`. A design may retire a promise; it may not do so unseen. |
| `demoted` | An `act` or obligation id of the base (owed or proven there) is proposed now (section 4.1): `ERROR  ratchet: demoted to proposed: <id>; proposed is for candidates, not a way out of an obligation`. |
| `retired` | An `act` or obligation id that was proven at the base (not owed there) is retired now: `warn   ratchet: retired: <id> (<reason>)`. Retiring an id that was owed at the base prints nothing; the entry is the record. |
| `tier-lowered` | An id has a lower tier than at the base: `ERROR  ratchet: tier lowered: <id> <old> -> <new>`, unless the risk file records the lowering under `lowered:` (section 23), which prints as `warn` with the recorded reason. |
| `baseline-grew` | The file configured by `constraints.baseline` or `tests.baseline` has an entry the base did not have, unless the entry's file is newly in scope (it matches a scope glob the base did not have and was outside the base's scope). For `unit-test` the finding is `ERROR  ratchet: baseline grew: unit-test <subject>; remove the new baseline entry: the baseline holds the tests the project had at adoption; a new unit test goes under a path of tests.unit, or end to end under an e2e root (docs/formats.md section 11.3)`. For other rules it is `ERROR  ratchet: baseline grew: <rule> <subject>; remove the new baseline entry (docs/formats.md section 11.3)`. |
| `unit-allowed` | Each distinct `tests.unit.paths` glob the base did not list, compared as written, prints `warn   ratchet: unit tests allowed since <ref>: "<glob>" (<reason>)`. Dropping globs or changing only the reason prints nothing. |
| `supplementary` | Switching on `tests.unit.supplementary` prints `warn   ratchet: supplementary tests enabled since <ref> (<reason>)`. The new path warnings and the protections against promoting a unit test by widening roots still apply. |
| `unit-not-inherited` | With `tests.unit` set and supplementary tests disabled, at least one unit test file committed at `<ref>` must match the current `tests.unit.paths`. The base's scope, test-file patterns and e2e roots classify its files as in section 9.4. If no unit test file matches, `ERROR  ratchet: unit tests allowed in a project that had none at <ref>; a project without unit tests keeps none: write the test end to end under an e2e root and remove tests.unit` replaces all `unit-allowed` warnings. This applies even when the project records its first baseline in the change. |
| `e2e-widened` | Each effective e2e path glob or marked glob and text pair added since the base is reported, as is a unit test that became end to end by a retained marker. See below. |
| `spec-weakened` | A formal baseline acceptance (section 16.6) that the base did not have prints as `warn   ratchet: weakened since <ref>: <spec>: <change> (<reason>)`. |
| `waiver-added` | A waiver (section 6.7) whose rule and id pair the base's merged `machinery.yaml` and `design/adoption.yaml` did not have prints as `warn   ratchet: waiver added since <ref>: <rule> <id> (<reason>)`, one warning line per added waiver, sorted by rule then id. An added `unlinked` waiver whose `fm:<id>` is absent from the base's generated obligation list is `ERROR  ratchet: unlinked waiver for a new failure mode since <ref>: fm:<id>; link it or declare it with no_subject and a reason: only a failure mode the base already had may be waived`. With no generated obligation list at the base it is the usual warning. Line breaks within a value print as `\n` or `\r`. A waiver records a reviewed decision with its reason. Moving a waiver between the files, removing it, or changing only its reason prints nothing. With no configuration at the base, the ratchet stage is not applicable, so this rule prints nothing. |
| `rendering-off` | The tool compared the rendering beside a model at the base (`design.rendering` `tool`, which a base without the key had) and does not now: `warn   ratchet: rendering switched off: design.rendering was tool at <ref> and is <project|off> now`. A project whose house-style pass rewrites the Markdown changes it on purpose; the ratchet makes the change seen. |
| `review-off` | A review gate (section 15.10) that was required at the base is off now: `warn   ratchet: review switched off: review.<kind> was required at <ref> and is off now`. A project being adopted switches a gate off on purpose; the ratchet makes the change seen. |
| `adapter-widened` | The policy `evidence.adapter` (section 10.3) lets adapter evidence prove an id it could not prove at the base, or at a weaker granularity. Policies are compared by what they admit, not by how they are written: for each tier and each kind among `inv`, `sc`, `fm` and `ck`, the least granularity an adapter pass needs to prove such an id, `function`, `file`, or `never` (the kind is not in `allow` or the tier not in `tiers`). One finding per tier and change, `<kinds>` in the order `inv`, `sc`, `fm`, `ck`, separated by `, `: `ERROR  ratchet: adapter widened: <tier> <kinds> ids: never -> <granularity>; an id of a critical or vital area needs a receipt its test emits after its own assertions` for a critical or vital tier, and `warn   ratchet: adapter widened: <tier> <kinds> ids: <old> -> <new>` for every other change that admits more (`never -> function`, `never -> file`, `function -> file`, in this order within a tier, the tiers from routine to vital). For `evidence.adapter.sources`, compared as pairs of a `package` glob and a `files` glob: `warn   ratchet: adapter widened: evidence.adapter.sources: <package> <- <files> added`, one per package glob in the order written, with the file globs the base did not map from it; an entry with `dir: true` is the pair of its pattern and `dir: true`, which prints in the place of the file globs. `evidence.adapter.claims` `all` at the base and `any` now lets one claimant prove an id several claim: one finding per tier for which adapter evidence may now prove some kind, `<kinds>` those kinds, `ERROR  ratchet: adapter widened: <tier> <kinds> ids: claims all -> any; an id of a critical or vital area needs a receipt its test emits after its own assertions` for a critical or vital tier and `warn   ratchet: adapter widened: <tier> <kinds> ids: claims all -> any` for the others. For `evidence.adapter.excused`, compared as pairs of a `tests` glob and a `functions` pattern (none for an entry without `functions`): an entry with a pair the base did not have is `ratchet: adapter widened: evidence.adapter.excused: entry <n> <added|widened>: <pairs>: <reason>`, `widened` when the base had a pair of one of its `tests` globs and `added` otherwise, `<pairs>` the new ones as `tests <glob>[, functions <pattern>]` joined by `; `; it is an ERROR, followed by `; it covers a claimant of <id>, in a <tier> area (<areas>)` (the first such id, sorted), when the new pairs cover a claimant (section 10.3) of an id of a critical or vital area, and a warn otherwise. An entry of `design/excused.yaml` (section 2.2) is named `design/excused.yaml: entry <n>` in place of `evidence.adapter.excused: entry <n>`, and the pairs of the base are those of both files at the base: moving an entry from one file to the other raises nothing. For `evidence.junit.declares` (section 2), compared as the entries in force (the defaults of section 2, an entry written with the glob of a default taking its place): `warn   ratchet: adapter widened: evidence.junit.declares: "<glob>" changed`, one for every glob the base had whose pattern is different now or that is gone, sorted by glob, because a different pattern may count fewer declared tests and a file then passes on a partial run. Then `warn   ratchet: adapter widened: evidence.junit.declares: "<glob>" added`, one for every glob the base did not have, sorted by glob, because a file that no entry matched could get no pass from the adapter and can now, held to whatever the new pattern counts. A base without the key had the defaults. A base without the block had the defaults. Narrowing raises nothing, and neither does a policy written another way that admits the same. |
| `exempt-widened` | A glob of `evidence.exempt` (section 10.1) that the base did not list, compared as written: `ratchet: evidence exempt widened: "<base glob>" -> "<glob>": a run stays valid across a change to the files it matches` when it takes the place of a glob the base listed and that is gone now, whose fixed prefix (the part before its first wildcard, up to the last `/` there) begins with the fixed prefix of the new one, and `ratchet: evidence exempt added: "<glob>": a run stays valid across a change to the files it matches` otherwise, one finding per glob in the order written. Each is a warn, and an ERROR followed by `; the risk file has a critical or vital area (<areas>)` while the risk file has one, `<areas>` in the order of the file. Removing or narrowing a glob raises nothing. |
| `platform-removed` | A platform that `evidence.platforms` listed at the base and does not list now, the key removed included (section 10.4): `ratchet: evidence platform removed: <platform>: an id is now proven without being proven on it`, one finding per platform. Each is a warn, and an ERROR followed by `; the risk file has a critical or vital area (<areas>)` while the risk file has one, `<areas>` in the order of the file. Adding a platform raises nothing here: the ids it leaves without a pass are owed (`proven-to-owed`, above). |
| `settle-changed` | `evidence.settle` (section 10.5) differs from the base, a missing key counting as more than any number (a fail that stands). Lower now, the key set where the base had none included: `ratchet: evidence settle weakened: <old> -> <new>: fewer passing runs outweigh a fail at a commit`, a warn, and an ERROR followed by `; the risk file has a critical or vital area (<areas>)` while the risk file has one and the change lowers what an id of such an area needs (the larger of the value and 3). Higher now, the key removed included: `warn   ratchet: evidence settle raised: <old> -> <new>: ids may be owed again: more passing runs must follow a fail at a commit`. `<old>` and `<new>` are the numbers, `unset` for a missing key. |
| `vital-weakened` | A vital area of the base (section 23.1) states less now: `ERROR  ratchet: vital weakened: <area>: <what>; record it under lowered: in the risk file with a reason`, unless the risk file records that area and that `<what>` under `lowered:` (section 23), which prints as `warn   ratchet: vital weakened: <area>: <what> (<reason>)`. Adding or strengthening raises nothing. |
| `tiers-weakened` | The base declared its tiers (section 23): its risk file listed an area, or stated that no area is tiered. Now `design.risk` is gone, or its file does neither: `ERROR  ratchet: tiers weakened: <n> area(s) declared at <ref> and no tier declaration now; declare the areas again, or state in the risk file that no area is tiered (none: "<why>")`, and for a base that stated it, `ERROR  ratchet: tiers weakened: the statement at <ref> that no area is tiered is gone and nothing replaces it; restore it, or declare the areas`. Where the base listed areas and the risk file states now that no area is tiered: `warn   ratchet: tiers weakened: <n> area(s) declared at <ref>, and <risk file> states now that no area is tiered (<reason>)`; the statement is the record, and every id that loses its tier is a `tier-lowered` finding all the same. |

The `<what>` of `vital-weakened`, one finding per change, in the order the base's area lists its
parts (properties, then assumptions, then `core.paths`, then `core.entry`):

| Change against the base | `<what>` |
|---|---|
| No area of that name is in the risk file | `area removed` |
| A property of that name is gone | `property <name> removed` |
| A property's `statement` differs (white space at either end ignored) | `property <name>: statement changed` |
| A property's `kind` differs | `property <name>: kind <old> -> <new>` |
| An id of a property's `over` is gone | `property <name>: over <id> removed` |
| An assumption of that name is gone | `assumption <name> removed` |
| An id of an assumption's `evidence` is gone | `assumption <name>: evidence <id> removed` |
| A glob of `core.paths` is gone | `core path <glob> removed` |
| An entry of `core.entry` is gone | `core entry <entry> removed` |
| A `not_vital` entry the base did not have matches an id that a vital area held at the base | `not_vital <id> added` (the area is the first vital area of the base that held it) |

Parts are matched by name: a renamed property is one removed and one added. An area that is still
in the risk file at a lower tier is a lowering, which `tier-lowered` holds: `vital-weakened` says
nothing more about it. A removed area is one finding; its parts are not listed again. An id
added to `over` or `evidence`, a new property, assumption, glob or entry, and a new vital area
raise nothing. The ids a `not_vital` entry is matched against are the ids of the design now and
the obligations and actions of the base.

The `served-to-owed` rule reports an action in both models that was served and was not owed at
the base, and is owed and no longer served in the work tree:
`ERROR  ratchet: <act id> was served at <ref> and is owed now; restore the serving code and its machinery:serves marker (docs/formats.md section 8)`.
It reads serves markers as stage `trace` does (section 8), using the code and configuration on
each side of the comparison. An action that stays owed, stays served, loses its marker without
becoming owed, or is removed from the model raises no finding under this rule.

`checked:` counts obligations, scope globs, tiered ids and baseline entries compared, and, when the
base has a vital area, its vital areas. An unknown
ref is a usage error. A base at which the project has no `machinery.yaml` established nothing:
the stage is `not applicable: no machinery.yaml at <ref>: nothing was established there`.

The configuration at the base is the base's own `machinery.yaml` with the base's own
`design/adoption.yaml` merged into it when the base has one (section 2.1), and the entries of the
base's `design/excused.yaml` (section 2.2), as the configuration now is the files of the work
tree: a scope glob, a stage or a policy counts the same in
either file, and moving one from one file to the other changes nothing. The paths of the
obligations, the owed list, the risk file and the baselines at the base come from that
configuration.

**End-to-end roots (`e2e-widened`).** Compare distinct path globs and marked glob and text
pairs as written. A marked entry contributes every pair of one of its `paths` and one of its
`contains` texts. Effective path globs come from `tests.e2e`, or `trace.tests` when `tests.e2e`
is omitted. Removing a glob or pair produces no finding.

- An added path glob gives `warn   ratchet: e2e roots widened since <ref>: "<glob>"`.
- An added marked pair gives `warn   ratchet: e2e roots widened since <ref>: "<glob>" containing "<text>"`.
- Either warning is replaced by
  `ERROR  ratchet: e2e roots widened: <root> takes in unit tests of <ref>: <file> (and <n> more); a unit test does not become end to end by configuration: move the tests, or allow the path in tests.unit`
  when the added root matches a path recorded as `unit-test` in the base's tests baseline or a
  unit test file the base allowed under `tests.unit.paths` (section 9.4). `<root>` is `"<glob>"`
  for a path glob and `"<glob>" containing "<text>"` for a marked pair. An added marked pair
  matches a regular file if the path and text match the file committed at the base or the
  regular file at the same path in the work tree, so adding the entry and the marker in one
  change is still reported as configuration widening.
- A unit test file classified at the base that is now end to end by a retained marked pair
  and has no current e2e path root is counted once at the same regular-file path. If any such
  files exist, print one line:
  `warn   ratchet: <total> unit test file(s) of <ref> are end to end by marker now: <file> (and <n> more)`.

For both counted findings, use the first matching path in sorted order and omit
` (and <n> more)` for one match. For `unit-not-inherited` and `e2e-widened`, classification
of unit tests at the base uses the base scope, test-file patterns, roots and committed contents.
When the marked-root comparison cannot list or read files, it gives
`ERROR  ratchet: cannot compare marked e2e roots at <ref>: <error>`.

When the project is adopted now and was not adopted at `<ref>` (section 14, using the files
committed at `<ref>` for the base), the ratchet skips `proven-to-owed` and `served-to-owed` and
checks `baseline-grew` only for entries whose files were absent at `<ref>`. Files already at `<ref>` may enter the
baseline, and files added since `<ref>` may not, even with wider scope. An added `unlinked`
waiver gets the usual `waiver-added` warning. The stage prints one line:
`warn   ratchet: adopted since <ref>: the owed list and the baselines were first recorded by adoption and are not compared`.

## 12. Verify

Stage `verify` joins obligations to evidence.

Evidence is every receipts file in the receipts directory that is valid for the current commit
(section 10.1) and that `machinery run` produced and nothing changed since (section 10.2). When
the working tree has uncommitted changes outside the owed file, the receipts directory and the
property records, the evidence does not describe what is on disk: without `--allow-dirty` that
is `ERROR  working tree has uncommitted changes`. A file without an `end` line is
`ERROR  incomplete run: <file>` and its receipts are not used. A file whose header says
`dirty: true` is used only with `--allow-dirty`, and then the stage prints
`warn   dirty evidence: not valid for acceptance`. A run whose `end` line has a non-zero exit
prints `warn   run exited <n>: <file>`; its receipts are still used.

Per obligation:

| State | When |
|---|---|
| `failed` | At least one `fail` receipt that later passes at the commit do not outweigh (section 10.5). For a `cx` id: a receipt whose `replay` differs from the trace's `expect`. |
| `proven` | Not failed, at least one `pass` receipt, and for a `tc` id at least one `pass` receipt whose `effects` equal the case's effects as a set. For a `cx` id: a receipt whose `replay` equals the trace's `expect`. For an `fv` id: the formal stage finds nothing against the area (section 16.9); no receipt is involved. |
| `partial` | A `tc` id that is not failed, has a `pass` receipt, but no `pass` receipt observed every effect. |
| `partly run` | Not failed, an adapter pass that counts is used for the id, and a claimant of the id, not excused, is not satisfied at the commit (section 10.3, "Every claimant"). |
| `not on every platform` | `evidence.platforms` is set, the id is unproven on a listed platform, and some run used at the commit holds evidence of it (section 10.4). With `evidence.platforms` set, every state of this table is the one section 10.4 combines from the judgment of each listed platform. |
| `settling` | `evidence.settle` is set, a run used fails the id, and fewer runs pass it after its last fail than it needs (section 10.5). |
| `run missing` | A missing run that a complete run follows holds the id back: the runs used would prove it, and fewer runs after the latest missing run pass it than it needs (section 10.2). |
| `unproven` | Anything else, an id every claimant of which is excused included. `skip` receipts never count. |

For adapter receipts used under section 10.2, a `pass` counts in this table only when the policy
`evidence.adapter` lets it count for its id, and a `fail` counts regardless of that policy
(section 10.3). An id proven by such passes alone is proven by adapter, at function or at file
granularity, and is counted apart. With `evidence.adapter.claims: all`, an id for which such a
pass is used is proven only when every claimant of it that is not excused is satisfied at the
commit, by a verdict of the adapter or by a receipt its own test emitted, and is `partly run`
otherwise, also when a receipt a test emitted would prove it on its own; an id for which none
is used is judged by this table alone (section 10.3, "Every claimant").

Findings:

- `ERROR  receipts: <file>: not produced by machinery run; ...`,
  `ERROR  receipts: <file>: changed after the run; ...` and
  `ERROR  receipts: <file>: recorded by machinery run and no longer present; ...` (section 10.2,
  with the full text).
  Nothing in the file is used.
- `ERROR  receipt: <id>: <test> does not claim it; <what to do>` (section 10.2). A `pass` is not
  used; a `fail` still fails its obligation.
- `ERROR  receipt test-double: <file>: ignored receipts for <n> id(s); ...` (section 10.2, with
  the full text). None of those receipts are used.
- `ERROR  malformed receipts file: <file>: line <n>: <what>`; a receipt without `id` or without
  `test` is one (`<id>: receipt without test: name the test file in test`), and so is a receipt
  whose `source` is neither `adapter` nor `junit-xml` (`<id>: source must be adapter, junit-xml or absent, got "<value>"`),
  whose `source` is `adapter` or `junit-xml` and whose `granularity` is neither `function` nor `file`
  (`<id>: granularity must be function or file, got "<value>"`), that has a `granularity` and
  no `source` (`<id>: granularity without source: adapter`), or that has `source`, `granularity`,
  `tags` or `subtests` and is not one of the lines the adapter wrote before the end line of a
  run whose header names that adapter, `source` `adapter` for `go-test-json` and `junit-xml` for
  `junit-xml` (sections 10.3 and 10.6:
  `<id>: source, granularity, tags and subtests are written only by the run adapter: a test that emits receipts leaves them out`).
  Such a line is not read. A file whose first
  line is not a run header is not a receipts file and is ignored.
- `ERROR  unknown id in receipt: <id>` (an `act` id is not an obligation), and for a proposed or
  retired id (section 4.1) `ERROR  proposed id in receipt: <id>; a proposed id yields no obligation:
  drop the receipt, or take the id out of <status file>` (`retired`). For a proof obligation
  (section 23.2) it is `ERROR  proof id in receipt: <id>; tests do not discharge a proof obligation: drop the receipt`.
- `ERROR  unexpected effect: <id> observed <name>` when a receipt lists an effect the case does
  not have.
- `ERROR  failed: <id> (<test>)`.
- `ERROR  counterexample reproduced on the real system: <id>: a real bug; fix the code, or record
  the run as a finding with a story` and `ERROR  counterexample did not reproduce: <id>: the model
  is presumed wrong; fix the model, not the property` (section 16.10).
- `ERROR  unproven: <id>` for an obligation that is `unproven` or `partial` and not owed.
- `warn   adapter: <id> not counted: a test that names it passed (<granularity> granularity); <reason>`
  for an id that is not proven, is neither partly run nor an id no claimant of which can run
  here, and has an adapter pass the policy does not let count (section 10.3, with the reasons).
  Owed or not, the id is unproven.
- `ERROR  partly run: <id>: <n> of <m> claimants passed: run the claimants without a pass at this commit, or excuse those that cannot run here in <excused place>`,
  with ` (<k> claimant(s) excused)` after `passed` when some are, for a partly run id that is
  not owed, in place of `unproven: <id>`, and the same line as a `warn` for one that is owed.
  Then one line per claimant that is not satisfied (section 10.3):
  `warn   partly run: <id>: no verdict: <claimant>` for one the adapter can judge
  (`skipped: <claimant>` for one whose receipt is a `skip`, a file with no test function whose
  set ran in full with a skip included), `<claimant>` as `<file>::<function>` or `<file>` (a file
  with no test function whose set was cut by a filter, a build tag or a failure is a file the
  adapter cannot judge, section 10.3), and for a file the adapter cannot judge
  `warn   partly run: <id>: <file>: cannot be judged by the adapter (<why>); <what to do>`,
  `<why>` as in section 10.3 ("A file the adapter cannot judge"), `<what to do>` as
  `fix the file so that it can be read as Go, or give it an excused entry with a reason` for
  `cannot be read as Go: ...`,
  `put the marker above a test function, emit a receipt from its own test, or give it an excused entry with a reason`
  for `it carries a build constraint: it may not have been built`,
  `run its whole set, every test function of its package, in one run, emit a receipt from its own test, or give it an excused entry with a reason`
  for `no test function; its set did not run in full`, and otherwise as
  `it needs a receipt its own test emits, a sources entry if it is a staged Go source, or an excused entry with a reason`,
  followed for `not a Go file` by `; if the file is not a test (a README, a golden file), remove its marker for the id`.
  `<excused place>` is `design/excused.yaml` when the project has that file and
  `evidence.adapter.excused` otherwise (section 10.3).
  Without `--partly` they print for the first ten partly run ids, sorted, up to three for each
  id, the first in the order they print; when some are left out,
  `warn   partly run: <k> more claimant(s) without a pass: machinery verify --partly lists every one`
  follows them, `<k>` counting every line left out, and it prints after every other line that
  begins `partly run: `. With `--partly` every one of them prints.
- `ERROR  no claimant can run here: <id>: <k> claimant(s) excused: run a claimant of it here and narrow <excused place>, or prove it with a receipt a test emits`
  for an id every claimant of which is excused and that is not proven otherwise, in place of
  `unproven: <id>`, and the same line as a `warn` for one that is owed (section 10.3).
- With `evidence.platforms` set, for an id that the judgment per platform leaves neither proven
  nor failed and that has evidence on some platform, one line,
  `ERROR  <state>: <id>: <state> on <platform>[ (<n> of <m> claimants passed)], ...: <what to do>`
  (section 10.4, with the texts), for one that is not owed, and the same line as a `warn` for one
  that is owed, in place of `unproven: <id>` and of `partly run: <id>: <n> of <m> ...`. Its
  claimants without a pass on each platform where it is partly run print as below, whatever its
  state, with `on <platform>: ` before what each lacks.
- For a partly run id, an id no claimant of which can run here, an id judged per platform, a
  settling id (section 10.5) and a run missing id (section 10.2), the line of that state is
  the only line of the id about why it is not proven: `unproven: <id>` and
  `adapter: <id> not counted` do not print for it, whatever its adapter passes and the policy
  give. The claimants without a pass and the other findings of the id print as for any id.
- `warn   by its set: <id>: <file>: no test function of its own; every test function of its package passed in one run`
  for every claimant of an id under the rule of every claimant that its set satisfied (section
  10.3), proven or partly run; with `--story` for the ids of the story only.
- `warn   excused: <id>: proven (<k> claimant(s) excused)` for a proven id with claimants
  excused, `warn   adapter excused: entry <n>: ...` once per entry, with its globs and patterns
  under `--partly`, and the ERRORs of a glob or a pattern through which an entry covers no
  claimant (section 10.3, with the texts).
- `warn   run: <file>: made at <short sha>, valid at HEAD through <n> commit(s)`, once for
  every run used that was made at an earlier commit (section 10.1), each followed by
  `warn   run: <file>: evidence.exempt "<glob>" exempted <k> path(s) changed since <short sha>`
  for every glob of `evidence.exempt`, in the order written (section 10.1). They are a record,
  not a judgment; with `--story` and `--affected` they print all the same.
- `warn   platforms: <platform> (<n> run(s)[, <k> stated]), ...`, once whenever a run is used
  (section 10.4), with or without `evidence.platforms`. It is a record, not a judgment; with
  `--story` and `--affected` it prints all the same.
- `warn   adapter environment: <file>: <what the header recorded>`, once for every adapter run
  that is used (section 10.3, with the text). It is a record: environments that differ between
  runs at the same commit are no finding. With `--story` it prints for every such run.
- `ERROR  settling: <id>: <k> of <N> passes since the last fail: run its tests again at this commit through machinery run`
  for a settling id that is not owed, and the same line as a `warn` for one that is owed (section
  10.5), in place of `failed: <id> (<test>)`.
- `warn   ledger: <n> run(s) at a commit valid at HEAD have no receipts file that matches what machinery run recorded: <file>, ...; their verdicts are unknown, and a fail may have been removed: run the tests again at this commit through machinery run`,
  once while the ledger holds a missing run that is not outweighed (section 10.2), with `--story` and `--affected` all the
  same, and `ERROR  run missing: <id>: <k> of <N> passes since the last missing run: run its tests again at this commit through machinery run`
  for a run missing id that is not owed, the same line as a `warn` for one that is owed.
- `warn   inconsistent: <n> id(s) failed in some runs and passed in others`, once when a run used
  fails an id that another passes, then
  `warn   inconsistent: <id>: <f> failing and <p> passing run(s): <outcome>, ...` for each of the
  first ten such ids, sorted, and
  `warn   inconsistent: <k> more id(s): machinery verify --inconsistent lists every one` when some
  are left out (section 10.5). They are a record, whatever the state of the id; with
  `--inconsistent` every id prints.
- `ERROR  stale owed entry: <id> is proven` for an owed id that is proven. Run
  `machinery owed sync --prune-only`.
- `ERROR  unknown owed id: <id>`.

When no complete run exists for the current commit the stage is
`not demonstrated: no evidence at <short sha>`.

`checked:` counts obligations, proven, partial, owed and receipts. `receipts` is the number of
receipt lines read from the runs that are used; a `pass` that is not used is among them and has
its ERROR. When an id is proven by adapter (section 10.3), the count of the proven is followed
by how many of them that is, each part only when it counts something:
`14 proven, 3 by adapter at function granularity, 2 by adapter at file granularity, 0 partial`.
The ids that are partly run follow `partial` when there are any: `0 partial, 2 partly run, 3 owed`.
The ids not on every platform follow them when there are any:
`0 partial, 2 not on every platform, 3 owed`. The settling ids follow them when there are any:
`0 partial, 1 settling, 3 owed`. The run missing ids follow them when there are any:
`0 partial, 1 run missing, 3 owed`.

`--partly` names every claimant without a pass of the partly run ids, lists the globs and
patterns of every excused entry, and prints on standard
error, before the stage block, one line per test whose adapter passes at the commit record a
different number of subtests (section 10.3) in different runs:
`machinery verify: hint: <test>: subtests differ between runs at <short sha>: <k> in <receipts file>, <k> in <receipts file>`,
the tests and the files sorted, a `pass` without `subtests` counted as 0. A parent test whose
cases an environment variable selects shows there. It is a hint, not a finding: the stage block
and the exit code are those of `verify` without it. With `--story` or `--affected` the hints
and the claimants are those of the selected ids.

When the risk file has a vital area, the stage also prints, so that its evidence never reads as
more than it is (section 23.2): `warn   proofs awaiting: <n>`, the number of proof obligations;
`warn   vital: <id> proven (by test and model; proof awaited)` for every id a property is over
that the evidence proves; and `warn   assumed, unproven: <area> <name>: <statement>` for every
assumption whose evidence is owed. With `--story` they are limited to the vital areas of the
story's ids and to those ids.

This is how a noop shows up. A skeleton moves state for real but its effects do nothing, so its
tests observe the target state and no effects: the case is `partial`, therefore owed. When a story
makes the effect real and the test observes it, the case becomes `proven` and leaves the list.

`--story <id>` judges only the ids of that backlog story (section 15.1); every other obligation is
ignored except for `failed` ones, which always print. A refused receipts file, an incomplete
run and `receipt: <id>: <test> does not claim it` (section 10.2) always print too, whatever id
they name. The `adapter: <id> not counted` warning, the `partly run`, `no claimant can run here`,
`not on every platform`, `partial` (section 10.4), `settling` and `inconsistent` (section 10.5), `run missing` (section 10.2),
`excused: <id>` and `by its set: <id>` lines and the claimants without a pass print for the ids of
the story only;
the lines of the excused entries always print.

### 12.1 Targeted runs: `machinery affected`

Testing shifts right: per change, run what the change can break; run everything once, at the end
(section 12.2).

`machinery affected --base <ref>` prints, one per line and sorted, the obligation ids touched by
the difference between `<ref>` and the working tree: what is committed or staged since `<ref>`
(`git diff-index --cached <ref>`) and what `git status` reports, read as section 10.1 says
(untracked files and both paths of a rename included; a copy is its new path):

1. ids whose entry in `obligations.json` is new or differs from the base (title, effects);
2. ids named by a `machinery:verifies` tag, or claimed by a verifies or scenarios marker
   (section 8.1), in a changed test file;
3. for each `act` id named by a `machinery:serves` tag or a serves marker in a changed code file:
   every `tc` id of
   the entity's lifecycle machine whose trigger is that action's event, and every `inv` id the
   action `preserves`;
4. every `tc` id of a machine whose file changed,
5. for each formal manifest whose `sources.paths` globs match a changed path, every
   obligation in its areas (including the model and its replays), obligations derived
   from actions in those areas by rule 3, and its assumption evidence IDs,
6. checker obligations whose subject is selected by these rules, or shares a declared
   risk area with a selected ID. Include system and entity subjects on any nonempty
   selection, since the design has no narrower dependency for them. Apply this
   expansion once to the original selection, including actions. An outcome expands
   explicit IDs the same way. Each checker obligation still needs its own observation.

When a changed file in scope under `trace.code` or under `trace.tests` contributes no
obligation, widen to all obligations. This applies per file even when another file has a
known mapping, including removed files. With no trace block use the project scope.
For a changed file still carrying mappings, include the IDs from its trace tags
at the base too, resolved against the active design. Removing the last mapping still
widens selection. A change to `machinery.yaml`, the adoption or excused file, a build
manifest, a formal manifest, declared facts or a configured checker evidence file
also widens selection. The first such path in lexical order
prints on stderr as `affected: uncertain impact of <path>, selecting the full suite`.
The same selection applies to listing, running and verifying. A full selection runs the
command without `MACHINERY_ONLY`, even with zero known obligations. A missing or malformed
formal manifest cannot establish a narrower selection. These mappings are conservative
hints for iteration and do not establish completeness.

Rule 1 compares the design as it is now with `obligations.json` at the base, so it is right
before `machinery gen` ran. In rule 3 the cases of an action are its `on:<action>` transitions,
their guard-clause cases and the `ignore:<action>` cases.

With nothing touched it prints nothing and exits 0.

`machinery run --affected --base <ref> -- <command>` computes the same list and exports it as
`MACHINERY_ONLY`. Outside the full-suite fallback an empty list runs nothing and exits 0. `--affected` and `--base`
go together. `machinery verify --affected --base <ref>` reports `unproven`, `partly run`,
`no claimant can run here`, `not on every platform`, `partial` (section 10.4), `settling`
(section 10.5) and `run missing` (section 10.2) as ERRORs only for those ids, prints the `inconsistent` lines of those ids only,
and names the claimants without a pass of those ids only; the lines of the excused entries always
print. A targeted verify is a check for one change; only a full `verify` supports a landing.

### 12.2 The end gate: `machinery landing`

```
machinery landing --base <ref> [--stack "<description>"] [--repair] [--review <file> [--intent <text>]] [-- <command> [args...]]
machinery landing --clear-red --reason "<text>"
```

Before counting an attempt, use the common ancestor supplied as the base and
the revised tests rule of section 12.3. If any such test changed, require the
independent review from that section at a clean commit. Use the inferred outcome
without additional IDs and with the same intent. A supplied review is always
checked. A missing required review, rejection, stale scope or invalid record
blocks landing before running the suite, without setting or clearing a red marker.
Other outcome review requirements still belong to the acceptance workflow.
A landing does not authorize changes to business meaning.

Runs, in order and stopping at the first that does not pass: `machinery check --base <ref>`,
recorded as `machinery check` records it (section 14);
`machinery formal check --verify` when the project has formal models (section 16.9); the
project's whole end-to-end suite through `machinery run` (the command after `--`, else
`commands.e2e`); `machinery verify`; and with `--probe` (optionally `--probe-max <n>`) stage
`probe` over the proven transition cases (section 20). It prints the stage blocks of each and one final line:

```
landing: <passed|failed> at <short sha> (attempt <n>, fix-forward <k> of 2)
```

The whole suite runs once, at the head that is ready, not per story. machinery counts attempts
per branch in `<git common dir>/machinery/landing.json`: an attempt at a new head after a failed
attempt is a fix-forward. After two fix-forwards a further failure also prints
`stop: two fix-forwards used; return the failing stories to the backlog`. The count is a report:
it never turns a passing landing into a failing one. A passed landing resets it. A repeated
attempt at the same head raises the attempt number only. With neither a command after `--` nor
`commands.e2e` it is a config error and nothing is counted.

**A red integration branch.** A landing that fails writes `<git common dir>/machinery/red.json`,
which every worktree of the repository shares:

```json
{"version": 1, "commit": "<full sha>", "base": "<the --base ref>", "stages": ["<stage>"]}
```

`commit` is the head the landing failed at. `stages` lists, in the order they ran, the stages
whose outcome was failed or not demonstrated; the end-to-end suite is `run` when its command did
not start or exited non-zero. A later failure rewrites the file; a landing that passes removes it.
While the file exists the integration branch is red, and two commands refuse to move work onto
it:

- `machinery landing` at a head other than the marker's commit (another attempt at the red head
  is allowed);
- `machinery accept --close` (section 15.6).

Both print `ERROR  the integration branch is red since <short sha> (<stages>): repair or revert
first` and exit 1 before anything runs or is written, unless given `--repair`. With `--repair` a
landing runs as usual (a fix-forward is still counted), and `accept --close` first appends
`machinery:repair <short sha of the red commit>` to the story's notes. `--repair` on `accept`
needs `--close`; without a red marker it changes nothing.

`machinery landing --clear-red --reason "<text>"` removes the marker after a revert, prints
`red: cleared <short sha> (<stages>): <reason>`, or `red: none` when there is no marker, and
exits 0. It runs nothing else, takes no `--base`, and an empty reason is a usage error.
`machinery status` prints the red line first (section 14).

### 12.3 An outcome without a scheduler

```
machinery outcome --base <ref> [--ids <id>,... | --all] [--intent <text>] [--json]
machinery outcome --base <ref> [--ids <id>,... | --all] [--intent <text>] --gate [--review <file>] [--json]
machinery outcome --base <ref> [--ids <id>,... | --all] [--intent <text>] --record <kind> --actor <name> [fields]
```

Use the accepted base, an ancestor of HEAD or HEAD itself. Resolve it once. The caller
chooses that base and the intent. CI should supply both independently of the builder.
This command reads no backlog, takes no locks, runs no test command and changes no
tracker, review file, wave, landing or receipt. A project with a tracker can use it too.
The outcome is a local decision. It cannot close a story, authorize changed business
meaning, discharge a mathematical proof or replace landing.

**Preview.** Union the active IDs supplied by repeatable `--ids` with the affected
obligations of section 12.1 and the actions those mappings used. Include all active IDs
on uncertain impact, a changed build manifest or a change to the configuration, adoption
or excused files, design sources or formal directory. List the latter contract paths
separately. Require independent review when any of them change or the highest applicable
tier is consequential or higher.

Also require review for a changed test file that carried an eligible verifies tag at
the base, using the trace rules at that base. An edit is exempt from this rule
only if both conditions hold:

- Every changed path matches `trace.tests` and none is also in-scope `trace.code`.
- The file retains all previous lines in order, including their terminators.

Report the original path once as `test revised: <path>` and in `revised_tests`,
even if the file or tag is gone. New files alone do not trigger this rule.
An inserted guard can hide a regression when an implementation and its test
change together. The comparison cannot establish semantic equivalence. Test-only
insertions, new files and untagged helpers can also alter what a suite observes.
Use trusted base selection, independent cases and risk-based review.
An explicit selection can only add work. Use `--all` instead of `--ids` to select all active IDs. Reject an
unknown or inactive ID. An empty preview or a dirty tree can guide iteration.

Text shows the revision, scope, tier, review requirement, reasons to widen, changed
promises, IDs with their titles and evidence states, and the verdict. JSON version 1
has `version, base, commit, scope, intent, dirty, tier, review_required, full_reason,
contract_changes, revised_tests, claims, verdict, findings`. Each claim gives `id, title, state, owed`.
An action has state `action`, separate from execution evidence. Sort paths and IDs.
The scope key is the SHA-256 hex of a versioned JSON tuple binding the project path
inside git, full base and HEAD, contract hash, intent, tier and sorted IDs. The verdict
is `preview` until gated. A preview exits 0 even with outstanding obligations.

**Gate.** Require a clean commit, at least one obligation, checks with the base ratchet
and without the tracker, section 12 verification for these IDs, and the same per-ID,
debt, formal model, replay and vital checks as a story (section 15.6). An action alone
cannot demonstrate an outcome. The command computes the evidence directly. No separate
proof post is needed for routine work under unchanged commitments. Require the review
below when indicated. A supplied review always counts, including a rejection.
Print `passed` (exit 0) or `blocked` (exit 1) with findings, including warnings.
Usage errors exit 2. Invalid inputs and operational failures may exit before rendering.

**Portable review.** A record command emits one JSON line on stdout. Store the lines
outside the working tree or in ignored local storage. The trusted harness supplies
actor names, preserves the order and integrity of the records, and delivers the
verifier a fresh context. Each record binds `version: 1`, `scope`, `kind`, `actor`
and, when provided, `session` and `agent` from section 15.1. Use a clean commit and
a single word for the actor. A review consists of exactly these lines, in order:

1. `--record build` after the builder has demonstrated the outcome. Recheck all
   automatic gate conditions before emitting this line.
2. `--record predict --observation <disproof> --expect <expectation>` from an independent
   verifier before reading the builder's evidence. Recording this does not read receipts.
3. `--record accept|reject --observed <result>` by that same verifier context.

Use the same base, IDs and intent for all three. Refuse malformed records, blank required
fields, mismatched scope, self-review, a shared session with the same agent, and a
verdict from another context. Apply the session warnings of section 15.6. An explicit
rejection blocks. A new commit requires new records, even for exempt paths. The gate
always rechecks the current evidence. These are attributed statements. The tool cannot
authenticate authors, prove when they read a document or establish honesty.

### 12.4 Coordinate work on a shared base

```
machinery overlap --base <ref> --peer <project-root> [--json]
```

Compare the current project and a second checkout of the same project. The peer path
is relative to the invocation directory. Resolve the base once in the current project.
It must be an ancestor of both heads. Require different roots and the same project path
within git. Include committed and pending work, including untracked files. No backlog,
wave, worktree creation, network or test run is needed.

Compute section 12.3 impact on both sides. Report the intersection of changed paths,
active IDs (including actions) and risk areas of every tier. A change to evidence for a
vital assumption also touches its area. A full selection, an unmapped path even outside
the trace globs, an unreadable design inventory, or a side with no mapped work makes independence unknown. Name the
side and reason. Any intersection or uncertainty gives `coordinate` (exit 1). Otherwise
report `disjoint` (exit 0). An unreadable checkout or incompatible base is an error.
JSON version 1 gives `version, base, current, peer, paths, ids, areas, unknown, decision`,
with full commit IDs, sorted lists and no absolute paths.

This is a read-only snapshot for dispatch and replanning. Disjoint means no known shared
dependency. Rerun after changes. It does not predict future files, certify semantic
independence, allow modifying a frozen contract or make evidence transferable.
Explicit story scope and the existing freeze remain authoritative in a coordinated wave.

## 13. Proof

```
machinery proof [--ids <id>,<id>...] [--prefix <id prefix>] [--story <id> [--post]]
                [--limit "<text>"]... [--learning "<text>"]... [--observation "<kind>: <text>"]...
```

Prints a block for the selected obligations (all obligations when no selector is given), from the
evidence at the current commit:

```
PROOF
commit:   <full sha>
tier:     <highest tier among the selected ids> (<areas>)
command:  <command of the run, one line per run>
adapter environment: <file>: <what the header of an adapter run recorded>
result:   <p> passed / <f> failed / <s> skipped, against <stack>
ledger: <n> run(s) at a commit valid at HEAD have no receipts file that matches what machinery run recorded: <file>, ...; ...
adapter:  <n> proven by adapter at function granularity, <n> proven by adapter at file granularity
criteria:
  <id> -> <test> -> pass: <observed>
  <id> -> <test> -> FAIL: <observed>
not proven:
  <id> (<state>)
  assumption <spec> <A-id>: <text>
limits:
  <a claim the change makes that is still unproven>
learnings:
  <a rule the next story or the planner should know>
observations:
  <kind>: <something seen outside this story's scope>
```

`--ids` and `--prefix` select the union; each must match something. A proof obligation
(section 23.2) has no evidence to select:
`usage: --ids: <id> is a proof obligation: it awaits a machine-checked proof and has no evidence to show`. Without evidence the block
has no `command:` line and `result:   no evidence at <short sha>`. The `, against <stack>` part is
left out when no run names a stack. An owed id prints under `not proven` as
`<id> (<state>, owed)`. A partly run id (section 10.3) prints as
`<id> (partly run: <n> of <m> claimants passed)`, with ` (<k> claimant(s) excused)` after
`passed` when some are and `, owed` after it when it is owed; an id that is not proven because
every claimant of it is excused ends with `, no claimant can run here` after the other parts:
`<id> (unproven, owed, no claimant can run here)`. A settling id (section 10.5) prints as
`<id> (settling: <k> of <N> passes since the last fail)`, with `, owed` after it when it is owed.
A run missing id (section 10.2) prints as
`<id> (run missing: <k> of <N> passes since the last missing run)`, with `, owed` after it when it
is owed, and while the ledger holds a missing run that is not outweighed the `ledger:` line of
section 10.2 follows the `result:` line, refused or not.
An id the judgment per platform leaves not
proven (section 10.4) prints as `<id> (<state>: <state> on <platform>[ (<n> of <m> claimants passed)], ...)`,
with `, owed` after it when it is owed. When a receipts file is refused (section 10.2) or a run is incomplete
(section 12), no count stands: the line is
`result:   <n> receipts file(s) refused: machinery verify names each and what to do`
and the exit code is 1, whatever the other runs prove. `--post` posts that block as it is.

An `adapter environment:` line follows the `command:` line of every adapter run, with the text
of section 10.3, whatever ids are selected.

The `adapter:` line prints only when a selected obligation is proven by adapter (section 10.3),
with the parts that count something: the block never shows such an id as if its test had
emitted the receipt. When an id has receipts of both kinds, its line shows one a test emitted. Its `pass` line under `criteria` ends with
` (by adapter at <granularity> granularity)`, before the words of a vital property, and
` (by adapter at <granularity> granularity, <k> claimant(s) excused)` for an id proven with
claimants excused (section 10.3). A selected
obligation that is not proven and has an adapter pass the policy does not let count prints under
`not proven` as `<id> (<state>, adapter pass not counted)`, after `owed` when it is owed.

`criteria` lists one line per selected obligation that has a receipt, sorted by id; an `fv` id
prints as `<id> -> formal -> pass: <n> run(s), <n> mutation(s) detected`. The `pass` line of an
id that a property of a vital area is over ends with ` (by test and model; proof awaited)`
(section 23.2). The line of an inconsistent id (section 10.5) ends with its history, the text of
its `inconsistent` line, after the adapter part and before the words of a vital property, so that
the proof shows what its counts leave out: the `pass` line of an id whose fails later passes
outweigh with ` (outweighed: <f> failing and <p> passing run(s): <outcome>, ...)`, and the line of
any other, a failed or a settling id, with ` (inconsistent: <f> failing and <p> passing run(s): <outcome>, ...)`. `not proven` lists the selected obligations that are partial, unproven or owed,
every unproven assumption of a formal model that covers a selected id, and, for every vital area
a selected id belongs to (the ids of the story, with `--story`), each of its proof obligations
as `<pf id> (awaiting proof)` and each assumption whose evidence is owed as
`assumed, unproven: <area> <name>: <statement>`. Exit 0 when every selected obligation is proven,
1 otherwise, 2 when a selector matches nothing; the lines of a vital area do not change it.

`limits`, `learnings` and `observations` are written by the author, one line per `--limit`,
`--learning` and `--observation` (each repeatable), in the order given; a part without one prints
`  none`. A newline inside a value becomes a space. An observation is `<kind>: <text>`, the kind one
of `bug`, `security`, `debt`, `perf` and `doc`; a value of another shape is a usage error
(`usage: --observation "<value>": write <kind>: <text>, the kind one of bug, security, debt, perf, doc`),
and so is an empty value.

`--story <id>` selects the ids of a backlog story. `--post` appends the block to the story's notes
after a line `machinery:proof <full sha> <actor>` (section 15.1), and after the block, in the same
note, one `machinery:learning <text>` line per learning and one `machinery:observation <kind>
<text>` line per observation: the lines `machinery learnings` and `machinery observations` read
(section 15.8).

## 14. Status

```
red: since <short sha> (<stages>): repair or revert first
project: <root directory name>
obligations: <n> (tc <n>, sc <n>, inv <n>, fm <n>)
tiers: routine <n>, consequential <n>, critical <n>, vital <n>
ids: <n> proposed, <n> owed, <n> required, <n> retired
proven: <n> (<n> by adapter at function granularity, <n> by adapter at file granularity)  partial: <n>  failed: <n>  owed: <n>  unproven and not owed: <n>
adapter, not counted: <n> (<kind> <n>, ...)
partly run: <n> (<kind> <n>, ...): <n> of <n> claimants passed
excused: <n> id(s) proven with <n> claimant(s) excused, <n> id(s) with no claimant that can run here
not on every platform: <n> (<kind> <n>, ...): not proven on <platform> (<n>), <platform> (<n>)
settling: <n> (<kind> <n>, ...)
inconsistent: <n> (<kind> <n>, ...): failed in some runs and passed in others
inconsistent: <id>: <f> failing and <p> passing run(s): <outcome>, ...
run missing: <n> (<kind> <n>, ...)
proofs awaiting: <n>
vital: <id> proven (by test and model; proof awaited)
assumed, unproven: <area> <name>: <statement>
owed without a story: <n>
owed, claimed by a test, no receipt yet: <n> (<kind> <n>, ...)
owed, no test names it: <n> (<kind> <n>, ...)
owed, planned: <n> (<kind> <n>, ...)
owed, proven by a receipt, still listed: <n> (<kind> <n>, ...)
owed, actions: <n> served by code, <n> not served
refused: <receipts file>: <why: the text of section 10.2 before the semicolon, or incomplete run>
ledger: <n> run(s) at a commit valid at HEAD have no receipts file that matches what machinery run recorded: <file>, ...; ...
evidence: <short sha> <clean|dirty>, <n> run(s), <n> receipt(s)
platforms: <platform> (<n> run(s)[, <k> stated]), ...
run: <receipts file>: made at <short sha>, valid at HEAD through <n> commit(s)
check: passed at <short sha>, valid at HEAD through <n> commit(s)
```

The `red` line prints only while the integration branch is red (section 12.2). The first count
line lists only kinds that occur, in the order `tc, sc, inv, fm, fv, cx, ck`. The `ids` line
counts every `act` and obligation id by its status (section 4.1): `owed` the ids the owed list
holds, `required` the remaining active ids, including actions. Only the next line
counts current evidence for obligations. Its `proven` count uses the evidence rules of
section 12 and makes no claim of mathematical proof. After its count of the proven it says, in parentheses,
how many of them are proven by adapter (section 10.3), by granularity, each part only when it
counts something and no parentheses when neither does. The line `adapter, not counted` prints
only when it counts something: the ids that are not proven and have an adapter pass the policy
`evidence.adapter` does not let count, by kind, a partly run id and an id no claimant of which
can run here excepted. The line `partly run` prints only when an id is partly run (section
10.3): those ids by kind, the sum of their claimants that passed and the sum of their claimants
that are not excused; `verify` names them and their claimants (section 12). The line
`excused` prints only when it counts something, each part only when it does: the proven ids
with claimants excused and how many claimants that is, and the ids that are not proven because
every claimant of them is excused. A partly run id that is not owed counts in
`unproven and not owed`. The line `not on every platform` prints only when an id is in that state
(section 10.4): those ids by kind, then each listed platform on which some of them are not
proven, sorted, with how many. Such an id that is not owed counts in `unproven and not owed` too.
An id that the judgment per platform leaves partly run counts in the `partly run` line, with the
claimants of every listed platform on which it is partly run. The line `settling` prints only when
an id is settling (section 10.5), those ids by kind; one that is not owed counts in `unproven and
not owed` too. The line `inconsistent` prints only when a run used fails an id that another
passes (section 10.5), those ids by kind, whatever their state. One line follows it for each of
the first ten such ids, sorted, `inconsistent: <id>: <f> failing and <p> passing run(s): <outcome>, ...`
as `verify` prints it, then `inconsistent: <k> more id(s): machinery verify --inconsistent lists every one`
when some are left out. The line `run missing` prints only when a missing run holds an id back
(section 10.2), those ids by kind; one that is not owed counts in `unproven and not owed` too.
The `tiers` line counts obligations by the tier of their area and is omitted when there is no
risk file; its `vital` part, and the `proofs awaiting`, `vital` and `assumed, unproven` lines, print only when the
risk file has a vital area (section 23.2): the number of proof obligations, one `vital` line per
id a property is over that the evidence proves, and one `assumed, unproven` line per assumption
whose evidence is owed, each group sorted.

The `owed,` lines print only in an adopted project: while the owed list holds an entry
with a reason `machinery adopt` wrote (section 11.1). They count the owed ids the design knows,
each obligation on the first line that applies:

| Line | Counts |
|---|---|
| `planned` | An entry planned at adoption (section 11.1), whatever names or proves it. |
| `proven by a receipt, still listed` | An id the evidence proves at the current commit (section 12): its entry is stale, and `owed sync` removes it. |
| `claimed by a test, no receipt yet` | An id a test file names, read statically as stage `trace` reads tags and markers (section 8), that no valid receipt proves. |
| `no test names it` | Every other one. |

The `claimed` and `no test names it` lines always print, in that order, then `planned`, `proven`
and `actions`, each only when it counts something. The kinds are listed in the order
`tc, sc, inv, fm, cx, ck`, only those that occur, and a count of zero prints as `0`. An owed
`act` id is in none of the four: an action is served, not claimed, and the `actions` line
counts the owed ones by whether code serves them. An `fv` id is proven by the formal stage
and is in no line. A claim is not evidence: the `claimed` line says where a receipt is all that
is missing.

One `refused` line prints per receipts file that section 10.2 refuses and per incomplete run
(section 12), after the `owed,` lines, and while the ledger holds a missing run that is not outweighed
its `ledger` line follows them (section 10.2). When there is no evidence the line is
`evidence: none at <short sha>`. After the `evidence` line, the `platforms` line says where the
runs used were made (section 10.4), and one `run` line per run used that was
made at an earlier commit says through how many commits it is valid at HEAD (section 10.1), in
the order of the receipts files. In an adopted project one `check` line follows, which says what the last
check recorded found (below). When
`backlog.tool` is set and the backlog can be read, one line follows per open intake item, sorted by
id: the summary line of `machinery intake status` (section 15.7),
`intake <id>: <n> of 7 steps done; next: <step>`; then the latest review of each kind (section 15.10):
`review backlog: <verdict> at <12 hex> by <actor>[, <n> issue(s)]` for the latest backlog review, and
`review <design|intake> <intake id>: <verdict> at <12 hex> by <actor>[, <n> issue(s)]` for the latest
review of that kind on each open intake item, by intake id, the 12 hex being the contract hash
the review was for; then, when a question is open (section 15.9),
`questions: <n> open, <k> held`; and last the lines of the closed stories whose acceptance the
story gate would not count at HEAD (below), `closed, acceptance void at HEAD: <n> (...)` and
`closed without acceptance: <n> (...)`, each only when it counts a story, its ids sorted, the first
three and then how many more. With `--no-backlog` or `MACHINERY_NO_BACKLOG=1` the backlog is not
read and, when `backlog.tool` is set, the one line `backlog: not read` stands in their place
(section 15.1): nothing is judged, and the line says so. When `bd` cannot be run or cannot list
the backlog, nothing is judged either, and one line says so in their place:
`closed stories: not judged: bd not runnable` or `closed stories: not judged: the backlog cannot be read`.
Exit 0, unless a usage or config error
stops `status` before it prints (2: an invalid configuration, and `--voided` under the switch,
without `backlog.tool` or with a `bd` that cannot be run), or a failure stops it after (1): the owed
file does not parse (section 11.1), a git command fails (section 10.1), or `--voided` cannot list
the backlog.

**Closed stories whose acceptance is void.** A story is closed once accepted (section 15.6), and
its acceptance is bound to the commit it was made at: a later commit can void it, and nothing but
`machinery story` would say so. `status` and stage `intake` (section 15.7) judge the closed
stories whose acceptance the story gate judges: every closed story of the backlog, but an intake
item and a design story, whose tier asks for a verifier (consequential, critical or vital, and
every capstone) and that names ids of its own or is a capstone (section 15.6). A routine story and
a design story have no acceptance the gate judges, so neither is reported, however many a project
has closed. The judgment is that of the gate on the proof, prediction and verdict lines of the
story (section 15.6), and only that part of the gate:

- an accept verdict counts at HEAD: nothing is reported;
- the story has an accept verdict and none counts: it is counted in
  `closed, acceptance void at HEAD: <n> (<id>, <id>, <id> and <k> more)`, with the reason the gate
  gives for its latest accept verdict, or, when another verdict counts, as the gate names it,
  `verdict <verdict> by <actor> at <short sha of HEAD>`;
- the story has no accept verdict (a verdict line without a commit is none): it is counted in
  `closed without acceptance: <n> (<id>, <id>, <id> and <k> more)`.

A story whose latest accept verdict resolves to a commit HEAD does not descend from (amended,
rebased, squashed, made on another branch) and none of whose verdicts counts is not judged: no
commit of the history of HEAD voided it, and a project that squashes its branches would see every
story it ever closed. A value that resolves to no commit (section 15.6) is judged, and reported
with that reason. A story voided before this version cannot be told from one the last commit
voided, so each line, like each finding of stage `intake`, is one count, not one line per story.
`status --voided` prints, in place of the two lines, one line per such story, the void ones first,
each kind sorted by id:

```
closed, acceptance void at HEAD: <id>: accepted at <short sha> by <actor>: <why>
closed without acceptance: <id>: <tier>, no accept verdict
```

`<short sha>` and `<why>` are as the story gate words them (section 15.6). The judgment reads the
backlog once, in the list the other backlog lines are read from, and git at most three times
besides reading HEAD, whatever the number of stories: one `cat-file --batch-check` that resolves
every commit the lines of those stories name, one `rev-list` from HEAD, which stops once it has
met every commit they resolve to, and one `diff-tree --stdin` that compares with HEAD each of
those HEAD descends from; a command with nothing to read is not run. A git command that fails
stops `status`, as section 10.1 says, so that no line reads as nothing found. `--voided` needs
the backlog: without `backlog.tool` or with a `bd` that cannot be run it is a config error
(section 15.1), a `bd list` that fails stops it, and under `--no-backlog` or
`MACHINERY_NO_BACKLOG=1` it is refused before anything runs:
`usage: --voided reads the backlog, which --no-backlog or MACHINERY_NO_BACKLOG=1 says not to read`.

**Checks recorded.** A check of the tool leaves a record, so that `status` can say what the tool
last found for the commit at hand. `machinery check` with every stage it has (no `--stage`;
`--base`, `--story` and `--no-backlog` keep every stage), and the check step of
`machinery landing` (section 12.2), record, once their stages have run, the commit they ran at and
their verdict, `passed` when the stages exit 0 and `failed` otherwise, in
`<git common dir>/machinery/checks/<key>/<full sha>.json`:

```json
{"version": 2, "commit": "<full sha>", "project": "<project>", "verdict": "passed", "tools": {"go":"<compiler>"}}
```

Check records include the Go compiler and applicable tool identities. For configured
models record the Modelith executable digest. When XState is enabled, record the
Node executable and XState package digests. For formal models include the applicable
pinned solver and reader identities. Ignore earlier formats. Never reuse a verdict
from a different selection. If a changed path invalidates the check, report that
path even if the change also affects which tools the project uses. Reading status
does not execute those programs. A toolchain.json
file is a build manifest. Changing a trace invalidates prior replay evidence even
if an evidence exemption would otherwise cover the file.

`<project>` is the project directory relative to the top of the work tree, `.` for the top, and
`<key>` the first 16 hex digits of the SHA-256 of `<project>`: each project of a repository has a
file of its own per commit, so projects that check one commit at the same time write different
files and none is shared. A later check of the project at the same commit writes its file anew:
the latest run at a commit is the one recorded. The records are in the git directory, which every
worktree of the clone shares and which no push or fetch carries, so they are local to one clone: a
gate that runs only in CI leaves none here. They stay; they are a few bytes each. A record that
cannot be read, does not parse, or names another commit, another project or a verdict other than
`passed` and `failed` counts as none.

A check of a tree with an uncommitted change (`git status --porcelain=v2`, read as section 10.1
says) in any path but a receipts file or a property record judged files HEAD does not hold, and
writes no record; an uncommitted change of the owed list, `design/adoption.yaml` or
`design/excused.yaml` blocks it too, although the dirty rule of a run leaves the owed file aside. It says so on stderr, after its stage
blocks, in one line:
`machinery check: not recorded: uncommitted changes in <files>; commit them and run machinery check again`,
`<files>` sorted, the first five and then `and <n> more`. Nothing is recorded outside a git
repository, before the first commit or on a usage or config error (exit 2), and the hooks
(section 21.1), `assess` and a rehearsal record nothing. The exit code of a check is that of its
stages (section 3.3), whatever happens to the record: a record that cannot be written is one line on
stderr, `machinery check: warning: not recorded: <path>: <why>`, `<path>` the record's own path
from the project root (never a temporary file the write went through) and `<why>` the system's
reason (`permission denied`, `not a directory`), and a git command that fails while the record
is made is `machinery check: warning: not recorded: git <arguments> exited <n>`, without the
directory or what git said, either of which may hold an absolute path.

In an adopted project with a commit, `status` prints exactly one `check` line, after the
`evidence` and `run` lines, one of:

```
check: passed at <short sha>
check: passed at <short sha>, valid at HEAD through <n> commit(s)
check: failed at <short sha>: fix what machinery check finds before work lands
check: failed at <short sha>, valid at HEAD through <n> commit(s): fix what machinery check finds before work lands
check: none recorded in this clone at <short sha>; run machinery check
check: none recorded in this clone at <short sha>; the check at <short sha> is void: <why>; run machinery check
```

It reads the nearest record of the project: the one at HEAD, else the first found walking from
HEAD to its parents, in their order, and on to theirs, through commits that cannot change what a
check finds. Those are the ancestors from which every path changed to HEAD is exempt by the rule of
section 10.1 for a run of an earlier commit, except the owed list, `design/adoption.yaml` and
`design/excused.yaml`: a change of one of them voids a check record, and only receipts files,
property records and paths a glob of `evidence.exempt` matches keep it. The rule is stricter than
that of a run because a check judges those three files itself (the owed list in stages `trace` and
`ratchet`, the adoption and excused files as its configuration), while what a run's tests do
depends on none of them. A `passed` or `failed` line names the commit of that record and, when it
is not HEAD, through how many commits it reaches HEAD (`git rev-list --count <commit>..HEAD`), as a
`run` line does. So the nearest verdict wins: a check that failed after one that passed is the one
reported, and it stays reported across commits that change only exempt paths, until a check at a
later commit records another verdict. A commit that changes the code, the tests, a design source,
the owed list, the adoption file or the excused file needs a check of its own; an ancestor reached
only through such a commit is not looked at, even when a later commit changed it back. The line
reports what a check found at that commit and runs none. With no such record the line is
`none recorded in this clone`: the project may run its gate elsewhere, in CI say, and this clone
holds no record of it. The walk lists the records of the project first, reads the history once,
one `rev-list` piped into one `diff-tree --stdin` that compares each commit with its parent, and
stops at the first record it reaches or where no parent is left to follow; a merge is compared
with each parent on its own. From a commit a record reaches HEAD across, a parent is reached
exactly when the change between the two voids nothing, so this is the rule above, not a second
one. A git command that fails before the walk ends stops `status`, as section 10.1 says. When the walk stopped at a parent that has a record of the project, the
line names the first such, in the order of the walk, and why it is void, `<why>` as the story gate
words it (section 15.6), with `the owed list`, `the adoption file` or `the excused file` as the
kind of those paths: `design/owed.yaml (the owed list) changed since`. A record behind such a
commit is not looked for. `machinery adopt --write` names the
line the project's own gate runs (section 17.2).

For this line and stage `tests`, a project is adopted when its configuration (`machinery.yaml` with
`design/adoption.yaml`, section 2.1) sets `tests.baseline` (section 9.4), or when its owed list
holds an entry with a reason `machinery adopt` wrote. `adopt --write` sets `tests.baseline` in
every project it adopts, with a design or before any exists (section 17.2, step 1), and nothing
removes the key as the baseline shrinks, so the line still prints once the entries adopt owed are
proven and pruned. The adoption file is no such signal: adopt writes none for a project whose
`machinery.yaml` it creates, and the file may be removed by hand (section 2.1). The `owed,` lines
keep their own rule (above).

## 15. Backlog and scheduling

The backlog is the plan and the record of delivery. machinery bridges the design to it: what is
owed becomes stories, the dependency graph becomes parallel waves, and a story is accepted with
the formality of its tier. The backlog tool is `bd`; these commands apply when `backlog.tool` is
set, and are a config error otherwise. `backlog migrate` can prepare a bd backlog before that
setting is added (section 15.12).

### 15.1 The adapter and story tags

machinery talks to the backlog only by running the `bd` executable (`tools.bd`) in the project
directory and reading its JSON output. The backlog is never committed and machinery never writes
its files directly. When `bd` cannot be run, a command that needs it exits 2 with
`config: bd not runnable: <reason>`.

`backlog migrate` can also read nd through its executable, or read a source export from a file.
It writes to bd only through `bd import -` (section 15.12).

**Commands that read only design and evidence.** `adopt`, `status`, `trace` and `owed`,
and `verify` and `check` without `--story`, never need the backlog tool. `trace`, `owed`
and `verify` without `--story` never run it.
`adopt` (its `backlog:` line, section 17.2), `status` (its intake, review, question and void
acceptance lines, section 14) and `check` (stage `intake`, section 15.7) run it only for the lines they derive from
the backlog, and with the flag `--no-backlog`, or with the environment variable
`MACHINERY_NO_BACKLOG` set to `1`, they do not run it at all: adopt's backlog line is
`backlog: not read` when a `.beads` directory exists (otherwise it reports any nd signs as in
section 17.2), status prints `backlog: not read` in place of its backlog lines when
`backlog.tool` is set, and stage
`intake` is `not applicable: backlog: not read`. A `bd` that is missing or fails is never an
error for these commands: adopt's line is `backlog: bd not runnable`, status prints in place of its
backlog lines the one line `closed stories: not judged: bd not runnable` or
`closed stories: not judged: the backlog cannot be read` (section 14), and stage `intake` is not
applicable (section 15.7). `--story` of `verify` and of
`check --base` names a story of the backlog and reads it, so with the switch it is refused
before anything runs:
`usage: --story reads its story from the backlog, which --no-backlog or MACHINERY_NO_BACKLOG=1 says not to read`.
`--voided` of `status` lists stories of the backlog and is refused alike (section 14).

A story carries machine-readable lines, anywhere in its description or notes. They use the tag
syntax of section 8:

```
machinery:ids tc:ORDE-2e883d tc:ORDE-70d94f
machinery:scope internal/api/** e2e/orders_test.go
machinery:proof <full sha> <actor> [session=<session>] [agent=<agent>]
machinery:prediction commit=<full sha> actor=<actor> [session=<session>] [agent=<agent>] observation="<text>" expect="<text>"
machinery:verdict <accept|reject> commit=<full sha> actor=<actor> [session=<session>] [agent=<agent>] observed="<text>"
machinery:intake
machinery:intake <intake id>
machinery:intake-base <full sha> <contract hash> [actor=<actor>] [session=<session>] [agent=<agent>]
machinery:intake-planned <full sha> <contract hash> [actor=<actor>] [session=<session>] [agent=<agent>]
machinery:intake-design
machinery:no-design-change <reason>
machinery:capstone
machinery:demo <command>
machinery:learning <text>
machinery:observation <kind> <text>
machinery:observation-filed <item id> <kind> <text>
machinery:repair <short sha>
machinery:decision <actor>
machinery:decision-source <path>#<12 hex>
machinery:supersedes <decision id>
machinery:vetoable
machinery:confirmed <actor>
machinery:overruled <actor>
machinery:question <actor> [session=<session>] [agent=<agent>]
machinery:option <n> <text>
machinery:recommend <n>
machinery:default <text>
machinery:about <topic> <topic>
machinery:amount <number> <unit>
machinery:story <id>
machinery:answer <n|refuse|hold> actor=<actor> [clause=<clause id>] [session=<session>] [agent=<agent>] reason="<text>"
machinery:review <backlog|design|intake> <approved|rejected> commit=<full sha> contract=<contract hash> actor=<actor> [session=<session>] [agent=<agent>] [stories=<id>,<id>] [issue1="<text>"]...
```

- `machinery:ids` lists the design ids the story delivers. Several lines add up.
- `machinery:scope` lists the path globs the story writes.
- The tier of a story is the highest tier among its ids (section 23). The label `tier:<tier>` on
  the story mirrors it for people and for routing; when label and ids disagree the ids win.
- The actor is `--actor`, else the environment variable `BEADS_ACTOR`, else `git config user.name`.
- The session is the environment variable `MACHINERY_SESSION`, white space at either end removed.
  When it is set and not empty, `proof --post`, `predict` and `accept` write `session=<value>` on
  their line, and no session part otherwise; so do `intake new` and `intake plan --apply` on the
  intake lines, `review`, `ask` and `answer --delegate`. A value that is not one word (it holds white space
  or a `"`) is a usage error, before anything is written:
  `usage: MACHINERY_SESSION must be one word, got "<value>"`. In Claude Code the `session-start`
  hook exports the harness's session id as `MACHINERY_SESSION` (section 21.1); another harness sets
  it or leaves it unset. The last words of a proof line are its session and its agent when they
  start with `session=` and `agent=`; the words between the sha and them are the actor. The
  question line is read the same way: the words after `machinery:question` are the actor.
- The agent is the environment variable `MACHINERY_AGENT`, read like the session: white space at
  either end removed, one word or else `usage: MACHINERY_AGENT must be one word, got "<value>"`
  before anything is written, and `agent=<value>` on the same three lines (after the session)
  only when it is set and not empty, and on the other lines that write the session. It names the
  worker context within a session. A harness
  gives the subagents of a session the session's id, so the session alone cannot tell a builder
  from a verifier run as a subagent: whoever spawns a worker sets `MACHINERY_AGENT` for it to a
  value no other worker of the session has. `machinery brief` prints that value for a builder
  and a verifier (section 15.5): `<story id>-<role>`.
- `machinery:intake` with nothing after it marks an intake item; `machinery:intake <id>` marks a
  story of that intake. The other intake lines are described in section 15.7, the review line in
  section 15.10.
- `machinery:repair` records that a story was closed while the integration branch was red, as
  its repair (section 12.2). The learning, observation and decision lines are described in
  section 15.8, the question and answer lines in section 15.9.

### 15.2 `machinery plan`

Prints one story per group of owed ids, as Markdown (one `##` heading per story with `### Type`,
`### Priority`, `### Labels`, `### Description` and `### Acceptance Criteria` sections), or with
`--json` as a `bd create --graph` plan.

Groups:

- owed `tc` ids are grouped by machine and trigger event: one story per `(machine, event)` holds
  every case about that event (the `on:<event>` transition cases, the `ignore:<event>` cases,
  the guard-clause cases of those transitions and the refusal cases whose handler names the
  event); one story per machine named `internal transitions` holds the cases with no caller
  event (`after`, `always`, `onDone`, `onError`, `stateDone`);
- one story per owed `sc`, `fm`, `inv`, `cx` and `ck` id;
- one story per owed `fv` id, titled `Model <area> (<tool>)`;
- one story `Serve <Entity> actions` per entity with owed `act` ids.

**Optional grouping by outcome.** Both `plan` and `intake plan` accept a repeatable
`--group "title=id,id,..."`. Preview before applying. Each group replaces the default
assignment for exactly the listed IDs. Remaining IDs follow the default rules. No
design, evidence, debt or tier is changed by preview. Supply the same flags to apply.
The title is a unique nonempty single line without control characters or the reserved text `machinery:`. List at least
two distinct exact IDs from the plan, each at most once across all groups. Formal model
and wire-evidence stories retain their own assignments. An ID with an existing story
cannot be reassigned. Project-supplied IDs are outside the plan. Invalid groups and
dependency cycles fail before writes (exit 1). Grouping cannot combine with `--link`.

A grouped story has title `Outcome: <title>`, intent `<title>`, summary kind `outcome`,
and the highest tier and priority of its members. Each ID retains its acceptance line.
Dependencies follow the IDs, including every group holding internal transitions needed by
a failure mode. Collapse duplicate edges and omit edges within an outcome. Keep design
and capstone stories separate. An ordinary grouped apply refuses to split existing
ownership or drop a dependency between a new story and an already linked one.
Reapplying a completed plan without the grouping flags skips existing assignments.
The `existing` count is the number of distinct linked backlog stories skipped.

**Wire evidence.** An id a test already claimed when the project was adopted needs no story of
its own: its test exists, and what is missing is the receipt. An owed entry whose reason begins
`claimed at adoption` (section 11.1), and whose id a test file still claims (read as stage
`trace` reads it, section 8), leaves the groups above and joins one story per test file,
`Wire evidence <file>`, that lists the ids the file must emit receipts for. An id several files
claim goes to the first of them in path order, and its acceptance line names them all. When
more test files would get a story than `plan.wire_max_files` (section 2, default 20), the
stories are one per directory instead, `Wire evidence <directory>/`, each holding the ids of
the files directly in it. Every other owed id is grouped as above: an id no test names, an id
owed for any other reason though a test claims it now, an id claimed at adoption whose claim is
gone, and an id planned at adoption, which already carries the project's story. A project in
which adopt found nothing claimed is planned exactly as before.

Every story has type `task` and a priority from its tier: 2 routine, 1 consequential, 0
critical and vital.

A story title is `Prove <machine> <event>` or `Prove <id>` unless given above. A wire-evidence
story has, under `Excludes`, a second line:
`- No new test: the tests that claim these ids exist; this story makes them emit receipts.`, and
each of its acceptance lines starts `- <id>: claimed by <file>[, <file>...]; ` before the text of
the table below. Its labels
are `tier:<tier>` and `machinery`. Its acceptance criteria (the backlog's own field) say that
each listed id is proven by `machinery verify` at the story's commit and removed from
`owed.yaml`, and for a consequential, critical or vital tier that `machinery story <id>` passes.

**Story text.** The description of every story a plan creates, here and in section 15.7, has
five sections in this order, each a header line followed by its lines, one blank line between
sections:

```
Intent:
<what the ids prove, one line>
Requirement <intake id>: <the intent of the intake>

Acceptance:
- <id>: <what is observed>

Ids:
machinery:ids <id> <id>...
machinery:intake <intake id>

Excludes:
- No design change: a design change is its own story.

Needs:
- <title of the blocking story>: <the output needed>
```

The `Requirement` and `machinery:intake` lines are written only for a story of an intake.
`Acceptance` has one line per id, in id order. `Needs` has one line per edge, sorted by title,
and `- none` without one. No line outside the `Ids` section starts a tag (section 15.1).

| Story | Intent line |
|---|---|
| `Prove <machine> <event>` | `Machine <machine> answers <event> on the running system as its table says.` |
| `Prove <machine> internal transitions` | `Machine <machine> makes its internal transitions on the running system as its table says.` |
| `Prove sc:<slug>` | `The scenario runs end to end on the running system.` |
| `Prove inv:<id>` | `The invariant holds on the running system.` |
| `Prove fm:<id>` | `The failure gets its required behavior on the running system.` |
| `Prove cx:<spec>:<run>` | `The counterexample of the formal model cannot happen on the running system.` |
| `Prove ck:<checker>:<name>` | `The external checker holds the obligation for this design.` |
| `Model <area> (<tool>)` | `The formal model of <area> answers its questions and is proven.` |
| `Serve <Entity> actions` | `Code serves the actions of <Entity> through their operations.` |
| `Wire evidence <file>` | `The tests of <file> emit a receipt for each id they already claim.` |
| `Wire evidence <directory>/` | `The tests under <directory>/ emit a receipt for each id they already claim.` |

| Id | Acceptance line |
|---|---|
| `tc`, transition case | `- <id>: <case title>, effects: <effects, or none>; observed on the running system` |
| `tc`, ignore case | `- <id>: refused: <event> in <state> changes nothing and has no effect (<reason>)` |
| `tc`, refusal case | `- <id>: refused: in <state>, with every guard of <handler> false, nothing changes and no effect happens` |
| `tc`, clause case | `- <id>: refused: with only <clause> of <guard> false, <source> <trigger> does not fire` |
| `inv` | `- <id>: holds on the running system: <statement>` |
| `sc` | `- <id>: runs end to end on the running system: <name>` |
| `fm` | `- <id>: <failure> Required behavior (<required>): <behavior>`; with `required: refuse` it starts `- <id>: refused: ` and has no parenthesis, and so has every failure mode with no required value, a catalog row linked with a subject and none (section 5.4.1) or one declared subject-less with `no_subject` among them: `- <id>: <failure> Required behavior: <behavior>` |
| `fv` | `- <id>: machinery formal check proves the model: <why>` |
| `cx` | `- <id>: refused on the running system: the replay of <spec> run <run> keeps <violated property>` |
| `ck` | `- <id>: the checker's evidence for this design holds it: <title>` |
| `act` | `- <id>: served by code and reachable through its operation: action <action> of <Entity>` |

Edges. An edge means that one story needs a specific output of another:

| From (blocked) | To (blocker) | The output needed |
|---|---|---|
| Every `Prove` or `Wire evidence` story with an id in a critical or vital area | The `Model <area>` story | The formal model the tier requires. |
| `Prove fm:<id>` whose subject is `invoke:<machine>.<src>` | The `internal transitions` story of that machine | The invoke path the failure is induced on. |
| `Prove cx:<spec>:<run>` | The `Prove` stories of the cases its trace steps name | The transitions the replay drives. |

Edges are only created between stories of the same plan, except that the capstone of an intake
is also blocked by the stories its intake already has (section 15.7).

`machinery plan --apply [--parent <id>]` creates the stories and edges in the backlog, skips a
group whose ids all carry a `story` that exists in the backlog, writes the new story ids into the
`story` field of the owed entries, and prints `plan: <n> created, <n> existing, <n> edge(s)`.
On later applies, new debt can fall into the same default group as an ID that already
has a live story. Preserve the existing assignments. For an independent group create a
story for the remaining IDs alone, deriving its tier and acceptance criteria from those IDs.
If splitting the group could change a dependency, fail before writes and name the group
so the planner can explicitly link the remaining IDs. Preview does not query live stories.
The Markdown plan ends with the same count lines that `--apply` prints after its
created/existing/edges line. The first is `stories by kind: <kind>: <n>, ...`, sorted by kind
and listing only the kinds with stories, by obligation prefix or `wire` for wire-evidence
stories. When the plan has wire-evidence stories, the next line is
`wire evidence: <n> stories for <m> claimed id(s), one per test <file|directory>` (with `1 story`
for a single story). The counts cover every story in the plan, including groups that `--apply`
finds in the backlog.
`machinery plan --summary` prints only these count lines and does not read or write the backlog.
`--summary` cannot be combined with `--apply`, `--json` or `--link`.
With no `backlog.tool` set, all forms of `plan` exit 2. When the project has an nd sign
(section 18.8), stderr says `config: no backlog configured: this project keeps a backlog in nd: run machinery backlog migrate --from nd, then set backlog.tool: bd in machinery.yaml`.
Otherwise it says `config: no backlog configured: set backlog.tool: bd in machinery.yaml`.

**A story the project supplied.** An entry planned at adoption carries the story of the
project's own mark, and plan never replaces it. Such an id is in no group: the plan has no
story for it, printed, with `--json` or applied, so no count of stories includes one that
`--apply` would not create for this reason, and the other ids of what would have been its group
keep their story. When its story is in the backlog nothing is said. When it is not, as when
the project's ids come from another tracker, `--apply` prints, after the lines above, one line
per such id: `plan: <id>: external story <story>, not in the backlog; nothing created`. The
entry keeps its story on every run. `plan --link <story> <id>` to another story is a usage error:
`<id> carries the story <story> the project planned it under; plan never replaces it: edit <owed file> to change it`.
Printing the plan does not read the backlog, so a printed plan still shows a group whose ids
all carry a story that `--apply` may find in the backlog and skip.
`machinery plan --link <story> <id>...` attaches ids to an existing story instead: it appends a
`machinery:ids` note to the story, sets the `story` field of those owed entries and prints
`plan: <n> id(s) linked to <story>`.

Output is sorted and deterministic. With no stories, print modes produce no output and exit 0.

### 15.3 `machinery waves`

Reads every story that is not closed, not deferred, not an epic, not an intake item (section
15.7), not a decision (section 15.8) and not a question (section 15.9), with its blocking edges, and prints the layers of the graph: wave 1 holds the stories with no open blocker, wave 2 those
blocked only by wave 1, and so on. Stories of one wave can run in parallel.

```
contract: <first 12 hex of the contract hash> (<n> design file(s))
wave 1
  <story id>  <tier>  <title>
    route: <routing text for the tier>
    scope: <globs, or none>
wave 2
  ...
== waves ==
checked: <n> stories, <n> edges, <n> waves
passed
```

Findings:

- `ERROR  cycle: <a> -> <b> -> <a>`;
- `ERROR  competing writers in wave <n>: <a> and <b> both write <glob>` when two stories of one
  wave declare scopes that overlap (equal globs, or one glob's fixed directory prefix contains
  the other's). Add an edge or split the story;
- `warn   no scope declared: <story>`;
- `ERROR  no design ids: <story>: a story proves ids; a requirement starts with machinery intake new`
  for an open story labelled `machinery`, or belonging to an intake (section 15.7), that has no
  `machinery:ids` line and is neither a capstone nor a design story (`machinery:intake-design`). Work in the design's name names the ids it proves;
  a new requirement goes through `machinery intake` instead;
- `warn   <n> open stories outside machinery (no design ids)`: the other open stories without a
  `machinery:ids` line, counted on one line when there is at least one, never listed one by one;
- `warn   no acceptance criteria: <story>: bd update <story> --acceptance "<what is observed when it is done>"`
  for an open story in the design's name (one with a `machinery:ids` line, a capstone, a design
  story, one labelled `machinery` or one of an intake) whose acceptance criteria, the backlog's
  own field (`acceptance_criteria`), are empty or white space. The stories `machinery plan` and
  `machinery intake plan` create always have them; a story written by hand may not, and its
  verifier then has only the ids to read. The first ten such stories, by id, are named; when
  more are left out,
  `warn   no acceptance criteria: <k> more open story(ies) in the design's name: machinery waves --criteria lists every one`
  follows them. With `--criteria` every one is named and that line does not print;
- `warn   <n> open stories outside machinery without acceptance criteria`: the stories counted
  by the line of those without design ids whose field is empty, on one line when there is at
  least one. A planner grooming such a backlog reads those stories in `bd`; machinery names only
  its own.

The findings print sorted by severity and then by message, as in every stage (section 3.2): the
count lines print before the stories without acceptance criteria, and the line of those left
out prints after them.

Two scopes overlap when they are equal or when one glob's fixed directory prefix (the path
before its first wildcard segment) contains the other's. With no open story the stage is
`not demonstrated: nothing to check`. bd refuses to store a blocking cycle, so the cycle finding
guards against a backlog edited by other means.

`--json` prints the same data as one JSON document: `{contract, design_files, waves: [{wave,
stories: [{id, tier, title, route, scope}]}], stage}`. `--criteria` combines with `--json` and
`--freeze`, not with `--thaw`. The exit code follows section 3.3.

### 15.4 Contract freeze

Parallel work is safe only against one contract. The **contract hash** is the sha256 over the
sorted list of `<path> <sha256 of the file>` lines of the design sources: the model files, every
`*.machine.json` or imported machine source, the register of the imported machines, the
failure-mode file, the imported failure-mode catalog and its links file, the risk file, the status
file (section 4.1), the facts file, the contract files and every configured checker
evidence file. Include the latter even when missing. A checker can change the
obligation inventory without changing the input projection. Changes to its report
require review in section 12.3 and cannot be exempted from evidence freshness.
Generated files, the owed list and formal models are not part of it, and neither are
`machinery.yaml`, `design/adoption.yaml` (section 2.1) and `design/excused.yaml` (section 2.2): they are configuration, and the hash
covers the model, machine and contract files they name.

`machinery waves --freeze` requires a clean `gen-drift` stage and writes
`<git common dir>/machinery/wave.json`, which every worktree of the repository shares:

```json
{"version": 1, "contract": "<sha256>", "commit": "<full sha>", "files": {"<path>": "<sha256>"}, "stories": ["<wave 1 story ids>"]}
```

Stage `contract` (part of `machinery check`) is `not applicable: no wave is frozen` without that
file. With it, a design source whose hash differs from the frozen one is
`ERROR  contract changed during fan-out: <path>`. A contract change is its own story: land it
alone, then freeze again. For the same reason `machinery intake plan` refuses while a wave is
frozen (section 15.7): stories against a changed contract must not join a running wave. Freezing and thawing are the planner's acts and leave no trace but the wave file.
`machinery waves --thaw` removes the file when the wave has landed (`wave: thawed`, or
`wave: none frozen`). `--freeze` prints `wave: frozen <12 hex> at <short sha>, <n> stories` and
refuses when stage `gen-drift` or the waves stage itself does not pass. A design source that was
added or removed since the freeze counts as changed.

With `review.backlog` required (section 2), the waves stage of `--freeze` also holds the
checker's review (section 15.10). The latest backlog review for the current contract hash and the
current set of wave-1 story ids must be approved, else
`ERROR  no approved review of this backlog at <12 hex>: the checker runs machinery review backlog`.
It must come from another context than the one that freezes, compared as in section 15.10, else
`ERROR  the review of this backlog at <12 hex> is the planner's: <reason>; the checker reviews in a fresh context`;
the warnings of that comparison print as `warn` lines. `checked:` then also counts the reviews
read. Without `--freeze` the review is not looked at.
`checked:` counts design files.

### 15.5 `machinery brief`

```
machinery brief <story> [--role builder|verifier|modeler]
```

Prints what a worker needs as pointers, never as inlined content. The default role is `builder`.

```
BRIEF <story id> (<role>)
title: <story title>
tier: <tier> (<area>: <why>)
route: <routing text for the tier>
agent: <story id>-<role>                  # builder and verifier only
contract: <first 12 hex> at <short sha>
ids:
  <id>  <title>
read:
  <path>[#<anchor>]
decisions:
  <backlog id>  <title>
scope:
  <glob>
run:
  <command>
done when: <one line>
```

- `read` lists, for the ids of the story: the machine file and its generated table for `tc` ids,
  the model file for `act`, `inv` and `sc` ids, the failure-mode file for `fm` ids, the spec
  manifest and trace file for `fv` and `cx` ids, and `docs/formats.md` when the project has it.
- `decisions` lists, sorted by id, the current decisions (section 15.8) that govern an id of the
  story: an id or pattern of the decision's `machinery:ids` and an id of the story overlap. It is
  a pointer: the decision is read in the backlog.
- `run` for a builder: `machinery check --base <base> --story <id>`, `machinery run --affected --base
  <base> -- <commands.e2e>`, `machinery verify --story <id>`, `machinery proof --story <id> --post`.
- For a verifier, `read` never contains the proof, and `run` starts with
  `machinery predict <id> --observation "..." --expect "..."`, then
  `machinery proof --story <id>`, then `machinery accept <id> --verdict accept|reject --observed
  "..."`. The brief also lists every formal weakening accepted since the base (section 16.6).
- For a builder and a verifier, the line `agent: <story id>-<role>` follows `route`, and the first
  line of `run` is `export MACHINERY_AGENT=<story id>-<role>` (section 15.1): the worker exports it
  before it runs the other lines. A modeler brief has neither.
- For a modeler, `read` is the machine or model the formal model is derived from and the manifest;
  `run` is `machinery formal gen`, `machinery formal check <spec>`, `machinery formal baseline`.

An empty section prints `none`. Without `commands.e2e` the run lines say `<the end-to-end
command>`. A brief for a routine story fits in 40 lines.

### 15.6 Tier gates: `predict`, `accept`, `story`

`machinery story <story>` is stage `story`: it reads the story from the backlog and judges it at
the current commit.

| Tier | The gate requires |
|---|---|
| routine | Every id of the story is `proven` by evidence valid for the current commit (section 12) and is not owed. A `machinery:proof` line exists for a commit the evidence is valid for. |
| consequential | The routine gate. A `machinery:prediction` for that commit by an actor other than the proof's actor. A `machinery:verdict accept` for that commit by the predicting actor, recorded after the prediction. |
| critical | The consequential gate. Every `fv` id of the areas the story's ids belong to is `proven`, and every `cx` id of the formal models covering them is `proven`. |
| vital | The critical gate, the areas being the critical and vital ones. Every evidence id of every assumption of the vital areas the story's ids belong to is not owed: `ERROR  assumed, unproven: <area> <name>: <id> is owed; a story of a vital area needs the evidence of every assumption proven`. |

A vital gate never waits on a proof obligation and never counts one as proven: it prints
`warn   proofs awaiting: <n>` for the proof obligations of the story's vital areas and
`warn   vital: <id> proven (by test and model; proof awaited)` for each id of the story that a
property of those areas is over and the evidence proves. A story whose `machinery:ids` names a
`pf` id is `ERROR  proof: <id> awaits a machine-checked proof; a story does not discharge it: take it out of the story`.

An `act` id of the story only has to be not owed. A reject verdict is recorded and fails the gate
(`machinery accept --verdict reject` itself exits 0; `--close` with `reject` is a usage error).
The verifier must differ from every actor who posted a proof the evidence is valid for.

**An acceptance is bound to its commit.** A proof, a prediction and a verdict each record the
commit they were made at, and each counts at the current commit only when evidence of that commit
is valid for it, by the rule of section 10.1 and no other: the commit is HEAD, or an ancestor of
HEAD from which every path changed since is exempt. The commit of a line is a commit id:
its full sha, the form `proof --post`, `predict` and `accept` write, or a prefix of at least 4 hex
digits, in either case, read by `git cat-file --batch-check` and peeled to a commit, so that a
prefix one commit and other objects begin with is that commit. Any other value, a branch, a tag,
`HEAD` or an expression such as `HEAD~1`, is a name that moves with the history, so that
`commit=HEAD` would never be void and a moved branch would carry a verdict to a commit nobody
verified: it counts for nothing, and so does a commit id that names no object, an object that is no
commit, or, as a prefix, several commits or several objects none of which is a commit. A prefix
that is also the name of a ref (a branch or a tag spelled in hex digits) is ambiguous too, since git
reads it as the ref, which can move: `<short sha> is ambiguous in this repository`. A message names
a commit by the short sha of the commit it resolves to, a commit id that resolves to none by its
first seven digits, and any other value as it is written, whatever its length. So a commit after the acceptance that changes
the code, a test, a design source, `machinery.yaml`, a build manifest, a submodule pointer or a
path no glob of `evidence.exempt` matches voids it. So does amending or rebasing the accepted
commit, which makes another commit whatever its tree, and a merge that brings such a change in:
the merge commit descends from the accepted one and is compared with it path by path. When the
story has an accept verdict and no verdict counts under the consequential gate (a verdict for a
commit the evidence is valid for, by an actor whose prediction counts, recorded after it), the
gate names the latest accept verdict, by its place in the story, whatever commit it is for; a
verdict line without a commit is no accept verdict here. When the evidence is not valid for its
commit:
`ERROR  acceptance is for <short sha>, HEAD is <short sha>: <why>; the builder runs the tests through machinery run and posts a proof at <short sha of HEAD>, then a fresh verifier runs machinery predict and machinery accept <story>`,
where `<why>` is what section 10.1 finds first: `<value> is not a commit id: write the sha of the
commit`, `<short sha> is not in this repository`, `<short sha> is ambiguous in this repository`,
`<short sha> is not a commit`,
`<short sha> is not an ancestor of HEAD`, `<path> is a submodule pointer: a change of it voids
earlier runs`, or `<path> (<kind>) changed since` for the first path in git's order that is not
exempt, `<kind>` being `a file under trace.tests`, `a file under trace.code`, `a design
source`, `the configuration`, `a build manifest` or `matched by no glob of evidence.exempt`.
When the evidence is valid for its commit, it does not count for another reason, and the gate
names it with that reason:
`ERROR  acceptance at <short sha> by <actor> does not count: <why>; a verifier who posted no proof runs machinery predict, then machinery accept <story>`,
where `<why>` is the first that holds: `<actor> is the builder` (the actor posted a proof the
evidence is valid for), `<actor> made no prediction for a commit the evidence is valid for`, or
`it was recorded before the prediction of <actor>`. An older accept verdict, void or not, is not
named: the latest says where the acceptance stands.
The accept verdict that counts, when it was made at an earlier commit, keeps the acceptance, and
the gate says how it reaches the current commit, as `verify` says it of a run (section 10.1):
`warn   acceptance: made at <short sha> by <actor>, valid at HEAD through <n> commit(s)`.

When the tier asks for a verifier, the sessions and agents of section 15.1 are compared as well.
Take a prediction for the commit, by an actor who posted no such proof, and a proof the evidence
is valid for. They are compared only when their sessions are equal; different sessions are no
finding. In the same session:

- both record an agent and the agents are equal: `ERROR  verifier shares a session and an agent
  with the builder: <session> <agent>`, once per session and agent;
- both record an agent and the agents differ: no finding (the harness gave subagents their
  parent's session, and the worker contexts are distinct);
- either records no agent: `warn   verifier and builder share session <session> and no agent is
  recorded for <proof|prediction>: independence rests on the actor name`, once per session and
  line kind, naming each line kind that lacks an agent.

When such a proof records no session the gate prints
`warn   no session recorded for proof: independence rests on the actor name`, and when such a
prediction records none, `warn   no session recorded for prediction: independence rests on the actor name`.
A missing session is never an error: harnesses that give none exist.

Findings name what is missing, for example `ERROR  no prediction for <short sha>: a verifier runs
machinery predict before reading the proof`, `ERROR  verifier is the builder: <actor>`,
`ERROR  unproven: <id>`. Adapter evidence (section 10.3) satisfies the gate only where the policy
`evidence.adapter` lets it count, which by default is never for an id of a critical or vital
area: such an id needs a receipt its test emits after its own assertions. An id of the story
that is not proven and has an adapter pass which does not count is
`ERROR  unproven: <id>; adapter evidence does not count: <reason>`, with the reason of section
10.3. A partly run id is
`ERROR  partly run: <id>: <n> of <m> claimants passed: run the claimants without a pass at this commit, or excuse those that cannot run here in <excused place>`
(with ` (<k> claimant(s) excused)` after `passed` when some are), and an id that
is not proven because every claimant of it is excused is
`ERROR  unproven: <id>; no claimant can run here: <k> claimant(s) excused: run a claimant of it here and narrow <excused place>, or prove it with a receipt a test emits`
(section 10.3), `<excused place>` as in `verify` (section 12): `design/excused.yaml` when the
project has that file, `evidence.adapter.excused` otherwise. An id the judgment per platform
leaves not proven (section 10.4) is `ERROR  <state>: <id>: ...`, the line `verify` prints for it,
for every kind of id the gate judges: the ids of the story, and the `cx` ids of the formal models
of a critical or vital area. So is a settling id (section 10.5):
`ERROR  settling: <id>: <k> of <N> passes since the last fail: run its tests again at this commit through machinery run`,
and a run missing id (section 10.2):
`ERROR  run missing: <id>: <k> of <N> passes since the last missing run: run its tests again at this commit through machinery run`;
while the ledger holds a missing run that is not outweighed the gate prints its `ledger` line as a
warn. An id that a file the adapter cannot judge leaves partly run is partly run here
too; `machinery verify` names the file and says what it needs. A refused receipts file or an incomplete run fails the gate of every
story with the finding `verify` has for it (`ERROR  receipts: <file>: ...`,
`ERROR  incomplete run: <file>`; sections 10.2 and 12): the failure of the story may be in it.
`checked:` counts ids, proofs, predictions and verdicts. A story without a `machinery:ids` line
is `not demonstrated: story names no design ids`.

**The design story.** A story that carries `machinery:intake-design` lands the design change of its
intake (section 15.7) and names no ids. `machinery story` judges it at the current commit by the
design, not by evidence: every lint stage and stage `gen-drift` pass or are not applicable
(`ERROR  design: <stage>: <outcome line>`), the working tree is clean, and with `review.design`
required the latest design review of its intake for the current contract hash is approved
(`ERROR  no approved design review of <intake> at <12 hex>: the checker runs machinery review design <intake>`).
`checked:` counts the stages and the design reviews read. It asks for no verifier: the checker's
review is the independent reading of a design change.

An intake item (section 15.7) is not a unit of build work. The gate refuses it:
`ERROR  <id> is an intake item: an intake item is planned, not built; run machinery intake status <id>`.

**The capstone.** The capstone of an intake (section 15.7) has no `machinery:ids` line of its own:
its ids are the ids of the other stories of its intake, and `machinery story`,
`machinery proof --story` and `machinery brief` read those. Its tier is the highest of their tiers
and of its `tier:` label, and at least consequential. On top of the gate of its tier it requires:

- at least one `machinery:demo <command>` line:
  `ERROR  no demo: record each command that shows the intent on its own machinery:demo line`;
- every other story of the intake closed:
  `ERROR  open story of the intake: <id> <title>: the capstone closes last`;
- when it has no id at all (an intake that added none), evidence at the current commit:
  `ERROR  no evidence at <short sha>: run the tests through machinery run`.

`checked:` then also counts the demo lines and the other stories of the intake. For a capstone
without ids, `machinery proof --story` prints a block with no criteria.

`machinery predict <story> --observation "<what would disprove the claim>" --expect "<predicted
outcome>"` appends the prediction line. It refuses when a proof for the current commit was posted
by the same actor.

`machinery accept <story> --verdict accept|reject --observed "<what was seen>" [--close [--repair]]`
appends the verdict line. With `accept` it then runs the gate and exits with its code; `--close`
closes the story in the backlog when the gate passed. While the integration branch is red,
`--close` refuses without `--repair` (section 12.2).

A story that names a proposed or retired id (section 4.1) is not accepted on it:
`ERROR  proposed: <id> yields no obligation; commit it first` (`retired: <id> yields no
obligation; take it out of the story`).

The verifier is a fresh context that did not build the change. It receives the verifier brief,
predicts, and only then reads the proof. machinery cannot see what an agent read, and an actor
name is only as trustworthy as the backlog's own record of who wrote a note. What the gate
checks is what is recorded: that a prediction exists for this commit, under another name than
the proof's and, where both record a session and an agent, not from the same session and agent,
before the verdict.

**Limit: the lines are backlog text.** The gate reads the proof, prediction and verdict lines as
text in the backlog, and nothing binds a line to the command that writes it: its commit, actor,
session and agent are words, and its order is its place in the story. A line appended by hand
(`bd update <id> --append-notes "machinery:verdict accept commit=<full sha> actor=<name> observed=..."`)
with a commit the evidence is valid for and the right actor counts as if `machinery accept` had
written it. So an actor who can write the backlog can fake every part of the gate those lines
carry: a proof under any name, a prediction under another, a verdict after it, sessions and agents
that differ, and a story closed without the gate. It cannot fake what the gate reads from the
clone: every id of the story proven by receipts that `machinery run` wrote in this repository and
its run ledger binds (section 10.2), valid for the current commit (section 10.1) and not owed, and
at the critical and vital tiers the formal results (section 16.9). A line for a commit the
evidence is not valid for counts for nothing, whoever wrote it. The gate holds the evidence and
records who said what; that the builder and the verifier are two contexts rests on who may write
the backlog, and the proof still needs receipts made by `machinery run`.

### 15.7 Intake: `machinery intake`

Backlogs are not static: a requirement arrives while work runs. Left alone, agents write the
stories (or the code) first and patch the design later, or never. Intake makes the order a
property of the tool: the requirement is recorded; the design changes (model, machines, failure
modes and tiers, formal models where the tier asks for them, generation); only then are its
stories written, all at once, from what the design now owes.

```
machinery intake new "<title>" --intent "<who needs what, and the observable result>" [--refuses "<what must be refused>"]... [--parent <id>]
machinery intake status <id> [--json]
machinery intake plan <id> [--group "title=id,id"...] [--apply]
```

**The intake item.** `intake new` creates one backlog item, the record of one requirement, of
type `feature` with the label `machinery-intake` (a child of `--parent` when given), and prints
its id. Its description:

```
Intent:
<intent>

Refuses:
- <refusal>

machinery:intake
machinery:intake-base <full sha of HEAD> <contract hash> actor=<actor>[ session=<session>][ agent=<agent>]
```

There is one `- ` line per `--refuses`, in the order given, and `- none` without one; a newline
inside a value becomes a space. The base is the commit the requirement arrived at and the
contract hash (section 15.4) there, and the planner who recorded it: the actor of section 15.1,
with the session and the agent when they are set. An empty title or intent is a usage error. `intake new`
refuses (exit 1) without a commit, and while a design source has uncommitted changes:
`machinery: uncommitted design change: <path>, ...; a requirement starts from a committed design`.

An item is an intake item when its description or notes carry a `machinery:intake` line with
nothing after it. It is never a unit of build work: `waves` leaves it out (section 15.3) and
`machinery story` refuses it (section 15.6). The **stories of an intake** are the items that
carry `machinery:intake <id>` or are its children; its **capstone** is the story of the intake
that carries `machinery:capstone`. `intake status` and `intake plan` refuse an item that is not an
intake item: `usage: <id> is not an intake item: it has no machinery:intake line` (exit 2).

**Steps.** `machinery intake status <id>` prints where the requirement stands at the current
commit, one line per step, in this order:

```
intake <id>: <title>
base: <short sha>, contract <first 12 hex>
  design changed  done     <reason>
  design sound    done     <reason>
  generated       done     <reason>
  new ids         done     <reason>
    <id>  <tier>[ (<area>, <area>)]
    proposed, not planned: <id> <id>
  tiers           done     <reason>
    routine by default: <act id> <act id>
  formal          done     <reason>
  planned         missing  <reason>
intake <id>: 6 of 7 steps done; next: planned
```

| Step | Done when (reason) | Missing (reason) |
|---|---|---|
| `design changed` | The contract hash differs from the base hash and no design source has uncommitted changes (`contract <12 hex>, base <12 hex>`). Or the hash is the base hash, the item carries `machinery:no-design-change <reason>` and no id is new: the requirement is one the design already covers (`no design change: <reason>; the design already covers it`). | `uncommitted design change: <path>, ...; commit it`; `the contract is the base contract: change the design first, or record machinery:no-design-change <reason>`; `machinery:no-design-change needs a plan without new ids: <n> id(s) are new` |
| `design sound` | Every lint stage (section 3.1) passes or is not applicable (`every lint stage passes or is not applicable`). | `machinery lint: <stage>: <outcome line>; ...`, one part per stage that failed or was not demonstrated |
| `generated` | Stage `gen-drift` passes or is not applicable and no file of the gen directory has uncommitted changes (`machinery gen --check: no drift`). | `machinery gen --check: <outcome line>; run machinery gen and commit`; `uncommitted generated file: <path>, ...; commit it` |
| `new ids` | The base commit exists (`<n> new id(s) since <short sha>`, or `none since <short sha>: only the capstone is planned`). | `base commit <short sha> is not in this repository` |
| `tiers` | Stage `risk` passes or is not applicable (`stage risk passed`, `no design.risk configured: every new id is routine`, or `<risk file> states that no area is tiered: every new id is routine`). | `stage risk: <outcome line>; run machinery lint --stage risk` |
| `formal` | Every critical or vital area that holds a new id has its `fv` obligation proven, or for each of its questions a spec of the matching tool that lists the area (section 16.1) (`no critical area holds a new id`, or `modeled: <area>, ...`). | `fv:<area>: no <tool> spec answers <question>; ...; scaffold it with machinery formal new` |
| `planned` | Every new id is in the `machinery:ids` of a story of the intake, the intake has its capstone and, when its contract hash is not the base hash, its design story (`every new id has a story; capstone <id>`, then `; design story <id>` when there is one). | `<n> new id(s) without a story; run machinery intake plan <id> --apply`, `no capstone; run machinery intake plan <id> --apply`, or `no design story; run machinery intake plan <id> --apply` |

`machinery:no-design-change <reason>` is written by the planner on the item's notes
(`bd update <id> --append-notes "machinery:no-design-change <reason>"`). The **new ids** are the
`act` and obligation ids now (section 4) that are not in the generated obligation list at the base
commit, `<gen>/obligations.json` read at `<base>` with `git ls-tree` and `git cat-file` (the gen
directory of the base's own `machinery.yaml`); a base without that file has no ids, so every id is
new. A proposed id (section 4.1) yields no obligation and is never new: the proposed ids now that
are neither in that list nor proposed in the base's status file print on one line under the step,
`proposed, not planned: <id> <id>`, left out when there is none, and `intake plan` plans none of
them. The new ids print sorted, each with its tier and the areas that give it. Under `tiers`, the
new `act` ids that are in no area print as `routine by default`, so the planner sees what was left
routine; the line is left out when there is none. An item without a `machinery:intake-base` line
(one not made by `intake new`) has neither `design changed` nor `new ids` done, and while the new
ids are not known `planned` is missing too.

The last line is the summary: `intake <id>: <n> of 7 steps done`, followed by
`; next: <first missing step>` when a step is missing. Exit 0 when every step is done, 1
otherwise, 2 for a usage error. `--json` prints the same data as one document; `next` is empty when
every step is done:

```json
{"intake": "<id>", "title": "<title>", "base": {"commit": "<full sha>", "contract": "<sha256>"}, "contract": "<sha256>",
 "steps": [{"step": "design changed", "done": true, "reason": "<reason>"}],
 "new_ids": [{"id": "<id>", "tier": "<tier>", "areas": ["<area>"]}], "proposed": ["<id>"], "routine_by_default": ["<act id>"],
 "done": 6, "next": "planned"}
```

**Plan.** `machinery intake plan <id> [--group "title=id,id"...] [--apply]` refuses (exit 1) while a wave is frozen
(section 15.4): `machinery: a wave is frozen: land or thaw it; a contract change lands alone`. It
refuses unless the steps `design changed`, `design sound`, `generated`, `new ids`, `tiers` and
`formal` are done, with one line per missing step:
`machinery: cannot plan intake <id>: <step> is missing: <reason>`.

With `--apply`, when `review.design` is required (section 2) and the contract hash is not the base
hash, it also refuses (exit 1) unless the latest design review of the intake for the current
contract hash is approved (section 15.10):
`machinery: cannot plan intake <id>: no approved design review of <id> at <12 hex>: the checker runs machinery review design <id>`,
and unless that review comes from another context than the one applying the plan, compared as in
section 15.10:
`machinery: cannot plan intake <id>: the design review of <id> at <12 hex> is the planner's: <reason>; the checker reviews in a fresh context`.
The warnings of the comparison print on stdout as `warn: <text>`. Without `--apply` the review is
not looked at.

Then it does what `machinery plan` does (section 15.2) for the new ids that no story of the
intake lists yet, instead of for the owed list: the same groups, titles, tiers, priorities, edges
and story text. Every story is a child of the intake and carries `machinery:intake <id>` and the
intake's intent. One more story, the **capstone**, is added when the intake has none:

- title `Demonstrate: <intake title>`, type `task`, labels `machinery` and `tier:<tier>`, where
  the tier is the highest tier of the new ids and at least consequential, priority from that tier;
- blocked by every other story of the intake: the ones created now and the ones it already has;
- the story text with the intent line `Show the requirement on the running system through its
  real interface.`; the acceptance lines `- The intent is observed: <intent>` and
  `- Refused: <refusal>` for each refusal of the intake; `machinery:capstone` and
  `machinery:intake <id>` in `Ids`, without a `machinery:ids` line; the exclusion
  `- No new behavior: the capstone shows what the other stories built.` before the design one;
  and its blockers under `Needs`, each with the output `the behavior shown`;
- acceptance criteria: the intent is shown on the running system through its real interface,
  including each refusal the intake lists; the commands that reproduce it are recorded on the
  story, one `machinery:demo <command>` line each; every other story of the intake is closed;
  `machinery story` passes for it (section 15.6).

When the capstone exists already, the stories created now are added to its blockers.

One more story, the **design story**, is added when the contract hash is not the base hash and no
story of the intake carries `machinery:intake-design`. It is the one story that lands the design
change, alone and before the stories that build on it, so stage `scope` (section 15.11) lets it
change design sources:

- title `Land the design: <intake title>`, type `task`, labels `machinery` and `tier:<tier>`, where
  the tier is the highest tier of the new ids (`routine` without one), priority from that tier;
- it blocks every other story created now: each lists it under `Needs` with the output
  `the design it builds on`, and the capstone, blocked by every other story of its intake, with
  `the behavior shown`;
- the story text with the intent line `Land the design change of the requirement alone, before
  the stories that build on it.`; the acceptance lines `- The design sources are committed, sound
  and generated: machinery lint and machinery gen --check pass.` and `- The checker approved the
  design change: machinery review design <id>.`; in `Ids`, `machinery:intake-design`, then
  `machinery:scope` with the design sources of the contract hash (section 15.4) and `<gen>/**`,
  sorted, then `machinery:intake <id>`, without a `machinery:ids` line; the exclusion
  `- No code and no test: the stories of the intake build on this design.`; and `- none` under
  `Needs`;
- acceptance criteria: the same two lines, and `machinery story` passes for it (section 15.6).

The design was committed before the plan (step `design changed`): the story records the change
and is landed by its branch, `machinery check --base <ref> --story <id>` holding it to its scope.
A planner who wants another story to land the design appends `machinery:intake-design` to it
before planning; then none is created.

Without `--apply` it prints the stories as the Markdown of section 15.2, the design story first and
the capstone last. With
`--apply`:

1. it creates every story and edge in one `bd create --graph` call; an edge to a story that
   exists already uses its id. bd creates the graph whole or not at all;
2. only after that call succeeded it writes `owed.yaml`: each id of a story created now is added
   when it is not owed yet, with the reason `owed by intake <id>`, and the `story` field of each of
   those ids names its story. When the call fails nothing is written, so the owed list and the
   backlog are as they were;
3. it appends `machinery:intake-planned <full sha> <contract hash> actor=<actor>[ session=<session>][ agent=<agent>]`
   to the intake's notes, unless a line with the current contract hash is there already.

It prints `plan: <n> created, <n> existing, <n> edge(s)` (existing: the stories the intake had
before), `owed: <n> added`, and `intake <id>: planned at <short sha>, contract <12 hex>` when step 3
wrote a line. Both forms first print `intake <id>: no new id: the design change adds none; only
the capstone is planned` for an intake without new ids (a rewording, a removal, or a
requirement the design already covers), with `only the design story and the capstone are
planned` in place of the last part when the contract hash is not the base hash, and `intake <id>: every new id has a story; nothing to
create` when there is nothing left to create. Running it again therefore creates nothing twice.

When it does not refuse, both forms print first a reminder when closed stories carry learnings
the planner has not read (section 15.8): `learnings: <n> unread since <short sha>; machinery learnings --since
<short sha>`, where the commit is the last planned one, the newest commit of a
`machinery:intake-planned` line of any intake item, and `<n>` counts the learning lines of the
stories closed since it. With no planned line yet the reminder is
`learnings: <n> unread; machinery learnings`. It is a reminder, never a refusal, and it is not
printed when `<n>` is 0.

**Stage `intake`.** Part of `machinery check`. It reads the backlog with one `bd list`, only when
`backlog.tool` is set and `bd` is runnable. It is `not applicable: no backlog configured`,
`not applicable: backlog: not read` (with `check --no-backlog` or `MACHINERY_NO_BACKLOG=1`,
section 15.1), `not applicable: bd not runnable`, `not applicable: the backlog cannot be read` or
`not applicable: no open intake item and no closed story to judge` (section 14) otherwise. For each open intake item:

- `warn   intake <id>: the design changed and no stories were planned from it; run machinery intake plan <id>`
  when the contract hash differs from its base and no `machinery:intake-planned` line carries the
  current contract hash;
- `warn   intake <id> is delivered and still open; close it` when its capstone and every other
  story of the intake are closed.

And for the closed stories, judged as `status` judges them (section 14) from the same `bd list`,
one finding for each of its two lines, whatever their number:

- `warn   closed, acceptance void at HEAD: <n> (<id>, <id>, <id> and <k> more); machinery status --voided says what voids each`;
- `warn   closed without acceptance: <n> (<id>, <id>, <id> and <k> more); their tier asks for a verifier: machinery status --voided lists each`.

Warnings only: the stage passes. A void acceptance is a record that no longer covers HEAD, not a
behavior that broke: what the ids of a story show at HEAD is for stage `verify` and the story gate
to judge (sections 12 and 15.6), and a blocking check protects a named product behavior (section
1). `checked:` counts the open intake items and the closed stories judged. A git command that
fails while they are judged is an ERROR, the line of section 10.1, and the stage fails: it does not
read as nothing found.

### 15.8 Decisions, observations and learnings

The backlog keeps three more records of the work: decisions taken, observations made outside a
story's scope, and learnings for the next story. Each is a tag line (section 15.1), so the backlog
stays the one record.

**Decisions.**

```
machinery decide "<title>" --why "<reason and alternatives>" [--ids <id>...] [--supersedes <decision id>] [--vetoable] [--actor <name>]
machinery decisions [--ids <id>...] [--open-vetoes]
```

`decide` creates one backlog item of type `decision` and prints `decision: <id>`. Its description:

```
Why:
<why>

machinery:decision <actor>
machinery:ids <id> <id>
machinery:supersedes <decision id>
machinery:vetoable
```

The `machinery:ids` line lists the ids and id patterns the decision governs, sorted, and is left
out without `--ids`; `--ids` is repeatable and takes comma-separated values, and each must name
an id of the design or a pattern that matches one (section 4.1 statuses included). The
`machinery:supersedes` and `machinery:vetoable` lines are written only with their flags. A
vetoable decision is one an agent took within its remit that the owner may overturn. A newline in
the title or the reason becomes a space. Refusals (exit 2): an empty title or reason
(`usage: machinery decide needs --why`), an id that names nothing
(`usage: --ids <id> names no design id`), no actor, and a `--supersedes` item that is not a
current decision (`usage: <id> is not a decision: it has no machinery:decision line`,
`usage: <id> is superseded already by <id>`).

With `--supersedes <id>` the new item is created first, then `bd supersede <id> --with <new id>`
closes the older one with a link to it, and `superseded: <id> by <new id>` is printed.

An item is a decision when its description or notes carry a `machinery:decision` line. It is
**current** unless another decision carries `machinery:supersedes <its id>`, whatever its status,
or it carries `machinery:overruled <actor>` (an answer on the owner's behalf that the owner
answered otherwise, section 15.9).
The owner confirms a vetoable decision by appending `machinery:confirmed <actor>` to its notes
(`bd update <id> --append-notes "machinery:confirmed <actor>"`) and overturns it with a decision
that supersedes it. A decision is never a unit of build work: `waves` leaves it out.

`machinery decisions` lists the current decisions, sorted by id, three lines each, then a count:

```
<id>  <title>
  governs: <id> <id>
  by: <actor>[, vetoable][, confirmed by <actor>]
decisions: <n> current
```

`governs: none` when the decision has no `machinery:ids` line. `--ids` (repeatable,
comma-separated, patterns allowed) keeps the decisions that govern one of them: a decision governs
an id or pattern when one of its own ids or patterns overlaps it (equal ids, or an id with the
prefix of a pattern, or two patterns of which one prefix contains the other). A decision without
ids governs none. `--open-vetoes` keeps the vetoable decisions that are not confirmed, and the last
line is then `decisions: <n> open to veto`. `machinery brief` lists the same decisions for the ids
of a story (section 15.5). Exit 0.

**Importing decisions.** A project that already keeps its decisions in a file moves them into the
backlog record by record:

```
machinery decisions import --file <path> --record "<regex of a record's heading line>" [--apply] [--actor <name>]
```

`--file` is a path relative to the project root, inside it. A **record** starts at a line the
`--record` expression matches and runs to the line before the next such line, or to the end of the
file; lines before the first record belong to none. Per record, in file order:

- the **title** is the heading line with its leading `#` characters and white space removed (the
  heading as written when that leaves nothing);
- the **body** is the record's other lines, blank lines at either end dropped (the title when no
  line is left); a `machinery:` in it is written `machinery :` so that no line of the body starts
  a tag;
- the **ids** are every design id the text (heading and body) names that exists in the design
  (section 4.1 statuses included): each token of `[A-Za-z0-9_.:-]` characters, trailing `.` and
  `:` dropped, is resolved as a token of a project's own trace marker is (section 8.1): with a
  kind prefix as written, a bare one as `inv:`, `act:`, `fm:` (lower-cased) and `sc:`, the first
  that names an id; sorted, once each;
- the **source** is `<path>#<12 hex>`, the 12 hex the start of the sha256 of the heading line
  (trailing white space dropped).

Without `--apply` it prints, per record:

```
<line>: <title>
  source: <path>#<12 hex>
  governs: <id> <id>
  backlog: new
```

`governs: none` without ids, and `backlog: <item id>` when an item of the backlog, open or closed,
carries `machinery:decision-source <the same source>`: the record was imported already. The
backlog is read with one `bd list` when `backlog.tool` is set and `bd` can run; otherwise every
record is new and the summary says so (`backlog: not read: <reason>; every record counts as
new`). Then:

```
decisions import: <n> record(s) in <path>, <k> naming design ids, <c> new, <e> imported already
shed: <n> line(s): an instructions file that loads <path> is that much shorter once the file is removed from what agents load
```

where `shed` counts the lines of the file as section 18.7 does. With `--apply` it creates every
new record, in one `bd create --graph` call, as one backlog item of type `decision` whose title
is the record's title and whose description is

```
Why:
<body>

machinery:decision <actor>
machinery:ids <id> <id>
machinery:decision-source <path>#<12 hex>
```

(the `machinery:ids` line only with ids), prints `backlog: <new id>` for each and `<c> created` in
the summary in place of `<c> new`. Running it again creates nothing twice. It reads the file and
never writes, moves or deletes it. Refusals, exit 2, before anything is written:
`usage: machinery decisions import needs --file <path> and --record "<regex>"`,
`usage: --record is not a regular expression: <error>`, `usage: --file <path>: cannot read`,
`usage: --record "<regex>" matches no line of <path>`, a path outside the project, no actor (with
`--apply`) and, with `--apply`, a project without a backlog (`config:`, section 15.1).

**Observations.** A builder who sees something outside the story's scope records it with
`machinery proof --observation "<kind>: <text>"` (section 13); posted, it is a line
`machinery:observation <kind> <text>` on the story.

```
machinery observations [--file]
```

lists, for every item of the backlog, open or closed, sorted by item id and then in the order of
the lines, each observation line that is not filed: `<item id>  <kind>: <text>`, then
`observations: <n> not filed`. An observation is filed when the same item carries
`machinery:observation-filed <id> <kind> <text>` with the same kind and text; the same kind and
text twice on one item are one observation.

With `--file` each of them becomes one backlog item: type `bug` for `bug` and `security`, `task`
for `debt`, `perf` and `doc`; the label `observation:<kind>`; the text as the title; the
description `Observed in <item id> (<item title>): <kind>: <text>`; and a `discovered-from`
link to the item it was seen in. Then the line
`machinery:observation-filed <new id> <kind> <text>` is appended to that item, so a second run
files nothing. It prints `filed: <new id>  <kind>: <text> (from <item id>)` per observation and
`observations: <n> filed`. Exit 0; a backlog call that fails stops the run, and what was filed
before it stays filed and marked.

**Learnings.** A builder records a rule the next story or the planner should know with
`machinery proof --learning "<text>"`; posted, it is a line `machinery:learning <text>`.

```
machinery learnings [--since <git ref>]
```

prints the learning lines of the closed stories, grouped by intake (the intake of a story, section
15.7), the intakes sorted by id and the stories outside an intake last:

```
intake <intake id>: <intake title>
  <story id>  <learning>
outside an intake
  <story id>  <learning>
learnings: <n> from <n> closed stories since <short sha>
```

Within a group the lines are sorted by story id and keep their order on the story. With
`--since`, a closed story counts when one of its `machinery:proof` commits is neither the ref nor
an ancestor of it (a commit this repository does not have counts); a closed story with no proof
line counts only without `--since`, and the last line then has no `since` part. An unknown ref is
a usage error (`usage: --since <ref>: not a commit of the project`). Exit 0. The planner reads
them before the next plan; `machinery intake plan` reminds it (section 15.7).

### 15.9 Questions for the owner

**Experimental.** Questions and answers on the owner's behalf are an experiment: the commands,
lines and policy format of this section may change in any release.

Agents stall when a decision is the owner's and the owner is away. A question puts the decision
in the backlog with what the owner needs to answer it at a glance, and with what happens if
nobody does. A policy the owner writes lets an agent answer some questions on the owner's
behalf, within limits, as a decision the owner may overturn.

```
machinery ask "<question>" --option "<a>" --option "<b>" [--option "<c>"]... --recommend <n> --default "<what happens if nobody answers>"
              [--about <topic>]... [--amount <number> --unit <unit>] [--story <id>] [--actor <name>]
machinery answer <id> --option <n> --reason "<text>" [--actor <name>]
machinery answer <id> --delegate --clause <clause id> (--option <n> | --hold | --refuse) --reason "<text>" [--actor <name>]
machinery questions [--held]
```

**Asking.** `ask` creates one backlog item of type `task` whose title is the question, and prints
`question: <id>`. Its description:

```
machinery:question <actor>
machinery:option 1 <a>
machinery:option 2 <b>
machinery:recommend <n>
machinery:default <what happens if nobody answers>
machinery:about <topic> <topic>
machinery:amount <number> <unit>
machinery:story <id>
```

The options are numbered from 1 in the order given. `machinery:about` lists the topics sorted, once
each; it, `machinery:amount` and `machinery:story` are written only with their flags. A newline in a
value becomes a space. A topic is a free word of `^[a-z][a-z0-9-]*$` that says what the question is
about (`refund`, `naming`, `dependency`). Five topics are reserved, because a wrong answer to them
is hard to undo or changes the rules themselves: `publish`, `payment`, `destructive`, `method` and
`delegate-policy`. An amount is what the answer may spend or move: a number of
`^[0-9]+(\.[0-9]+)?$` in a unit that is one word (`EUR`, `hours`). `--story` names the story the
question holds up.

`ask` refuses an incomplete question, exit 2, before anything is written:
`usage: machinery ask takes one question`, `usage: a question needs at least two --option`,
`usage: --option: an option must not be empty`,
`usage: a question needs --recommend <n>: the number of the option you recommend`,
`usage: --recommend <n> names no option: give 1 to <k>`,
`usage: a question needs --default: what happens if nobody answers`,
`usage: --about "<topic>": a topic is one word of ^[a-z][a-z0-9-]*$`,
`usage: --amount and --unit go together`, `usage: --amount "<value>" is not a number`,
`usage: --unit "<value>" is not one word`, no actor, and a `--story` the backlog does not hold.

An item is a question when its description carries a `machinery:question` line. A question is
never a unit of build work: `waves` leaves it out.

**The owner's answer.** `machinery answer <id> --option <n> --reason "<text>"` appends
`machinery:answer <n> actor=<actor> reason="<text>"` to the item's notes, prints
`answered: <id> option <n>: <option>`, closes the item when it is open and prints `closed: <id>`.
When the question carries an answer given on the owner's behalf that decided (an option or a
refusal), the owner's answer settles it, in the same note: the same option appends
`machinery:confirmed <actor>` and prints `confirmed: <id>`; another answer appends
`machinery:overruled <actor>` and prints `overruled: <id>`. Usage errors, exit 2:
`usage: machinery answer takes one question id`, `usage: machinery answer needs --option <n>, or --delegate`,
`usage: <id> is not a question: it has no machinery:question line`,
`usage: --option <n> names no option of <id>: give 1 to <k>`, `usage: machinery answer needs --reason`,
`usage: --hold, --refuse and --clause go with --delegate`, `usage: <id> is answered already by <actor>`
(an answer of the owner exists) and no actor. When a delegate policy is configured, the actor must
be the owner it names, else exit 1:
`machinery: refused: <actor> is not the owner the delegate policy names (<owner>); an agent answers with --delegate`.

**An answer on the owner's behalf.** `delegate.policy` in `machinery.yaml` (section 2) names the
owner's policy file:

```yaml
version: 1
owner: <name>                    # the actor whose answers are the owner's
clauses:
  - id: small-refunds            # ^[a-z][a-z0-9-]+$, unique
    about: [refund]              # the topics it covers; "*" covers every topic that is not reserved
    effect: allow                # allow | refuse | hold
    limit: {amount: 200, unit: EUR}   # optional: the most the option answers under it move together
    confirm: true                # optional, default false: the item stays open for the owner
    note: "refunds below the limit while I am away"   # required: why the owner grants it
```

The path is absolute or relative to the project root and may lie outside the project. It is the
owner's file: machinery reads it and never writes it, and keeping it outside the project keeps it
out of the agents' reach. A problem with it is a config error, exit 2,
`config: delegate.policy <path>: <message>`: the file cannot be read or is not YAML of this shape
(unknown keys included), `version must be 1`, `owner is required`,
`clause <n>: id must match ^[a-z][a-z0-9-]+$`, `clause <id>: duplicate id`,
`clause <id>: about needs at least one topic`,
`clause <id>: effect must be allow, refuse or hold, got "<effect>"`,
`clause <id>: limit needs an amount (a number) and a unit`, `clause <id>: note is required`.

An answer on the owner's behalf comes from the delegate, never from the context that asked.
`ask` writes the session and the agent on the question line (section 15.1). With `--delegate`,
before the conditions below, `MACHINERY_AGENT` must be set and end in `-delegate`, and the
question must not have been asked by this session and agent; each refuses, exit 1, nothing
written: `machinery: refused: MACHINERY_AGENT is not set: an answer on the owner's behalf comes from the delegate, whose agent ends in -delegate`,
`machinery: refused: MACHINERY_AGENT <agent> does not end in -delegate: an answer on the owner's behalf comes from the delegate`,
`machinery: refused: <id> was asked in session <session> by agent <agent>: the asker does not answer its own question`
(compared only when the question records both). The answer line records the session and the agent.

With `--delegate`, `--clause` and exactly one of `--option`, `--hold` and `--refuse` are required
(`usage: --delegate needs --clause`, `usage: --delegate needs one of --option, --hold and --refuse`),
and a question that carries an answer of the owner, or an answer on the owner's behalf that
decided, is `usage: <id> is answered already by <actor>`. The answer is accepted only when every
condition below holds, checked in this order; the first that fails refuses it, exit 1, with
`machinery: refused: <reason>` on stderr, and nothing is written. A hold decides nothing: it is
accepted once the clause exists, so every later refusal ends with `; answer --hold`.

| Condition | Reason when it fails |
|---|---|
| `delegate.policy` is set | `no delegate policy: delegate.policy is not set in machinery.yaml; only the owner answers <id>` |
| The clause is in the policy | `clause <clause> is not in the delegate policy` |
| The question names a topic | `<id> names no topic: a clause covers only the topics it names; answer --hold` |
| Each reserved topic of the question is named in the clause's `about` | `<id> is about <topic>, a reserved topic, and clause <clause> does not name it; answer --hold` |
| The clause covers every topic of the question: `about` names it, or holds `*` and the topic is not reserved | `clause <clause> does not cover <topic>; answer --hold` |
| The clause's effect permits the answer: `allow` an option, `refuse` `--refuse`, `hold` only `--hold` | `clause <clause> has effect <effect>: it does not permit <--option or --refuse>; answer --hold` |
| An option to a question with an amount: the clause has a limit | `clause <clause> sets no limit: an answer that moves <amount> <unit> needs one; answer --hold` |
| ... in the question's unit | `clause <clause> limits <unit>, the question is in <unit>; answer --hold` |
| ... that the amount and the earlier option answers under the clause do not exceed | `<amount> <unit> with <spent> <unit> answered under clause <clause> exceeds its limit of <limit> <unit>; answer --hold` |

The earlier option answers under a clause are the `machinery:answer <n> ... clause=<clause>` lines
of every item of the backlog, open or closed, read when the answer is given, each counted with
the amount of its question when that amount is in the limit's unit. An answer overruled or
superseded later still counts: the ledger records what agents committed to. Amounts are added
exactly, as decimals, and printed without trailing zeros.

An accepted option or refusal appends, in one note, `machinery:answer <n|refuse> actor=<actor>
clause=<clause> reason="<text>"`, `machinery:decision <actor>` and `machinery:vetoable`: the
question is now a vetoable decision (section 15.8), listed by `machinery decisions --open-vetoes`
until the owner confirms or overrules it with `machinery answer`, or supersedes it with
`machinery decide --supersedes`. It prints `answered: <id> option <n>: <option> (on the owner's
behalf, clause <clause>)`, or `answered: <id> refuse (on the owner's behalf, clause <clause>)`, then
`closed: <id>`; under a clause with `confirm: true` the item stays open and the line is
`open: <id> waits for the owner's confirmation (clause <clause>)`. An accepted hold appends
`machinery:answer hold actor=<actor> clause=<clause> reason="<text>"`, prints
`held: <id> (clause <clause>): <reason>` and leaves the item open.

**Listing.** `machinery questions` lists the open questions, sorted by id, three lines each, then a
count:

```
<id>  <question>[ (story <story id>)]
  recommended: <n> <option>; default: <default>
  waits for: <what>
questions: <n> open, <k> held
```

`<what>` follows the last answer: `the owner` when there is none, `the owner; held under clause
<clause>: <reason>` after a hold, `the owner's confirmation of option <n> under clause <clause>` or
`the owner's confirmation of the refusal under clause <clause>` after an answer on the owner's
behalf, `nothing: answered by <actor>` after an answer of the owner. A question is **held** when
its last answer is a hold. `--held` keeps the held questions, and the last line is then
`questions: <k> held`. Exit 0. `machinery status` prints the count line when a question is open
(section 14).

### 15.10 Reviews: `machinery review`

The checker (`agents/machinery-checker.md`) is called at set points and answers pass or fail. A
review that lives only in a reply cannot hold anything, so the checker records it, and the
gates of dispatch wait for it:

```
machinery review backlog --verdict approved|rejected [--issue "<rule>: <scope>: <instances>"]... [--actor <name>]
machinery review design <intake id> --verdict approved|rejected [--issue "..."]... [--actor <name>]
machinery review intake <intake id> --verdict approved|rejected [--issue "..."]... [--actor <name>]
```

| Kind | When | Recorded on | Waited for by |
|---|---|---|---|
| `backlog` | Before a wave is dispatched. | The review item. | `machinery waves --freeze` (section 15.4), with `review.backlog` required. |
| `design` | After the design change of an intake, before its stories. | The intake item. | `machinery intake plan <id> --apply` (section 15.7), with `review.design` required. |
| `intake` | After `intake plan <id> --apply`: the stories of one intake. | The intake item. | Nothing: `machinery status` shows it. |

A design review names its intake, since it is the change of that one requirement that it reads
and the plan of that one intake that waits for it. The command appends one line to the notes:

```
machinery:review <kind> <approved|rejected> commit=<full sha of HEAD> contract=<contract hash> actor=<actor>[ session=<session>][ agent=<agent>][ stories=<id>,<id>][ issue1="<text>" ... issue5="<text>"]
```

- `stories` is written for a backlog review only: the ids of wave 1 of `machinery waves` at the
  review, sorted, comma-separated, left out when wave 1 is empty.
- The **review item** holds the backlog reviews: the first item, by id, with the label
  `machinery-review`. When there is none, `review backlog` creates it (type `task`, the label
  `machinery-review`, title `Reviews of the backlog`, description `Reviews of the backlog by the
  checker, one machinery:review line each.`) and closes it at once: it is a record, never work.
- The **latest review** of a kind is the last such line, in the order of the lines of an item and
  the items in id order. A gate reads the latest one for the current contract hash (and for a
  backlog review the current wave-1 ids): a rejection after an approval withdraws it.
- It prints `review: <kind>[ <intake id>] <verdict> at <12 hex> on <item id>`, and the warnings
  of the comparison below as `warn: <text>`.

Refusals, exit 2, before anything is written: `usage: machinery review takes backlog, design <intake id> or intake <intake id>`,
`usage: machinery review needs --verdict approved|rejected`,
`usage: an approved review takes no --issue`,
`usage: a rejected review needs one to five --issue "<rule>: <scope>: <instances>"`,
`usage: --issue "<text>": an issue names its rule and its scope: "<rule>: <scope>: <instances>"`
(an issue is split at `: `; its rule and its scope must not be empty, its instances may be; a
newline becomes a space), `usage: <id> is not an intake item: it has no machinery:intake line`,
no actor, and a session or agent that is not one word (section 15.1).

**The reviewer is not the planner.** The planning lines of a review are the
`machinery:intake-base` and `machinery:intake-planned` lines that record an actor: those of the
intake item for a design or intake review, and those of every intake item with a story in wave 1
for a backlog review. The reviewer (its actor, session and agent) is compared with each, as the
verifier is with the builder (section 15.6):

| Reviewer and planner | Outcome |
|---|---|
| Both record a session, and the sessions differ | Two contexts: no finding. |
| The same session, both record an agent, the agents equal | One context: `same session <session> and agent <agent>`. |
| The same session, both record an agent, the agents differ | Two contexts: no finding. |
| The same session, an agent missing, the same actor | One context: `same actor <actor> in session <session>, and no agent tells them apart`. |
| The same session, an agent missing, other actors | `warn: reviewer and planner share session <session> and no agent is recorded for <which>: independence rests on the actor name` |
| A session missing, the same actor | One context: `same actor <actor>, and no session tells them apart`. |
| A session missing, other actors | `warn: no session recorded for <which>: independence rests on the actor name` |

`<which>` is `the review`, `the plan` or `the review and the plan`, whichever lacks it. One context
refuses, exit 1, nothing written:
`machinery: refused: the reviewer is the planner: <reason>; the checker reviews in a fresh context`.
`waves --freeze` and `intake plan --apply` compare the review they wait for in the same way with
the context that runs them, the planner's.

### 15.11 Stage `scope`

A story's scope (`machinery:scope`, section 15.1) says which paths it writes. `waves` compares
scopes to find competing writers; stage `scope` holds a story to its own:

```
machinery check --base <ref> --story <id>
```

The changed files are those of `git diff-index --cached <merge base>` (read as section 10.1 says:
both paths of a rename, the new path of a copy), the merge base being
`git merge-base <ref> HEAD`: what is committed since the branch left the base, and what is staged
to be committed. The owed list and the tests and architecture baselines are not judged: a builder
prunes them (`machinery owed sync --prune-only`), and the ratchet holds them. For every other changed file, in
path order:

- a design source (a file of the contract hash, section 15.4), unless the story carries
  `machinery:intake-design` (section 15.7):
  `ERROR  scope: <file> is a design source; a design change is an intake`;
- a file no glob of the story's `machinery:scope` lines matches (doublestar, section 2):
  `ERROR  scope: <file> is outside the scope of <story>`.

`checked:` counts the files and the scope globs. A story without a `machinery:scope` line is
`not demonstrated: <story> declares no scope; the planner adds a machinery:scope line`, and no
changed file is `not demonstrated: nothing changed since <ref>`. Without `--story` the stage does
not run; asked for with `--stage scope` it is `not applicable: no story named; run machinery check --base <ref> --story <id>`.
`--story` without `--base` is `usage: --story needs --base <ref>`, a story the backlog does not
hold is `usage: no story <id> in the backlog: <reason>`, and a project without a backlog is a
config error (section 15.1). The pre-commit hook runs the stage when the branch is named after a
story (section 21.1).

### 15.12 `machinery backlog migrate`

```
machinery backlog migrate --from file --file <path> [--source <name>] [--status <src>=<bd>]... [--apply]
machinery backlog migrate --from nd [--source <name>] [--status <src>=<bd>]... [--apply]
```

Run in the destination project directory or select it with `-C`. Relative export paths are
resolved there. The command uses `tools.bd` when the directory has a `machinery.yaml`, or `bd`
on PATH otherwise. Initialize the bd database before running the command. `--source` names the
source for migration provenance, defaults to the value of `--from`, and takes one word without a
colon. Usage errors exit 2:

- `usage: machinery backlog migrate takes no arguments`
- `usage: --from must be nd or file`
- `usage: --from file needs --file <path>`
- `usage: --from nd does not take --file`
- `usage: --source must be one word without a colon`
- `usage: --status <value> must be <source status>=<bd status>` (`<value>` is quoted)
- `usage: --status maps <status> more than once` (`<status>` is quoted)

The file export is JSONL in bd's import schema, with one issue object per nonblank line. Each issue
must have `id`, `title` and `status` as nonblank strings. Optional
fields include `issue_type`, `priority`, `labels`, `dependencies`, `description`,
`acceptance_criteria`, `design`, `notes`, `comments`, timestamps and `assignee`. An edge is in
the `dependencies` of its `issue_id` and names its target by `depends_on_id`. Both issues must be
in the source. The command keeps the id as the bd id, sets `external_ref` to `<source>:<id>`
and `source_system` to `<source>`, and adds `migrated:<source>` to the labels if absent.
`--status` maps a source spelling to a built-in or configured bd status. Other spellings must
already be valid in the destination.

The nd reader runs `nd list --all --json` in the selected project directory using `tools.nd`,
which defaults to `nd` on PATH. nd resolves its own vault, including a vault outside the work
tree. The reader translates the JSON array to the same bd import rows as the file reader.

| nd issue field or body section | bd import field |
|---|---|
| `ID`, `Title`, `Status`, `Type`, `Priority`, `Labels` | `id`, `title`, `status`, `issue_type`, `priority`, `labels` |
| `Assignee`, `CreatedBy`, `CreatedAt`, `UpdatedAt`, `CloseReason` | `assignee`, `created_by`, `created_at`, `updated_at`, `close_reason` |
| `ClosedAt`, `DeferUntil` | `closed_at`, `defer_until` for RFC3339 timestamps. Other nonempty values go verbatim into notes under `## From nd: ClosedAt` or `## From nd: DeferUntil`, including the date-only value written by `nd defer --until`. |
| `Body` | nd returns no section as a field of its own: the sections in the rows below that name no other nd field come from splitting the body, or the body is kept whole (see below). |
| Description, Acceptance Criteria, Design, Notes | `description`, `acceptance_criteria`, `design`, `notes` |
| Comments | `comments`, with `created_at`, `author` and `text` taken from each `### <RFC3339 timestamp> <author>` entry outside fenced code. Unattributed text and repeated entries that bd would deduplicate go verbatim under `## From nd: Comments` in notes. |
| `BlockedBy`, `Parent`, `Related` | `blocks`, `parent-child`, `related` edges from the issue to the named issue |
| History, Links | Verbatim in notes under `## From nd: History` and `## From nd: Links` |
| `Follows`, `LedTo`, `WasBlockedBy` | In notes under `## From nd: <field>`, one original id per line |
| `Blocks` | Represented by the other issue's `BlockedBy` edge. Unmatched entries go under `## From nd: Blocks` in notes, one original id per line. |

`ContentHash`, `FilePath`, and the computed `AllBlockedBy` are nd bookkeeping and have no import fields.

**The body.** nd keeps the text of an issue as one Markdown string, `Body`, and returns no section
by itself: `nd list --json` and `nd show --json` give the same string. nd writes it from a fixed
template of seven headings, each a line `## <name>`, in this order: `Description`,
`Acceptance Criteria`, `Design`, `Notes`, `History`, `Links`, `Comments`. It puts the text of a
section after its heading verbatim and escapes nothing, so text written by a person can hold the
same heading lines. The reader decides between two cases for each body.

1. **Split.** A delimiter is a line equal to one of the seven headings that is outside fenced
   code. A fence opens with a line of three or more backticks (with no backtick after them) or
   tildes, after any leading white space, and closes with a line of the same character, at least as
   long and followed by nothing, so a shorter fence inside a longer one is text. A fence still open
   at the end of the body hides the rest. The body is split when its delimiters are exactly the
   seven headings, each once, in nd's order, with only blank lines before the first. Each section
   is the text between its delimiter and the next, without surrounding line breaks. Delimiter lines
   are not copied anywhere; every other line goes to the field of the table above for its section.
   A heading line inside a fence, or one that is not exactly `## <name>`, is text of its section.
2. **Kept whole.** For every other body that has a nonblank line, two or more readings exist, for
   example a user heading equal to a section heading outside a fence, a repeated or missing
   section heading, text before the first heading, a body with no heading, or an open fence. The
   reader does not choose one. The whole body, unchanged and with its own headings, is the bd
   `description`; `acceptance_criteria`, `design`, `comments` and the nd sections in notes are
   empty; and the label `migrated:unsplit` is added after `migrated:nd`. Notes from the fields
   that nd returns separately (`Follows`, `LedTo`, `WasBlockedBy`, unmatched `Blocks`,
   timestamps that bd rejects) still apply. A body with only blank lines gives no fields and no
   label.

Either way every nonblank line of the body reaches bd once and no text moves to another field. The
dry run and the apply output name the issues kept whole, after the detail lines and before the final
line, as `<n> issue(s) kept whole: <id>, <id>: their text could not be split into fields with certainty`,
with ids sorted. The line is absent when every body was split.

The edge count covers the edges read from the source. bd applies its own dependency constraints
during import. The original nd link text remains in notes.

The command reads bd before writing. An existing issue must carry the same `external_ref`.
Only a strictly newer `updated_at`, compared at bd's second precision, counts as an update.
An existing issue with an equal, older or absent source timestamp is unchanged and omitted from
the import. Apply sends the creates and updates to `bd import -` in one call, or makes no import
call when all rows are unchanged. bd holds its own timestamp guard during import. Run migration
without other writers creating issues with the source ids, since the ownership check uses the
list read before import. A successful import leaves the source and its export intact.

On success both forms print the following summary and one detail line per issue, sorted by id.
Line breaks in ids and titles are shown as spaces, and the status shown is the mapped status.

```
backlog migrate: <n> issue(s) from <source>: <n> to create, <n> to update, <n> unchanged; <n> dependency edge(s)
  <create|update|unchanged> <id>  <status>  <title>
```

When an nd body is kept whole, the line `<n> issue(s) kept whole: <ids>: their text could not be split into fields with certainty`
comes after the detail lines. Without `--apply`, the final line is `dry run: nothing written; add --apply`. With `--apply`,
it is `the <source> backlog is unchanged: both trackers now hold these issues; retire one`.
Both exit 0.

Before import, these refusals exit 1 and print one line on stderr:

- `backlog migrate: <file>: cannot read the export: <reason>`
- `backlog migrate: <file>: no issues: export at least one issue`
- `backlog migrate: <file>:<line>: not a bd issue object: <reason>`
- `backlog migrate: <file>:<line>: no id: every issue keeps the id it had in <source>`
- `backlog migrate: <file>:<line>: no <title|status>: include it in the export`
- `backlog migrate: <file>:<line>: duplicate id <id>; first seen at <file>:<line>`
- `backlog migrate: <file>:<line>: dependency on <target id> has issue_id <issue id>; put the edge in the row for <issue id>`
- `backlog migrate: <id> depends on <missing id>: export every issue, closed ones too, or remove the edge`
- `backlog migrate: --status target <status> is not a bd status` (`<status>` is quoted)
- `backlog migrate: status "<status>" of <n> issue(s) (<first id>) has no bd status: add --status <status>=<bd status>`
- `backlog migrate: <id> is already an issue of bd that did not come from <source>`

File names in the messages are relative to the destination project. If more than one status
is unknown, the first by status spelling is printed, with its issue count and first sorted id.
For nd, an empty list exits 1 with `backlog migrate: nd: no issues: create at least one issue or select the source vault`.
Malformed output exits 1 with `backlog migrate: nd list --all --json: unreadable issue array: <reason>`.
For errors in an nd issue, `nd:<row>` identifies its one-based position in the array, using the
same validation as file rows. If nd cannot run the list command, the exit code is 2 and stderr
says `config: nd not runnable: <reason>: install nd, or export its issues and use --from file`.
If nd starts and exits unsuccessfully, the reason is `nd list --all --json: <process error>`,
with the exit status or signal.
An unavailable bd database exits 2 with
`config: bd not runnable: <reason>: run bd init --prefix <prefix of the source ids> first`.
The suggested prefix is the part before the last hyphen of the first sorted id when present,
or `bd` when the id has no prefix. If the import command fails, migration exits 1 with
`backlog migrate: bd import: <reason>`; bd may have committed part of the import, and the same
command can be run again.

## 16. Formal models

A critical or vital area (section 23) gets a formal model. A model is worth nothing when it is vacuous,
out of date, quietly weakened, or built on unstated assumptions, so every model carries the
mechanical checks below. `machinery formal check` runs the tools and records results; stage
`formal` is pure and reads only committed files, so `machinery check` needs no Java.

### 16.1 Which tool

The area's `questions` pick the tool:

| Question | Meaning | Tool |
|---|---|---|
| `ordering` | Which sequences of events are legal, and what each leaves behind. | TLA+ |
| `concurrency` | What happens when callers act at the same time. | TLA+ |
| `recovery` | What happens when work is lost or repeated: crash, timeout, retry. | TLA+ |
| `structure` | Which shapes of data may exist: ownership, authorization reachability, referential rules. | Alloy |

A critical or vital area needs, for each of its questions, at least one spec of the matching tool that
lists the area. Otherwise: `ERROR  fv:<area>: no <tool> spec answers <question>`.

### 16.2 Files

Everything lives in the formal directory (`design.formal`):

| File | Written by | Holds |
|---|---|---|
| `<spec>.spec.yaml` | A person or agent (`machinery formal new` scaffolds it) | The manifest. |
| `<Machine>.tla` | `machinery formal gen` | TLA+ skeleton generated from a machine. Never edited. |
| `<model>.als` | `machinery formal gen` | Alloy skeleton derived from a Modelith model. Never edited. |
| `<properties>.tla` / `<properties>.als` | A person or agent | The properties. Extends or opens the skeleton. |
| `<spec>.result.json` | `machinery formal check` | Results bound to the spec bytes (section 16.9). |
| `baseline.json` | `machinery formal baseline` | Section 16.6. |
| `traces/<spec>.<run>.trace.json` | `machinery formal check` | Counterexamples (section 16.10). |

The manifest:

```yaml
version: 1
spec: order-payment              # ^[a-z][a-z0-9-]+$, equals the file name stem
tool: tla                        # tla | alloy
areas: [order-payment]           # the risk areas this spec is a model of
questions: [concurrency]         # which of the areas' questions it answers
machine: Order                   # tla: base name of the machine file the skeleton comes from
model: design/model/shop.modelith.yaml   # alloy: the model the skeleton is derived from
properties: OrderProps           # module or file stem of the hand-written properties
sources:                         # section 16.7
  read_at: <full sha>
  paths: ["design/machines/Order.machine.json", "internal/**"]
  log: []
assumptions:                     # section 16.3
  - {id: A1, text: "A transition is applied as one compare-and-set on the stored state.", status: proven, evidence: "cx:order-payment:race"}
  - {id: A2, text: "The payment provider answers, fails or times out.", status: unproven}
runs:                            # section 16.4
  - name: strict
    constants: {Instances: 2, Callers: 2, Atomic: true}
    invariants: [TypeOK, ChargedOnce]
    properties: [Settles]
    reach: [SomePaid, SomeCancelled]
    expect: pass
  - name: race
    constants: {Instances: 1, Callers: 2, Atomic: false}
    invariants: [ChargedOnce]
    expect: finding
    assumption: A1
mutations:                       # section 16.5
  - id: M1
    bug: "A paid order can be charged again."
    file: Order.tla
    from: "st[i] = \"Pending\""
    to: "st[i] \\in {\"Pending\", \"Paid\"}"
    detects: ChargedOnce
    run: strict
    origin: ""
```

Unknown keys are an ERROR in stage `formal`. `machine` is required for `tla`, `model` for `alloy`.

**The TLA+ skeleton.** Generated from the machine's runtime table (section 7.3), so it changes
exactly when the table does. The module is named after the machine file. It declares:

- `CONSTANTS Instances, Callers, Atomic`. `Instances` and `Callers` are sets of strings; `Atomic`
  is a boolean.
- `VARIABLES st, fx, pend, last` and `vars`. `st[i]` is the leaf state path of instance `i`.
  `fx[i][e]` counts how often effect `e` ran for `i`, saturating at 2 (0, 1, more than once).
  `pend` is the set of steps in flight, records `[c, i, id]`. `last` is the step just taken, a
  record `[id, i, c, step]` of strings; traces are read from it.
- `States`, `Effects`, `Final` (leaf paths of top-level final states), `Resting`, `InitialState`
  (the initial leaf), `TypeOK`, `Init`. When the machine declares `_entries`, `EntryStates` holds
  the initial leaf of each entry state and `Init` starts each instance in `InitialState` or in a
  state of `EntryStates`; otherwise every instance starts in `InitialState`.
- For each transition row, in table order, with the suffix `<TAG>_<hex>` of its id:
  `Apply_<s>(i)` sets the target (the leaf reached through `initial` for a compound target; the
  state is unchanged for an internal transition) and bumps the row's effects. A row of kind `on`
  is caller-driven and yields `Do_<s>(i, c)` (enabled when `Atomic`: checks the source and
  applies in one step), `Begin_<s>(i, c)` (enabled when not `Atomic`: checks the source and puts
  the step in `pend`; a caller has at most one step in flight) and `Commit_<s>(i, c)` (applies a
  pending step without looking at the state again). Every other row is engine-driven and yields
  `Do_<s>(i)` only, with `c` recorded as `"engine"`.
- `CallerStepOf(i)`, `CommitStepOf(i)`, `EngineStepOf(i)` and `InternalOf(i)` (the engine-driven
  and commit steps of one instance); `Terminated` (every instance final and nothing pending:
  stutter, so termination is not a deadlock); `Next`;
  `Fairness == \A i \in Instances : WF_vars(InternalOf(i))`, so no instance is starved by
  another; and `Spec == Init /\ [][Next]_vars /\ Fairness`.

Guards are not modeled: any branch may fire, the environment decides. Ignore, refusal and clause
cases change nothing and are not actions. The generated header states these as assumptions `G1`
(engine-driven steps are atomic), `G2` (any guard may hold) and `G3` (a source on a compound state
applies in each of its leaves).

The property module `EXTENDS` the skeleton and defines invariants, temporal properties and reach
predicates. It may define its own specification (more actions, other fairness) and a run then
names it with `spec: <name>`.

**The Alloy skeleton.** Derived from the Modelith model. The module is named after the model file.

| Model | Alloy |
|---|---|
| Enum `E` with values | `abstract sig E {}` and `one sig V extends E {}` per value. A value name used twice in the model is prefixed with its enum name. |
| Entity `A` | `sig A { ... }`; with `subtypeOf: B`, `sig A extends B`. |
| Attribute whose type is an enum or an entity | A field with multiplicity `one`. Attributes of primitive types are not structural and are left out. |
| Relationship of `A` to `B` with cardinality `l:r` | A field of `A` named by the lower-camel `role` when it is a single word, else the lower-camel name of `B` (a number is appended on a clash). Its multiplicity comes from `r`: `1` is `one`, `0..1` is `lone`, `1..n` is `some`, `n` is `set`; a count or other range is `set` plus a fact bounding `#`. A fact states `l` for the other direction: for `1`, `all b: B | one f.b`; `0..1` gives `lone`, `1..n` gives `some`, `n` nothing. |
| `ownership: owned` | An extra fact `all b: B | some f.b`: an owned thing has an owner. |
| Two relationships that mirror each other (`A` to `B` and `B` to `A`, one pair only) | A fact that the two fields are inverses. |

Scoped references to imported models and derived entities are skipped and listed in the header.
A name of the model that is an Alloy keyword (`set`, `once`, `releases` and the other reserved
words of Alloy 6) appears with a trailing underscore (`releases_`), in the skeleton and wherever
machinery writes Alloy. A fact names a field by itself, or as `(<Entity> <: <field>)` when another
entity has a field of the same name and target, where the bare name would be ambiguous.
The property file starts with `open <model>` and holds facts, predicates and assertions, and no
commands: machinery writes the commands from the runs.

`machinery formal gen` writes the skeleton of every manifest and never touches a property file.
`--check` prints a block named `formal-gen` with `DRIFT  <path>: stale` or `missing`.
`machinery formal new <spec> --tool tla --machine <Name> --area <area>` (or `--tool alloy --model
<path>`) writes a manifest with `sources.read_at` set to the current commit and one `strict` run,
and a property file: for TLA+ a reach predicate `SomeFinal` beside the skeleton's `TypeOK`; for
Alloy a reach predicate `NonEmpty` and a placeholder assertion `ReplaceMe` that the mutation rule
(section 16.5) then asks to be replaced. It needs a git repository with a commit and never
overwrites.

### 16.3 Assumptions

A model is a statement about a system under assumptions about its host: what is atomic, what the
platform guarantees, what a dependency does. They are numbered data, not comments:

- `id` matches `^A[0-9]+$` and is unique in the spec; `text` is required.
- `status: proven` requires `evidence`, the id of an obligation (often the `cx` id of the run that
  negates the assumption, section 16.4). Evidence that is not an obligation is an ERROR. While
  the evidence is in the owed list the assumption counts as unproven.
- Stage `formal` reads no receipts: whether the evidence is in fact proven is `verify`'s
  judgment, which fails on an obligation that is neither proven nor owed.
- Every unproven assumption prints in stage `formal` as
  `warn   <spec>: assumption <id> unproven: <text>`, in every proof block that touches the area
  (section 13) and in the verifier brief. It cannot be hidden, and it does not block.

### 16.4 Runs, reach predicates and findings

A run is one configuration of the model.

| Key | Meaning |
|---|---|
| `name` | `^[a-z][a-z0-9-]+$`, unique in the spec. |
| `constants` | TLA+: values for the constants. `Instances` and `Callers` are counts and become sets of strings (`"i1"`, `"c1"`, ...); defaults 1, 2 and `Atomic: true`. Alloy: `scope` is the only constant (default 4). |
| `spec` | TLA+: the specification to check; default `Spec`. |
| `invariants`, `properties` | TLA+: state invariants and temporal properties. Alloy: `invariants` are assertions, checked with `check <name> for <scope>`. |
| `reach` | Predicates the model must be able to satisfy. TLA+: a state predicate, reached when its negation is violated as an invariant. Alloy: a predicate, reached when `run <name> for <scope>` finds an instance. |
| `expect` | `pass` or `finding`. |
| `assumption` / `story` | Required with `expect: finding`: the assumption the run negates, or the tracker id of the known bug it records. Exactly one. |
| `timeout_seconds` | Default 300. A tool run that reaches it did not complete (section 16.9). |

**Reach.** A property that holds because the interesting state is never reached proves nothing.
Every run with `expect: pass` lists at least one reach predicate, and each must be reached:
otherwise `ERROR  <spec> run <run>: reach <name> not reached: the pass is vacuous`.

A violated run's trace is taken with one worker, whatever `--workers` says, so that the trace
file does not change between runs.

**Findings.** A run with `expect: finding` is expected to fail. It records a known bug (`story`)
or shows what breaks when a host assumption is false (`assumption`). It keeps failing in the
open; nobody weakens the property to make it pass. When such a run passes:
`ERROR  <spec> run <run>: expected a finding and the run passed; the bug is gone or the model
changed: set expect: pass`.

A run with `expect: pass` that is violated is
`ERROR  <spec> run <run>: <property> violated; replay <cx id> against the real system`.

### 16.5 Mutations

A property that no bug can violate checks nothing. Beside the properties, each spec lists
plausible bugs. A mutation is a text swap in one of the spec's files and names the property that
must catch it.

- `id` matches `^M[0-9]+$`; `bug` says what would be wrong, in the system's words.
- `file` is the skeleton or the property file (default: the skeleton). `from` must occur exactly
  once in it; it is replaced by `to` in a temporary copy. The tree is never modified.
- `detects` names an invariant or property of `run`, which must be a run with `expect: pass`.
- `origin` is optional: the commit of a bug fix, which must exist. A past bug becomes a mutation
  that puts the old behavior back, so the model is shown to catch what already went wrong once.

`machinery formal check` first applies each mutation. When `from` does not occur exactly once in
its file, the mutation is `inapplicable`: that is decided before any tool runs, and it is the only
way a mutation is inapplicable. Otherwise the mutated spec runs with only the named property, and
the mutation is `detected` (the run completed and the property is violated) or `missed` (the run
completed and the property holds). When the run did not complete (section 16.9), a mutated spec
the tool cannot parse included, the mutation is `incomplete` with its `reason`, never detected,
missed or inapplicable.

Stage `formal`: `ERROR  <spec> mutation <id> missed: <detects> does not catch "<bug>"`,
`ERROR  <spec> mutation <id> does not apply`, and for every invariant and property of an
`expect: pass` run that no mutation names:
`ERROR  <spec>: <property> has no mutation it must catch`. `TypeOK` is exempt. An `incomplete`
mutation makes the stage not demonstrated (section 16.9).

### 16.6 Baseline

An agent asked to make a failing check pass can weaken the property instead of fixing the system.
The baseline makes that visible and deliberate. `baseline.json`:

```json
{
  "version": 1,
  "specs": {
    "order-payment": {
      "properties": {"ChargedOnce": "<sha256>", "Settles": "<sha256>", "SomePaid": "<sha256>"},
      "fairness": "<sha256>",
      "runs": {"strict": {"expect": "pass", "constants": {"Atomic": true, "Callers": 2, "Instances": 2}}},
      "accepted": [{"at": "<short sha>", "change": "property Settles changed", "reason": "<text>"}]
    }
  }
}
```

- A property hash is the sha256 of the definition's text with runs of whitespace collapsed: for
  TLA+ from `<Name> ==` to the next definition that starts a line or the end of the module; for
  Alloy the `assert` or `pred` block. Every name used in a run's `invariants`, `properties` and
  `reach` is recorded.
- `fairness` is the hash of the definition named `Fairness` in effect (empty for Alloy).

Stage `formal` compares the tree with the baseline:

| Difference | Finding |
|---|---|
| A spec, property or run the baseline does not have | `DRIFT  baseline: <spec>: <what> not recorded; run machinery formal baseline` |
| A recorded property is gone or its hash differs | `ERROR  weakened: <spec>: property <name> removed` or `changed` |
| Fairness differs | `ERROR  weakened: <spec>: fairness changed` |
| A recorded run is gone, its `expect` went from `pass` to `finding`, a numeric constant is lower, or another constant differs | `ERROR  weakened: <spec>: run <run>: <what>` |
| A recorded spec has no manifest any more | `ERROR  weakened: <spec>: spec removed` |

`machinery formal baseline` records additions and larger bounds. It refuses the differences in the
ERROR rows unless given `--accept --reason "<text>"`, which records the new state and appends to
`accepted`. Stage `ratchet` shows acceptances the base did not have (section 11.3), and the
verifier brief lists them (section 15.5). A changed property is always called weakened: whether a
change strengthens is a judgment, and the reason records it.

### 16.7 Sync

A model describes the sources as someone read them at one commit. `sources.read_at` is that
commit and `sources.paths` the files and globs that were read. The spec's own files are never
sources.

Stage `formal`: when a commit after `read_at` touches a source path,
`DRIFT  sync: <spec>: <n> commit(s) touched its sources since <short sha>; classify with
machinery formal sync <spec>`. A `read_at` that is not an ancestor of the current commit is an
ERROR.

`machinery formal sync <spec>` lists those commits and the files they changed.
`machinery formal sync <spec> --class <class> [--evidence "<text>"] [--story <id>]` classifies:

| Class | Meaning | Requires | Effect |
|---|---|---|---|
| `no-effect` | The change does not touch what the model describes. | `--evidence` saying why. | `read_at` moves to the current commit. |
| `model-drift` | The model was behind and has been updated from the code. | A file of the spec differs from its content at `read_at`. | `read_at` moves. |
| `promise-change` | The promise itself changed on purpose. | `--evidence` naming the decision. | `read_at` moves. |
| `possible-bug` | The code may now break the promise. | `--story`. | `read_at` stays. Stage `formal` reports `ERROR  sync: <spec>: possible bug under investigation (<story>)` until a later classification. |

Each classification appends `{at, from, class, evidence, story}` to `sources.log`. The model is
updated from the code, never from the result of a check.

### 16.8 Tools

The `tla2tools` and `alloy` entries in [the toolchain lock](../internal/version/toolchain.json)
supply the versions, asset URLs and SHA-256 values for `jars/tla2tools.jar` and `jars/alloy.jar`.
The CLI prefixes the selected versions with `v` in results and tool reports.

`machinery formal tools` downloads what is missing from the projects' release pages into the
tools directory (section 2) and verifies the checksum; `--check` only verifies. A file with
another checksum is never used and never replaced: `ERROR  <file>: checksum mismatch`. The
environment variable `MACHINERY_TOOLS_MIRROR` names a base URL (`https://` or `file://`) that holds
the two files under the names `tla2tools.jar` and `alloy.jar`, for offline use; the checksums
still apply. `machinery formal check` needs
the jar of each tool it runs and a Java runtime (`tools.java`); when one is missing the command is
`not demonstrated` with the reason and exits 1. It never passes on absence.

#### Tool selection in this checkout

`internal/version/toolchain.json` is the release lock. It records selection, platform,
official source and checksum (Go module h1, npm integrity or SHA-256) or OCI digest.
Go embeds the formal entries. The local installer, CI and CRM read this same file.
Minimum versions and the deliberate old Modelith control are separate from release selection.

The lock groups tools by workflow. Installation, upgrade, compatibility tests,
freshness enforcement and host replay use the same selection. The default is
`core`. Set `PROFILES` to a comma-separated list to add groups, or `all` for
every tool. Unknown groups are errors. Each installation selects a complete set.
An installed superset may satisfy a narrower check when all requested pins match.

- Core installs Modelith. The installer itself needs Node, Go, Git, Make and tar.
- `formal` adds the two jars and Java. `xstate` adds XState.
- `backlog` checks for bd. `migration` installs nd for import. Import into bd
  uses both groups. Neither tool is a core prerequisite.
- `controls` installs the old Modelith fixture. `native` includes all five
  groups above core for full native integration testing.
- `ci` covers scanner modules, Docker, Dagger and build images. `crm` includes
  formal and XState tools, Docker, PostgreSQL and Chrome or Chromium. Match
  the CRM runner's browser order. An explicit `CRM_CHROME` takes precedence,
  then the standard macOS Chrome app, then `chromium` and `google-chrome` on
  PATH. A broken explicit override is an error. `npm` covers manual npm use.

Currency checks report stable releases across the entire inventory, including
unselected entries marked optional. Only selected entries gate the requested
workflow. A core update must not resolve, run, install or change optional tools.
The full assurance job explicitly checks native, CI and CRM requirements.
Replay checks only the requested host versions and refuses a host with no
recorded version. This does not change which CLI commands use a tracker
(section 15), or remove tests from integration workflows.

- `make tools` and `make tools-update` discover official stable releases, including new
  majors. They stage digest-verified project tools in a versioned directory, exercise the
  real CLI against fixtures and switch only a passing set. Unsupported drift is reported.
- `make tools-check` queries upstream afresh and reports installed, selected, latest,
  platform and source. Outdated, unavailable, incompatible, unverified and offline/unknown
  entries in scope block release. Schedule this command daily. `make assurance` requires a new check
  in that invocation, never a cached result.
- `make tools-frozen` installs exactly the checked-out selection, without discovery.
  `make tools-offline` uses only verified local artifacts. Normal checks do no discovery.
  `make tools-replay` additionally requires the recorded native test platform and host tool
  versions, then performs an offline install. After changing a solver, regenerate and independently review its results before landing.
  Never reuse a prior approved result as proof of a different solver.

Conflicting metadata for the same release, or a changed published checksum for
a selected artifact, is unverified. Check the selected release independently
of the latest release. An intervening patch or major cannot hide contradictory
metadata or permit promotion from that selection. A candidate outside the supported range
cannot hide a newer compatible stable release in range. Check cached candidates
against the current CLI before promotion. Frozen installs preserve the exact
bytes of the lock. CI commands are installed separately by `make tools-ci`;
missing or mismatched CI installations cannot establish CI freshness.

See `docs/toolchain.md` for platform support, the external prerequisites, controls and
the policy for compatibility failures.

### 16.9 Results and stage `formal`

`machinery formal check [<spec>...] [--workers <n>]` (all specs when none is named; workers
default 2), for each spec: verifies the skeleton is current (else `ERROR  run machinery formal gen
first`), copies the spec's files to a private temporary directory, runs every run, then every reach
predicate, then every mutation, writes trace files (section 16.10), writes
`<spec>.result.json`, and regenerates `obligations.json` so new `cx` ids appear. It prints stage
`formal` for the specs it ran.

```json
{
  "version": 1,
  "spec": "order-payment",
  "tool": "tla",
  "tool_version": "tla2tools v<selected-version>",
  "provenance": {"jar_sha256": "<sha256>", "reader": "tlc-text-v2", "go": "<compiler>", "java": "<runtime>"},
  "input_sha256": "<sha256>",
  "runs": [
    {"name": "strict", "outcome": "passed", "violated": "", "reach": {"SomeCancelled": true, "SomePaid": true}},
    {"name": "race", "outcome": "violated", "violated": "ChargedOnce", "reach": {}, "trace": "traces/order-payment.race.trace.json"}
  ],
  "mutations": [{"id": "M1", "outcome": "detected"}]
}
```

`machinery formal check --verify` runs the tools the same way, writes nothing, and prints a block
named `formal-verify` with `ERROR  <path>: a fresh run of the tools does not reproduce the
committed file` for every result or trace file that differs. Committed results are data anyone
can edit; `machinery landing` runs this step, so a result that the tools did not produce does not
land. When a fresh run does not complete, nothing is compared and the block is
`not demonstrated: <spec> run <run> did not complete: <reason>` (or `mutation <id>`): a run with
no verdict neither confirms nor refutes a committed file.

`outcome` is `passed`, `violated` or `incomplete`. `violated` names the violated property;
`reason`, present only when the outcome is `incomplete`, says why the run did not complete. A
mutation's `outcome` is one of section 16.5, with `reason` when it is `incomplete`. `input_sha256`
is the sha256 over the manifest without its `sources` block (canonical JSON), the skeleton bytes,
the property file bytes and the canonical `provenance` object, separated by newlines.
That object records the verified jar SHA-256, the result reader revision, the Go compiler
and the Java runtime version and vendor. Resolve the selected tool directory and Java
executable once for the batch. Pure checks compare solver, reader and compiler identity
and check the recorded runtime binding without launching Java. A live reproduction
also requires the same Java build. Regenerate earlier results under review.
Only tools actually used in the formal run affect its binding. The file has no timestamps and no durations.

**Runs that did not complete.** A tool run completes when the tool ends on its own with a
verdict: TLC exits 0 after `Model checking completed. No error has been found.`, or exits with a
violation status (10 to 14) after naming the violation (including TLC 1.8 named temporal property violations); Alloy exits 0 and writes a receipt that
holds every command machinery gave it. Anything else did not complete: the run reached
`timeout_seconds`, the tool could not start, crashed or was killed, reported an error (a spec it
cannot parse included), or left output that cannot be read. Such a run gives no verdict. When a
run's own check, one of its reach predicates, the check that isolates the violated property or
the one-worker trace (16.4) did not complete, the run is `incomplete`; when a mutation's run did
not complete, the mutation is `incomplete`. `reason` says why, naming files relative to the
spec's directory: `timed out after 300s`, `TLC was killed: signal: killed`, or the tool's first
error line. An incomplete run is never judged passed, violated, reached or not reached, and its
trace file is left as it was; an incomplete mutation is never detected, missed or inapplicable.

Every tool run has a private working directory and a private Java temporary directory
(`java.io.tmpdir`), so runs at the same time, of one command or of several, share no file. TLC
unpacks its standard modules (`Naturals.tla` and the others) into the Java temporary directory
and deletes them when it exits; with a shared one, a run can delete or truncate the modules
another run is reading.

Stage `formal` applies when the formal directory holds a manifest or the risk file has a critical
or vital area, and in a project without `design.risk` when the design has a tier candidate
(section 23.5). Otherwise it is `not applicable: no formal model and no critical area`, or, when the
risk file states that no area is tiered (section 23),
`not applicable: <risk file> states that no area is tiered: <reason>`. With no manifest and every
critical or vital area's `fv:<area>` obligation owed, it is
`not applicable: no formal model yet: <n> critical areas owed`, or
`not applicable: no formal model yet: 1 critical area owed` for one area. Each critical or vital
area counts once regardless of how many questions it lists. The stage reads the manifests, the
results, the baseline, the risk file and git history, and runs no tool:

- manifest errors; skeleton drift (as `formal gen --check`);
- `not demonstrated: no result for <spec>; run machinery formal check` when a result file is
  missing; `DRIFT  <spec>.result.json: stale` when `input_sha256` does not match;
- the run, reach and finding rules of 16.4, the mutation rules of 16.5, the baseline rules of
  16.6, the sync rules of 16.7, the assumption warnings of 16.3, the coverage rule of 16.1;
- `ERROR  <spec>: unknown area <name>`;
- `warn   <spec> run <run> did not complete: <reason>` and
  `warn   <spec> mutation <id> did not complete: <reason>` for every incomplete run and
  mutation, and the stage is `not demonstrated: <the first of them>; fix the cause and run
  machinery formal check` (runs before mutations, in manifest order). There is no verdict to
  judge, so the stage neither passes nor fails on that account; when it also has an ERROR or
  DRIFT it is failed (section 3.2), and the warn lines still say what did not complete.

An `fv:<area>` obligation is proven when the area is covered (16.1), no ERROR or DRIFT names a
spec that lists the area, and every such spec has a result in which every run and mutation
completed. When `fv:<area>` is in the owed list, findings about specs whose areas are all owed
print as `warn   owed: <message>`, and such a spec's missing result or incomplete runs do not make
the stage not demonstrated: a model under construction does not block unrelated work.

`checked:` counts specs, runs, reach predicates, mutations and assumptions.

**No tier declared.** A project without `design.risk` has not said that no area needs a formal
model; it has said nothing. With no manifest and at least one tier candidate (section 23.5), the
stage is not demonstrated, with one finding that names the count, the first three candidates in
the order in which section 23.5 lists them, each with its evidence (` and <k> more` when there are
more), and the two remedies, each spelled out to the smallest file that satisfies it:

```
== formal ==
checked: 4 tier candidates
  warn   no tier declared: 4 tier candidate(s): fm:risk-1 (failure mode of kind abuse), tc:LOAN-0a1b2c (transition requires Librarian), tc:LOAN-3d4e5f (transition requires Librarian) and 1 more; add design.risk: design/risk.yaml to machinery.yaml and write that file with version: 1 and the areas (docs/formats.md section 23), or with version: 1 and none: "<why no area is tiered>"
not demonstrated: no tier declared and the design has 4 tier candidate(s); set design.risk in machinery.yaml, and in that file declare the areas or none: "<why no area is tiered>" (docs/formats.md section 23)
```

Not demonstrated blocks (section 3.3): `machinery check` exits 1 and `machinery landing` stops at
it, until the project declares its areas or states that none is tiered. The outcome line does not
point at `machinery assess`: assess reads the last commit and check reads the work tree, so a design
not yet committed has candidates only check sees. It names the key to set and both ways to fill the
risk file. Without a candidate the stage stays `not applicable: no formal model and no critical area`.
A project with a risk file, or with a manifest, is judged by the rules above whatever its candidates.

### 16.10 Counterexamples and replay

Every violation the tools find is written as a trace file and becomes an obligation
`cx:<spec>:<run>`. A counterexample is a claim about the real system, and only the real system can
settle it.

```json
{
  "version": 1,
  "id": "cx:order-payment:race",
  "spec": "order-payment",
  "run": "race",
  "tool": "tla",
  "violates": "ChargedOnce",
  "expect": "refuted",
  "machine": "order",
  "steps": [
    {"n": 1, "case": "tc:ORDE-2e883d", "instance": "i1", "caller": "c2", "step": "begin", "state": {"i1": "Pending"}},
    {"n": 2, "case": "tc:ORDE-2e883d", "instance": "i1", "caller": "c1", "step": "begin", "state": {"i1": "Pending"}},
    {"n": 3, "case": "tc:ORDE-2e883d", "instance": "i1", "caller": "c1", "step": "commit", "state": {"i1": "paying"}},
    {"n": 4, "case": "tc:ORDE-2e883d", "instance": "i1", "caller": "c2", "step": "commit", "state": {"i1": "paying"}}
  ],
  "loop": 0,
  "instance": {}
}
```

- TLA+: `steps` come from the `last` and `st` variables of each state after the initial one;
  `state` is `st` after the step. `loop` is the step a liveness counterexample returns to, else 0.
- Alloy uses trace **version 2**. Steps are empty. See the relational representation below.
- `expect` says what the real system must do when a test replays the trace:

| The run | `expect` | Meaning |
|---|---|---|
| `expect: finding` with `assumption` | `refuted` | The real host keeps the assumption, so the trace cannot be followed to its end. A replay that reproduces it shows the assumption is false: a real bug. |
| `expect: finding` with `story` | `reproduced` | A known bug. The replay reproduces it until the story fixes it; then the test fails, and the run is changed to `expect: pass`. |
| `expect: pass`, violated | `undetermined` | Stage `formal` already fails. The replay tells which side is wrong: reproduced means the code, refuted means the model. |

A project's end-to-end suite replays a trace by driving the real system through the steps: steps
of one instance whose `begin` steps precede their `commit` steps are fired concurrently, and the
test observes whether the violated property's bad outcome occurs. It emits one receipt for the
`cx` id with `replay: reproduced` or `replay: refuted` (section 10). Stage `verify` compares
(section 12). With `undetermined` no replay proves the id: a reproduced replay is reported as a
real bug and a refuted one as a wrong model, and both are failures until the code or the model is
fixed.

A trace file whose run no longer produces a violation is removed by `machinery formal check`, and
its `cx` id disappears with it. Trace files are generated and never edited.

#### Alloy witness contract

Each invocation requests one solution per named command with `exec -t xml`.
The receipt must contain exactly the requested commands with matching names, kinds and
scope. Repeated labels within a run are refused. A command with no solution member and
no XML is UNSAT. A solution requires exactly one static instance in the receipt and
one matching `<name>-solution-0.xml` with the same command and scope. Unreadable,
extra, temporal or ambiguous witnesses make the run incomplete, including reach and
mutation checks. Validate every solution before selecting the first violated assertion
in manifest order. Never read the receipt's atom values.

An Alloy trace's `instance` records command, bitwidth, maxseq, signatures and relations.
A signature has its qualified name, direct atoms and either an extends parent or a list
of subset bounds. Subsets list their actual members. Ancestors inherit membership.
Atom labels are opaque within this solution only. Int is the signed bitwidth domain,
seq/Int is [0,maxseq), and strings retain their quoted labels. Each field names its
declaring owner, each skolem has no owner. Types are alternatives of ordered signature
lists. Their common length is the arity. Tuples are sorted arrays of atom labels,
including the owner column for fields. An empty relation has an empty tuple array.

Check unique declarations and tuple rows, membership, signature cardinalities, field
owners, column types and arity. Check binary field declarations and their one, lone,
some or set multiplicity against the generated module, including inherited state.
The XML does not specify arbitrary field multiplicities or facts. Their semantics
require reproducing the solver run. No universal state requirement applies.

The result binds each Alloy trace by SHA-256 over its generated bytes. Stage formal
checks the manifest, result and trace together. A broken binding cannot supply a replay.
If a recorded Alloy violation lacks a readable trace or its header disagrees,
retain the obligation under the manifest's spec and run with an undetermined
verdict. Generation drift and formal checks must flag the missing binding.
An incomplete run preserves the previous file for diagnosis only. Version 1 Alloy
projections cannot be migrated by renaming atoms. Preserve historical evidence,
regenerate with `formal check` in a review branch, inspect every changed binding,
run `formal check --verify` and repeat native replay before granting credit.
Machinery 2.5.1 reads only headers for inventory and may credit new IDs despite an
incompatible instance. Its solver verification cannot reproduce the new files. Do not
mix readers. Roll back the whole revision and its frozen tools for diagnosis only.
The cx ID still identifies the spec and run. A trace change selects the replay even
when its ID and title stay fixed. The property and bound baseline is unchanged.

## 17. Starting: `init` and `adopt`

### 17.1 `machinery init`

For a new project. Creates, in an empty or existing directory with no `machinery.yaml`: a
`machinery.yaml` in which nothing applies yet, `design/model/`, `design/machines/`, an empty
`design/owed.yaml`, and the line `.machinery/` in `.gitignore` when it is not there; and prints
the Makefile targets the project should add (`check`, `verify`). It never overwrites a file. It
refuses, exit 2 and before anything is written, where `machinery.yaml` exists
(`config: machinery.yaml exists; init never overwrites (use machinery adopt for an existing project)`)
and where `design/adoption.yaml` exists without it, with the refusal of `adopt` (section 17.2):
the file would join the new configuration unseen (section 2.1).

### 17.2 `machinery adopt`

For a project that already has code, tests, a way of working and a backlog. Adoption starts
from the code and the project as they are, covers only what it is pointed at, and is widened
over time. A project can adopt with its existing tracker. Backlog commands require bd.

```
machinery adopt [--paths <glob>]... [--e2e <glob>]... [--write] [--no-backlog]
```

Without `--write` it changes nothing and prints the report and the files it would write. The
report:

```
adopt: <root directory name> at <short sha>
scope: <globs>
languages: <go, typescript, ... found in scope>
code files: <n> in scope
test files: <n> under e2e roots, <n> elsewhere (unit tests), <n> with test doubles
design: <n> model(s), <n> machine(s), <n> contract(s)
backlog: bd, <n> open, <n> ready, <n> closed, cycles: <none|n>
would write:
  <path>  <what>
<file> is stale; the project regenerates it
next:
  <one line per suggested step>
```

With at least one `tests.e2e_marked` entry, the test-file line reads
`test files: <n> under e2e roots (<n> by path, <n> by marker), <n> elsewhere (unit tests), <n> with test doubles`.
A test file that matches both kinds of root is counted by path.

When the project has no `.beads` directory, an nd sign (section 18.8) produces
`backlog: nd found, not migrated: run machinery backlog migrate --from nd`, and without either
the line is `backlog: none found`. With a `.beads` directory, the bd line takes precedence:
`backlog: bd not runnable` when `bd` fails, and `backlog: not read` with `--no-backlog` or
`MACHINERY_NO_BACKLOG=1` (section 15.1). Only a `.beads` directory makes adoption set
`backlog.tool: bd`. Files under the gen directory are generated, never design sources: adopt
does not find models, machines or contracts there. An `import` section is configured by hand
(section 2); adopt detects nothing for it, but
it works with an existing `machinery.yaml` that has one: `design:` counts the files
`import.machines.files` matches as machines, and adopt never adds `design.machines` beside
`import.machines`. With `--write`:

1. **Config.** Without a `machinery.yaml`, writes one, every list in it a block list: `scope` from `--paths`, `tests.e2e` from
   `--e2e` (default `e2e/**`), and, once design sources exist, `trace.code` equal to the scope
   and `trace.tests` equal to the e2e roots, with the model, machine and contract files found (`*.modelith.yaml`, `*.machine.json`, `openapi.{yaml,yml,json}`),
   `tests.baseline`, and `backlog.tool: bd` when a backlog was found. It creates that file
   and never replaces one.

   With an existing `machinery.yaml`, adopt never writes that file, with or without `--write`:
   it does not edit, reformat or replace it, whatever the file holds (any line endings, tabs,
   anchors, flow style, a byte order mark), and it reads it only as every command does, through
   the YAML decoder. What the configuration is missing goes to `design/adoption.yaml` (section
   2.1), which adopt owns and writes whole: the values the file held, then what this run adds.
   The configuration is the two files merged, and adopt adds:
   - to `scope` and to `trace.code`, where the key is there, the `--paths` globs it does not
     match yet; to `trace.tests` and `tests.e2e`, where the key is there, the `--e2e` globs it
     does not match yet, and `tests.e2e` from `--e2e` when neither it nor `trace.tests` is
     there;
   - the design sources it finds that are not configured yet (so a model written after the
     first adoption is picked up): a model to `design.models`, `design.machines` when neither
     it nor `import.machines` is set, a contract to `contracts`;
   - `trace`, with `code` (the scope) and `tests` (the e2e roots), when there is none and
     design sources exist;
   - `tests.baseline` when it is not set, with `tests.e2e` (the e2e roots) when there is
     neither `tests` nor `trace`, and `constraints.baseline` when `constraints` has none;
   - `backlog.tool: bd` when a backlog was found and there is no `backlog`;
   - the waivers of steps 4 to 6.

   "Where the key is there" is asked of the merged configuration: a key with an empty list or
   no value counts as absent. Under `would write:` the line of the file is
   `design/adoption.yaml  adds: <what>; <what>`, each `<what>` one of `<key> +<values>` for a
   list or for `design.machines`, `contracts +<path>`, `tests.baseline`,
   `constraints.baseline`, `backlog.tool: bd` or a waiver count from steps 4 to 6.
   When nothing is missing the file is not written, and one that exists is left as it is. A
   later `adopt`, such as one that widens the scope, writes only this file again.

   A project adopted by an earlier build has those additions in its `machinery.yaml`. They
   stay there and nothing is moved: both files are read. A `design/adoption.yaml` in a
   directory that has no `machinery.yaml` is refused before anything is written, exit 2:
   `config: design/adoption.yaml exists and machinery.yaml does not: it holds what adopt added to a machinery.yaml; restore that file or remove this one`.
2. **Baselines.** Writes the tests baseline with every `unit-test` and `test-double` violation
   now in scope (section 9.4), and the architecture baseline when `constraints` are configured.
   Existing entries are kept; entries are added only for paths newly in scope.
3. **Owed.** Runs `machinery gen` (with no design yet it writes an empty obligation list). When
   design sources exist and stages `model`, `machines` and `failure-modes` pass, it adds to
   `owed.yaml` every obligation and every unserved `act` id that is new: neither in the owed
   list nor, if the project was adopted at the last commit (section 14), in that commit's
   obligation list (owing a known id again could undo the ratchet). Each is added with one of
   three reasons, the first that applies:

   | Reason | For |
   |---|---|
   | `planned at adoption (<short sha>)` | An obligation whose source carries one of the project's own planned marks (`import.planned`, section 2): an invariant by its statement, a scenario by its description, a catalog row by a cell. The entry gets `story: <id>`, the story the mark names. It is owed like any other, also when a test claims it: the project said it is not delivered. |
   | `claimed at adoption (<short sha>)` | An obligation a test file already claims, by a tag or a marker (section 8). No receipt exists yet, so it is owed; `machinery plan` wires its evidence instead of giving it a story (section 15.2). |
   | `unproven at adoption (<short sha>)` | Every other obligation, and every unserved `act` id. |

   It never removes an entry and never changes a reason, so an entry owed before adoption keeps
   the reason it has. A planned mark whose `story` is not a story id (section 2) stops adoption
   before anything is written, with or without `--write`: one line per mark,
   `<file>:<line>: <id>: import.planned entry <n> captured the story "<text>"; a story id has only letters, digits, ".", "-" and "_": tighten the pattern`,
   the first after `machinery: `, and exit 1. The line is that of the invariant's statement, of the
   scenario's description or of the catalog row. A catalog row whose links entry names a subject
   and no required value is no finding of these stages (section 5.4.1): it is owed like any row,
   and stage `xref-failure` counts it. When a stage fails the config and the baselines are
   still written, no owed entry is written and the exit code is 1. The report then says exactly
   what blocks, and nothing else (warnings do not block and are not printed):

   ```
   blocked: machinery gen refuses while <n> finding(s) stand; no owed entry is written until they are fixed
     <stage>: <message>
     <stage>: not demonstrated: <reason>
   fix in the project first: no waiver covers a finding of stage model, machines or failure-modes; only cross-reference rules are waived (section 6.7)
   ```

   one line per ERROR of the stages `model`, `machines` and `failure-modes`, in that order and
   sorted within a stage, and one per stage that is not demonstrated. An unsupported machine
   key covered by `import.machines.rename` carries the same remedy as stage `machines` (section
   6.2). The last line prints when an ERROR without that remedy was listed. No adoption waiver
   is offered for these: a waiver covers only a cross-reference rule (section 6.7). A
   finding about the form of an imported failure catalog (a row in no table, a duplicate id, a
   table without its column, an empty cell, an id that does not lower-case to a valid one,
   section 5.4.1) is fixed in the catalog itself.
4. **Failure waivers.** Findings of `failure-state-mode` and `failure-event-mode` (section 6.6)
   must not block day one: a failure state or failure event the design already has is
   unmodeled, not new. For each such finding no waiver covers, it adds a waiver to the file
   step 1 writes (a new `machinery.yaml`, or `design/adoption.yaml`) with the reason `unmodeled at adoption (<short sha>)`.
   It never removes or rewrites a waiver, so the list only shrinks as failure modes are written:
   a waiver whose finding is gone is an ERROR `stale waiver` (section 6.7). While the
   failure-mode file has an ERROR it adds none, since what the file names is then unknown.
   Without `--write`, the line of that file under `would write:` says `new waivers: <n>`.
5. **Unbound waivers.** Findings of `machine-binding` and `entity-machine` (section 6.4) must not
   block day one either: a machine the design already has that binds to nothing, or an entity
   with actions and no lifecycle machine yet, is unbound, not new. For each such finding no
   waiver covers, it adds a waiver with the reason `unbound at adoption (<short sha>)`, one per
   rule and subject. It never removes or rewrites one, so the list only shrinks as machines are
   bound and lifecycles written. While a model or a machine cannot be loaded (a file that cannot
   be read or parsed, or a translation finding of section 5.2.1) it adds none, since what binds
   to what is then unknown. Without `--write`, the line of that file says
   `unbound waivers: <n>`. A waived machine is still unbound: while no machine is the lifecycle
   machine of a model entity, stage `xref-model-machine` is not demonstrated (section 6.4).
6. **Found and unlinked waivers.** When the committed project at HEAD is not adopted (section 14),
   adopt adds a waiver for each remaining ERROR of a waivable cross-reference rule (section 6.7),
   with the reason `found at adoption (<short sha>)`, and for each unlinked failure-mode row without
   a matching waiver, with rule `unlinked`, id `fm:<id>` and reason `unlinked at adoption (<short sha>)`.
   It writes them to the file step 1 writes, sorted like the other adoption waivers, and preserves
   existing waivers. Without `--write`, the line of that file under `would write:` appends
   `found waivers: <n>` and `unlinked waivers: <n>` in that order, each when its count is positive.

`adopt` writes only a `machinery.yaml` where there is none (never one that exists), files under
the design directory `design/`, `design/adoption.yaml` among them, files under
the gen directory, and the owed list and the baselines where the configuration puts them. It
never creates, changes or deletes any other file of the project. That includes the rendering
`<name>.modelith.md` beside a model kept outside `design/` (section 5.1): it is the project's
file, which the project may produce its own way, and `machinery gen`, which the project runs,
writes it; `adopt`'s step 3 does not. When the rendering differs from the one generation would
write, adopt leaves it and prints `<file> is stale; the project regenerates it`, and
`<file> is missing; the project generates it` when there is none, one line per model, sorted:
after the `would write:` list without `--write`, and after the files written with `--write`.
Stage `model` reports such a rendering as a DRIFT (section 6.1) until it is regenerated. With
`design.rendering: project` or `off` (section 5.1) the project's own pass keeps the rendering or none
is kept: adopt prints no such line, stage `model` reports no DRIFT, and a rehearsal has no note of it. That
includes `.gitignore`: when the receipts directory is not ignored it prints
`note: add .machinery/ to .gitignore; receipts are evidence of one run and are not committed`
and leaves the edit to the team. It prints `adopt: wrote <n> file(s)` and the paths. Running it twice with the same
arguments writes nothing the second time.

Unless step 3 was blocked, `adopt --write` prints these three gate lines, even when it writes
nothing. The dry run and a rehearsal do not print them.

```
gate: commit what adopt wrote and run the first line until it passes; from then on the project's own check runs the second, <base> the branch changes land on:
  machinery check
  machinery check --base <base>
```

adopt never reads or edits the project's Makefile or CI files. `machinery status` says when no
check is recorded at HEAD (section 14).

adopt writes nothing about tiers: which areas need more formality is the team's decision, not
the tool's. In a project without `design.risk` it ends, after the gate, with one line that says how
many tier candidates (section 23.5) the design has and where tiers are declared, `0` included:

```
tiers: no tier declared and machinery assess finds <n> tier candidate(s); add design.risk: design/risk.yaml to machinery.yaml and write that file with version: 1 and the areas (docs/formats.md section 23), or with version: 1 and none: "<why no area is tiered>"
```

It prints whenever the gate does, and never with `design.risk` set.

`adopt --write` writes the applicable configuration (`machinery.yaml` or `design/adoption.yaml`,
including any adoption waivers), generated files, baselines and owed list as described above.
The project commits what adopt wrote, runs `machinery check` until it passes, then gates changes
with `machinery check --base <base>`.

From there:

- the area's design is written or extended a piece at a time (the riskiest stateful resource
  first), and each `machinery gen` plus `machinery adopt --write` owes the new obligations;
- `machinery plan --apply` adds stories for the owed ids to the existing backlog, beside the
  stories already there, and `machinery plan --link` attaches ids to stories that already exist;
- stories prove ids and prune the owed list; baselines shrink as files are touched;
- `machinery adopt --paths <more> --write` widens the scope when the team is ready.

The ratchet (section 11.3) holds each step: scope does not narrow, baselines do not grow without
a wider scope, and nothing proven becomes owed.

### 17.3 Rehearsing: `machinery adopt --rehearse`

Adoption writes into the project. Before it does, `--rehearse` adopts a copy and reports what
adoption would take, as `assess` reports where the project stands:

```
machinery adopt --rehearse [--config <file>] [--out <dir>] [--paths <glob>]... [--e2e <glob>]...
```

- The project, `--config`, `--out` and the snapshot are those of `assess` (sections 18.1 and
  18.2), the same code with `adopt --rehearse` in the messages and `machinery-rehearse-*` as the
  default out directory. Without `--config` the project's `machinery.yaml` is used when it
  exists; without either the snapshot has none and adoption starts from scratch, as `adopt` does.
  The project's `design/adoption.yaml` goes with either, as for `assess` (section 18.1).
  `--write` is a usage error (`usage: --rehearse writes only in its out directory; it takes no --write`).
- In the snapshot it runs `machinery adopt --write` with the `--paths` and `--e2e` given,
  commits the result (hooks and signing off), runs the stages of `machinery check`, and builds
  the story text of `machinery plan`, which it writes to `<out>/plan.md` and never applies.
- It never runs the backlog tool: adopt reports the backlog as `backlog: bd, not read in a
  rehearsal` when a `.beads` directory exists in the snapshot. Otherwise it detects nd signs
  in the project work tree and uses the nd or `none found` line of section 17.2. Stage `intake` is
  `not applicable: a rehearsal never reads the backlog`.
- Nothing is written in the project. The output of adopt and of check is saved as
  `<out>/stages/adopt.txt` and `<out>/stages/check.txt`.
- Every commit a file of the rehearsal names is the project's HEAD that was snapshotted, the
  `<short sha>` of `project: <directory name> at <short sha>`: in the reasons adopt writes to
  `owed.yaml` (`planned at adoption (<short sha>)`, `claimed at ...`, `unproven at ...`), in the
  reasons of the waivers it adds in the snapshot (`unmodeled at adoption
  (<short sha>)`, `unbound at ...`) and in every `waivable:` line (`found at adoption
  (<short sha>)`). The commits of the snapshot itself (`snapshot of <sha>`, then `rehearsed
  adoption`) exist so that the stages have a commit to read; no file of the out directory names
  one, outside the snapshot's own `.git`.

`<out>/rehearsal.md` (for people) and `<out>/rehearsal.json` hold the same content, without a
timestamp or an absolute path:

| Part | What |
|---|---|
| `backlog` | The backlog line above, after `- ` in `rehearsal.md`; then the lines of the gates that need the backlog, read from the snapshot as section 18.8 reads them, each gate after `  - `. |
| `files` | The files adopt wrote in the snapshot, each with its size in bytes: `design/adoption.yaml` among them when the snapshot has a `machinery.yaml` and adoption adds to the configuration, and never that `machinery.yaml`. |
| `waivers` | The waivers adopt added to the configuration, by rule, with counts. |
| `baselines` | The tests and architecture baselines, each with its number of entries. |
| `owed` | The entries of the owed list, by kind (`tc`, `sc`, `inv`, `fm`, `fv`, `cx`, `ck`, `act`), and their total; then the same ids as the `owed,` lines of `machinery status` count them (section 14), each after `- ` instead of `owed, `: `- claimed by a test, no receipt yet: <n> (<kind> <n>, ...)`, `- no test names it: <n> (...)` and, when they count something, `- planned: <n> (...)`, `- proven by a receipt, still listed: <n> (...)` and `- actions: <n> served by code, <n> not served`. |
| `blocked` | When adopt was blocked (section 17.2): the lines of its `blocked` report. |
| `check` | The summary line of `machinery check` and the outcome line of each stage. |
| `plan` | The stories `machinery plan` would create, by kind (the kind of their ids, and `wire`, listed last, for a wire-evidence story) and tier, with counts, their total and the number of edges. The total is exact unless every id of a story carries a story already: `--apply` skips such a group when that story is in the backlog, which a rehearsal never reads, so the line then starts `Up to <n> stories` and ends `; <m> may exist already: every id of the group carries a story, and a rehearsal never reads the backlog.` Both groups show: when the plan has a wire-evidence story, `- wire evidence: <n> stories for <n> claimed id(s), one per test <file|directory>` (`1 story`), and when ids were planned at adoption, `- already planned in the project: <n> id(s) planned at adoption keep the story the project gave them; no story is planned for them`. |
| `blocks` | What blocks adoption: each stage of the check that failed or was not demonstrated, with its outcome line and its first 5 findings, and the number of the others. |
| `notes` | The renderings adopt left to the project (section 17.2), one line each, sorted: `<file>: stale rendering, the project regenerates it`, or `<file>: missing rendering, the project generates it`. |
| `fix_first` | Fix in the project first: every ERROR of stage `model`, `machines`, `failure-modes` or `risk`. No waiver covers one (section 6.7); a finding about the form of an imported failure catalog is one of them. |

A rehearsal of a first adoption writes the waivers of step 6 in the snapshot using the project's
HEAD in their reasons and includes them in `waivers`.

A finding under `blocks` carries its disposition: `fix in the project first` for an ERROR of the
stages of `fix_first`; for an ERROR of a cross-reference rule (sections 6.4 to 6.6, the message
`<rule>: <subject>: <what>`), the waiver that would cover it, offered and never written:
`waivable: - {rule: <rule>, id: "<subject>", reason: "found at adoption (<short sha>)"}`; none
otherwise. A rendering beside a model kept outside `design/` that adopt left stale or missing
(with `design.rendering: tool`, section 5.1) is a DRIFT of stage `model` (sections 6.1 and 17.2), and in a rehearsal it is a note, not a
finding of `blocks`: `adopt --write` does not stop on it, and the project's own
`machinery gen` writes the file. Stage `model` then blocks only when it has another ERROR or
DRIFT or is not demonstrated, and the summary line of the check still counts it as failed. With
no block, `rehearsal.md` says
`Nothing: stage model failed only on the renderings of the notes below, and every other stage passed or was not applicable.` `rehearsal.json` is `{version, project, head, config, backlog, backlog_gates: {files, lines: [{command, file, line}]}, dirty, outside_links, files:
[{path, bytes}], waivers: [{rule, count}], baselines: [{path, entries}], owed: {by_kind, total,
claimed: {by_kind, total}, unnamed: {by_kind, total}, planned: {by_kind, total}, proven: {by_kind, total},
actions: {served, unserved}},
blocked: [<line>], check: {result, stages: [{name, outcome}]}, plan: {stories: [{kind, tier,
count}], total, edges, planned_ids, may_exist, wire: {stories, ids, by}}, blocks: [{stage, outcome, findings: [{severity, message, disposition,
waiver}], more}], notes: [<line>], fix_first: [{stage, message}]}`, keys sorted.

stdout:

```
out: <absolute path of the out directory>
project: <directory name> at <short sha>
dirty: <n> changed, <n> untracked file(s) are not rehearsed
outside links: ...
adopt: wrote <n> file(s), <n> waiver(s), <n> owed
adopt: blocked: machinery gen refuses while <n> finding(s) stand; nothing is owed
gates needing the backlog: <n> line(s) in <k> of <m> gate file(s): they cannot run in a clone without bd and its database
check: machinery check: <p> passed, <f> failed, <d> not demonstrated, <n> not applicable
plan: <n> stories, <n> edge(s)
plan: up to <n> stories, <n> edge(s); <m> may exist already: a rehearsal never reads the backlog
wire evidence: <n> stories for <n> claimed id(s), one per test <file|directory>
blocks adoption: <n> stage(s): <stage>, <stage>
note: <file>: stale rendering, the project regenerates it
fix in the project first: <n> finding(s)
rehearse: rehearsal.md, rehearsal.json
```

One of the two `adopt:` lines and one of the two `plan:` lines print (the second when a story's
ids all carry a story already); the `gates needing the backlog` line only when a gate needs it; the `wire evidence` line only when the plan has such a
story (`1 story`); `blocks adoption: nothing` when every stage passed or was
not applicable, or failed only on a rendering adopt left; one `note:` line per such rendering,
the line of `notes` (`missing rendering, the project generates it` for one that is missing);
and the `fix in the project first` line only when there is one. Exit 0 when the
rehearsal ran, whatever it found; 1 when the snapshot could not be taken; 2 for a usage or config
error, nothing written.

## 18. Assessing: `machinery assess`

Before a team decides to adopt, `machinery assess` gives a deterministic account of where an
existing project stands against its own design. It is read-only: nothing is written inside the
project, ever, including its `.git` directory and its tracker.

```
machinery assess [--config <file>] [--out <dir>] [--since <git-ref>]...
```

### 18.1 Inputs and refusals

- The project is the directory `-C` names. Without it, the nearest directory upward from the
  current one that holds `machinery.yaml`, else the top of the git work tree that holds the
  current directory. It must be a git repository with a commit: assess reads `HEAD`.
- `--config` names the `machinery.yaml` to use. It may live outside the project; its paths are
  relative to the project root as always (section 2). Without it the project's own
  `machinery.yaml` is used. Either is read from the file, never from `HEAD`, and so is the
  project's `design/adoption.yaml` when it exists (section 2.1): it is merged into the config
  used, `--config` or not. A relative
  `tools.dir` is resolved against the project, which assess reads and never writes.
- `--out` is the directory for everything assess produces. It must be absent or an empty
  directory, outside the project and outside the git work tree that holds it. Default: a new
  directory `machinery-assess-*` under the system temp directory, which must then be outside the
  project too.
- `--since` (repeatable) names commits for the history section (section 18.6).

Each refusal exits 2 before anything is written:

| Case | stderr |
|---|---|
| Neither `--config` nor a `machinery.yaml` | `config: no machinery.yaml in <dir> and no --config: write one by hand (docs/brownfield.md, step 1) and pass it with --config` |
| An invalid config | `config: <message>` (section 2) |
| No commit | `usage: <dir> is not a git repository with a commit; assess reads its HEAD` |
| `--out` inside the project or its work tree | `usage: --out <dir> is inside <root>; assess never writes in the project: name a directory outside it` |
| `--out` not empty, or not a directory | `usage: --out <dir> is not empty; name an absent or empty directory` |
| An unknown `--since` | `usage: --since <ref>: not a commit of the project` |

### 18.2 The snapshot

assess lists the tree of `HEAD` with `git ls-tree -r HEAD`, run in the project root (a project
inside a larger repository is taken alone), and writes each entry into `<out>/snapshot` from
`git cat-file --batch`: no worktree, no checkout and no attributes, so `export-ignore`,
`export-subst`, filters and line-ending settings change nothing and every file is written as it
is committed; a submodule is an empty directory. It writes the config there as `machinery.yaml`
and the project's `design/adoption.yaml` as it is in the work tree (the one of `HEAD` is removed
when the work tree has none), runs `git init` and one commit inside the snapshot (hooks and
signing off) so that stages that need a commit work, and runs every section there.

The extraction writes through a root bound to `<out>/snapshot`, so nothing lands outside it. A
symbolic link of `HEAD` whose target is absolute, or resolves outside the snapshot (by `..`, or
through another link), is not created: what it points at is not assessed. stdout and the report
say `outside links: <n> symbolic link(s) leave the project and are not in the snapshot: <paths>`,
and the inventory has `warn   outside-link: <path>: leaves the project; not in the snapshot, not
assessed` for each. Links that stay inside are kept. A tree entry whose name is absolute or holds
a `..` segment stops the snapshot (exit 1).

What assess reads of the project itself: `git` commands that write nothing, run with optional
locks off so the index is not refreshed (`ls-tree`, `cat-file`, `rev-parse`, `rev-list`,
`diff-tree`, `symbolic-ref`, `for-each-ref` and `status`, section 10.1), the config file,
`design/adoption.yaml`, the tracker export and the file signs of a backlog (section 18.8).
When the work tree differs from `HEAD` the report says `dirty: <n> changed, <n> untracked file(s) are not
assessed`: changed counts the tracked files that differ, untracked the files git neither tracks
nor ignores. They are not in the snapshot.

### 18.3 Sections

In this order. Each has a result (`passed`, `failed`, `not demonstrated`, `not applicable`,
decided as for a stage, section 3.2), its `checked:` counts and the count of its findings per
rule, most frequent first. A section made of stages fails when one of them fails, else is not
demonstrated when one is, else passes when one passes, else is not applicable. A section that
crashes is failed with `ERROR  crashed: <error>`, and the others still run. The full output of
each section is saved under `<out>/stages/`.

| Section | What runs | Saved as |
|---|---|---|
| `inventory` | The facts of the adopt report (section 17.2) for the snapshot: scope, languages, code files, test files (under e2e roots, elsewhere, with test doubles), design sources. The test-file line includes the path and marker breakdown of section 17.2 when marked roots are configured. When the snapshot has excluded test files (section 9.4), the inventory includes `test files outside scope: <n>; add their directories to scope so they are judged`. This line also prints after the inventory summary on stdout. `checked:` counts the files. | `inventory.txt` |
| `design` | The stages of `machinery lint` (section 3.1), and one ERROR of the section's own per problem of the owed file (section 11.1). When at least one machine was read, `checked:` adds the machines bound to the model and those unbound (section 6.4): `checked: 8 stages, 1 bound machines, 1 unbound machines`. The line `ids: <n> proposed, <n> owed, <n> required, <n> retired` counts the ids by status (section 14). When the risk file has a vital area, `proofs awaiting: <n>` follows, then `vital: <id> required (proof awaited)` for every id a property is over that is not owed, and `assumed, unproven: <area> <name>: <statement>` for every assumption whose evidence is owed (section 23.2). Then the candidates of section 23.3, always: `vital candidates: <n>, dismissed: <n>`, and one line `  <id>  <reason>` per candidate. | `<stage>.txt` each |
| `tiers` | The tier declaration and the candidates of section 23.5. Lines: `tiers: <n> area(s) in <risk file>`, `tiers: <risk file> states that no area is tiered: <reason>` or `tiers: none declared`; then `tier candidates: <n>` and one line `  <id>  <evidence>` per candidate. Before them, `tier vocabulary: <word>, <word>, ... (<n> words)`, the vocabulary of section 23.5 in its order. `checked:` counts the candidates and the areas, and when the risk file lists an area and a candidate is in none, `<n> in no area` after them: `checked: 8 tier candidates, 1 areas, 8 in no area`, the warn line of stage `risk` (section 23) following among the findings. With `design.risk` set the section passes (an ERROR of the risk file is stage `risk`'s, in the section `design`): a candidate in no area is the project's recorded choice to leave it routine, and the count and the warn line keep it in view. Without it, the section is not demonstrated when there is a candidate, with the warn line and the reason of stage `formal` (section 16.9), and `not applicable: no tier declared and no tier candidate` when there is none. | `tiers.txt` |
| `generation` | `machinery gen` (section 7). When gen refuses, not demonstrated: `gen refused: <stages> have errors`. | `generation.txt` |
| `trace` | The stage of that name. With a `trace` block, the `owed,` lines of `machinery status` (section 14) follow, counting the owed ids of the snapshot the same way, whether or not the project is adopted: `owed, claimed by a test, no receipt yet: <n> (<kind> <n>, ...)`, `owed, no test names it: <n> (...)` and the others when they count something. | `trace.txt` |
| `tests`, `arch` | The stage of that name. | `<stage>.txt` |
| `formal` | The sanity run, section 18.5. | `formal.txt` |
| `history` | Section 18.6. | `history.txt` |
| `decisions` | Section 18.7. | `decisions.txt` |
| `backlog` | Section 18.8. | `backlog.txt` |

### 18.4 The rule of a finding

A finding's rule is the name of its stage or section and the leading rule word of its message,
when it has one that is not a design name (`trace: unserved`,
`xref-failure: invoke-failure-mode`). Otherwise the message is reduced to a pattern: leading file
names (`<path>:` or `<path>:<line>:`, and JSON pointers) are dropped, the text is cut at the
first `; ` or ` (`, and every word that is not plain lower-case text, or is a name the design
declares (a machine, state, event, entity, enum value, action, invariant or failure-mode id),
becomes `*` (`machines: dead-end non-final leaf state *`). A rule counts its findings of one
severity.

### 18.5 Formal sanity

Not the formal models of section 16: those carry hand-written properties, and their manifests and
results record no state counts, so the sanity run is kept separate and writes nothing under
`design/formal`.

**Machines.** For every machine, assess writes `<out>/formal/machines/<machine id>/Sanity.tla`
from its runtime table (section 7.3): one variable `st` over the leaf states; the initial leaf
and the leaves of the entry states (`_entries`) as the initial states; one action per
transition row, from each leaf of its source to the leaf its target reaches (an internal row
leaves `st` unchanged; guards are not modeled, any branch may fire); and a stutter step in final
leaves and in the leaves of states declared `_terminal`. It holds no hand-written property. TLC
runs it with one worker and deadlock checking on, dumping the states it found; after a deadlock it
runs again with deadlock checking off for the full set of reachable states. Findings:

- `ERROR  <machine>: unreachable state <state>`: no behavior from the initial or an entry state
  reaches the leaf.
- `ERROR  <machine>: deadlock in state <state>: neither final nor _terminal, and no transition
  applies`. TLC reports the first deadlock it reaches.

**Models.** For every model, assess writes `<out>/formal/models/<module>/<module>.als` (the
skeleton of section 16.2) and `Sanity.als`, which opens it and runs `Inhabited` (an atom of every
entity signature at once; `some univ` when there is none) `for 4`. Alloy must find an instance:
otherwise `ERROR  <model>: no instance in which every entity exists (for 4)`.

**Runs that did not complete.** A sanity run completes as a run of section 16.9 does: TLC exits
0 after `Model checking completed. No error has been found.`, or with the deadlock status after
naming the deadlock; Alloy exits 0 and writes a receipt that holds `Inhabited`. Anything else
gave no verdict: the run reached 300 seconds, the tool could not start, crashed or was killed,
reported an error (a generated spec it cannot parse included), reported a violation the sanity
spec has no property for, or left output that cannot be read (no state dump). A machine with no
state has no run. Such a machine or model is never judged passed or failed on its account:
`warn   <machine>: the sanity run did not complete: <reason>` (or `<model>`), with the reason of
section 16.9 naming files relative to the run's directory, and the section is
`not demonstrated: <the first of them>; fix the cause and run machinery assess again` (machines
in design order, then models). When the section also has an ERROR it is failed (section 3.2),
and the warn lines still say what did not complete. A deadlock found by the first TLC run stays
an ERROR when the run that explores past it does not complete.

The tools are the pinned jars and the Java runtime, found as `machinery formal check` finds them
(section 16.8). When one the project needs is missing the section is not demonstrated with the
reason, never passed. Lines: `<machine>: <n> states, <n> distinct states found, passed` (or
`failed`) per machine, or `<machine>: <n> states, did not complete`; `<model>: instance found`
(or `no instance`, or `did not complete`) per model. `checked:` counts machines, states and
models.

### 18.6 History

For each `--since` ref, or by default for each configured model file the first commit that adds
it (one comparison per distinct commit), assess compares the ids of the models at that commit,
read with `git ls-tree` and `git cat-file` on the project (the first commit that adds a file is
the oldest of `git rev-list HEAD -- <path>` whose `git diff-tree --diff-filter=A` names it),
with those at `HEAD`:

| Kind | Id | Its text |
|---|---|---|
| `inv` | `inv:<id>` | the statement |
| `sc` | `sc:<slug>` | the steps |
| `entity` | the entity name | the definition |
| `act` | `act:<Entity>.<action>` | the description |

An id is added, removed, or reworded when its text differs once runs of whitespace are collapsed.
A model file absent at a ref has no ids there. Per comparison and kind, the lines give the
counts, then the removed and the reworded ids in full; added ids only as a count. Not applicable
without a configured model; not demonstrated when no model file has a commit. History has no
findings.

### 18.7 Decisions

`assess.decisions` (section 2) names a project's own decision records. For each file its globs
match in the snapshot: `<file>: <n> records, <n> lines, <n> words`, where a record is a line the
`record` expression matches. `ERROR  assess.decisions.files matches no file`;
`warn   <file>: no line matches assess.decisions.record`.

The agent instruction files at the root of the snapshot, `CLAUDE.md` and `AGENTS.md`, are
counted too: `<file>: <n> lines, <n> words`. When one is a symbolic link to the other, or holds a
single non-empty line that names the other, it is counted once, under the file it points at, with
`(<file> links to it)`.

When the tracker's export (section 18.8) can be read, the decision items it holds are counted
too, so that a project that keeps its decisions in the backlog (section 15.8) shows it:
`backlog: <n> decision item(s) in .beads/issues.jsonl, <n> current`, and `checked:` adds
`<n> backlog decisions`. A decision item is one of type `decision` or one that carries a
`machinery:decision` line; it is current unless an item of the export carries
`machinery:supersedes <its id>`. Not applicable when `assess.decisions` is not configured,
neither instruction file exists and the export holds no decision item.

### 18.8 Backlog

assess reads the tracker's export, `.beads/issues.jsonl` in the project work tree, and never runs
the tracker. Each line is a JSON object; `id`, `title`, `status` and `issue_type` are read, and
`title`, `description`, `design`, `notes` and `acceptance_criteria` are searched for ids. A
line whose `_type` is present and is not `issue` is skipped. Lines: issues by status and by type;
the issues in progress (status `in_progress`), id and title; how many open issues (every status
but `closed`, `deferred` and `tombstone`) name an obligation id of the design (the full id, or
for an imported failure mode the project's own id, in any case); and the local branches other
than the current one (`git for-each-ref refs/heads`). A line that is not a JSON object is
`ERROR  .beads/issues.jsonl:<n>: not a JSON object`.

Other trackers are detected by file signs in the project work tree, including ignored and
untracked files. The first matching sign in this table is reported. A sign must be a regular
file, and symbolic links in its path are not followed. The contents of the signs are not read.

| Tracker | Sign | Text in parentheses |
|---|---|---|
| nd | At least one `.vault/issues/*.md` file directly in that directory | `.vault/issues: <n> issue file(s)` |
| nd | `.vault/.nd-shared.yaml` | `.vault/.nd-shared.yaml` |
| nd | `.vault/.nd.yaml` | `.vault/.nd.yaml` |

Without a readable bd export, the backlog detail in the reports and `stages/backlog.txt` starts
with `backlog: nd found (<sign text>); not in bd: run machinery backlog migrate --from nd` when
nd is detected. For the shared-vault sign it instead says
`backlog: nd found (.vault/.nd-shared.yaml); its issues are kept outside the work tree`.
In either case the section outcome is `not demonstrated: a backlog in nd is not read`.
With neither a readable export nor an nd sign, the detail starts with `backlog: none found`
and the outcome is `not applicable: none found (no .beads/issues.jsonl)`. The branches line
still prints in all cases. When a readable bd export and an nd sign both exist, the bd section
keeps its outcome and lines and appends `also found: nd (<sign text>)`.

Two more lines say what of the project's own work and gates needs the tracker. After the line of
the open issues that name an obligation id, `open issues without acceptance criteria: <n> of <m>`
counts the open issues whose `acceptance_criteria` is empty or white space. After the branches
line, with the export or without it, the **gate files** of the snapshot are read: the
`Makefile`, `makefile`, `GNUmakefile` and every `*.mk` file at the project root, and every
`*.yml` and `*.yaml` file directly under `.github/workflows/`; regular files only, so no
symbolic link is followed, and nothing below the root (a vendored makefile, an include kept in a
directory) is read. What a gate file runs:

- in a makefile, its **recipe lines**, the lines that begin with a tab, a line that ends in a
  backslash joined to the next one. The make prefixes `@`, `-` and `+` are left out, and a
  reference `$(NAME)` or `${NAME}` to a variable the same file assigns (`NAME = value`, `:=`,
  `::=`, `?=`, `+=`, a comment after the value left out) is replaced by its value; one to a
  variable it does not assign stays a word of its own, and `$$` is `$`. Assignments, rules and
  every other line run nothing;
- in a workflow, the value of a `run:` key, on its line (quotes around the whole value removed),
  or, after `run: |` or `run: >`, each line of the block, the lines indented deeper than the key.
  Every other line, prose in a list item included, runs nothing.

Of that text, a `#` that begins a word outside quotes starts a comment, which runs nothing. The
commands are its parts between `;`, `&`, `|`, `(`, `)`, `$(` and a backquote, outside quotes.
Of each, leading variable assignments (`NAME=value`) and the words `sudo`, `env` (with the
options after either), `exec`, `command`, `nohup`, `time`, `if`, `then`, `else`, `elif`, `do`,
`while`, `until` and `!` are left out; the next word, without its directory, is the **command
word**. A line **needs the backlog** when a command word of it is `bd`, or `machinery` followed
(after a `-C <dir>`) by a command that reads the backlog (section 15.1): `accept`, `answer`,
`ask`, `brief`, `decide`, `decisions` (`decisions import` only with `--apply`), `intake`,
`learnings`, `observations`, `plan` with `--apply` or `--link`, `predict`, `questions`, `review`,
`story`, `waves`, and `verify`, `check` or `proof` with `--story`. Then:

```
gates needing the backlog: <n> line(s) in <k> of <m> gate file(s): they cannot run in a clone without bd and its database
  <file>:<line>: <the line, white space at either end removed>
```

one line per such line, sorted by file and line (a recipe line joined to the next by a backslash
under its first line), or `gates needing the backlog: none in <m> gate file(s)`. `status`, `adopt`
and `check` without `--story` are not listed: they run without the tracker and say so (section
15.1). The evidence these lines produce (a story gate, a verdict) is out of reach in a clone that
has no backlog. What is not read is not listed: a script a recipe calls, a gate file below the
root, a command named through a variable the file does not assign, a command word written in
quotes (`"bd list"`). The
list is a floor, not the whole; it is no finding and changes no result.

### 18.9 Output and exit codes

`<out>/report.md` (for people) and `<out>/report.json` hold the same content: the project
directory name, the short `HEAD` sha, where the config came from, the dirty counts, the outside
links, and per section its result, reason, `checked:` counts, number of blocking findings, rules,
lines and, for a section made of several stages, each stage's result. `report.json` also gives
the numbers of the lines as facts. Neither has a timestamp or an absolute path.

```json
{
  "config": "machinery.yaml",
  "dirty": {"changed": 0, "untracked": 0},
  "entities": [{"drift": 0, "entity": "Loan", "errors": 3, "rules": [{"count": 3, "rule": "trace: unserved", "severity": "error"}], "warnings": 0}],
  "head": "<short sha>",
  "machines": [{"drift": 0, "errors": 2, "machine": "loan", "rules": [{"count": 2, "rule": "trace: unverified", "severity": "error"}], "source": "machines/loan.json", "warnings": 0}],
  "outside_links": [],
  "project": "<directory name>",
  "sections": [
    {"checked": [{"n": 9, "noun": "files"}], "facts": {"code_files": 1}, "findings": 0,
     "lines": ["code files: 1 in scope"], "name": "inventory", "output": "stages/inventory.txt",
     "reason": "", "result": "passed", "stages": [],
     "rules": [{"count": 2, "rule": "machines: dead-end non-final leaf state *", "severity": "error"}]}
  ],
  "summary": {"failed": 0, "not_applicable": 0, "not_demonstrated": 0, "passed": 11, "sections": 11},
  "version": 1
}
```

Both reports also group the findings of every section by what they name, so a large design is
read one machine or one entity at a time. A finding names a machine when its message holds the
machine id or the machine's file as a whole word (no letter, digit or `_` right before or after
it, and for the file no `/`, `.` or `-` either), or a case id with the machine's tag
(`tc:<TAG>-`). It names an entity when it holds the entity name as a whole word, as
`entity:<E>` and `act:<E>.<action>` do. A finding may name several machines and entities, and
counts for each. `report.md` ends with `## Findings per machine` and `## Findings per entity`:
one line per machine or entity that at least one finding names, sorted by name,
`- <machine id> (<file>): <n> error(s), <n> drift, <n> warn(s)` (`- <Entity>: ...`), then its
rules (section 18.4) with their counts, most frequent first, as `  - <count> <severity>: <rule>`;
`No finding names a machine.` (`No finding names an entity.`) when none does. `report.json`
gives the same as `machines` and `entities`, sorted by name.

Keys are sorted. `config` is `machinery.yaml` or `--config <file name>`. `result` is `passed`,
`failed`, `not demonstrated` or `not applicable`, and `reason` holds the reason of the last two.
A stage entry has `checked`, `findings`, `name`, `output`, `reason` and `result`. The facts:

| Section | Keys of `facts` |
|---|---|
| `inventory` | `code_files`, `contracts`, `double_test_files`, `e2e_test_files`, `languages`, `machines`, `models`, `scope`, `unit_test_files` |
| `design` | `statuses`: `{owed, proposed, required, retired, proven}` (`proven` is a deprecated alias of `required` for existing readers); `bound_machines`, `unbound_machines` (when at least one machine was read); `proofs_awaiting`; `vital_candidates`: `{id, reason}`; `vital_dismissed` |
| `tiers` | `areas` (the number of areas), `candidates`: `{id, reason}`, `in_no_area` (the candidates in no area when the risk file lists an area, else 0), `none` (the reason of the statement, else empty), `risk` (the risk file, else empty), `vocabulary` (the words of section 23.5, in order) |
| `generation` | `files` (generated files), `written` |
| `trace` | `claimed`, `unnamed`, `planned`, `proven`: each `{by_kind, total}`; `actions`: `{served, unserved}` (with a `trace` block) |
| `formal` | `machines`: `{deadlock, distinct, machine, reason, result, states, unreachable}`; `models`: `{model, reason, result}`; `result` is `passed`, `failed` or `incomplete` (`instance found`, `no instance` or `incomplete` for a model), and `reason` says why a run did not complete, else is empty |
| `history` | `comparisons`: `{commit, kinds, since}`, `kinds` mapping `inv`, `sc`, `entity`, `act` to `{added, removed, reworded}` |
| `decisions` | `files`: `{lines, path, records, words}`; `instructions`: `{linked, lines, path, words}`; `backlog`: `{current, decisions}` when the export can be read |
| `backlog` | `branches`, `by_status`, `by_type`, `export`, `gates` (`{files, lines}`, each line `{command, file, line}`), `in_progress` (`{id, title}`), `issues`, `open`, `open_naming_obligations`, `open_without_acceptance` |

stdout:

```
out: <absolute path of the out directory>
project: <directory name> at <short sha>
dirty: <n> changed, <n> untracked file(s) are not assessed
outside links: <n> symbolic link(s) leave the project and are not in the snapshot: <paths>
<section>: <outcome>; checked: <counts>
assess: <n> sections, <p> passed, <f> failed, <d> not demonstrated, <a> not applicable
```

The dirty line prints only when the tree is dirty, and the outside links line only when there
is one. `<outcome>` is the last line of a stage block (section 3.2); a not applicable section has
no `checked:` part. The out path is the only absolute path assess prints.

| Code | Meaning |
|---|---|
| 0 | The assessment ran, whatever it found. |
| 1 | The snapshot could not be taken; nothing was assessed. |
| 2 | A usage or config error; nothing was written. |

## 19. The order of work this supports

**Local execution.** For a bounded change under existing promises, a builder may
investigate, prototype and revise an implementation in one context. Choose the order
of experiments and edits. Keep the assigned scope, frozen contracts, evidence and tier
gates. A new promise or a conflict with another writer goes back to planning. Projects
without a backlog may directly run the verification commands. A passing local check
alone cannot certify independent acceptance.

**Intake.** Every new requirement starts as an intake item (section 15.7), before any story and
before any code. The tool holds the order:

1. `machinery intake new "<title>" --intent "..." --refuses "..."` records it at the current
   commit.
2. The design changes first and lands alone: the model and the machines, the failure modes and
   the tiers in `risk.yaml`, a formal model where a critical or vital area asks for one
   (`machinery formal new`), then `machinery lint` and `machinery gen`, committed.
3. `machinery intake status <id>` names the step that is missing and why.
4. The checker reads the change against the requirement and records it:
   `machinery review design <id> --verdict approved|rejected` (section 15.10).
5. `machinery intake plan <id> --apply` writes every story at once from what the design now owes,
   owes the new ids, and adds the design story that lands the change and the capstone that will
   show the requirement on the running system.
6. `machinery waves` schedules the stories; the checker reviews the backlog
   (`machinery review backlog`), and `machinery waves --freeze` pins the contract for a
   wave. A design change found later is its own change that lands alone, never an edit inside a
   running wave, and `machinery intake plan` refuses while a wave is frozen.

**Plan.** The planner (the PM role) owns the backlog and the risk file. Obligations owed without a
requirement behind them (the skeleton of a new project, an adoption) become stories with
`machinery plan --apply`. Either way, a story in the design's name names the ids it proves:
`machinery waves` fails on one that does not, and counts the stories outside machinery.

**Build.** One story, one builder, one worktree, briefed with `machinery brief <story>`:

1. Exercise the story's IDs on the real stack. For a new regression check, show that
   the original fault or a controlled change fails the intended assertion. Test-first
   development is one way to do this.
2. Iterate on implementation and tests. Per change: `machinery check --base <base> --story <id>`
   (stage `scope` holds the story to its paths) and a targeted run
   (`machinery run --affected`, `machinery verify --story <id>`).
3. `machinery owed sync --prune-only`, commit, `machinery proof --story <id> --post`, with a
   `--limit` for each claim still unproven, a `--learning` for each rule the next story should
   know and an `--observation` for each thing seen outside the story's scope.

**Accept.** By tier (section 15.6): routine on evidence; consequential, critical and vital
through a fresh verifier who predicts, reads, then accepts; critical and vital with the formal
model current; vital with the evidence of its assumptions proven. The
capstone of an intake closes last: when every other story of the intake is closed, its builder
records the commands that show the intent (`machinery:demo` lines) and a fresh verifier accepts
it. Then the intake item is closed; stage `intake` warns while a delivered one stays open.

**Land.** Stories of a wave are integrated; then the whole suite runs once at the head that is
ready, with `machinery landing --base <base>`, and at most two fix-forwards (section 12.2). A failed
landing marks the integration branch red: no story closes and no other head lands until a repair
(`--repair`) or a revert (`--clear-red`). Between plans the planner files the observations
(`machinery observations --file`) and reads the learnings (`machinery learnings`); decisions are
recorded with `machinery decide` and reach the briefs of the stories they govern.
`machinery probe` runs per batch and before a release.

A new project starts with a full-breadth skeleton: every action has an operation and a mounted
handler, every machine moves state through its generated table, and effects do nothing yet. At
that point `verify` passes with a long owed list. The work that remains is the owed list.

An existing project starts with `machinery assess` (section 18), then
`machinery adopt --rehearse` (section 17.3), then `machinery adopt` (section 17.2): the first owed list is whatever the first modeled area declares, and everything
outside the scope is left alone.

## 20. Probe

A receipt is a claim made by a test. `machinery probe` checks that the tests would notice if the
system were wrong, by giving the system a wrong table on purpose:

```
machinery probe [--ids <id>,...] [--prefix <id prefix>] [--max <n>] -- <command> [args...]
```

It relies on one convention: **when the environment variable `MACHINERY_TABLES_DIR` is set, the
system under test loads its transition tables from that directory instead of its usual place.**
The tests keep reading the committed tables. So during a probe run the system follows a mutated
table while the tests still expect the real one. A system that does not take its transitions from
the tables, or that ignores the variable, survives every mutation, and that is exactly what the
probe reports.

Precondition: evidence valid for the current commit (section 10.1) and a clean working tree, as
for `verify` without `--allow-dirty`. Otherwise the stage is
`not demonstrated: no evidence at <short sha>`, or `not demonstrated: working tree has uncommitted
changes: the probe needs the evidence of a clean tree`, and the command exits 1.

For every selected `tc` id of kind `transition` that is `proven` by the current evidence
(section 12), in id order, and for each mutation that applies to it:

| Mutation | Change made in the copy of the table | Applies when |
|---|---|---|
| `retarget` | The transition's `target` becomes another state of the same machine: the first state in document order that is neither its target nor its source. | The transition has a target and the machine has such a state. |
| `drop-effect` | The first name is removed from the transition's `actions` and from its `effects`. | The transition has at least one action. |

With no selector every proven transition case is probed; `--max <n>` keeps the first `n`
mutations. For each case, first run a control with an unchanged temporary copy of the committed
tables. Reuse this control across that case's mutations in this invocation. The command,
working directory and case selection are the same for both arms. Each run gets a separate
temporary copy via `MACHINERY_TABLES_DIR`, its case ID via `MACHINERY_PROBE_CASE` and a
temporary `MACHINERY_RECEIPTS` outside the evidence directory. Remove each copy after use.

The control must exit zero and prove the selected case. Otherwise report each of its
mutations as inconclusive and skip the changed runs. For each changed run, apply exactly
one mutation. Judge the selected case using the same test identity as a full control pass.

- A failure receipt from that test kills the mutation. For a dropped effect, a partial pass
  by that test missing the dropped effect also kills it when the case is partial overall.
- A full pass from the control test with the case still proven is a survivor.
- Missing or skipped cases, unrelated receipts, a changed test identity or an unexplained
  result are inconclusive. Report `ERROR  inconclusive: <id> <mutation>: <reason>`.
  A completely silent run keeps `ERROR  probe run produced no receipts: <id> <mutation>`.
  Neither counts as a kill or survivor. Either fails the gate.

A matching failure is evidence that the test distinguished these runs. It cannot establish
why the assertion failed or guarantee that the service loaded the tables. Inspect the
observation and repeat suspect results before attributing a defect.

`<what was changed>` is `target <old> -> <new>` or `dropped <name>`. The command's output goes to
stderr.

Stage `probe` reports `ERROR  survived: <id> <mutation> (<what was changed>)` for every survivor
and `checked: <n> mutations, <n> killed, <n> survived`. Selecting nothing that can be mutated is
`not demonstrated: nothing to check`. The exit code follows section 3.3. Probe runs never count
as evidence: a probe run has no entry in the run ledger, and its receipts are judged as they are,
without the claim rule of section 10.2, which the evidence that selected the case has already
passed.

The probe is expensive: one control per case plus one run per mutation. It is run per batch and at the end of an epic,
not per story, and it is never part of `machinery check` or `machinery verify`.

The probe measures the quality of the tests that claim behavior. A suite is good when it kills
the mutations of the behavior it claims.

## 21. Agent surfaces

Agents use machinery through its commands. The checks are tools, not prose: an agent is told
which command to run and reads its findings, and is never asked to remember a rule.

| Surface | Where | Holds |
|---|---|---|
| Skill | `skills/machinery/SKILL.md` | The entry point: which role a context is in and the command whose output says what to do next. At most 120 lines. Route design questions to Modelith, XState, TLA+/TLC, Alloy, external checks or runtime experiments. Load the relevant guide from `skills/machinery/references/` on demand. Commands and flags there have the same contract as those in the prompts. |
| Agent prompts | `agents/machinery-pm.md` (the planner), `agents/machinery-modeler.md`, `agents/machinery-builder.md`, `agents/machinery-verifier.md`, `agents/machinery-checker.md`, `agents/machinery-delegate.md` (experimental, section 15.9) | One role each, at most 60 lines: the role's goal, what it may and may not write, the gates the tool holds on it, and the rules that are judgment, each with the failure it prevents. |
| Roles | `docs/roles.md` | Who may write what, what the tool verifies about each role, when the checker and the delegate are called, and the judgment rules with the failure each prevents. At most 120 lines. |
| Plugin manifests | `.claude-plugin/plugin.json`, `.codex-plugin/plugin.json` | Name, version and skill directory. The Claude plugin lists each of the six agent Markdown files explicitly. |
| Hooks | `hooks/hooks.json` (the Claude Code plugin) | Three hook events, each running `machinery hook <event>` (section 21.1). |

The hooks put the checks in front of an agent at the points where it acts: the status when a
session starts, the static check before `git commit` and `git push`, and after a turn that changed
files. They are a convenience in front of the gates, not the gates: the gates fail closed where
they run, `make check`, `machinery landing` and CI. A hook keeps one small file per session and
never takes custody of the project's files.

### 21.1 Hooks: `machinery hook <event>`

```
machinery hook session-start | pre-tool | stop
```

One command a harness calls from its hooks. It reads the harness's hook input, one JSON object,
on stdin and writes the harness's hook output, one JSON object or nothing, on stdout. The logic
is in the tool; a plugin only wires it. The fields are those of the Claude Code hooks reference:

| Field | Read or written | Use |
|---|---|---|
| `session_id` | read, every event | the session (section 15.1) |
| `cwd` | read, every event | where the project is looked for, walking up; the process directory when absent; `-C` wins |
| `tool_name`, `tool_input.command` | read, `pre-tool` | the Bash command about to run |
| `stop_hook_active` | read, `stop` | the loop guard: true while the turn continues because of a stop hook |
| `CLAUDE_ENV_FILE` (environment) | appended to, `session-start` | `export MACHINERY_SESSION=<session_id>` for the session's later commands |
| `hookSpecificOutput.hookEventName`, `.additionalContext` | written | context for the model (`SessionStart`; `PreToolUse` in warn mode) |
| `hookSpecificOutput.permissionDecision` (`deny`), `.permissionDecisionReason` | written, `pre-tool` | refuses the command; the reason is shown to the model |
| `decision` (`block`), `reason` | written, `stop` | the turn goes on; the reason is shown to the model |
| `systemMessage` | written | a message shown to the user that changes nothing (`stop` in warn mode, an internal error) |

`machinery hook` always exits 0: a hook must never fail the harness, and for a harness exit 2
would block. Any internal error (stdin that is not hook JSON, an invalid `machinery.yaml`, a git
or backlog command that fails, an unknown event) prints
`{"systemMessage":"machinery hook <event> could not run: <why>"}` and changes nothing. A directory
that is not in a machinery project prints nothing. An owed file that does not parse
(section 11.1) or has a problem of its own is not an internal error: `pre-tool` and `stop` run no stage and hold
`owed: ERROR  <owed file>: <error>; ...` as their one finding, so a commit or push is refused in
block mode, and `session-start` prints the `could not run` message with it. Other harnesses call the same command with
JSON of the same shape.

Config in `machinery.yaml` (section 2), each `block`, `warn` or `off`:

```yaml
hooks:
  commit: block     # default block: git commit
  push: block       # default block: git push
  stop: warn        # default warn: the end of a turn
```

`block` refuses (`pre-tool`) or continues the turn (`stop`); `warn` hands the same text over
without stopping anything (`additionalContext` for `pre-tool`, `systemMessage` for `stop`, since
context on a stop continues the turn); `off` prints nothing. A value outside the three is a config
error (`hooks.commit must be block, warn or off, got "<value>"`).

**session-start.** Never blocks. In a project it prints
`{"hookSpecificOutput":{"hookEventName":"SessionStart","additionalContext":"<text>"}}`, the text
being the line `machinery: <root directory name> is a machinery project; machinery status prints the full summary.`
and then, in their order there, the lines of `machinery status` (section 14) that start with `red:`,
`ids:`, `proofs awaiting:`, `intake ` and `questions:`. At most 30 lines: beyond that the first 29
and `<k> more line(s): run machinery status`. When `session_id` is one word of
`^[A-Za-z0-9][A-Za-z0-9._-]*$`, it also records the session's start in
`<git common dir>/machinery/sessions/<session_id>.json`,
`{"version": 1, "session": "<session_id>", "head": "<full sha of HEAD, empty before the first commit>"}`,
unless that file exists already (a resumed or compacted session keeps its first start), and, when
`CLAUDE_ENV_FILE` is set, appends `export MACHINERY_SESSION=<session_id>` to that file. The
session files stay; they are a few bytes each.

**pre-tool.** Without loading the project, it reads `tool_input.command` when `tool_name` is
`Bash` and finds the git commands in it: the command is split into simple commands at `;`, `&`,
`|`, newlines, parentheses and backquotes outside quotes; leading `NAME=value` words and one
`env`, `command`, `exec`, `nohup`, `time` or `sudo` are skipped; a simple command is a git
command when its first word is `git` (or ends in `/git`), and its subcommand is the first word
after git's own options (`-C`, `-c`, `--git-dir`, `--work-tree`, `--namespace` and
`--super-prefix` take the next word). Anything other than `commit` or `push` prints nothing; a
command line that holds both is a push. Then, by `hooks.commit` or `hooks.push`, it runs the
stages of `machinery check` and stage `ratchet` against the base: `backlog.base`, or `main`
without a backlog. When `backlog.tool` is set and the name of the current branch is the id of an
item of the backlog (`bd show` finds it), stage `scope` runs too, for that story (section 15.11):
a builder's worktree named after its story is held to its scope at every commit. Before the repository's first commit the ratchet is left out; when HEAD
exists and the base names no commit the ratchet is `not demonstrated: base <ref> is not a commit;
set backlog.base to the integration branch`. For a push, a red integration branch (section 12.2)
is a finding too:
`red: the integration branch is red since <short sha> (<stages>); marker <path>; repair: fix forward and run machinery landing --base <ref> --repair, or revert and run machinery landing --clear-red --reason "<what was reverted>"`,
`<path>` relative to the project root. The findings are, in the order the stages ran (the red line
first), each ERROR and DRIFT line of a stage that failed, `<stage>: <ERROR|DRIFT>  <message>`, and
each stage that was not demonstrated, `<stage>: not demonstrated: <reason>`: a stage that is not
demonstrated blocks like one that failed. Without findings it prints nothing. With findings the
text is

```
machinery: git <commit|push> refused: machinery check --base <ref> found <n> finding(s)
<the first 40 findings>
<k> more finding(s): run machinery check --base <ref>
```

(the last line only past 40), returned as `permissionDecision` `deny` with the text as
`permissionDecisionReason`; in warn mode the first line reads
`machinery: git <commit|push> goes ahead (hooks.<commit|push>: warn): machinery check --base <ref> found <n> finding(s)`
and the text is `additionalContext`.

**stop.** By `hooks.stop`, when files changed since the session started (`git status` of the
project is not empty, or HEAD is not the head of the session's file; without a session file only
`git status` counts), it runs the stages of `machinery check` and collects the findings as
`pre-tool` does. Without a change or without findings it prints nothing. With findings the text is

```
machinery: machinery check found <n> finding(s) in the files changed this session
<the first 40 findings>
<k> more finding(s): run machinery check
```

In block mode it prints `{"decision":"block","reason":"<text>"}`, so the turn goes on with the
findings in front of the model, except while `stop_hook_active` is true: then, as in warn mode, it
prints `{"systemMessage":"<text>"}`, so a stop chain is blocked at most once.

A surface names a command only as the tool has it: every `machinery <command>` in the skill and the
agent prompts exists, with the flags shown. A surface states a rule the tool enforces as a pointer
to the command that enforces it, and keeps its own sentences for what the tool cannot see.

Routing. Model classes follow the role first and the tier second. The design roles (planner,
modeler, checker, delegate) run on the strongest class whatever the tier: a wrong design or plan
is repeated by every story built on it. A builder runs on a standard class, and a verifier on a
class at least as strong as its builder's: a weaker one cannot disprove what the builder claims.
A brief and `machinery waves` print the text for the tier (`routing` in `machinery.yaml`, section
2), whose defaults say this per tier; a vital core is built on the strongest class. The texts name
classes, never a vendor's model, and the agent prompts carry no model id. A brief gives pointers
and commands; context is read from the files it names, in the worker's own session.

## 22. External checkers

A project can plug its own deterministic checker into `machinery check`: a static analyzer, a
logic solver, or a rule engine that encodes a standard, a control catalog or a regulation.
machinery never learns what the checker is. It defines one input file, one output file and where
the command that connects them is kept.

### 22.1 The parts

| Part | Who writes it | Where | Committed |
|---|---|---|---|
| The manifest | The project | `checkers:` in `machinery.yaml` | Yes |
| The projection | `machinery gen` | `<gen>/projection.json` | Yes |
| The evidence | The checker | `design/checkers/<id>.evidence.json` | Yes |
| The registry | Each person, per machine | `.machinery/checkers.local.yaml` | Never |

The split matters. The manifest, the projection and the evidence are neutral: they name a checker
only by an id the project chose, so a repository can be public while the tool behind a checker is
private. The registry, which holds the actual command, stays on the machine. A person without the
tool can still run `machinery check`: the stage is pure and reads only committed files.

A manifest entry:

```yaml
checkers:
  - id: rules                     # ^[a-z][a-z0-9-]+$, unique
    covers: ["act:*", "inv:*"]    # required: the design ids this checker claims to judge
    evidence: design/checkers/rules.evidence.json   # optional; default design/checkers/<id>.evidence.json
```

A `covers` entry is a full id or a prefix ending in `*`. It selects among the ids of the
projection: `act`, `inv`, `sc`, `tc` (every transition, ignore, refusal and guard-clause case of every
machine), `fm` and `entity:<Name>`.

### 22.2 Declared facts

Some things a checker needs are true of the system but are in no other design source: that an
action handles payment data, that the system makes automated decisions about people. The optional
facts file states them:

```yaml
version: 1
facts:
  - subject: "act:Order.pay"      # an id of the projection, or the word system
    predicate: handles-payment-data   # ^[a-z][a-z0-9-]+$
    value: true                   # a string, a number or a boolean
```

Unknown keys, an unknown subject, and two facts with the same subject and predicate are ERRORs in
stage `checkers`. machinery gives facts no meaning; it carries them to the checkers.

### 22.3 The projection

`projection.json` is the whole design as one deterministic JSON document. It is the only thing a
checker reads; a checker never reads the project's sources. Every list is sorted by id or name.

```json
{
  "version": 1,
  "entities": [
    {"id": "entity:Order", "name": "Order",
     "attributes": [{"name": "status", "type": "OrderStatus"}],
     "relationships": [{"entity": "Customer", "cardinality": "n:1", "ownership": "referenced", "role": ""}],
     "actions": [{"id": "act:Order.pay", "name": "pay", "actor": "Customer", "preserves": ["inv:paid-before-shipped"]}]}
  ],
  "enums": [{"name": "OrderStatus", "values": ["Pending", "Paid", "Shipped", "Cancelled"]}],
  "invariants": [{"id": "inv:paid-before-shipped", "entity": "Order", "statement": "..."}],
  "scenarios": [{"id": "sc:customer-pays-and-the-order-ships", "name": "...", "actors": ["Customer", "Clerk"], "invariants": ["inv:paid-before-shipped"]}],
  "machines": [
    {"id": "order", "tag": "ORDE", "role": "lifecycle", "lifecycle_of": "Order",
     "states": [{"path": "Pending", "kind": "atomic", "resting": true}],
     "transitions": [{"id": "tc:ORDE-2e883d", "source": "Pending", "kind": "on", "event": "pay", "guard": "hasPaymentMethod", "target": "paying", "effects": ["stampAttempt"]}],
     "ignores": [{"id": "tc:ORDE-2fa2af", "state": "Pending", "event": "ship"}],
     "refusals": [{"id": "tc:ORDE-f3dfea", "state": "Pending", "handler": "cancel"}],
     "clauses": [{"id": "tc:ORDE-1457d2", "transition": "tc:ORDE-2e883d", "guard": "hasPaymentMethod", "clause": "cardOnFile"}],
     "invokes": [{"state": "paying", "src": "chargePayment"}]}
  ],
  "operations": [{"contract": "contracts/openapi.yaml", "id": "payOrder", "method": "POST", "path": "/orders/{id}/pay", "actions": ["act:Order.pay"]}],
  "failure_modes": [{"id": "fm:payment-provider-down", "subject": "invoke:order.chargePayment", "required": "surface"}],
  "dependencies": [{"name": "postgres", "posture": "real"}],
  "facts": [{"subject": "act:Order.pay", "predicate": "handles-payment-data", "value": true}]
}
```

An invariant's `entity` is empty for a top-level invariant. A failure mode carries the values it
has, linked or not (section 5.4.1): an imported row no links entry names has an empty `subject`
and `required`, and a row that has no required value (neither its entry nor its cell gives one)
an empty `required`. A machine's `role` is `lifecycle` or
`operational`. A machine lists, after its `ignores`, its `refusals` and its guard `clauses` (section 7.2),
each with its `tc` id. Lists that have nothing are empty lists, never absent. The projection does not
contain `ck` obligations: it is the input of the checkers, not their output.

### 22.4 The evidence

A checker writes one JSON document:

```json
{
  "version": 1,
  "checker": "rules",
  "input_sha256": "<sha256 of the projection.json bytes it read>",
  "verdict": "pass",
  "covers": ["act:Order.pay", "inv:paid-before-shipped"],
  "findings": [
    {"severity": "error", "subject": "act:Order.pay", "rule": "R-12", "message": "what is wrong and what would fix it"}
  ],
  "obligations": [
    {"name": "operator-can-halt", "title": "An operator can halt order processing", "subject": "system"}
  ],
  "details": {}
}
```

- `checker` equals the manifest id.
- `input_sha256` binds the verdict to one exact design. Evidence for another projection is stale.
- `verdict` is `pass` or `fail`, and is `fail` exactly when there is a finding with severity
  `error`. `severity` is `error` or `warn`.
- `covers` lists the ids the checker actually judged.
- A finding's `subject` and an obligation's `subject` are ids of the projection, or `system`.
  `rule` is the checker's own name for the rule, free text.
- `obligations` is optional. Each `name` matches `^[a-z][a-z0-9-]+$` and is unique in the file.
- `details` is optional and free: a checker may keep its own proof or trace there. machinery
  ignores it.

Anything else in the document, or a document that breaks one of these rules, is invalid evidence.

### 22.5 Obligations from a checker

A checker can do more than judge the design. It can say what the running system must be shown to
do: "an operator can halt processing", "every automated decision is logged with its inputs". Each
entry of `obligations` becomes an obligation `ck:<checker id>:<name>` with the entry's title. From
there it is an obligation like any other: it appears in `obligations.json`, a test claims it with
`machinery:verifies`, a receipt proves it, and until then it is in `owed.yaml`. This is how a
requirement that comes from outside the design reaches the same proof loop as the rest.

A checker obligation inherits the risk areas of its subject in addition to those
declared directly for its ID. Use the higher tier, including for planning, proof,
review, parallel work and the base comparison in section 11.3. Read the subject
from the corresponding evidence at each revision. A change to the subject cannot
silently lower an established tier. System and entity subjects have no implicit
risk area. Give such obligations their own tier when appropriate.

### 22.6 The registry and `machinery checkers run`

`.machinery/checkers.local.yaml`, or the file named by `--registry` or by the environment variable
`MACHINERY_CHECKERS_REGISTRY`:

```yaml
version: 1
checkers:
  rules:
    command: ["sh", "tools/rules-adapter.sh", "{projection}", "{evidence}"]
    timeout_seconds: 120          # optional, default 300
```

`{projection}`, `{evidence}` and `{project}` are replaced by absolute paths. The command is run
directly, without a shell.

`machinery checkers run [<id>...]` (all configured checkers when no id is given), for each one:

1. refuses when `projection.json` is stale or missing: `ERROR  run machinery gen first`;
2. finds the command; no registry, or no entry for the id, is a config error (exit 2):
   `config: no command registered for checker <id> in <registry path>`;
3. runs it in the project directory with `{evidence}` pointing at a temporary file;
4. a non-zero exit, a timeout or no file written is `ERROR  checker <id> did not run: <reason>`;
   the committed evidence is left as it was;
5. validates the document (section 22.4), including that `input_sha256` is the hash of the
   projection it was given; invalid evidence is an ERROR and is not installed;
6. moves the document to the evidence path, and prints its findings and
   `checker <id>: <verdict>, <n> finding(s), <n> obligation(s), <n> covered`.

After the last checker it regenerates `obligations.json`, so new `ck` obligations appear at once.
Exit 1 when any checker has an ERROR or the verdict `fail`, else 0.

**Compare an independent rerun.** `machinery checkers run [<id>...] --compare`
uses the same registry and validation. Instead of installing anything it requires
the exact bytes of each fresh report to match the existing evidence file. It leaves
the inventory alone. A missing or unreadable file prints
`ERROR  <path>: no readable evidence to compare`. A difference prints
`ERROR  <path>: checker output differs from recorded evidence`. Either exits 1.
Matching reports print the usual summary and a matching failure still exits 1.
Use deterministic adapters and a trusted registry in a clean, isolated checkout.
The command runs local programs with the caller's privileges. It does not sandbox
them. Always run the ordinary check too for coverage and generation drift.

### 22.7 Stage `checkers`

Part of `machinery check`, after `formal`. It runs no tool and reads no registry. Not
applicable when neither `checkers:` nor `design.facts` is present.

| Finding | When |
|---|---|
| `ERROR  <facts path>: <problem>` | The facts file is invalid (section 22.2). |
| `ERROR  <id>: no evidence; run machinery checkers run <id>` | The evidence file does not exist. |
| `ERROR  <evidence path>: <problem>` | The evidence is invalid. |
| `DRIFT  <evidence path>: stale` | `input_sha256` is not the hash of the current `projection.json`. |
| `ERROR  <id>: <subject>: <message> [<rule>]` | A finding with severity `error`. |
| `warn   <id>: <subject>: <message> [<rule>]` | A finding with severity `warn`. |
| `ERROR  <id>: covers matches nothing: <pattern>` | A `covers` pattern selects no id. |
| `ERROR  <id>: not covered: <design id>` | An id selected by `covers` is missing from the evidence's `covers`. |

`checked: <n> checkers, <n> covered ids, <n> findings, <n> obligations, <n> facts`.

Stale evidence still has its findings reported, so a person sees both that it is stale and what
it said.

## 23. Risk tiers

Formality follows risk. The planner decides, per area of the design and before work starts, how
much formality the area gets, and writes it down as data:

```yaml
version: 1
areas:
  - name: order-payment          # ^[a-z][a-z0-9-]+$, unique
    tier: vital                  # consequential | critical | vital
    why: "money moves; a customer charged twice cannot be made whole by a retry"
    ids: ["act:Order.pay", "tc:ORDE-*", "inv:paid-before-shipped"]
    questions: [concurrency]     # required for critical and vital: ordering | concurrency | recovery | structure
    property:                    # vital only, required (section 23.1)
      - name: charged-once
        statement: "An order is charged at most once, whatever its callers do at the same time."
        kind: exactly-once       # invariant | pre-post | exactly-once | never
        over: ["act:Order.pay", "tc:ORDE-8bd6e7"]
    core:                        # vital only, required
      paths: ["internal/domain/**"]
      entry: ["internal/domain/order.go#Apply"]
    assumes:                     # vital only, required
      - name: provider-charges-once
        statement: "The payment provider charges a payment at most once, however often it is asked."
        evidence: ["fm:payment-provider-down"]
  - name: order-ownership
    tier: critical
    why: "an order belongs to exactly one customer, whatever the data looks like"
    ids: ["act:Order.place"]
    questions: [structure]
  - name: shipping-permission
    tier: consequential
    why: "authorization: only a Clerk ships"
    ids: ["act:Order.ship"]
not_vital:                       # optional: dismissed candidates (section 23.3)
  - {id: "tc:ORDE-70d94f", reason: "a refused pay records the refusal and moves no money"}
```

An id in no area is **routine**. An id in several areas has the highest of their tiers, in the
order routine, consequential, critical, vital.

| Tier | Use it for | What it adds |
|---|---|---|
| routine | Work where a wrong result is cheap to see and to undo. | The machine, its generated transition cases, end-to-end evidence. |
| consequential | Published contract semantics, authorization, tenant isolation, money or audit integrity, data migrations. | An abuse case for every action in the area (section 6.6), and acceptance by a fresh verifier who predicts a disproving observation before reading the proof (section 15.6). |
| critical | Promises whose break harms users and that tests rarely reach: races, lost or repeated work, structural rules that must hold for every shape of data. | A formal model with the checks of section 16. The area yields the obligation `fv:<name>`. |
| vital | Paths that must never go wrong: a customer charged twice, an audit record lost, a signature attributed to the wrong person. | Everything critical adds; the exact properties the code must keep, the core that holds them, shaped for a proof (section 9), and what that core assumes, each assumption with its evidence (section 23.1). Each property yields the proof obligation `pf:<area>:<name>` (section 23.2) and the area its property record (section 23.4). |

Every action that yields an obligation (section 4.1) in a consequential, critical or vital
area needs an abuse failure mode that names it as the subject. Stage `xref-failure` checks this
even when no failure-mode file is configured (section 6.6). A waiver of `tiered-action-abuse`
for the action requires a reason (section 6.7).

**What vital is for, and what it is not.** A formal model (section 16) checks the design; it does
not check the code that runs. On most paths that gap is acceptable: the tests and the model
together catch what matters. A vital area names the few paths where it is not, and makes them
explicit, countable and shaped for proof: each property is stated exactly, over the design ids it
holds for; the code that must keep it is confined to a small core; what the core takes on trust
is written down with its evidence. This version proves nothing more about a vital area than about
a critical one. A later version will require a machine-checked proof of each property; until
then every report that calls an id of a vital property proven says what kind of proof it has:
`(by test and model; proof awaited)`.

Stage `risk`:

| Rule | Check |
|---|---|
| `area-shape` | Unique names, a valid tier, a non-empty `why`, at least one id pattern. |
| `id-resolves` | Every pattern matches at least one `act`, `inv`, `sc`, `tc` or `fm` id. |
| `critical-question` | A critical or vital area lists at least one question; another area lists none. |
| `vital-shape` | A vital area has `property`, `core` and `assumes`, each well formed; another area has none of them (section 23.1). |
| `vital-refs` | Every id a property is over, and every evidence id of an assumption, is an id of the design of the right kind (section 23.1). |
| `not-vital` | Every dismissed candidate names ids of the design that are in no vital area, with a reason (section 23.3). |
| `none` | A file that states that no area is tiered gives the reason, on one line, and lists no area (below). |
| `untiered` | A file that lists an area: the tier candidates (section 23.5) in no area are one warn line, `<risk file>: <n> tier candidate(s) in no area: <id> (<evidence>), ... and <k> more; place each in an area, or leave it routine (machinery assess lists them)`, the first three by id. None in no area: no line. It never fails the stage: leaving a candidate routine is the planner's choice, made in the file. |
| `status-file` | The status file (section 4.1) is well formed and every entry names ids of the design. |

Stage `risk` holds both files the planner writes about ids: tiers and statuses. `checked:` counts
areas, consequential ids and critical ids when `design.risk` is set, and, when an area is vital,
vital ids, properties and assumptions; then the dismissals when `not_vital` has an
entry; then, when the status file exists, the proposed ids and the retired ids it gives. Not
applicable when `design.risk` is absent and there is no status file
(`not applicable: no design.risk configured`). Not demonstrated when it has no area and no status
entry; with the statement `none` (below), no ERROR and no status entry it is
`not applicable: <risk file> states that no area is tiered: <reason>`.

**No tiered area.** A project in which no area is consequential, critical or vital says so in the
risk file, with the reason, so that the choice is recorded and reviewed like a tier:

```yaml
version: 1
none: "a read-only report generator: it grants no access, moves no money and keeps no audit trail"
```

`none` is one line of text that says why no area of the design is tiered. A file that states it
lists no area; `lowered` and `not_vital` may stand beside it. Every id is then routine, and stage
`formal` without a manifest is `not applicable: <risk file> states that no area is tiered: <reason>`
(section 16.9). Each problem is an ERROR of stage `risk`:
`<risk file>: none: the reason no area is tiered is required, as one line of text` (for a value
that is empty, not a string, or more than one line) and
`<risk file>: none: the file also lists areas; remove none, or the areas`. A project with no risk
file has declared nothing: with a tier candidate (section 23.5) its stage `formal` is not
demonstrated until it declares its areas or states that none is tiered, and the ratchet reports a
declaration that is removed, or areas replaced by the statement (section 11.3, rule
`tiers-weakened`).

Evidence follows the tier too: a pass written by a run adapter proves an id of a routine or
consequential area and, unless `evidence.adapter.tiers` says otherwise, never one of a critical
or vital area (section 10.3). A fail of an id of a critical or vital area at a commit is
outweighed only by at least three passing runs after it, whatever `evidence.settle` says, and
without `evidence.settle` it stands (section 10.5).

The tier is chosen at planning, not discovered at review. When it is unclear which tier applies,
the higher one does. Lowering a tier is a deliberate, recorded act: the ratchet (section 11.3)
fails on a lowered tier unless the risk file says so:

```yaml
lowered:
  - {ids: ["act:Order.pay", "tc:ORDE-*"], from: critical, reason: "card payments moved to the hosted page"}
```

`ids`, `from` (the tier the ids had: `consequential`, `critical` or `vital`) and `reason` are
required. The entry stays in the file as the record of the decision. Lowering a vital area to
critical is a lowering like any other.

What a vital area states can be weakened while its tier stays (section 11.3, rule
`vital-weakened`). Such a change is recorded with the second form of entry, the area and the
exact `<what>` of the ratchet finding:

```yaml
lowered:
  - {area: order-payment, what: "property charged-once: over tc:ORDE-8bd6e7 removed", reason: "the retry path moved to the provider"}
```

An entry has `ids` and `from`, or `area` and `what`, never both; `reason` is required in both
forms. Each problem is an ERROR of stage `risk`: `<risk file>: lowered entry <n>: an entry has ids
and from, or area and what, not both`, `<risk file>: lowered entry <n>: area must match
^[a-z][a-z0-9-]+$`, `<risk file>: lowered entry <n>: what is required`, and the messages of the
first form (`ids needs at least one id pattern`, `from must be consequential, critical or vital`,
`reason is required`).

### 23.1 Vital areas

A vital area has every key of a critical area and three more, all required:

- `property`: one or more entries, each an exact thing that must hold, stated over inputs and
  stored state:
  - `name` matches `^[a-z][a-z0-9-]+$` and is unique in the area;
  - `statement` is the property in the system's words;
  - `kind` is `invariant` (it holds in every reachable state), `pre-post` (an operation that
    starts where its precondition holds ends where its postcondition holds), `exactly-once` (an
    effect happens once per request, however often the request is repeated) or `never` (no
    behavior reaches the state or the effect);
  - `over` lists one or more full ids (no `*`) of kind `inv`, `act` or `tc` that yield an
    obligation and that the area's `ids` match: the design ids the property is a statement about.
- `core`: where the code of the path lives. `paths` is one or more globs; `entry` is one or
  more entry points, each `<file>#<symbol>`. Stage `arch` holds the files to the shape of
  section 9.
- `assumes`: one or more entries, each something the core relies on from its surroundings (the
  database enforces a unique key; the caller is authenticated): `name` (`^[a-z][a-z0-9-]+$`,
  unique in the area), `statement`, and `evidence`, one or more obligation ids. An assumption is
  only as good as its evidence: while one of its evidence ids is in the owed list it is
  **assumed, unproven**.

Each problem is an ERROR of stage `risk`, `<risk file>: <area>: <message>`:

- `a vital area states at least one property`; `a vital area names its core (core.paths and core.entry)`;
  `a vital area states what its core assumes (at least one entry under assumes)`;
- `only a vital area has property, core and assumes`;
- `property <n>: name must match ^[a-z][a-z0-9-]+$`, `property <name>: duplicate name`,
  `property <name>: statement is required`,
  `property <name>: kind must be invariant, pre-post, exactly-once or never, got "<kind>"`,
  `property <name>: over needs at least one id`;
- `property <name>: over <id>: a property is over inv, act or tc ids`,
  `property <name>: over <id>: name an exact id, not a pattern`,
  `property <name>: over <id> is not an id of the design`,
  `property <name>: over <id> is proposed: it yields no obligation` (`retired`),
  `property <name>: over <id> is not in the area; add it to ids, or name an id the area holds`;
- `core.paths needs at least one glob`, `core.paths: "<glob>" is not a valid glob`,
  `core.entry needs at least one <file>#<symbol>`, `core.entry: "<entry>" is not <file>#<symbol>`;
- `assumes <n>: name must match ^[a-z][a-z0-9-]+$`, `assumes <name>: duplicate name`,
  `assumes <name>: statement is required`, `assumes <name>: evidence needs at least one id`,
  `assumes <name>: evidence <id> is not an obligation of the design`.

### 23.2 Proof obligations

Each property yields the proof obligation `pf:<area>:<name>`, with the tier of its area. In this
version nothing can prove one, and machinery says so wherever the evidence of a vital area is
reported:

- A `pf` id is **awaiting proof**, a status of its own: never owed and never proven. It is not in
  `obligations.json` (it is in the property record, section 23.4), `owed sync` neither adds nor
  removes it, and an owed entry that names one is an ERROR (section 11.1).
- No test discharges it: a tag or marker that names one is a trace ERROR (section 8), a receipt
  that names one a verify ERROR (section 12), and a story whose ids name one a story ERROR
  (section 15.6).
- `status`, `verify` and the design section of `assess` count the proof obligations on their own
  line, `proofs awaiting: <n>` (sections 14, 12, 18.3), and a proof block lists those of the
  selected areas as `<pf id> (awaiting proof)` under `not proven` (section 13).
- An id a property is over is proven as any id is (section 12): by its tests, and for the area by
  its formal model. Wherever such an id is reported as proven (status, verify, the proof block,
  the story gate, assess), the line ends with `(by test and model; proof awaited)`.
- An assumption with an owed evidence id prints as `assumed, unproven: <area> <name>: <statement>`
  in status, verify, the proof block and assess, fails the story gate (section 15.6), and is
  `assumed, unproven` in the property record.

The `fv` obligation of a vital area, and the `inv`, `tc` and `act` ids its properties are over,
behave exactly as they do in a critical area.

### 23.3 Candidates: `machinery vital candidates`

So that nobody has to remember to look, `machinery vital candidates` lists the design ids that
look as if they belong in a vital area and are in none, from fixed rules over the design alone:
it reads no code. An id is in a vital area when the `ids` of a vital area match it. Only ids that
yield an obligation (section 4.1) are candidates. The rules, in this order:

| Rule | Candidate | Reason |
|---|---|---|
| action | An `act` id whose action name matches a word of `vital.names`. | `action <action> matches "<word>"` |
| entity | An `act` id whose entity name matches a word of `vital.names`. | `entity <Entity> matches "<word>"` |
| event | A `tc` id of a transition of kind `on` whose event matches a word of `vital.names`. | `event <event> matches "<word>"` |
| event entity | A `tc` id of a transition of kind `on` of a lifecycle machine whose entity name matches a word of `vital.names`. | `entity <Entity> matches "<word>"` |
| failure | An `fm` id whose `failure` or `behavior` text matches a word of `vital.failure`. | `failure mode text matches "<word>"` |
| effect | A `tc` id of a transition, of any kind, one of whose effects matches a word of `vital.effects`. | `effect <effect> matches "<word>"` |

The default lists:

- `vital.names`: pay, charge, refund, transfer, debit, credit, sign, approve, destroy, delete,
  erase, grant, revoke, seal, audit, ledger;
- `vital.failure`: lost, twice, duplicate, double, replay;
- `vital.effects`: charge, debit, credit, emit, send, publish.

A name or a text matches a word when one of its words, lower-cased, starts with it. Words are
split at every character that is not a letter or a digit, between a lower-case letter or a digit
and an upper-case letter, and before the last upper-case letter of a run that a lower-case letter
follows: `recordCharge` is `record`, `charge`; `HTTPServer` is `http`, `server`; `pay_out` is
`pay`, `out`. So `pay` matches `Payment` and not `display`. The reason names the first word of
the list that matches; for an effect, the first effect of the row that matches one.

Each candidate prints once, with the reason of the first rule that matched it, sorted by id in
byte order, then the summary line:

```
fm:charge-replayed  failure mode text matches "twice"
tc:ORDE-507e4f  effect refundPayment matches "refund"
vital candidates: 2, dismissed: 1
```

A candidate is dismissed by listing it in the risk file under `not_vital`, with the reason, so
that the list only shrinks and every dismissal stays on record. `id` is a full id or a pattern
(section 4); `dismissed` counts the candidates its entries match. Stage `risk` holds the entries,
`<risk file>: <message>`: `not_vital entry <n>: id is required`,
`not_vital: <id>: reason is required`, `not_vital: <id> is listed twice`,
`not_vital: <id> matches no act, inv, sc, tc or fm id` and
`not_vital: <id> is in vital area <area>; a dismissed id is not vital`.

The command needs a `machinery.yaml`, takes no arguments, writes nothing and exits 0 (2 on a usage
or config error). The design section of `machinery assess` prints the same list (section 18.3).

### 23.4 The property record: `<gen>/vital/<area>.json`

`machinery gen` writes one file per vital area, the hand-off a prover integration will read, and
`gen --check` holds it like every generated file (section 7):

```json
{
  "version": 1,
  "area": "order-payment",
  "why": "money moves; a customer charged twice cannot be made whole by a retry",
  "source": "design/risk.yaml",
  "properties": [
    {"id": "pf:order-payment:charged-once", "name": "charged-once", "kind": "exactly-once", "statement": "An order is charged at most once, whatever its callers do at the same time.", "over": ["act:Order.pay", "tc:ORDE-8bd6e7"], "status": "awaiting proof"}
  ],
  "core": {
    "paths": ["internal/domain/**"],
    "entry": ["internal/domain/order.go#Apply"],
    "files": [{"path": "internal/domain/order.go", "sha256": "<sha256 of the file bytes>"}]
  },
  "assumes": [
    {"name": "provider-charges-once", "statement": "The payment provider charges a payment at most once, however often it is asked.", "evidence": ["fm:payment-provider-down"], "status": "assumed, unproven"}
  ],
  "over": [
    {"id": "act:Order.pay", "status": "proven (by test and model; proof awaited)"},
    {"id": "tc:ORDE-8bd6e7", "status": "owed"}
  ]
}
```

- `properties` and `assumes` keep the order of the risk file, and so do the ids of a property's
  `over` and of an assumption's `evidence`. `core.paths` and `core.entry` are as written;
  `core.files` are the files `core.paths` matches, sorted, each with the SHA-256 of its bytes. The
  top-level `over` lists every id the properties are over, once, sorted.
- Statuses come from committed files only, so that the record is the same for everyone at one
  commit: an id is `owed` while the owed list holds it and `proven (by test and model; proof
  awaited)` otherwise (its status of section 4.1, with the wording of section 23.2); an
  assumption is `assumed, unproven` while one of its evidence ids is owed and `assumed,
  evidenced` otherwise; a property is always `awaiting proof`. Whether the evidence at a commit
  in fact proves an id is the judgment of `verify`.
- The records render the owed file: after `machinery owed sync`, run `machinery gen`. They are
  exempt with the owed file from the dirty rule and the validity rule of evidence (sections 10
  and 10.1), so committing them does not invalidate the run that justified the change.
- A file under `<gen>/vital/` whose area is not vital is
  `ERROR  <path>: unexpected file in gen directory`, as in section 7.

### 23.5 Tier candidates

A project with no risk file has not said that no area needs more than routine formality; it has
said nothing. So that this does not read as a decision, machinery lists the design ids that look
as if they belong in a tiered area, from fixed rules over the structured design alone. It reads no
code and no prose: no statement, definition, description, failure text or reason is searched,
only names and declared keys. Only ids that yield an obligation (section 4.1) are candidates, and
an id that the `ids` of an area match is not one. The rules, in this order:

| Rule | Candidate | Evidence |
|---|---|---|
| abuse | An `fm` id of kind `abuse` (section 5.4). | `failure mode of kind abuse` |
| entity | The `act` ids of the actions and the `inv` ids of the invariants of an entity whose name, or its `subtypeOf`, matches a word of the vocabulary. | `entity <Entity> matches "<word>"`, or, when only the `subtypeOf` matches, `entity <Entity> matches "<word>" through its supertype <Supertype>` |
| action | An `act` id whose action name matches a word of the vocabulary. | `action <action> matches "<word>"` |
| invariant | An `inv` id whose name, the id after `inv:`, matches a word of the vocabulary. | `invariant <name> matches "<word>"` |
| refusal | The `tc` id of a transition of kind `on`, or of an ignore case, whose event the machine declares in `_refusal_events` (section 5.2). | `refusal event <event> refuses <action>` |
| caller | The `tc` id of a transition whose `_requires` names a caller that is not `system/<name>`: an actor or a role. | `transition requires <caller>` |

The vocabulary is fixed, the same for every project, and kept in one place in the code:

`access`, `audit`, `authentic`, `authoriz`, `balance`, `encrypt`, `erasure`, `key`, `ledger`,
`payment`, `permission`, `retention`, `role`, `secret`, `signature`, `tenant`, `visib`.

A name matches a vocabulary stem when one of its words, lower-cased, starts with that stem.
Every non-letter, including digits, dots, dashes and underscores, separates words. Split also
between a lower-case letter and a following upper-case letter, and before the last upper-case
letter in a run when a lower-case letter follows (`HTTPServer` splits into `http` and `server`).
For example, `audit2key.results-log_name` splits into `audit`, `key`, `results`, `log` and `name`.
`authoriz` matches `authorize` and `authorization`. A whole word `Key` matches `key`, as in
`rotateKey`, `KeyResults` and `updateKeyResults`. Interior letters do not match: `key` in `monkey`
or `turkey`, and `role` in `parole`, are outside the rule. `broadcast` has no matching stem.
The evidence names the first word of the vocabulary, in the order above, that
matches, and for `caller` the first caller, in sorted order, that is not `system/<name>`. Each
candidate prints once, with the evidence of the first rule that matched it, sorted by id in byte
order:

```
act:Account.assignRole  action assignRole matches "role"
fm:forged-approval  failure mode of kind abuse
inv:ledger-append-only  invariant ledger-append-only matches "ledger"
tc:LOAN-3f2a91  transition requires Librarian
```

A candidate proposes an id for a reader to place in an area or to leave routine, and the line
names the id and what matched so that either is quick. Candidates are not dismissed one by one:
the project declares its areas, or states that no area is tiered (section 23), and both are
recorded, and reviewed, in the risk file. The candidates show in four places:

- stage `formal` of a project without `design.risk` and without a formal model (section 16.9),
  which is not demonstrated while there is one;
- stage `risk` of a project whose risk file lists an area, as one warn line for the candidates
  in no area (section 23, rule `untiered`);
- the section `tiers` of `machinery assess` (section 18.3), whatever the project declares, with
  the vocabulary, so that a word added or removed shows in the report;
- the last line of `machinery adopt --write` in a project without `design.risk` (section 17.2),
  as a count.

## Machinery as a project

The root design models the validity of a **reviewed outcome for one fixed scope**.
A candidate with current execution evidence starts Ready. The first passing gate
with an independent review makes it Approved. Repeating the gate for the same
scope is idempotent. Moving to a new revision retires the previous candidate for
that new head, even if its review is still in flight. A fresh run on the new head
cannot authorize reuse of the old review. These states describe observations at
command boundaries. They grant no lock over a mutable checkout.

The Modelith relationships describe who built, predicted and decided, which
obligations are required and which observations belong to the candidate.
Alloy checks the registration of roles, scope and coverage under a finite bound.
TLC checks ordering and concurrent attempts. A split authorization that ignores
an intervening revision must yield a counterexample. Replay its interleaving
against the CLI before recording a refutation.

The root testscript command `observed <id> <observation> [effect ...]` records
the effects asserted by a transition test. For a counterexample the command
`replayed <id> <reproduced|refuted> <observation>` records the actual replay.
Both belong to the enclosing run. `make self` verifies committed models with
the real tools, runs the selected scripts and verifies every root obligation.
The full inventory is critical. Without review the self-test must observe that
the gate blocks solely on missing independent review. This refusal is a test
of the gate, never acceptance. A real branch uses its own base and review.

## Repository assurance

These targets cover this repository. They add no dependency to the Machinery CLI.

- `make ci` requires a clean commit and full history. Run the native checks, vet the CRM,
  scan both Go modules for reachable known vulnerabilities, scan the history reachable
  from HEAD for secrets and build and vet both modules on Linux with Dagger. A missing
  tool, unavailable engine or unsuccessful check fails the target.
- `make assurance` runs CI and `make verify` at one clean commit. The native verification also reproduces the root formal results. The CRM uses a disposable
  Postgres instance. Only a successful run with complete CLI and CRM evidence, a passing
  landing and a nonempty probe with no survivors can refresh `docs/assurance/report.json`
  and the two SVGs beside it. The report names the tested revision, platforms, Go version,
  obligation and mutation counts, and SHA-256 of the local log.
- `make assurance-check` checks the report and rendered badges against the checkout.
  The tested commit must be an ancestor of HEAD or HEAD itself. Only those three generated
  files may differ from it. Stale, dirty, malformed or missing evidence fails. This checks
  consistency of a published snapshot. Reproducing the observations requires a new run.
