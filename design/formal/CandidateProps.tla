---- MODULE CandidateProps ----
EXTENDS Candidate

\* One instance is the old review scope as seen from the new head.
\* A pass counts only if the complete review and its evidence matched.
NoRevival == \A i \in Instances : fx[i]["retireScope"] > 0 => st[i] = "Retired"
ApprovalObserved == \A i \in Instances : st[i] = "Approved" => fx[i]["passGate"] > 0
RetirementPersists == [][\A i \in Instances : st[i] = "Retired" => st'[i] = "Retired"]_vars

ApprovedTwice == \E i \in Instances : st[i] = "Approved" /\ fx[i]["passGate"] = 2
RetiredBefore == \E i \in Instances : st[i] = "Retired" /\ fx[i]["passGate"] = 0
RetiredAfter == \E i \in Instances : st[i] = "Retired" /\ fx[i]["passGate"] > 0
====
