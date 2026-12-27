---
name: machinery
description: Use for design, adoption, implementation or verification in a project with machinery.yaml, or when asked to use Machinery. Turn requirements into Modelith and XState designs, explore risk with TLA+/TLC or Alloy, and gate outcomes with real execution evidence.
---

# Machinery

Start with the caller's goal, a refusal, and the consequence of getting either wrong.
Before committing to a design, ask **which mistaken assumption would cost the most
to discover after implementation?** Choose the cheapest experiment that could refute it.
Spend more effort where harm, uncertainty or shared dependencies warrant it.

## Choose a path

- **New design or changed promise.** Read [Explore a design](references/design.md).
  Start a new project with `machinery init`. In a coordinated project record the change
  with `machinery intake new "<title>" --intent "..." --refuses "..."`. Establish
  the design before deriving stories or delivering implementation changes.
- **Existing code.** Inspect `machinery status` and `machinery assess` on a committed
  snapshot. Without a project file, use `machinery assess --config <external-yaml>`,
  then `machinery adopt --rehearse --config <external-yaml>`. Inspect the dry run
  `machinery adopt --paths '<area>/**'` before authorizing writes.
- **Bounded change within a promise.** Keep one working context. Capture the accepted
  base, protected interfaces and refusal cases. Preview `machinery outcome --base <base>`.
  Explore and test in any order. See [Evidence and review](references/evidence.md).
- **A story or team.** Follow the coordination section below. The tracker is optional
  for local outcomes. A changed commitment still needs its owner's decision.

## Match the design question to the tool

| Question | Choose |
|---|---|
| What exists, belongs to whom, and must remain true? | Modelith entities, relationships, actions, invariants and scenarios |
| What can happen next, including refusals, timeouts and retries? | XState v5 JSON machines. Enable `tools.xstate: true` for runtime conformance. |
| Can two callers interleave, events reorder or retries duplicate an effect? | TLA+ checked by TLC for ordering, concurrency or recovery |
| Can any allowed arrangement of records violate ownership or authorization? | Alloy for structure |
| Does a dependency actually honor an assumption? | An experiment at the real interface, including failure and durable state |
| Does a specialized rule require another analysis? | A registered external checker. Inspect `machinery checkers list`. |

Tools can complement one another. Start with `machinery lint` and `machinery gen`.
Inspect risk candidates and justify the tier. An empty diff can preview as routine. Critical and vital areas require matching
formal coverage for each question. Use [Model and challenge](references/formal.md)
for scaffolding, reachability, mutations, counterexamples, baseline and drift.
A vital property awaiting proof stays open even after tests and model checks pass.

## Construction and acceptance

Choose implementation, decomposition and test order. Use small experiments or
supplementary tests when they reveal more per token and project policy permits them.
Keep a reproducer that distinguishes the fault. Only admissible real-system observations
can discharge execution obligations. Never weaken a test, property, tier or baseline to pass.

Run `machinery check` for static checks including formal result freshness.
Run `machinery run -- <real suite>` at the candidate commit and `machinery verify`.
Use the original selection and intent with `machinery outcome --base <base> --gate`.
Respect required independent review. Compare parallel work with
`machinery overlap --base <base> --peer <checkout>`. Use `machinery landing --base <base>`
for the integrated revision, including formal reproduction where applicable.

Treat “not demonstrated” as blocking. Separate observed behavior, bounded model results,
unproven assumptions, deferred obligations and outstanding proofs in the report.
Never hand-edit tables, skeletons, traces or generated results.

## Coordinated work

Keep roles distinct in coordinated projects. Open only the applicable prompt in the
plugin's `agents/` directory. A consequential, critical or vital story needs a fresh
verifier. An autonomous builder cannot provide its own independent acceptance.

| Role and prompt | Responsibility |
|---|---|
| Planner, `machinery-pm.md` | Record intent, decide tiers, plan, stage and land. |
| Modeler, `machinery-modeler.md` | Author and challenge the design. Commit design changes separately. |
| Checker, `machinery-checker.md` | Challenge omissions, invented requirements and drift. Record the review without fixing the work. |
| Builder, `machinery-builder.md` | Implement the assigned outcome and demonstrate behavior in the worktree. |
| Verifier, `machinery-verifier.md` | Predict a disproof before reading the report. Observe independently. |
| Delegate, `machinery-delegate.md` | Experimental. Answer within the owner's policy or hold. |

Use `machinery intake status <id>` for missing design steps. Record design and backlog
reviews with `machinery review`. Inspect `machinery owed list` and preview
`machinery plan` or `machinery intake plan <id>`. Group related IDs with `--group`.
Obtain design approval before applying the intake plan with `--apply`. Review the
resulting backlog and inspect `machinery waves` before freezing.
Use `machinery brief <story>` with the appropriate role and respect the project's routing.

Check `machinery story <id>` and `machinery verify --story <id>`. The builder posts
`machinery proof --story <id> --post`. The verifier uses `machinery predict`, observes,
then records the verdict with `machinery accept` where justified. Check the integrated
revision before closing. Read `machinery learnings` and `machinery observations --file`
before planning further. Record decisions with `machinery decide` and owner questions
with `machinery ask`. Continue independent work while a decision is pending.

For command details run `machinery checks` or the command's `--help`. A finding names
the applicable section of `docs/formats.md` in the Machinery distribution.
