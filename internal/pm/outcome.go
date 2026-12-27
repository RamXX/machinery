package pm

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/RamXX/machinery/v2/internal/affected"
	"github.com/RamXX/machinery/v2/internal/design"
	"github.com/RamXX/machinery/v2/internal/evidence"
	"github.com/RamXX/machinery/v2/internal/formal"
	"github.com/RamXX/machinery/v2/internal/gitx"
	"github.com/RamXX/machinery/v2/internal/project"
	"github.com/RamXX/machinery/v2/internal/report"
)

// Outcome is an assessment of the change, independent of the work scheduler.
type Outcome struct {
	Version         int      `json:"version"`
	Base            string   `json:"base"`
	Commit          string   `json:"commit"`
	Scope           string   `json:"scope"`
	Intent          string   `json:"intent"`
	Dirty           bool     `json:"dirty"`
	Tier            string   `json:"tier"`
	ReviewRequired  bool     `json:"review_required"`
	FullReason      string   `json:"full_reason"`
	ContractChanges []string `json:"contract_changes"`
	RevisedTests    []string `json:"revised_tests"`
	Claims          []Claim  `json:"claims"`
	Verdict         string   `json:"verdict"`
	Findings        []string `json:"findings"`
	ids             []string
	selection       affected.Selection
}

type Claim struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	State string `json:"state"`
	Owed  bool   `json:"owed"`
}

// machinery:serves act:Candidate.advance
// ScopeOutcome does not read receipts. A verifier can predict from intent alone.
func ScopeOutcome(d *design.Design, base, intent string, requested []string) (*Outcome, error) {
	p := d.P
	head, err := gitx.Head(p.Root)
	if err != nil {
		return nil, err
	}
	if ok, err := gitx.IsAncestor(p.Root, base, head); err != nil {
		return nil, err
	} else if !ok {
		return nil, fmt.Errorf("outcome: base must be an ancestor of HEAD")
	}
	paths, err := evidence.CheckDirtyPaths(p)
	if err != nil {
		return nil, err
	}
	sel, err := affected.Compute(p, d, base)
	if err != nil {
		return nil, err
	}
	o := &Outcome{selection: sel, Version: 1, Commit: head, Base: base, Intent: intent, Dirty: len(paths) > 0, Verdict: "preview", FullReason: sel.Uncertain,
		ContractChanges: []string{}, RevisedTests: append([]string{}, sel.RevisedTests...),
		Claims: []Claim{}, Findings: []string{}}
	ids := setOf(requested)
	for _, id := range requested {
		if !d.Known(id) {
			return nil, fmt.Errorf("outcome: unknown or inactive id %s", id)
		}
	}
	affected.IncludeChecks(d, ids, nil)
	for _, path := range sel.Paths {
		contract := path == project.ConfigName || path == project.AdoptionName || path == project.ExcusedName ||
			p.Cfg.DesignSource(path) || strings.HasPrefix(path, formal.Dir(p)+"/")
		if contract {
			o.ContractChanges = append(o.ContractChanges, path)
		}
		if o.FullReason == "" && (contract || project.BuildManifest(path)) {
			o.FullReason = path
		}
	}
	if o.FullReason != "" {
		o.ids = d.AllIDs()
	} else {
		for _, id := range sel.IDs {
			ids[id] = true
		}
		for _, id := range sel.Actions {
			ids[id] = true
		}
		o.ids = sortedKeys(ids)
	}
	o.Tier, _ = evidence.HighestTier(d, o.ids)
	o.ReviewRequired = o.Tier != design.Routine || len(o.ContractChanges) > 0 || len(o.RevisedTests) > 0
	prefix, err := gitx.Prefix(p.Root)
	if err != nil {
		return nil, err
	}
	key, err := json.Marshal([]any{o.Version, prefix, base, head, ContractOf(d).Hash, intent, o.Tier, o.ids})
	if err != nil {
		return nil, err
	}
	o.Scope = fmt.Sprintf("%x", sha256.Sum256(key))
	return o, nil
}

// Assess fills the claim ledger and on request runs the shared evidence gates.
func (o *Outcome) Assess(d *design.Design, gate bool) ([]*report.Stage, error) {
	ev, err := evidence.Evaluate(d.P, d, false)
	if err != nil {
		return nil, err
	}
	if ev.Head != o.Commit {
		return nil, fmt.Errorf("outcome: HEAD moved during evaluation, retry")
	}
	owed := d.OwedSet()
	for _, id := range o.ids {
		state := ev.State(id)
		if d.IsAct(id) {
			state = "action"
		}
		_, debt := owed[id]
		o.Claims = append(o.Claims, Claim{id, IDTitle(d, id), state, debt})
	}
	if !gate {
		return nil, nil
	}
	s := report.New("outcome").Count(len(o.ids), "ids")
	if o.Dirty || ev.Dirty {
		s.Errorf("working tree has uncommitted changes")
	}
	if len(ObligationIDs(d, o.ids)) == 0 {
		s.Errorf("no obligation selected: supply --ids or change a mapped behavior")
	}
	if err := judgeRequirements(s, d, ev, o.ids, o.Tier); err != nil {
		return nil, err
	}
	return []*report.Stage{s, StoryVerify(d, ev, o.ids, false, false)}, nil
}
