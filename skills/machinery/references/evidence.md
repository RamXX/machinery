# Evidence and independent review

## A local outcome

Keep the accepted base fixed. Include intent and any extra IDs consistently in
preview, submission, review and gate. Machinery infers a minimum from the diff.
Unknown impact can widen the selection. A narrow test run is feedback until
the required obligations have current evidence. An empty diff may preview as
routine. Selecting only an action supplies no execution obligation. For example,
explore CRM retry risk before editing with this selection.

```
machinery outcome --base HEAD --ids act:Deal.win,cx:deal-win:race,fm:deal-win-by-non-owner,inv:deal-owner-or-admin-writes
```

Recompute against the fixed, original base after editing. For a review to be used
at landing, use the inferred scope without extra IDs and the same intent. A review
expanded with `--ids` or `--all` cannot be reused if those selections differ.

```
machinery outcome --base <base>
machinery run -- <real end-to-end command>
machinery verify
machinery outcome --base <base> --gate
```

A test tags the IDs it checks and emits receipts **after** checking the outcome,
including any required effects. A passing process alone is insufficient.
Existing Go suites can use `machinery run --adapter go-test-json -- go test ./...`
when test names map to IDs. That adapter cannot prove transition cases. Adapter
evidence is ineligible by default for critical and vital IDs. Use native receipts
and the real dependencies for these claims.
For an existing report, inspect the `--help` output of `machinery run`.

## Specialized rules

Use `machinery checkers list` to inspect coverage, registration and evidence.
The project declares the checker and covered IDs. `machinery gen` writes the
projection. A trusted local registry supplies the executable. Inspect its inputs
and authority before running it. Use `machinery checkers run` to record evidence or
`machinery checkers run --compare` to challenge an existing report without replacing
it. A rule can add obligations. Exercise them on the system when required.
Describe which facts were supplied, observed or assumed. A pass covers the encoded
rules and inputs only.

## Independent challenge

For a required review, use the same arguments and clean revision across contexts.
The harness supplies each participant's identity, session and agent. Keep the
records outside the checkout. The builder runs the automated checks with
`machinery outcome --base <base> --record build --actor <builder>`.
An independent verifier predicts a disproof before reading the builder's report.

```
machinery outcome --base <base> --record predict --actor <verifier> --observation "<fault>" --expect "<expected>"
machinery outcome --base <base> --record accept --actor <verifier> --observed "<actual>"
```

Use `--record reject` for contrary evidence. Inspect revised tests for disabled
assertions and replay the previous test where compatible. Compare the state after
a refusal, even when the error code looks right. A controlled regression should
make the test fail for the intended reason.

The harness joins the build, prediction and verdict JSON lines in order and runs
`machinery outcome --base <base> --gate --review <file>`. Recheck at integration
with `machinery landing --base <base>`, supplying the matching review and intent
when required. Never manufacture a second identity to clear a gate. A changed
scope needs its own decision. Static checks detect stale files. Landing reproduces
formal results and runs the integrated suite.
