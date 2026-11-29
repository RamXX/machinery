package evidence

import (
	"fmt"

	"github.com/RamXX/machinery/v2/internal/design"
	"github.com/RamXX/machinery/v2/internal/project"
)

// RunMissing is the state of an id that a missing run holds back (section
// 10.2): the runs used would prove it, and fewer runs after the latest
// missing run pass it than it needs. Neither proven nor failed.
const RunMissing = "run missing"

// MissingRemedy follows the line of a run missing id (section 10.2).
const MissingRemedy = "run its tests again at this commit through machinery run"

// Hold is a run missing id: K passing runs after the latest missing run, of
// the N it needs.
type Hold struct{ K, N int }

// Text is "<k> of <n> passes since the last missing run".
func (h Hold) Text() string {
	return fmt.Sprintf("%d of %d passes since the last missing run", h.K, h.N)
}

// Finding is the line verify and the story gate print for the id.
func (h Hold) Finding(id string) string {
	return fmt.Sprintf("run missing: %s: %s: %s", id, h.Text(), MissingRemedy)
}

// missingRun is a ledger entry of this receipts directory, of a commit valid
// for the current one, whose file is gone or no longer matches what the
// entry bound (section 10.2).
type missingRun struct{ Rel, State string }

// LedgerLine returns the line that names the missing runs, and false when
// the ledger holds none (section 10.2).
func (e *Evaluation) LedgerLine() (string, bool) {
	if len(e.missing) == 0 {
		return "", false
	}
	return fmt.Sprintf("ledger: %d run(s) at a commit valid at HEAD have no receipts file that matches what machinery run recorded: %s; their verdicts are unknown, and a fail may have been removed",
		len(e.missing), NameList(e.missing)), true
}

// Held returns how many passes a run missing id has after the latest
// missing run, of how many it needs.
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

// holdBack applies the latest missing run that a complete run follows
// (section 10.2): the ledger records nothing of its ids, so every id the
// judgment proves, but an fv id, needs passing runs after it: 1 without
// evidence.settle, the trust a fresh clone gives its first run, and with it
// what a fail needs (at least SettleFloor in a critical or vital area).
// after is the receipts file of that missing run; vs the verdict of every
// run on every id.
func (e *Evaluation) holdBack(p *project.Project, d *design.Design, after string, vs map[string][]runVerdict) {
	e.holds = map[string]Hold{}
	if after == "" {
		return
	}
	settle := p.Cfg.EvidenceSettle()
	for i := range d.Obligations {
		o := &d.Obligations[i]
		if o.Kind == "fv" || e.states[o.ID] != Proven {
			continue
		}
		need := 1
		if settle > 0 {
			need = settle
			if tier, _ := TierOf(d, o.ID); tier == design.Critical || tier == design.Vital {
				need = max(need, SettleFloor)
			}
		}
		k := 0
		for _, rv := range vs[o.ID] {
			if !rv.Fail && rv.File > after {
				k++
			}
		}
		if k < need {
			e.states[o.ID] = RunMissing
			e.holds[o.ID] = Hold{K: k, N: need}
			delete(e.excusedOK, o.ID)
		}
	}
}
