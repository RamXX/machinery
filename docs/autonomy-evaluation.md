# Evaluating autonomy in Machinery v2

[Design direction](autonomy.md) explains the tradeoffs. This record separates observations
on 2.5.1 (3c0b8936) from hypotheses about future models and workflows.

## Baseline observations

Run destructive examples only in disposable repositories. Use the real binary.

1. **Receipt integrity and observation quality.** Start the ticket desk as in the README.
   On a refused second close, overwrite the stored resolution with a blank line while
   preserving the refusal and exit code. Commit the fault. Old evidence was refused.
   A fresh default landing nevertheless reported six of six obligations proven. The test
   checked line count after the refusal. Checking the actual content failed on the faulty
   implementation and passed on the original. The example verifier predicted retention
   of the resolution but its manual commands checked the error code alone. Table mutations
   also survived on the original shell implementation, which does not load the generated
   tables. This is a separate limit of the probe. Check that a mutation reached the system
   before interpreting a result.
2. **Work decomposition.** Follow the method walkthrough up to dispatch. The six owed
   ticket IDs produced four stories and no edges with the default planner. The walkthrough
   deliberately uses one story. In a disposable CRM with all 60 generated obligations
   marked owed and a backlog configured, the printed plan had 36 stories, 26 routine
   and 10 critical. This synthetic count measures grouping, not cost or defect rates.
3. **Impact.** In a clone with history, change the CRM positive amount guard from greater
   than zero to greater than or equal to zero. Commit only the guard file. The affected
   list was empty and the targeted command skipped execution. The formal stage detected
   source drift for two specs. The release gate was not shown to pass. Use these known
   dependencies and widen selection on unmapped implementation changes.
4. **Vocabulary.** With no receipts in a fresh CRM, status printed 69 IDs proven and zero
   of 60 obligations proven. The first count included actions and meant committed without
   an entry in the debt file. The second described evidence. Give the counts distinct names.

## What has been exercised since the baseline

On a clean commit, `make self` reproduces the [acceptance models](design-exploration.md#machinerys-own-design)
and exercises the CLI failure modes, including uncertain impact,
grouping, checker comparison and review of changes to existing tests. A product change
paired with insertions that bypassed an assertion once passed with fresh receipts.
That case now requires independent review at both outcome and landing. See
[local assurance](assurance.md) for the broader verification run. These results
establish behavior on specific cases. Measuring model cost and defect rates across
projects remains open.

## Priorities and release criteria

| Order | Experiment | Observable success |
|---|---|---|
| P0 | Distinguish design commitment, execution evidence and open proofs | A reader cannot mistake absence from debt for a passing run. |
| P0 | Improve impact and report uncertainty | The guard change selects the relevant evidence. Unmapped implementation changes cannot silently skip testing. No-op diffs stay cheap. |
| P0 | Let agents group obligations by outcome | One ticket story can cover all six IDs. Preserve the full inventory, highest risk, external prerequisites and existing ownership. |
| P1 | Offer autonomous execution without mandatory orchestration | A single builder can iterate locally. Changes to promises remain visible and independent acceptance still applies where required. |
| P1 | Permit cost-effective supplementary tests | No isolated test earns end-to-end credit. Measure incremental defect detection per token. |
| P1 | Strengthen adversarial verification | Detect plausible false passes, inconclusive experiments and missing requirements. Retain discoveries as executable checks. |
| P2 | Scope coordination to known dependencies | Unrelated changes can proceed while dependent workers receive explicit invalidation. |
| P2 | Separate scheduling from verification | Different scheduling arrangements produce the same evidence verdict for identical inputs. |

## Experiment design

Compare three workflows on the same starting revisions and requirements. Run the current
v2 method, an autonomous builder with the same evidence requirements, and the project's
ordinary development tools. Include local changes, cross-cutting refactors, concurrency,
ambiguous requirements, migrations and evolving scope. Start with this CLI and its CRM,
then repeat on an independent project with a different stack before generalizing.

Use fresh contexts, the same model version and budget within each comparison, randomized
order and repeated attempts. Retain failures and timeouts. Have an evaluator prepare
held-out cases from the intent in advance, including known regressions, omissions and
wrong but plausible implementations. Keep the evaluator independent of the builder.
Run all solutions against those cases at the integrated revision. Count a defect once
even when several tests detect it.

Record task, revision, model, workflow, attempt, budget, input and output tokens, tool
time, elapsed time, handoffs, human interventions, retries, replans, requirements met,
regressions, defects detected and escaped by severity, and missing requirements discovered.
Compare distributions and tail failures by task class. Count total cost including failed
attempts per independently accepted outcome. Compare mandatory test-first work against
selective supplementary testing separately so its contribution is identifiable.

Reject a change that hides missing evidence or allows a known high-risk regression.
Promote a workflow only when measured cost falls without a material loss of reliability.
Set acceptable margins and sample size before the comparative run. Report uncertainty
when the sample is too small. A faster successful example alone cannot justify weakening
a gate.

## Reproducible tool comparison

Run `make -s compare` after installing the tools. Set `ROUNDS` to a positive integer
(default three). Each round rotates the order of three local commands in fresh
clones of the same ticket change. The change touches the suite that claims all six
obligations. All three run that suite once. The plain command measures a test run
alone. The autonomous path runs the test through Machinery, then gates the inferred
outcome. The coordinated path checks the project, runs the test through Machinery,
verifies the six story IDs, posts proof and runs the story gate. The story already
exists when measurement starts. Exclude installation, generation, checkout and
tracker setup. Include actual tracker operations during the measured commands.

The CSV reports round, workflow, exit code, wall seconds and combined stdout and
stderr bytes. Require the expected successful verdict and a clean checkout for
each path. Keep a failed row and stop on unexpected behavior. The comparison needs
Git, `bd`, a POSIX shell and `/usr/bin/time -p`. It runs only in disposable directories.
These numbers describe local process overhead for one routine task. They cannot
measure model cost, time spent understanding code or the probability of a defect.
Use the experiment design above to evaluate model behavior.

### First local measurement

Three rotations on macOS arm64 with the CLI at `026d2960` gave the following
results. Every command exited zero. Each Machinery path verified all six claims.

| Workflow | Wall seconds by round | Median seconds | Output bytes per round |
|---|---|---:|---:|
| Plain ticket test | 0.11, 0.10, 0.11 | 0.11 | 27 |
| Autonomous outcome | 0.38, 0.38, 0.38 | 0.38 | 882 |
| Coordinated story | 2.60, 2.64, 2.68 | 2.64 | 2,733 |

For this task, the autonomous route added 0.27 seconds to the median plain run and
saved 2.26 seconds relative to the coordinated route. A slow integration suite may
dominate both. The plain run made no evidence decision. A separate regression
(`outcome_scheduler.txtar`) compares the same outcome JSON before and after creating
and proving a real story. Both gates refuse stale evidence. This is a feasibility
check for the shorter route. Model choice and quality remain unmeasured.

## When the test changes with the product

In a disposable Python and SQLite store, a duplicate insert printed the expected
error and exited with code 3 but overwrote the first value. A real query after the
refusal detected the corruption. Replacing the value comparison with a count of
one let the same faulty implementation pass the routine outcome gate at `f388d97d`.
Running the original test against that implementation saw the replacement. It saw
the original value after the fix.

An independent verifier found a second false pass at `3731de71`. Replacing a
resolution with the wrong value and inserting conditional guards around the old
assertions retained every line. Both the outcome and the landing passed. Replaying
the original test detected the corruption. The regression in
`landing_revised_test.txtar` keeps this counterexample.

Both gates now ask for a second judgment when a previously tagged test loses
lines or is edited alongside a non-test path. The ticket regression in `outcome_revised_test.txtar` exercises the
same failure through the CLI. This tradeoff can escalate a harmless refactor.
Measure how often these reviews find a lost assertion and how often a replay of the
accepted test would suffice. This experiment is a small reproduction, not a trial
on an independently maintained application.

## Questions for the independent verifier

What behavior could satisfy every current assertion while violating the original promise?
Predict the distinguishing observation before reading the builder's report. Exercise the
real boundary and check durable state as well as the response. Try missing or duplicated
effects, corruption that preserves counts, threshold values, reordered events, interruption,
partial writes, retries and old readers. Use a control run. An unexecuted check or an
unrelated failure is inconclusive. Preserve the smallest useful regression, counterexample,
assumption or decision so the next agent can start with the accumulated knowledge.
