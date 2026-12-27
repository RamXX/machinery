open acceptance

-- Inputs are admissible receipts and well-formed, ordered review records.
-- Identity here is the actor string. The harness has to establish provenance.
fun eligible: set Candidate {
  {c: Candidate |
    c.status != Retired and c.decision = Accept and
    c.builder != c.predictor and c.predictor = c.decider and
    c.reviewed = c.current and some c.needed and
    c.needed in (c.observations & observedAt.(c.current.atRevision)).claim}
}

assert Separation { no c: eligible | c.decider = c.builder }
assert PredictionBinds { no c: eligible | c.decider != c.predictor }
assert ExactScope { no c: eligible | c.current != c.reviewed }
assert RejectBlocks { no c: eligible | c.decision = Reject }
assert Coverage {
  all c: eligible | some c.needed and
    (all o: c.needed | some r: c.observations | r.claim = o and r.observedAt = c.current.atRevision)
}
pred TwoClaims { some c: eligible | #c.needed = 2 }
pred MixedHistory { some c: eligible | some r: c.observations | r.observedAt != c.current.atRevision }
pred ChangedIntent { some c: Candidate - eligible |
  c.reviewed != c.current and c.reviewed.atRevision = c.current.atRevision }
