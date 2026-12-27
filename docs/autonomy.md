# More freedom to build, stronger evidence to land

This records the reasoning behind the work since 2.5.1. The [outcome workflow](outcomes.md),
[external checks](external-checkers.md) and [local assurance](assurance.md) are implemented
on main. The broader claims about model performance remain hypotheses. [The contract](formats.md) defines implemented behavior.
[The evaluation plan](autonomy-evaluation.md) gives the experiments and rollout criteria.

## What should a better model be free to do?

The owner observes that recent models make fewer straightforward coding mistakes. Hard
test-first sequencing and a test for every small unit can consume the context, time and
tokens that would have bought a real integration experiment. Treat that observation as a
hypothesis to test across different kinds of change. A model can also produce a large,
internally consistent implementation of the wrong requirement very quickly.

Keep the promises precise and let the agent find the path. A project should be able to
change builders, models, planners and issue trackers without changing the meaning of a
passing check. Optimize the cost of a correctly delivered outcome, including review,
retries, escapes and context lost at handoffs. Lines of code and number of stories closed
are poor substitutes.

V1 concentrated the plan in a generated build document. V2 derives individual obligations
from the design and binds observations to revisions. Keep that progress. The remaining
opportunity is to separate the granularity of a promise from the granularity of work.

## Three responsibilities

1. **Human ownership.** State the outcome, refusals, nonnegotiable promises and decisions
   reserved to the owner. Identify costly or irreversible failures. Record decisions so
   they survive handoffs. An agent may discover a contradiction and propose a correction.
   It cannot authorize a change in business meaning on the owner's behalf.
2. **Autonomous development.** Give the agent those commitments, links to relevant
   evidence, constraints on shared resources and a definition of done. Let it investigate,
   prototype, choose abstractions, order tests and implementation, group related work,
   delegate when useful and revise the plan. Keep an unresolved assumption visible.
3. **Independent acceptance.** A deterministic engine derives the obligations, checks
   evidence, tracks debt and regressions and evaluates the integrated revision. Where
   judgment matters, a fresh verifier tries to falsify the result. An orchestrator can
   schedule waves, assign models and manage worktrees. These are coordination services.
   A solitary builder and a large team should be held to the same behavioral contract.

## Where constraints earn their cost

| Keep | Why it helps an agent | Where to allow discretion |
|---|---|---|
| Stable IDs, cross-checks and explicit refusals | Recover the goal after context loss. Catch contradictory artifacts and overlooked events. | Generate the obligation inventory deterministically. Allow an agent to combine several IDs into one observable outcome. |
| Shared ownership and conflict checks | Prevent concurrent edits from invalidating another builder's premise. | Let a builder expand local scope after recomputing impact. Coordinate contested paths and contracts. |
| Recorded decisions, risk tiers and ratchets | Prevent policy invention and gradual weakening. | Separate proposed solutions from approved promises. Require review of changes to the latter. |
| Fresh verification where the risk warrants it | Break the builder's attachment to its own explanation. | Combine investigation, design and implementation locally. Keep independent judgment separate. |
| Evidence at the integrated revision and release platforms | Catch stale, partial and environment-specific results. | Run targeted checks during development. Keep the full landing gate. |
| Formal assumptions, reachability, mutations and replay | Make concurrency, structural constraints and counterexamples tractable. | Use a formal model for the question it can answer. State the bounds and link assumptions to real observations. |

An assignment should say what has to work, what must be refused, what is protected, who
else depends on it, and how to recognize completion. Commands and files in a brief are
useful pointers. The agent needs room to discover a better sequence. Route difficult
implementation to an appropriate model too. A role alone says little about difficulty.

## Design while learning

Distinguish three kinds of knowledge. A commitment such as "a won deal is final" must
survive a refactor. A hypothesis such as "a queue will simplify recovery" is open to
experiment. A discovery such as "the store retries after a timeout" can expose a missing
state or a broken assumption. Preserve the counterexample while resolving the issue.

Before publishing a revised design, compare it to the accepted base. A change in meaning,
a weaker test, a lower tier, a removed ID or a relaxed bound needs an explicit disposition.
A builder may propose such a change alongside evidence. The same builder cannot silently
authorize it. Recompute obligations and impact before accepting the result. A missing
requirement is especially dangerous because every derived check can agree on the omission.
Have an independent reader derive expectations from the original intent before seeing the
design, then reconcile differences.

## Risk and coordination are independent

| Behavioral risk | Local effect | Shared effect |
|---|---|---|
| Routine | One agent and automatic evidence | Coordinate consumers and check compatibility |
| Consequential | Fresh independent challenge | Also review shared promise changes |
| Critical | Model the risky property and replay counterexamples | Also coordinate assumptions across components |
| Vital | Track exact properties, core and assumptions, including open proofs | Also require explicit ownership of changes to shared guarantees |

A rounding rule can demand strong verification from one builder. A widespread rename
can need substantial coordination with little behavioral risk. Eventually freeze only the
contracts on which active work depends. Retain conservative freezes and revision validity
until the dependency information justifies narrower ones. Unknown impact calls for wider
verification. A design review and a test observation answer different questions about
freshness.

## Spend the test budget on information

Prefer a real boundary experiment when the uncertainty is about integration. Avoid a
mandatory red-green sequence for every edit. Demonstrate that a new regression check
distinguishes the faulty and corrected behavior, using a previous revision, a controlled
mutation or another independent observation. A failure caused by the wrong setup proves
nothing about the claim.

Use a small supplementary test, property search, differential check, simulation or
throwaway experiment when it searches more cases per token or isolates a hard question.
Examples include parsers, arithmetic boundaries and state transformations. Retain it if it
protects a distinct failure cheaply. Never let a double or an isolated test discharge a
real-system obligation. A bounded model result is evidence about that model. A test
observation is evidence about the exercised execution. Reserve claims of mathematical
proof for discharged properties. Make evidence strength, uncertainty and debt visible.

## Example assignment

For the reference CRM, make it possible for an authorized caller to win a qualified deal
with a positive amount exactly once. Protect existing clients, permissions and the audit
trail. Show the final state, a single win and the required audit records with concurrent
callers. Show a refusal at zero and the required behavior after a storage failure. Check
the concurrency model and replay the race. Escalate any change to the published behavior
or a weakened guarantee. The builder chooses the transaction strategy and how to investigate
it. A verifier predicts a disproof independently and executes it.

## Applying this to machinery

Start with the real CLI and throwaway repositories. Group tests by observable command
behavior. Check both the useful result and its refusal cases. Use the tool's own layer and
test checks, run the relevant scripts while iterating, then the full suite and reference
project before promoting a release. Keep the exploration reversible. Proposed changes to
established gates remain proposals until the contract and their regression tests change.
