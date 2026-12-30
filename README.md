# Machinery v2

[![Local CI snapshot](docs/assurance/ci.svg)](docs/assurance/report.json)
[![Verification snapshot](docs/assurance/verify.svg)](docs/assurance.md)
[![Go Reference](https://pkg.go.dev/badge/github.com/RamXX/machinery/v2.svg)](https://pkg.go.dev/github.com/RamXX/machinery/v2)

**Machinery is design and verification infrastructure for autonomous software engineering.**

A coding agent can explore several designs, discard an approach and choose how to
implement a change. Machinery gives the agent executable ways to find a bad assumption
early and show what the finished system does.

[Explore a design](docs/design-exploration.md) · [Try the ticket desk](#ten-minutes) · [Gate a change](docs/outcomes.md) · [Use the agent skill](skills/machinery/SKILL.md)

## Can two people win the same deal?

The [reference CRM](examples/crm/) lets a deal owner or an administrator win a
qualified deal. Suppose both act at once. Which user succeeds? How many wins
and audit entries survive?

| Question | Design and experiment |
|---|---|
| Who owns a deal? | [Modelith](examples/crm/design/model/crm.modelith.yaml) describes entities, relationships, permitted actions and business invariants. |
| What happens after a win, a timeout or a refusal? | An [XState machine](examples/crm/design/machines/Deal.machine.json) defines legal behavior. Machinery generates transition cases and compares event cases with the XState runtime. |
| Can two requests each record a win? | [TLA+ and TLC](examples/crm/design/formal/deal-win.spec.yaml) explore interleavings. Remove atomicity and TLC finds a sequence that violates `WinAuditedOnce`. |
| Can an unrelated user write this record? | [Alloy](examples/crm/design/formal/crm_props.als) explores bounded arrangements of users, ownership and roles for a violation of the access rules. |
| Does the implementation prevent the race? | The [replay test](examples/crm/e2e/replay_test.go) drives the [counterexample](examples/crm/design/formal/traces/deal-win.race.trace.json) against real PostgreSQL. It requires one HTTP 200, one 409, one durable win and one applied audit entry. |

## From requirement to acceptance

```mermaid
flowchart TD
    R[Caller goal and refusal cases] --> M[Modelith domain]
    R --> X[XState lifecycle]
    M -->|structure| A[Alloy]
    X -->|ordering, concurrency, recovery| T[TLA+ and TLC]
    M --> O[Generated obligations]
    X --> O
    A -->|findings and assumptions| O
    T -->|counterexample traces| O
    O --> E[Exercise the implementation]
    E --> V[Verify receipts at the candidate revision]
    V --> G[Apply risk and independent review gates]
```

The agent chooses the abstraction, states the properties and explores alternatives.
Machinery derives tables, obligations and formal skeletons. It checks consistency,
reachability, mutations and drift. The agent can build and test in any order.
At acceptance, the actual diff sets a minimum scope. Reviewers can challenge the
claims independently. Use a [local outcome](docs/outcomes.md) or coordinate
[stories and waves](docs/pm.md). Both use the same design and evidence.

**Machinery checks itself.** Its [acceptance model](design/model/acceptance.modelith.yaml)
asks whether a builder can self-approve, a receipt can cover the wrong revision,
or a late approval can authorize a successor. TLC produces a stale approval
when the decision is applied without rechecking the revision. The [two-worktree replay](e2e/testdata/script/outcome_late.txtar)
checks that the CLI refuses it. Run `make self` to reproduce both formal models
and exercise the gate. [See what this establishes](docs/design-exploration.md#machinerys-own-design).

The badges name the last [locally verified revision](docs/assurance.md). Run
`make assurance-check` to see whether its inputs still match this checkout.

**2.5.1** is the latest tag. The outcome workflow, checker comparison and local
assurance targets described here are on `main` and still unreleased. v1 lives on branch
[`v1`](https://github.com/RamXX/machinery/tree/v1), and [CHANGELOG.md](CHANGELOG.md), "Upgrading
from v1", says how to move a project.

## The problem

Agents made writing code cheap. They did not make it cheap to know whether the code is right.

On a small program a mistake is loud: it runs or it does not. On a large one, mistakes go quiet.
An agent reports "done, all tests pass", and every word of that can be true while the feature is
broken. The tests that passed may not be the ones that check the feature. They may have passed two
commits ago, before a follow-up change. They may have passed on a laptop and never on the machine
the product ships on. Or the test exists, names the right requirement in a comment, and asserts
nothing about it.

We met all four of these while building machinery, some of them in machinery itself. A fix was
accepted by a reviewer, a small commit landed on top of it, and that commit brought the fault back.
An earlier version of the tool accepted a receipts file somebody had typed by hand. Nobody was
cheating. Each step looked reasonable to whoever was looking at it.

The usual answer is "review it carefully", and it stops working at agent speed for two reasons.
A review reads prose, and two readers fill the gaps in a paragraph differently, so two agents can
build different systems from the same spec and both be right about what it said. And a review is
a judgment about a snapshot. Ten edits later nobody knows whether it still holds, and an agent
makes ten edits before lunch.

## What machinery does about it

machinery asks three questions and answers each one with a command.

*What must be true?* The design is data, not prose: a domain model
([Modelith](https://github.com/stacklok/modelith)), state machines (the XState v5 JSON subset), API
contracts, a table of failure modes and a risk file. `machinery gen` reads them and writes out
obligations, each with a stable id. A scenario is an obligation. So is an invariant, a failure
mode, and every transition of every machine, including the events a state must refuse. Because the
list is generated, it cannot quietly disagree with the design.

*Has it been seen true?* A test claims the ids it checks and emits a receipt for each when it
runs. `machinery run` records that run and binds it to the commit, and `machinery verify` joins
receipts to obligations. A pass from another commit proves nothing about this one, with one
exception the contract spells out: commits that only touch files which cannot change a test
outcome. A receipts file that `machinery run` did not produce is refused.

*What is left?* `machinery verify` reports missing evidence and `machinery owed sync`
records outstanding work in `design/owed.yaml`. Teams can turn that list into stories
with `machinery plan` and schedule them with `machinery waves`. The ratchet
(`machinery check --base`) stops the list from growing by accident and reports any change that
weakens a rule.

No language model decides whether a mechanical check passes. Agents do the work that needs judgment: questioning the
product owner, naming things, writing the design and the code. The verdicts come from a
deterministic program, so the same bytes get the same answer every time, and each check prints
what it counted. A check that found nothing to check reports "not demonstrated". It never passes
on absence, which means an empty directory or a misspelled glob cannot read as green.

## How this differs from what you may be doing

Code review still happens here, but only where the risk calls for a person's or a fresh agent's
judgment, and the tool records which commit was judged. When HEAD moves past that commit with a
change that could matter, the acceptance is void and the story gate says so.

Specs written in Markdown and handed to agents are the closest relative. The difference is that a
machinery design can be linted and cross-checked. Every state has to answer every event. The
model, the machines and the contracts have to agree with each other. Those are the defects a
reader cannot see, because they live between two files.

Coverage tells you which lines ran. machinery asks which stated behaviors were observed, and
`machinery probe` tests the tests: it hands the system a wrong transition table and expects the
suite to notice.

Real-system tests earn evidence. For a parser, a calculation or a tricky boundary, a small
isolated check may find an error more cheaply. Projects can opt into supplementary tests
with `tests.unit.supplementary: true`, explicit paths and a reason
([test policy](docs/formats.md#94-stage-tests-end-to-end-roots-and-unit-test-policy)).
These checks cannot discharge end-to-end obligations. Machinery itself uses real CLI tests.

And for anyone coming from machinery v1: v1 generated a large build document and gated on it with
reviews that the tool recorded. v2 drops the build document and the ritual. The design is smaller,
execution evidence comes from real runs, the optional backlog lives in `bd`, and every blocking check has
to name the product behavior it protects (`machinery checks` lists them). Nothing checks that a
process step was followed.

## Formality follows risk

Ask which mistake would be most expensive to discover after implementation.
A risk file sorts areas into tiers. Each tier adds to the one before it.

| Tier | What the work needs |
|---|---|
| Routine | Execution evidence for applicable obligations, including generated transition cases where machines exist. |
| Consequential | A fresh verifier, who predicts what the proof must show before reading it. |
| Critical | A formal model: TLA+ for ordering, concurrency and recovery, Alloy for structure. TLC and the Alloy analyzer run for real. |
| Vital | Exact properties over its ids, a small core shaped for a later machine-checked proof, and its assumptions with evidence. |

The model checkers are there because some bugs do not show up in any test you would think to
write. On the first large project we tried this on, hand-written TLA+ and Alloy models turned up
nine design flaws in access control and audit code that had passing tests, and all nine were then
reproduced on the running system.

### When do the tools run?

- `machinery lint` runs Modelith for `design.models` and checks configured
  `design.machines` against the supported XState v5 JSON subset. Enable
  `tools.xstate: true` to also run the actual XState package.
- `machinery assess` can explore machine reachability and relational consistency
  on a committed snapshot before you write custom properties.
- For each critical or vital question, [scaffold a matching spec](docs/formal.md)
  with `machinery formal new`. Generate its skeleton with `machinery formal gen`.
  Supply the properties, assumptions, bounds and mutations. Mixed risks can use both tools.
- `machinery formal check` executes the analyzers and records results.
  `machinery check` validates recorded results and drift without running Java.
  `machinery formal check --verify` and `machinery landing` reproduce the models.
  Claims apply within their bounds. Deferred work and pending proofs remain explicit.
- For specialized rules, [register an external checker](docs/external-checkers.md).
  Compare its findings with `machinery checkers run --compare`.

## Existing projects

You do not have to start from an empty directory, and you do not have to rewrite anything.
`machinery assess` reads a project in its own formats and writes a report without changing a
file. `machinery adopt --rehearse` shows what adoption would do. `machinery adopt` then records
everything unproven as owed, so the first number you see is how much of the design nobody has
watched work. It is usually large. From there you take one area at a time, and an adapter lets a
Go test suite you already have produce evidence without rewriting its tests.
[docs/brownfield.md](docs/brownfield.md) walks through it.

## Install

For core setup use the Go version in `go.mod`, Git, Node, Make and tar.
Add `PROFILES=formal,xstate` to `make tools` for formal and state machine
checks. Backlog tools are optional. Use `PROFILES=native` for the full native
integration suite.
[Toolchain setup](docs/toolchain.md) covers currency, updates and offline installation.

```sh
make tools && make build
export MACHINERY_TOOLS="$(cd .bin/current && pwd -P)"
export PATH="$MACHINERY_TOOLS:$PWD/.bin:$PATH"
```

Check the revision with
`machinery --version`. The version number stays at the latest release until tagging.

To install the tagged release instead, run these commands.

```
go install github.com/RamXX/machinery/v2/cmd/machinery@v2.5.1
go install github.com/stacklok/modelith/cmd/modelith@v0.6.0   # minimum for that tag
```

Optional for the tagged release are Node and `xstate` 5.33.4 or newer below 6
(stage `xstate`), Java 21 and the pinned TLA+
and Alloy jars (`machinery formal tools` fetches them by checksum), and `bd` (the backlog
bridge).

`machinery --version` prints `machinery <version> (<commit>, <build date>)`. A `go install`
build prints `machinery dev (unknown, unknown)`: Go records no revision in a build from the
module cache, and `go version -m "$(command -v machinery)"` shows the module version. In a
checkout of the tag, `make tools && make build` puts the pinned tools and a binary that prints
`machinery 2.5.1 (<commit>, <build date>)` in `.bin/`.

## Ten minutes

A ticket desk, from an empty directory to a proven design. `MACHINERY_REPO` is a checkout of
this repository at the tag (`git clone --branch v2.5.1 https://github.com/RamXX/machinery`);
`docs/getting-started.md` explains each step. The test suite runs this block
(`docs_readme.txtar`):

```sh
machinery init
cp -R "$MACHINERY_REPO/e2e/testdata/fixtures/starter/." .
machinery gen
git init -q -b main
git add -A
git commit -q -m "ticket desk"
machinery check
machinery run -- sh e2e/tickets_test.sh
machinery verify
machinery status
```

`verify` ends with `machinery verify: 1 passed, 0 failed, 0 not demonstrated, 0 not applicable`:
six obligations, each observed on the running system at that commit.

## The commands

| Step | Command | What you get |
|---|---|---|
| Lint and cross-check the design | `machinery lint` | Every state answers every event; model, machines and contracts agree. |
| Explore assumptions | `machinery assess`, `machinery vital candidates` | Risk candidates and preliminary formal checks. |
| Challenge critical properties | `machinery formal check` | Reach witnesses, mutation results and traces for counterexample replay. |
| Generate what follows from it | `machinery gen` | Runtime transition tables and a list of obligations with stable ids. |
| Check the code against it | `machinery check` | Static stages: trace, layering, tests policy, drift; with `--base`, the ratchet. |
| Preview or gate a change | `machinery outcome --base main` | Actual impact, risk and evidence. Add `--gate` for a decision. |
| Compare concurrent work | `machinery overlap --base main --peer ../other` | Shared paths, claims, risk areas and uncertainty. |
| Observe it on the real system | `machinery run`, `machinery verify` | Receipts from real end-to-end runs, joined to the obligations at one commit. |
| Take in a new requirement | `machinery intake new` | The design changes first; then every story of the change is written at once, with a capstone that shows it on the running system. |
| Plan what is unproven | `machinery plan`, `machinery waves` | Backlog stories with a dependency graph, scheduled in parallel waves. |
| Accept by risk | `machinery story`, `machinery landing` | A tier gate per story; one full verification at the head that is ready. |
| Adopt an existing project | `machinery assess`, `machinery adopt` | A read-only report, a rehearsal, then one area at a time without a rewrite. |

## Limits and what v2 does not do

| Area | Limit |
|---|---|
| Hooks | Wired in `hooks/hooks.json`, and `machinery hook` is tested with hook JSON on stdin. They are not yet confirmed in a live harness session: try them in one of yours before you rely on them. The Codex plugin wires no hooks. |
| Vital cores | Denied imports, function sizes and entry symbols of a core are read in Go files only. A core in another language is not demonstrated. |
| Adapter evidence | Weaker than a receipt a test emits: it shows that a test which names the id passed, not that the test checked it. It never proves a `tc` or `cx` id, and by default no id of a critical or vital area. |
| Proof obligations | None is discharged. Each property of a vital area prints as awaiting proof, and an id it is over reads `(by test and model; proof awaited)`. |
| Delegate | Experimental: its commands and the policy format may change in any release. |
| Evidence rules | They catch mistakes and casual edits, not a party who can run commands as the tool or plant code in the project (`docs/formats.md` sections 10.2 and 10.3). |
| Backlog | `bd` is the only backlog tool. |

## Where to read next

| You have | Read |
|---|---|
| A new project | [docs/getting-started.md](docs/getting-started.md) |
| Existing code and a backlog | [docs/brownfield.md](docs/brownfield.md): assess, rehearse, adopt one area at a time, evidence from the suite you have |
| A backlog to plan and schedule | [docs/pm.md](docs/pm.md) |
| A team of agents to run | [docs/method.md](docs/method.md) |
| An uncertain design or concurrency risk | [docs/design-exploration.md](docs/design-exploration.md) |
| A critical or vital area to model | [docs/formal.md](docs/formal.md) |
| Machines to write | [docs/machine-format.md](docs/machine-format.md) |
| A deterministic checker of your own | [docs/external-checkers.md](docs/external-checkers.md) |
| A question about any format, command, output line or exit code | [docs/formats.md](docs/formats.md), the contract |

The reference project, a small CRM on a real Postgres built with this method from the design up,
is in [examples/crm](examples/crm).

## For coding agents

The [skill](skills/machinery/SKILL.md) routes agents to [design exploration](skills/machinery/references/design.md),
[formal experiments](skills/machinery/references/formal.md) and [evidence and review](skills/machinery/references/evidence.md)
as needed. Installing the CLI alone leaves agent configuration unchanged.
The plugin also ships one prompt per role under
`agents/` (planner, modeler, builder, verifier, checker and an experimental delegate; see
[docs/roles.md](docs/roles.md)), and three hooks (`hooks/hooks.json`, see
[docs/hooks.md](docs/hooks.md)): the status when a session starts, the static check before
`git commit` and `git push`, and after a turn that changed files. Checks are commands, not prose;
the hooks only call them. Workers are briefed by pointer with `machinery brief <story>`.

## Exploring autonomous development

Start with [a tracker-free outcome](docs/outcomes.md). A builder can inspect the impact,
run experiments in any order and ask for a decision against the accepted base.

```
machinery outcome --base main
machinery run -- <your end-to-end command>
machinery outcome --base main --gate
```

Read [the rationale](docs/autonomy.md) and [the evaluation plan](docs/autonomy-evaluation.md).
An agent can choose its local experiments and group related obligations with
[`plan --group`](docs/pm.md#choose-the-unit-of-work). Each claim still needs evidence.
Use `make self` on a clean commit to exercise the CLI against its own design.

## Development

Use `make check` while editing, `make ci` on a clean commit and `make assurance` to
include the full suite and refresh the badges. See [CONTRIBUTING.md](CONTRIBUTING.md).

## License

Apache-2.0. See [LICENSE](LICENSE).
