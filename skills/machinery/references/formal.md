# Model and challenge a risky premise

Start with a failure that would change a design decision. Decide what is bounded,
which properties matter and what an experiment on the real system must establish.

| Risk question | Derive from | Add by hand |
|---|---|---|
| `ordering`, `concurrency`, `recovery` | TLA+ actions from a machine | Safety or temporal properties, fairness where needed, bounds and reach predicates |
| `structure` | Alloy signatures and relationships from Modelith | Authorization rules, assertions, scope and witness predicates |

If both matter, use both. Critical and vital areas need a matching spec for every
question. Do not treat a deferred formal obligation as a demonstrated pass.

## Build an experiment

Use a project with a committed design and the relevant areas declared. Install
Java and run `machinery formal tools` for the pinned jars. For example, given
a machine file named Order.machine.json and a shop model, scaffold new specs once.

```
machinery formal new order-payment --tool tla --machine Order --area order-payment
machinery formal new order-ownership --tool alloy --model design/model/shop.modelith.yaml --area order-ownership
machinery formal gen
```

Edit the manifests and property modules only. Include implementation paths whose
changes invalidate assumptions. Confirm that the skeleton captures the meaningful
state. Generated TLA+ branches abstract guards. Primitive domain attributes may
require explicit modeling in Alloy. A generated skeleton alone cannot state the
property the caller cares about.

For example, check that no two callers can create two payment effects. Reach a
paid state. Allow a second charge in a mutation and require the property to catch
it. Split the atomic read and write in a separate run. If this is an intentional
challenge to assumption A1, declare `expect: finding` and name A1. Preserve the
violated property and trace. Investigate unexpected failures before changing the spec.

Run `machinery formal check` to execute TLC and Alloy and record results.
Inspect every run, reach predicate, assumption and mutation. An incomplete run
gives no verdict. Run `machinery formal baseline` for new models, then
`machinery check`. Commit the sources, generated skeletons, results, baseline
and traces together. Reproduce with `machinery formal check --verify`.

## Close the gap to the running system

Map each `cx:` trace to a concrete test. Verify the case IDs, actors, order and
expected violation. Drive the same schedule on real dependencies. Assert durable
state and effects. Record whether the trace was reproduced or refuted. A setup
error, timeout or unrelated failure establishes neither. Track unsupported
assumptions explicitly. For vital areas, distinguish pending machine-checked
proofs from evidence provided by models and tests.

When drift is reported, inspect `machinery formal sync <spec>` and the touched
sources. Classify the change with evidence. A possible implementation bug needs
investigation. Escalate a weakened property, fairness condition or bound for a
decision before accepting a changed baseline.
