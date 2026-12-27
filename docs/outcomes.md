# One change, one evidence decision

A builder can start with a goal, its refusal cases and an accepted base. Machinery looks
at the actual diff and derives a minimum set of obligations. The builder can add scope,
choose tools, experiment and discard ideas. No tracker, planner or wave is required.

## Local work

Capture the base before work starts. In CI use the base supplied by the integration
system. Use the ticket desk from the [getting started guide](getting-started.md) for this
example. The extra ID keeps the invariant visible even before the first edit.

```sh
base=$(git rev-parse HEAD)
outcome() {
  machinery outcome --base "$base" --intent "Keep a closed ticket's resolution" \
    --ids inv:closed-has-resolution "$@"
}
outcome
```

Read the claims. A preview is a plan. Change the implementation as needed. Commit it,
then run the actual boundary test and ask for a verdict.

```sh
machinery run -- sh e2e/tickets_test.sh
outcome --gate
```

A routine change with current evidence can finish here locally. The standard landing
still runs on the integrated revision. A failed gate lists what remains. The JSON form
`outcome --gate --json` carries the same decision and exit status for automation.
Keep the original base even after rebases. If it stops being an ancestor, reconcile
with the integration system before selecting a new base.

## Independent challenge

For higher tiers, changed commitments or revisions to previous checks, the harness
collects three lines. If the report says `test revised`, inspect what the previous
test could catch. Where compatible, replay it against the new product in isolation.
An intended behavior change may require replacing an obsolete assertion.

Machinery flags edits to previously tagged tests, using the trace rules at the
accepted base. Pure line insertions confined to test paths can proceed under
the usual rules. Changing a product alongside its existing test requires review,
even if the old assertions are still visible. A newly inserted guard could skip
them. New files, test-only insertions and changes to helpers can still alter what
runs. Keep independent challenges for risky behavior.

When tests are flagged, landing also checks the review before running the suite.
Collect the three records using the inferred selection without extra IDs, then
use `machinery landing --base "$base" --intent "$intent" --review "$review"`
with the same intent and the assembled file. Omit the intent if none was set.
A missing review leaves the attempt count and any red marker unchanged.

The following commands belong to **two independent contexts** with the same outcome arguments, clean
commit and project. Each role receives its own actor, session and agent identity from
the harness. The builder runs the automatic checks before submitting.

```sh
outcome --record build --actor "$BUILDER" > "$ARTIFACTS/build.json"
```

The verifier starts from the original request and the product. Withhold the builder's
report until the verifier has recorded a prediction. The verifier chooses how to test
it and records what actually happened. For example, try a second close and compare the
stored resolution byte for byte. Check the durable state even if the refusal looks right.

```sh
outcome --record predict --actor "$VERIFIER" \
  --observation "A refused second close corrupts the resolution" \
  --expect "The stored bytes are unchanged" > "$ARTIFACTS/predict.json"
# Exercise the real system. Set VERDICT to accept or reject and OBSERVED to the result.
outcome --record "$VERDICT" --actor "$VERIFIER" \
  --observed "$OBSERVED" > "$ARTIFACTS/verdict.json"
```

The integration job assembles the three records in order and rechecks the evidence.

```sh
cat "$ARTIFACTS/build.json" "$ARTIFACTS/predict.json" "$ARTIFACTS/verdict.json" > "$ARTIFACTS/review.jsonl"
outcome --gate --review "$ARTIFACTS/review.jsonl"
```

Keep the artifact directory outside the checkout. Control who can publish each line.
These records identify the statements presented to Machinery. The harness owns their
provenance. An actor string alone cannot prove independence. A changed business promise
still needs its owner's authorization. The outcome gate has no ability to grant that
authorization or to close a backlog issue.

## When an outcome is too broad

An unknown implementation dependency, a build manifest or a changed contract can expand
the selection to every active ID. Check the reported path. Add genuine trace mappings
or formal dependencies when available. Do not narrow the base to evade a wider test run.
On projects carrying historical debt, keep the full landing and work through the existing
debt process if a selected obligation is still owed. See [the contract](formats.md#123-an-outcome-without-a-scheduler).

## Check concurrent work before integration

Two worktrees can change different files and still depend on the same invariant.
Compare their live changes against one common base, including uncommitted work.

```
machinery overlap --base main --peer ../other-checkout --json
```

A scheduler can let work marked `disjoint` continue in parallel. On `coordinate`,
read the shared paths, IDs, risk areas and unknowns. Resolve shared decisions with
the other builder and rerun the comparison as the work evolves. For example, two
edits touching the same shipping invariant through different handlers need agreement
on that behavior. Unrelated shipping and cancellation edits can proceed separately
when their mapped dependencies are disjoint. A missing mapping asks for investigation.
This comparison has no power to thaw a wave or carry a verdict across a merge.
