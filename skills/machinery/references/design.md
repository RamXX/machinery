# Explore a design

Use this when a requirement changes the promise or you are unsure what to model.
Keep the exploration small enough to change direction. No separate report is required.

## Find the expensive mistake

Write one observable outcome and one way a superficially successful solution could
violate it. Identify the caller, protected resource, durable state and external effect.
Ask which choice needs an owner and which uncertainty an experiment can resolve.

For example, “a deal can be won once” might mean a single HTTP success, one database
transition, a single audit entry, or all three. With two callers, one success and one
conflict can coexist with two audit entries. Decide what must survive before choosing
a transaction strategy. Probe the actual storage boundary for guarantees the model assumes.

## Capture only what the decision needs

- Describe vocabulary, actors, permissions, actions, relationships, multiplicity,
  invariants and scenarios in a Modelith model under `design.models`. Give a rule a
  stable ID. Connect each new ID to the requirement and each promised outcome to an ID.
  Mark speculative IDs proposed in the status file until the owner commits to them.
- When history controls legality, use a machine under `design.machines`. Bind lifecycle
  states to the entity enum. Include explicit refusals, ignored events and reasons,
  failures of invoked actors and delayed transitions. Model externally visible effects.
  Cross-check actions against the API contract and declare failure modes for dependencies
  and abuse cases for tiered actions.
- Run `machinery lint`. The machine linter works on the supported XState v5 JSON subset.
  Enabling `tools.xstate: true` adds comparison with the installed XState runtime for
  initial state and event-case targets and actions. The application still has to
  demonstrate its real guards, timers, side effects and refusal behavior.
- Use `machinery gen` and inspect the resulting tables and obligations. After edits,
  `machinery gen --check` detects drift. In an existing project inspect
  `machinery assess` for the committed snapshot. It can run TLC sanity checks on machines and
  Alloy instance checks on domain models before bespoke properties exist.
  Read each section, including diagnostics and omissions.

## Calibrate risk

Look at the tiers report and `machinery vital candidates`. These are leads. Look
also for hidden authority, repeated effects, recovery decisions, irreversible harm
and shared assumptions missing from the vocabulary. If a candidate remains routine,
make sure you can explain why. A missing risk file with outstanding candidates can
block verification. Declaring no tiered areas requires a reason.

| Consequence | Decision |
|---|---|
| Reversible, local behavior | Routine execution evidence may suffice. |
| Requires judgment independent of the author | Consequential adds a fresh prediction and verdict. |
| A dangerous ordering or shape can escape realistic tests | Critical adds model checking and required trace replays. |
| Failure demands stronger assurance for a small core | Vital adds explicit properties, boundaries, assumptions and separate proof obligations. |

For critical and vital areas, list the IDs, why the risk matters and the questions
in the risk file. Follow [formal modeling](formal.md). A dependency outside the
model can require an [external check or runtime observation](evidence.md).
When the experiment contradicts the premise, revise the design before other work
depends on it. Keep a counterexample or decision that explains the change.
