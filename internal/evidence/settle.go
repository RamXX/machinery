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

// runVerdict is what one run says of one id: it fails it or it passes it,
// with the claimants that failed it, or that passed it (section 10.5).
type runVerdict struct {
	File   string
	Fail   bool
	Failed []string
	Passed map[string]bool
}

// claimantKey names the claimant a receipt is of: the test it names, its file
// resolved as the claim rule resolves it (section 10.2) and the name after
// "::"; as written when the file cannot be resolved.
func claimantKey(cl *claims, r Receipt) string {
	if r.Source == SourceAdapter {
		return claimantOf(r).String()
	}
	return testKey(cl, r.Test)
}

// testKey names the claimant of a test as a receipt writes it: its file
// resolved as the claim rule resolves it, and the name after "::".
func testKey(cl *claims, test string) string {
	file, name, has := strings.Cut(test, "::")
	if resolved := cl.fileOf(test); resolved != "" {
		file = resolved
	}
	if has {
		return file + "::" + name
	}
	return file
}

// runVerdicts returns, for every obligation that some run fails or passes,
// those runs in ledger order (the order of their receipts files), each with
// what it says: a run fails an id when its receipts of the id, judged alone,
// fail it, and passes it when they prove it or leave it partial (section
// 10.5). A run with only skips of the id says nothing of it.
func runVerdicts(d *design.Design, cl *claims, recs []Receipt) map[string][]runVerdict {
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
			rs := files[file]
			var st string
			if o.Kind == "cx" {
				st = judgeCX(id, expect[id], rs, quiet)
			} else {
				st = judgeReceipts(*o, rs, quiet)
			}
			rv := runVerdict{File: file, Passed: map[string]bool{}}
			for _, r := range rs {
				failing := r.Outcome == Fail || (o.Kind == "cx" && r.Replay != "" && (expect[id] == Undetermined || r.Replay != expect[id]))
				switch {
				case failing:
					rv.Failed = append(rv.Failed, claimantKey(cl, r))
				case r.Outcome == Pass:
					rv.Passed[claimantKey(cl, r)] = true
				}
			}
			switch st {
			case Failed:
				rv.Fail = true
				res[id] = append(res[id], rv)
			case Proven, Partial:
				res[id] = append(res[id], rv)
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
// one group without, are read in ledger order. A fail adds the claimants that
// failed to those the id owes and starts the count again; a passing run
// counts only when it passes every claimant the id owes, and once the count
// reaches what the id needs (evidence.settle, at least SettleFloor for an id
// of a critical or vital area) the id has settled and owes nothing. When a
// group ends owing with no run counted, nothing is dropped and the judgment
// fails the id. Otherwise the receipts of each group up to its last fail are
// dropped, and the id is settling while a group still owes, else outweighed.
// Without evidence.settle a fail stands: drop is nil.
func settle(p *project.Project, d *design.Design, runs []RunInfo, vs map[string][]runVerdict) (drop func(Receipt) bool, settling map[string]Settle, outweighed map[string]bool) {
	n := p.Cfg.EvidenceSettle()
	if n == 0 {
		return nil, nil, nil
	}
	group := map[string]string{} // receipts file -> its group
	if len(p.Cfg.EvidencePlatforms()) > 0 {
		for _, r := range runs {
			group[r.File] = platformOf(r)
		}
	}
	type count struct {
		owed    map[string]bool // the claimants that failed since the id last settled
		k       int
		pending bool
		last    string // the file of the last fail
	}
	settling, outweighed = map[string]Settle{}, map[string]bool{}
	upTo := map[string]map[string]string{} // id -> group -> the file of its last fail
	for id, rvs := range vs {
		need := n
		if tier, _ := TierOf(d, id); tier == design.Critical || tier == design.Vital {
			need = max(need, SettleFloor)
		}
		counts := map[string]*count{}
		for _, rv := range rvs {
			g := group[rv.File]
			c := counts[g]
			if c == nil {
				c = &count{owed: map[string]bool{}}
				counts[g] = c
			}
			if rv.Fail {
				for _, cl := range rv.Failed {
					c.owed[cl] = true
				}
				c.k, c.pending, c.last = 0, true, rv.File
				continue
			}
			if !c.pending || !covers(rv.Passed, c.owed) {
				continue
			}
			if c.k++; c.k >= need {
				c.pending, c.owed = false, map[string]bool{}
			}
		}
		last := map[string]string{}
		least, failed := need, false
		for g, c := range counts {
			if c.last == "" {
				continue
			}
			last[g] = c.last
			if c.pending {
				least = min(least, c.k)
				failed = failed || c.k == 0
			}
		}
		if len(last) == 0 || failed {
			continue
		}
		upTo[id] = last
		if least < need {
			settling[id] = Settle{K: least, N: need}
		} else {
			outweighed[id] = true
		}
	}
	drop = func(r Receipt) bool {
		last, ok := upTo[r.ID][group[r.File]]
		return ok && r.File <= last
	}
	return drop, settling, outweighed
}

// covers reports whether a run passed every claimant the id owes.
func covers(passed, owed map[string]bool) bool {
	for c := range owed {
		if !passed[c] {
			return false
		}
	}
	return true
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
