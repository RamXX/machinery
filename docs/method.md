# The working method: from story to landed commit

A wave of stories goes from brief to landed commit through the same steps every time. Held only
by the prompts of the agent that drives the run, the sequence drifts; this page writes it down.
Each step names the role that takes it (`docs/roles.md`: the planner also lands) and the
machinery command that makes it mechanical where one exists. Where none exists, the table
"What the tool checks, what the method still asks" says so. The contract is `docs/formats.md`,
sections 10.4, 12, 13, 14 and 15.

Every command in a `sh` block runs, in order, in the test suite (`docs_method.txtar`): the ticket
desk of `docs/getting-started.md`, before its end-to-end test exists, with a throwaway `bd`
backlog. Its files are in `e2e/testdata/fixtures/starter/` of the machinery repository
(`MACHINERY_REPO` below is a checkout of it). One story is built in its own work tree, verified
from another, staged, landed and closed.

The walkthrough plays every role from one shell, each under its own actor name (`BEADS_ACTOR`)
and agent name (`MACHINERY_AGENT`). With no session recorded (`MACHINERY_SESSION`, which a
harness sets), the tool tells the roles apart by the actor name alone and only warns that it does
(`independence rests on the actor name`): a name is not a context. In a real run each role is a
context of its own, and the harness records its session.

## The sequence

| Step | Who | What | The command that holds it |
|---|---|---|---|
| 1. Dispatch | Planner | One story per builder, each in its own work tree, briefed by pointer. | `machinery waves`, `machinery waves --freeze` (waits for `machinery review backlog` by the checker), `machinery brief <story>` |
| 2. Build | Builder | Exercise the failure and success cases, prove the ids at one commit, post the proof. | `machinery check --base <base> --story <id>`, `machinery run`, `machinery verify --story <id>`, `machinery proof --story <id> --post` |
| 3. Verify | Verifier | Predict, read the proof, observe for itself, accept or reject. | `machinery predict`, `machinery accept`; the tier gate of `machinery story <id>` |
| 4. Verify again | Builder, verifier | Any commit after the acceptance is proven and verified again. | The acceptance is bound to its commit: `machinery story <id>` names the commit it is for |
| 5. Stage | Planner | Accepted branches go onto one staging branch. | None; step 4 holds what staging changes |
| 6. Prove where it ships | Planner | The suite runs on the platform the project releases on. | `evidence.platforms`, `MACHINERY_PLATFORM` on `machinery run` |
| 7. Land | Planner | One full run at the staged head, then a fast-forward of the base. | `machinery landing --base <base>`; its check is recorded for the commit, and `machinery status` reports it and a red branch |
| 8. Push and watch | Planner | The remote checks pass on the pushed commit. | None |
| 9. Close | Planner | The story closes naming the landed commit and its proof. | `machinery story <id>` passes at the landed head; `machinery accept --close` |
| 10. Clean | Planner | The wave thaws; work trees and branches go. | `machinery waves --thaw` |

## The project

The ticket desk, with its lifecycle a consequential area so that a verifier is required, and a
backlog. Nothing is proven yet: a run that tests nothing lets `owed sync` owe every obligation.

```sh
desk=$PWD
machinery init
cp -R "$MACHINERY_REPO/e2e/testdata/fixtures/starter/." .
rm e2e/tickets_test.sh
cat > machinery.yaml <<'EOF'
version: 2
design:
  models:
    - design/model/tickets.modelith.yaml
  machines: design/machines
  risk: design/risk.yaml
trace:
  code: ["bin/**"]
  tests: ["e2e/**"]
tests:
  e2e: ["e2e/**"]
  files: ["**/*_test.sh"]
commands:
  e2e: ["sh", "e2e/tickets_test.sh"]
backlog:
  tool: bd
waivers:
  - {rule: action-event, id: "act:Ticket.open", reason: "opening creates the ticket in its initial state"}
EOF
cat > design/risk.yaml <<'EOF'
version: 1
areas:
  - name: ticket-lifecycle
    tier: consequential
    why: "a closed ticket's resolution is the record support answers from"
    ids: ["tc:TICK-*", "inv:closed-has-resolution"]
EOF
machinery gen
git init -q -b main
git add -A
git commit -q -m "ticket desk, untested"
machinery run -- true
machinery owed sync
git add -A
git commit -q -m "owe what is unproven"
bd init --stealth --non-interactive -p desk > /dev/null 2>&1
```

## 1. Dispatch (planner)

The planner writes one story per unit of work: its ids, its scope and its acceptance criteria.
`machinery plan --apply` and `machinery intake plan --apply` write them from the design; here the
one story is written by hand. The checker reviews the backlog from another context, and the
freeze waits for that review. Each builder gets the brief and nothing else, in a work tree of its
own, on a branch named after the story.

```sh
export BEADS_ACTOR=planner
cat > story.txt <<'EOF'
Prove the ticket lifecycle on the running system.

machinery:ids tc:TICK-837662 tc:TICK-5c7bf0 tc:TICK-e15af4 tc:TICK-484ed2
machinery:ids inv:closed-has-resolution sc:agent-closes-and-reopens-a-ticket
machinery:scope e2e/**
EOF
bd create --id desk-1 --title "Prove the ticket lifecycle" -l machinery --body-file story.txt --acceptance "Every id is proven at the story's commit and machinery story desk-1 passes." --silent
rm story.txt
machinery waves
machinery review backlog --verdict approved --actor checker
machinery waves --freeze
machinery brief desk-1
git worktree add -q ../desk-1 -b desk-1
```

## 2. Build (builder)

In its work tree the builder writes the end-to-end test, commits, holds the change to its scope,
runs the suite through `machinery run`, prunes what the run proved (pruning changes only the owed
list, so the run stays valid at the new commit), verifies and posts the proof. The
proof block is computed from the evidence at the commit; the builder's own account of what it
did is a claim, and only the limits, learnings and observations it adds are its words.

```sh
cd ../desk-1
export BEADS_ACTOR=builder MACHINERY_AGENT=desk-1-builder
mkdir -p e2e
cp "$MACHINERY_REPO/e2e/testdata/fixtures/starter/e2e/tickets_test.sh" e2e/
git add -A
git commit -q -m "End-to-end test of the ticket lifecycle"
machinery check --base main --story desk-1
machinery run -- sh e2e/tickets_test.sh
machinery owed sync --prune-only
git add -A
git commit -q -m "Prune the owed list"
machinery verify --story desk-1
machinery proof --story desk-1 --post --limit "one ticket at a time: concurrent closes are not exercised"
```

## 3. Verify (verifier)

A fresh context that did not build the story, in a work tree of its own at the same commit. It
predicts before it reads the proof, reads it, makes its own observation (here the run and the
one case its prediction is about, driven by hand), and only then accepts or rejects. The tool
holds the order and the names; what the verifier read before it predicted, it cannot see.

```sh
git worktree add -q --detach ../desk-1-verify desk-1
cd ../desk-1-verify
export BEADS_ACTOR=verifier MACHINERY_AGENT=desk-1-verifier
machinery brief desk-1 --role verifier
machinery predict desk-1 --observation "a second close of a closed ticket" --expect "refused with TICKET_ALREADY_CLOSED, and the log keeps one resolution line"
bd show desk-1
tickets=$(mktemp -d)
TICKETS_DIR=$tickets bin/tickets open T9
TICKETS_DIR=$tickets bin/tickets close T9
! TICKETS_DIR=$tickets bin/tickets close T9 2> "$tickets/err"
grep TICKET_ALREADY_CLOSED "$tickets/err"
test "$(TICKETS_DIR=$tickets bin/tickets show T9)" = Closed
printf 'resolution\n' | cmp - "$tickets/T9.log"
machinery run -- sh e2e/tickets_test.sh
machinery verify --story desk-1
machinery accept desk-1 --verdict accept --observed "the second close returned TICKET_ALREADY_CLOSED and preserved both the closed state and the exact resolution record"
```

A rejection names what was expected, what was observed and the rule broken. The next pass gets a
stronger class of model or a new approach from the planner, not the same brief again.

## 4. Verify again after any later commit

An acceptance counts by the rule of evidence (`docs/formats.md` section 10.1): at the commit it was
made at, and at a later commit only when that commit descends from it and every path changed
since is exempt. Exempt are the tool's own files (the owed list, `design/adoption.yaml`,
`design/excused.yaml`, receipts files, property records) and the paths a glob of
`evidence.exempt` matches, never a test, the code, a design source, `machinery.yaml`, a build
manifest or a submodule pointer. Every other commit voids it: one that changes any path not
exempt, documentation included unless a glob exempts it, a merge that brings one in, and an
amend or a rebase, which makes a commit that does not descend from the accepted one.
`machinery story <id>` then fails with `acceptance is for <sha>, HEAD is <sha>` and says why: the
first such path, or that the accepted commit is not an ancestor of HEAD. The builder runs
the suite and posts a proof at the new head, and a fresh verifier predicts and accepts again. The
gate holds this; the method adds only that nobody lands around it.

## 5. Stage and 6. Prove where it ships (planner)

Accepted branches go onto one staging branch, here one story by fast-forward. When staging makes
a new commit (a rebase onto a base that moved, a merge of two stories), step 4 applies to every
story it carries. The staging work tree has no evidence of its own until the landing runs there.

```sh
export BEADS_ACTOR=planner
unset MACHINERY_AGENT
git worktree add -q ../desk-staging -b staging main
cd ../desk-staging
git merge -q --ff-only desk-1
```

A pass on the developer's machine says nothing about the platform the project releases on: a test
pinned to a number measured on one architecture fails on another. A project lists the platforms
it ships on, and an id is proven only when it is proven on each (`docs/formats.md` section 10.4):

```yaml
evidence:
  platforms: [darwin/arm64, linux/amd64]
```

The run on the other platform is made from this clone by a command that runs the tests there, a
container or another host, with the platform stated. Here the desk ships where it is built, so the
walkthrough has no such run:

```
MACHINERY_PLATFORM=linux/amd64 machinery run -- ./scripts/e2e-in-linux.sh
```

## 7. Land, 8. push and watch (planner)

One full run at the staged head: the check with the ratchet, the formal models when there are
any, the whole suite and `verify`. The check is recorded for the commit in this clone, and in an
adopted project `machinery status` names the nearest one (`check: passed at <sha>`). A failed
landing marks the branch red, and `machinery status` says so first. Then the base moves by
fast-forward, so the landed commit is the one that was verified.

```sh
machinery landing --base main
cd "$desk"
git merge -q --ff-only staging
```

The push and the remote checks come next. machinery has no command for either: a check that runs
in CI records nothing in this clone (`docs/formats.md` section 14), so the planner reads the
result of the remote run on the pushed commit before it closes anything.

## 9. Close and 10. clean (planner)

The story closes only when its gate passes at the landed head, and the close names that commit.
Where the evidence was made (the staging work tree) the gate is read again:

```sh
cd ../desk-staging
machinery story desk-1
bd close desk-1 --reason "landed at $(git rev-parse --short HEAD); proof and verdict for that commit; remote checks passed"
cd "$desk"
machinery waves --thaw
git worktree remove ../desk-1-verify
git worktree remove ../desk-1
git worktree remove ../desk-staging
git branch -q -d desk-1 staging
```

## What the tool checks, what the method still asks

| Step | The tool checks | The method still asks of the agents |
|---|---|---|
| 1. Dispatch | `waves` fails on a cycle, on competing writers, and on a story labelled `machinery` or of an intake that names no ids; it counts the other stories without ids, and warns on stories without acceptance criteria. `--freeze` waits for an approved backlog review that is not the freezer's own: it refuses one from the same session and agent, or from the same actor where no session or agent tells them apart, and only warns when the actor name alone does. `brief` prints the route, the agent name and the commands. | One builder per story, each in its own work tree, given the brief and nothing else; the class of model its `route:` line names, and a fallback class for a model that refuses security-sensitive work. |
| 2. Build | Stage `scope` holds the story to its paths; evidence counts only from `machinery run` at the commit, from a test that claims the id; `proof` prints from that evidence. | That a regression check detects its intended fault, using the old behavior or a controlled variant, and that the limits, learnings and observations are posted. A builder's report is a claim, not evidence. |
| 3. Verify | A prediction for the commit before the verdict, by another actor than the proof's, and refused from the builder's session and agent where both are recorded (with only actor names it warns); the tier gate. | That the verifier read nothing of the build before it predicted, and made its own observation. A rejection gets a stronger class or a new approach, not a repeat. |
| 4. Verify again | The acceptance counts only where its commit is HEAD, or an ancestor of HEAD from which every changed path is exempt (section 10.1); any other commit voids it. | Nothing more. |
| 5. Stage | Nothing: staging is git. | That the staged head carries only accepted stories, and step 4 for each one staging changed. |
| 6. Prove where it ships | With `evidence.platforms`, an id is proven only on every listed platform, and the story gate and `verify` say which platform lacks it. | That the platform a run states is where it ran: `MACHINERY_PLATFORM` is the caller's claim. |
| 7. Land | `landing` runs the whole sequence once, counts fix-forwards, records the check for the commit and marks the branch red when it fails; `accept --close` and a landing at another head refuse while it is red. | That the base moves by fast-forward to the commit that landed, and by nothing else. |
| 8. Push and watch | Nothing: a remote run leaves no record in this clone. | That the remote checks passed on the pushed commit before anything closes. |
| 9. Close | `story` passes only with every id proven at the commit and, where the tier asks for one, an acceptance that counts there; `accept --close` closes only then. | That a close by hand (`bd close`) follows a passing `story` at the landed head and names the commit. |
| 10. Clean | `waves --thaw` removes the wave file. | That work trees and branches go once the story is closed. |

Two rules hold across the steps. A count the driver reports comes from the output of a command run
for it (`machinery status`, the `checked:` line of a stage), not from memory. And a story closed
while the goal is not observed is a plan that was wrong: a new intake, not a reopened story.

## A change to a stored or shipped format

A format that is stored or shipped apart from the code that reads it (a configuration file, a
saved document, a message on the wire) meets readers of other versions: the version a rollback
returns to, and older and newer ones side by side while a release rolls out. A key that only the
new reader knows can make the file unloadable by the old one. The proof of such a change names
every reader version that may meet it and what each does with it (reads it, ignores the new part,
refuses it), and the verifier rejects a proof that does not. machinery has no rule that finds such
a format. A project that keeps one names it as a system (`systems` in `machinery.yaml`) and gives
it a failure mode, `subject: system:<name>`, with its required behavior, so the obligation is owed
and proven like any other (`docs/formats.md` sections 5.4 and 6.6).

## A measured bound

A correct change can make a hot path several times slower and pass every stage: no stage measures
time or memory. A project states a bound it cares about with what exists, and no new kind of
obligation:

- an invariant of the model that states the bound with its margin, for example "a checkout
  completes within 1.5 times the recorded baseline", so the bound is an id with a sentence behind
  it and is owed until proven;
- an end-to-end test that measures the path, compares it with a baseline the project commits, and
  emits the receipt for that invariant only after the comparison passed (`pkg/receipt` for a Go
  test), so a run that is too slow writes a `fail`, which stands unless `evidence.settle` lets that
  many later passing runs at the commit outweigh it (`docs/formats.md` section 10.5);
- `evidence.platforms`, so the bound is judged on the release platform, where it matters, and a
  pass on a fast laptop proves nothing there;
- margins, never exact numbers: a bound pinned to a figure measured on one machine fails on
  another and is then loosened until it means nothing.

What the tool does not do: it does not time anything, keep or update a baseline, see a trend
across commits, or tell a slow machine from a slow change. It reads the receipt; the measurement,
the baseline and the margin are the project's, and their review is the verifier's.
