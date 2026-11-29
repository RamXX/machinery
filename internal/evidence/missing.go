package evidence

import (
	"fmt"
	"slices"

	"github.com/RamXX/machinery/v2/internal/design"
	"github.com/RamXX/machinery/v2/internal/project"
)

// RunMissing is the state of an id that a missing run holds back (section
// 10.2): the runs used would prove it, and some missing run has fewer runs
// after it that pass the id than it needs. Neither proven nor failed.
const RunMissing = "run missing"

// MissingRemedy follows the lines of a missing run and of a run missing id
// (section 10.2).
const MissingRemedy = "run its tests again at this commit through machinery run"

// Hold is a run missing id: K passing runs after a missing run, the fewest
// over the missing runs and their platforms, of the N it needs.
type Hold struct{ K, N int }

// Text is "<k> of <n> passes since the last missing run".
func (h Hold) Text() string {
	return fmt.Sprintf("%d of %d passes since the last missing run", h.K, h.N)
}

// Finding is the line verify and the story gate print for the id.
func (h Hold) Finding(id string) string {
	return fmt.Sprintf("run missing: %s: %s: %s", id, h.Text(), MissingRemedy)
}

// missingRun is an entry that names this receipts directory, of a commit
// valid for the current one, whose file is gone or no longer matches what the
// entry bound (section 10.2), with the platform the entry records ("" in an
// entry written before entries recorded it).
type missingRun struct {
	// Rel orders it among the runs; Show names it in a line: Rel, or the
	// name of the file alone for an entry of unknown place
	Rel, Show, State, Platform string
	Failed                     *map[string][]string // the ids each test failed; nil: not recorded
}

// failedBy returns, for a missing run that records what it failed, the tests
// that failed the id, and whether the run holds the id back: every id when it
// records nothing, else only an id a test failed in it (section 10.2).
func (m missingRun) failedBy(id string) (tests []string, holds bool) {
	if m.Failed == nil {
		return nil, true
	}
	for _, test := range sortedKeys(*m.Failed) {
		if slices.Contains((*m.Failed)[test], id) {
			tests = append(tests, test)
		}
	}
	return tests, len(tests) > 0
}

// LedgerLine returns the line that names the missing runs that are not
// outweighed, and false when none is left (section 10.2).
func (e *Evaluation) LedgerLine() (string, bool) {
	if len(e.missing) == 0 {
		return "", false
	}
	return fmt.Sprintf("ledger: %d run(s) at a commit valid at HEAD have no receipts file that matches what machinery run recorded: %s; their verdicts are unknown, and a fail may have been removed: %s",
		len(e.missing), NameList(e.missing), "run the tests again at this commit through machinery run"), true
}

// Held returns how many passes a run missing id has after a missing run, of
// how many it needs.
func (e *Evaluation) Held(id string) (Hold, bool) {
	h, ok := e.holds[id]
	return h, ok && e.states[id] == RunMissing
}

// HeldFinding returns the line of a run missing id, for every kind of id the
// story gate judges (section 15.6).
func (e *Evaluation) HeldFinding(id string) (string, bool) {
	h, ok := e.Held(id)
	if !ok {
		return "", false
	}
	return h.Finding(id), true
}

// RunMissingIDs returns the run missing ids, sorted.
func (e *Evaluation) RunMissingIDs() []string {
	var res []string
	for _, id := range sortedKeys(e.holds) {
		if e.states[id] == RunMissing {
			res = append(res, id)
		}
	}
	return res
}

// groupsOf returns the platforms a missing run holds back: with
// evidence.platforms the one its entry records, or every listed one when it
// records none; without, the one group every run is in.
func groupsOf(p *project.Project, m missingRun) []string {
	listed := p.Cfg.EvidencePlatforms()
	switch {
	case len(listed) == 0:
		return []string{""}
	case m.Platform == "":
		return listed
	}
	return []string{m.Platform}
}

// holdBack applies the missing runs (section 10.2). holding are those a
// complete run follows, nil while one is refused. The ledger records nothing
// of the ids of a run, so every id the judgment proves, but an fv id, needs
// passing runs after each of them on the platforms it holds back: 1 without
// evidence.settle, the trust a fresh clone gives its first run, and with it
// what a fail needs (at least SettleFloor in a critical or vital area). Any
// complete run that passes the id counts: a missing run names no claimant. A
// missing run that holds back no id is outweighed and leaves the ledger line;
// every other one stays in it.
func (e *Evaluation) holdBack(p *project.Project, d *design.Design, cl *claims, missing, holding []missingRun, vs map[string][]runVerdict) {
	e.holds = map[string]Hold{}
	holds := map[string]bool{} // the missing runs that hold back an id
	listed := len(p.Cfg.EvidencePlatforms()) > 0
	group := map[string]string{}
	for _, r := range e.Runs {
		if listed {
			group[r.File] = platformOf(r)
		}
	}
	settle := p.Cfg.EvidenceSettle()
	for i := range d.Obligations {
		o := &d.Obligations[i]
		if len(holding) == 0 || o.Kind == "fv" || e.states[o.ID] != Proven {
			continue
		}
		need := 1
		if settle > 0 {
			need = settle
			if tier, _ := TierOf(d, o.ID); tier == design.Critical || tier == design.Vital {
				need = max(need, SettleFloor)
			}
		}
		least := need
		for _, m := range holding {
			tests, held := m.failedBy(o.ID)
			if !held {
				continue
			}
			owed := map[string]bool{} // the tests that must pass the id again
			for _, t := range tests {
				owed[testKey(cl, t)] = true
			}
			for _, g := range groupsOf(p, m) {
				k := 0
				for _, rv := range vs[o.ID] {
					if !rv.Fail && rv.File > m.Rel && group[rv.File] == g && covers(rv.Passed, owed) {
						k++
					}
				}
				if k < need {
					holds[m.Rel] = true
					least = min(least, k)
				}
			}
		}
		if least < need {
			e.states[o.ID] = RunMissing
			e.holds[o.ID] = Hold{K: least, N: need}
			delete(e.excusedOK, o.ID)
		}
	}
	// the ledger line names what is not outweighed: every missing run while
	// one is refused, else those that hold back an id
	for _, m := range missing {
		if len(holding) < len(missing) || holds[m.Rel] {
			e.missing = append(e.missing, m.Show)
		}
	}
}
