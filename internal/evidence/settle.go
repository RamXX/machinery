package evidence

import (
	"fmt"
	"strings"

	"github.com/RamXX/machinery/v2/internal/design"
	"github.com/RamXX/machinery/v2/internal/project"
	"github.com/RamXX/machinery/v2/internal/report"
)

// Settling is the state of an id that a run fails and that fewer runs pass
// after its last fail than evidence.settle asks (section 10.5): neither proven
// nor failed.
const Settling = "settling"

// SettleFloor is the least number of passing runs after a fail that outweigh
// it for an id of a critical or vital area, whatever evidence.settle says
// (section 10.5).
const SettleFloor = 3

// SettleRemedy follows the line of a settling id (section 10.5).
const SettleRemedy = "run its tests again at this commit through machinery run"

// Settle is a settling id: K passing runs after its last fail, of the N it
// needs.
type Settle struct{ K, N int }

// Text is "<k> of <n> passes since the last fail".
func (s Settle) Text() string { return fmt.Sprintf("%d of %d passes since the last fail", s.K, s.N) }

// Finding is the line verify and the story gate print for the id.
func (s Settle) Finding(id string) string {
	return fmt.Sprintf("settling: %s: %s: %s", id, s.Text(), SettleRemedy)
}

// Flips are the outcomes of the runs that fail or pass an inconsistent id,
// in ledger order, true for a fail (section 10.5).
type Flips []bool

// Text is "<f> failing and <p> passing run(s): <outcome>, ...".
func (fl Flips) Text() string {
	fails := 0
	words := make([]string, len(fl))
	for i, fail := range fl {
		words[i] = Pass
		if fail {
			fails++
			words[i] = Fail
		}
	}
	return fmt.Sprintf("%d failing and %d passing run(s): %s", fails, len(fl)-fails, strings.Join(words, ", "))
}

// runVerdict is what one run says of one id: it fails it or it passes it.
type runVerdict struct {
	File string
	Fail bool
}

// runVerdicts returns, for every obligation that some run fails or passes,
// those runs in ledger order (the order of their receipts files), each with
// what it says: a run fails an id when its receipts of the id, judged alone,
// fail it, and passes it when they prove it or leave it partial (section
// 10.5). A run with only skips of the id says nothing of it.
func runVerdicts(d *design.Design, recs []Receipt) map[string][]runVerdict {
	byID := map[string]map[string][]Receipt{}
	for _, r := range recs {
		if o := d.Obligation(r.ID); o == nil || o.Kind == "fv" {
			continue
		}
		if byID[r.ID] == nil {
			byID[r.ID] = map[string][]Receipt{}
		}
		byID[r.ID][r.File] = append(byID[r.ID][r.File], r)
	}
	expect := map[string]string{}
	for _, t := range d.Traces {
		expect[t.ID] = t.Expect
	}
	quiet := func(string, ...any) {}
	res := map[string][]runVerdict{}
	for id, files := range byID {
		o := d.Obligation(id)
		for _, file := range sortedKeys(files) {
			var st string
			if o.Kind == "cx" {
				st = judgeCX(id, expect[id], files[file], quiet)
			} else {
				st = judgeReceipts(*o, files[file], quiet)
			}
			switch st {
			case Failed:
				res[id] = append(res[id], runVerdict{File: file, Fail: true})
			case Proven, Partial:
				res[id] = append(res[id], runVerdict{File: file})
			}
		}
	}
	return res
}

// inconsistent returns the ids that one run fails and another passes, with
// the outcomes of the runs that fail or pass them (section 10.5).
func inconsistent(vs map[string][]runVerdict) map[string]Flips {
	res := map[string]Flips{}
	for id, runs := range vs {
		fails := 0
		fl := make(Flips, len(runs))
		for i, r := range runs {
			fl[i] = r.Fail
			if r.Fail {
				fails++
			}
		}
		if fails > 0 && fails < len(runs) {
			res[id] = fl
		}
	}
	return res
}

// settle applies evidence.settle (section 10.5). For an id that a run fails,
// the runs of each group, the platform of the run with evidence.platforms and
// one group without, are read in ledger order. When a group has a fail that
// no pass follows, nothing is dropped and the judgment fails the id.
// Otherwise the receipts of each group up to its last fail are dropped, and
// the id is settling when a group has fewer passes after its last fail than
// the id needs: evidence.settle, at least SettleFloor for an id of a critical
// or vital area. Without evidence.settle a fail stands: drop is nil.
func settle(p *project.Project, d *design.Design, runs []RunInfo, vs map[string][]runVerdict) (drop func(Receipt) bool, settling map[string]Settle) {
	n := p.Cfg.EvidenceSettle()
	if n == 0 {
		return nil, nil
	}
	group := map[string]string{} // receipts file -> its group
	if len(p.Cfg.EvidencePlatforms()) > 0 {
		for _, r := range runs {
			group[r.File] = platformOf(r)
		}
	}
	settling = map[string]Settle{}
	upTo := map[string]map[string]string{} // id -> group -> the file of its last fail
	for id, rvs := range vs {
		last, after := map[string]string{}, map[string]int{}
		for _, rv := range rvs {
			g := group[rv.File]
			if rv.Fail {
				last[g], after[g] = rv.File, 0
			} else if _, failed := last[g]; failed {
				after[g]++
			}
		}
		if len(last) == 0 {
			continue
		}
		need := n
		if tier, _ := TierOf(d, id); tier == design.Critical || tier == design.Vital {
			need = max(need, SettleFloor)
		}
		least, failed := need, false
		for g := range last {
			least = min(least, after[g])
			failed = failed || after[g] == 0
		}
		if failed {
			continue
		}
		upTo[id] = last
		if least < need {
			settling[id] = Settle{K: least, N: need}
		}
	}
	drop = func(r Receipt) bool {
		last, ok := upTo[r.ID][group[r.File]]
		return ok && r.File <= last
	}
	return drop, settling
}

// without returns the receipts drop does not take.
func without(recs []Receipt, drop func(Receipt) bool) []Receipt {
	var res []Receipt
	for _, r := range recs {
		if !drop(r) {
			res = append(res, r)
		}
	}
	return res
}

// Settling returns how many passes a settling id has after its last fail, of
// how many it needs (section 10.5).
func (e *Evaluation) Settling(id string) (Settle, bool) {
	s, ok := e.settling[id]
	return s, ok && e.states[id] == Settling
}

// SettlingFinding returns the line of a settling id, for every kind of id
// the story gate judges (section 15.6).
func (e *Evaluation) SettlingFinding(id string) (string, bool) {
	s, ok := e.Settling(id)
	if !ok {
		return "", false
	}
	return s.Finding(id), true
}

// SettlingIDs returns the settling ids, sorted.
func (e *Evaluation) SettlingIDs() []string {
	var res []string
	for _, id := range sortedKeys(e.settling) {
		if e.states[id] == Settling {
			res = append(res, id)
		}
	}
	return res
}

// InconsistentIDs returns the ids that one run used fails and another
// passes, sorted (section 10.5).
func (e *Evaluation) InconsistentIDs() []string { return sortedKeys(e.inconsistent) }

// inconsistentIDs is how many inconsistent ids verify names without
// --inconsistent (section 10.5).
const inconsistentIDs = 10

// InconsistentFindings returns the lines of the inconsistent ids (of only,
// when it is set): their count, then the first ten with the outcomes of their
// runs, then how many more there are; every one with all (section 10.5).
func (e *Evaluation) InconsistentFindings(only map[string]bool, all bool) []report.Finding {
	var ids []string
	for _, id := range e.InconsistentIDs() {
		if only == nil || only[id] {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	// the count sorts before the lines of the ids, the rest after them
	res := []report.Finding{{Sev: report.Warn, Key: "inconsistent: \x00",
		Msg: fmt.Sprintf("inconsistent: %d id(s) failed in some runs and passed in others", len(ids))}}
	for i, id := range ids {
		if !all && i >= inconsistentIDs {
			break
		}
		res = append(res, report.Finding{Sev: report.Warn, Msg: "inconsistent: " + id + ": " + e.inconsistent[id].Text()})
	}
	if left := len(ids) - inconsistentIDs; !all && left > 0 {
		res = append(res, report.Finding{Sev: report.Warn, Key: "inconsistent: \uffff",
			Msg: fmt.Sprintf("inconsistent: %d more id(s): machinery verify --inconsistent lists every one", left)})
	}
	return res
}
