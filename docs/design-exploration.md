# Explore a design before committing to an implementation

**What would be expensive to discover only after the code works?** Identify one
caller, one outcome and one way a successful response could hide a broken promise.
Choose a small experiment that could change the design. Use the answer to decide
which obligations to keep. Most changes need only a subset of the tools below.

## A worked question

An authorized user retries a request to win a deal. What if an administrator acts
at the same time? Agree first on what “once” means. The [CRM](../examples/crm/)
requires one success, one conflict, a single durable win and a single applied audit
entry. A product that returns the original successful response on a retry has
different response semantics even if the database ends up identical. Also check
what a user without authority can change or learn by retrying.

Run these blocks from a shell with Git, Go, Node, Java 21 and the tools installed
by `make tools PROFILES=formal,xstate && make build`. Set `MACHINERY_REPO` to
the absolute path of a full checkout. Export `MACHINERY_TOOLS` pointing to
the physical directory under `.bin/current` and add it and `.bin` to PATH. This walkthrough needs no database or tracker.

### Inspect the existing design

```sh
crm="$MACHINERY_REPO/examples/crm"
base=$(git -C "$crm" rev-parse HEAD)
machinery -C "$crm" lint
machinery -C "$crm" assess
machinery -C "$crm" vital candidates
```

Lint checks the [Modelith domain](../examples/crm/design/model/crm.modelith.yaml),
the [machine](../examples/crm/design/machines/Deal.machine.json) and their agreement
with the contract and failure modes. The real XState runtime compares the generated
table with the supported event cases. There are 21 transitions in two machines
and 18 event cases in the conformance check. The runtime comparison leaves
application guard logic, timers and invoked services to other checks.

Assessment reads the committed snapshot with the selected configuration. In the
reported output directory, inspect `stages/tiers.txt` for unassigned risks and
`stages/formal.txt` for unreachable states, deadlocks and whether Alloy found an
instance containing every entity. These preliminary checks can run before custom
properties exist. A candidate match is a lead. Inspect the action, harm and
surrounding context before changing a tier.

### Choose the question and try to break the premise

| What could go wrong? | Cheapest informative check in this example |
|---|---|
| Someone can reopen another person's deal | Explore who may reach which records in [Alloy](../examples/crm/design/formal/crm_props.als), then send an unauthorized request. |
| A failed or repeated win creates two audit entries | Split the read and write in [TLA+](../examples/crm/design/formal/deal-win.spec.yaml). Ask TLC to violate `WinAuditedOnce`. |
| The database lock is ineffective in the real transaction | Replay the counterexample on Postgres with the two requests held at the same boundary. |
| Only one customer sees an unexpected response | Check the API contract and the caller's observation. A new formal model may add little here. |

These questions are already represented in the [risk file](../examples/crm/design/risk.yaml)
and the existing specs. For a new question, use the [formal guide](formal.md) to
derive a skeleton and supply properties, assumptions, reach predicates, bounds and
mutations. Avoid duplicating a spec that already answers the question.

```sh
machinery -C "$crm" formal gen --check
machinery -C "$crm" formal check --verify --workers 2
machinery -C "$crm" outcome --base "$base" --ids act:Deal.win,cx:deal-win:race,fm:deal-win-by-non-owner,inv:deal-owner-or-admin-writes
```

The atomic model must satisfy its properties. The split model must yield the
[expected trace](../examples/crm/design/formal/traces/deal-win.race.trace.json).
The last command previews critical scope. An unchanged HEAD alone selects nothing,
and an action alone supplies no execution obligation. The explicit IDs expose
the risk before any code changes. Recompute from the actual diff against the
original base when the implementation is ready.

### Decide what remains to demonstrate

A passing bounded run cannot establish database isolation. The [replay test](../examples/crm/e2e/replay_test.go)
holds the row lock until both requests are waiting. It checks responses, durable
state, win rows and audit rows before recording whether the counterexample was
refuted. Run `make crm` from the repository root on a clean commit with Docker
and Chrome available. A missing caller or unrelated failure invalidates the experiment.

Record a new promise in the design. Retain a useful counterexample and its test.
An unresolved assumption belongs in the manifest. An owner decision changes the
requirement. Keep implementation choices free unless the evidence demands a constraint.
For independent acceptance see [outcomes](outcomes.md).

## Machinery's own design

The same technique protects [reviewed acceptance](../design/model/acceptance.modelith.yaml).
One candidate starts with current execution evidence. An independent review allows
approval. Rechecking is idempotent. Advancing to a new revision retires that scope
for the successor. The old checkout can still demonstrate the old decision.

- [XState](../design/machines/Candidate.machine.json) describes four transitions
  across Ready, Approved and Retired. [TLC](../design/formal/revision.spec.yaml)
  checks two instances and two callers in the strict run. Splitting review from
  application exposes [a late approval](../design/formal/traces/revision.late.trace.json).
  The [CLI replay](../e2e/testdata/script/outcome_late.txtar) uses two Git worktrees
  and tests the same review at both heads. This covers a revision change between
  commands. It gives no locking guarantee during an individual invocation.
- [Alloy](../design/formal/acceptance_props.als) explores builder, predictor and
  decider relationships, the reviewed scope and coverage by admissible observations
  at the current revision. Mutations permit self-review, a borrowed prediction,
  a different intent at the same revision, a rejection or stale observations.
  Identity provenance remains a harness assumption. The CLI checks the identities
  presented to it and cannot authenticate the humans or agents behind them.

Run `make self` for the focused checks. An expected refusal without independent
review is part of that experiment. For the branch, collect a real review against
the accepted base. The automated result alone cannot authorize the change.
