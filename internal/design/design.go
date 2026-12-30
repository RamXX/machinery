package design

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/RamXX/machinery/v2/internal/machine"
	"github.com/RamXX/machinery/v2/internal/project"
)

// Obligation is an entry of obligations.json (section 7.1).
type Obligation struct {
	ID      string   `json:"id"`
	Kind    string   `json:"kind"`
	Source  string   `json:"source"`
	Title   string   `json:"title"`
	Effects []string `json:"-"`
	Subject string   `json:"-"` // checker subject, read from the evidence
	// HasEffects is true for tc ids: effects is then always written, even when empty.
	HasEffects bool `json:"-"`
}

// Served is an act id.
type Served struct {
	ID     string `json:"id"`
	Source string `json:"source"`
}

// TraceRef is what the inventory needs from a counterexample trace file.
type TraceRef struct {
	Version  int    `json:"version"`
	Tool     string `json:"tool"`
	Problem  string `json:"-"`
	Path     string
	ID       string `json:"id"`
	Spec     string `json:"spec"`
	Run      string `json:"run"`
	Violates string `json:"violates"`
	Expect   string `json:"expect"`
}

// Design is everything loaded from a project's design sources.
type Design struct {
	P *project.Project

	Models        []*Model
	ModelProblems []string

	Machines        []*machine.Machine
	MachineProblems []string

	FailureModes []FailureMode // native first, then the imported rows
	FMProblems   []string
	HasFM        bool // design.failure_modes is configured
	ImportsFM    bool // import.failure_modes is configured

	Areas        []Area
	RiskProblems []string
	HasRisk      bool
	NotVital     []Dismissal // dismissed candidates (section 23.3)
	// None is the reason the risk file gives when it states that no area is
	// tiered, and HasNone whether it states it in a valid form (section 23).
	None    string
	HasNone bool

	Owed         []OwedEntry
	OwedProblems []string

	HasStatus      bool // the status file exists (section 4.1)
	StatusList     StatusList
	StatusProblems []string

	Traces []TraceRef

	Obligations []Obligation // sorted by id
	Served      []Served     // sorted by id
	// Proofs are the proof obligations of the vital areas (section 23.2),
	// sorted by id. They are not obligations: nothing owes or proves them.
	Proofs     []Obligation
	Duplicates []string // ids declared more than once

	byID     map[string]*Obligation
	acts     map[string]bool // every declared action, whatever its status
	declared []string        // every declared id, sorted
	statuses map[string]StatusMark
	specs    map[string][]string
}

// Load reads every design source. It never fails: problems are kept per
// source for the stage that owns them.
func Load(p *project.Project) *Design {
	d := &Design{P: p}
	d.Models, d.ModelProblems = LoadModels(p)
	ms, probs, err := machine.Load(p)
	if err != nil {
		probs = append(probs, err.Error())
	}
	d.Machines, d.MachineProblems = ms, probs
	d.FailureModes, d.FMProblems, d.HasFM = LoadFailureModes(p)
	imported, probs, on := LoadImportedFailureModes(p, d.FailureModes)
	d.FailureModes = append(d.FailureModes, imported...)
	d.FMProblems = append(d.FMProblems, probs...)
	d.ImportsFM = on
	d.Areas, d.RiskProblems, d.HasRisk = LoadRisk(p)
	if d.HasRisk {
		if data, err := p.Read(p.Cfg.Design.Risk); err == nil {
			d.NotVital = ParseNotVital(data)
			d.None, d.HasNone = ParseNone(data)
		}
	}
	d.Owed, d.OwedProblems = LoadOwed(p)
	d.StatusList, d.StatusProblems, d.HasStatus = LoadStatus(p)
	d.Traces = loadTraces(d)
	d.inventory()
	return d
}

// ValidateAlloyTrace is supplied by the formal engine, which depends on design.
// An unvalidated trace remains an obligation but cannot grant replay credit.
var AlloyFindings func(*project.Project) map[string]TraceRef
var ValidateAlloyTrace func(*Design, TraceRef, []byte) error

func loadTraces(d *Design) []TraceRef {
	p := d.P
	files, _ := p.Glob([]string{strings.TrimSuffix(p.Cfg.Design.Formal, "/") + "/traces/*.trace.json"})
	var expected map[string]TraceRef
	if AlloyFindings != nil {
		expected = AlloyFindings(p)
	}
	var res []TraceRef
	for _, f := range files {
		data, err := p.Read(f)
		var t TraceRef
		if err != nil || json.Unmarshal(data, &t) != nil || t.ID == "" {
			continue
		}
		t.Path = f
		want, required := expected[f]
		if required || t.Tool == "alloy" || t.Version == 2 {
			err := fmt.Errorf("Alloy validation unavailable")
			if ValidateAlloyTrace != nil {
				err = ValidateAlloyTrace(d, t, data)
			}
			if err != nil {
				if required {
					t = want
				}
				t.Problem = fmt.Sprintf("%s: %v; regenerate with machinery formal check and review", f, err)
				t.Expect = "undetermined"
			}
		}
		delete(expected, f)
		res = append(res, t)
	}
	// An unreadable or absent file must never silently retire a finding.
	for _, t := range expected {
		t.Problem = t.Path + ": missing or unreadable Alloy trace; regenerate with machinery formal check and review"
		res = append(res, t)
	}
	sort.Slice(res, func(i, j int) bool { return res[i].Path < res[j].Path })
	return res
}

type checkerEvidence struct {
	Checker     string `json:"checker"`
	Obligations []struct {
		Name    string `json:"name"`
		Title   string `json:"title"`
		Subject string `json:"subject"`
	} `json:"obligations"`
}

// CheckerObligations reads the same subject links for the local and base
// inventories. Stage checkers validates the complete report separately.
func CheckerObligations(ck project.Checker, data []byte) []Obligation {
	var ev checkerEvidence
	if json.Unmarshal(data, &ev) != nil {
		return nil
	}
	var out []Obligation
	for _, o := range ev.Obligations {
		out = append(out, Obligation{ID: "ck:" + ck.ID + ":" + o.Name, Kind: "ck",
			Source: ck.Evidence, Title: o.Title, Subject: o.Subject})
	}
	return out
}

func (d *Design) inventory() {
	seen := map[string]bool{}
	add := func(o Obligation) {
		if seen[o.ID] {
			d.Duplicates = append(d.Duplicates, o.ID)
			return
		}
		seen[o.ID] = true
		d.Obligations = append(d.Obligations, o)
	}
	d.acts = map[string]bool{}
	for _, m := range d.Models {
		for _, inv := range m.Invariants {
			add(Obligation{ID: "inv:" + inv.ID, Kind: "inv", Source: m.Path, Title: Plain(inv.Statement)})
		}
		for _, e := range m.Entities {
			for _, inv := range e.Invariants {
				add(Obligation{ID: "inv:" + inv.ID, Kind: "inv", Source: m.Path, Title: Plain(inv.Statement)})
			}
			for _, a := range e.Actions {
				id := ActID(e.Name, a.Name)
				if d.acts[id] {
					d.Duplicates = append(d.Duplicates, id)
					continue
				}
				d.acts[id] = true
				d.Served = append(d.Served, Served{ID: id, Source: m.Path})
			}
		}
		for _, s := range m.Scenarios {
			add(Obligation{ID: "sc:" + Slug(s.Name), Kind: "sc", Source: m.Path, Title: s.Name})
		}
	}
	for _, m := range d.Machines {
		for _, c := range m.Table.Cases() {
			add(Obligation{ID: c.ID, Kind: "tc", Source: m.Path, Title: c.Title, Effects: c.Effects, HasEffects: true})
		}
	}
	for _, fm := range d.FailureModes {
		add(Obligation{ID: "fm:" + fm.ID, Kind: "fm", Source: fm.Source, Title: fm.Failure})
	}
	for _, a := range d.Areas {
		if Modeled(a.Tier) {
			add(Obligation{ID: "fv:" + a.Name, Kind: "fv", Source: d.P.Cfg.Design.Risk, Title: fmt.Sprintf("Formal model of %s: %s", a.Name, a.Why)})
		}
	}
	d.inventoryProofs()
	for _, t := range d.Traces {
		add(Obligation{ID: t.ID, Kind: "cx", Source: t.Path, Title: fmt.Sprintf("Replay %s (%s run %s)", t.Violates, t.Spec, t.Run)})
	}
	for _, ck := range d.P.Cfg.Checkers {
		data, err := d.P.Read(ck.Evidence)
		if err != nil {
			continue
		}
		for _, o := range CheckerObligations(ck, data) {
			add(o)
		}
	}
	sort.Slice(d.Obligations, func(i, j int) bool { return d.Obligations[i].ID < d.Obligations[j].ID })
	sort.Slice(d.Served, func(i, j int) bool { return d.Served[i].ID < d.Served[j].ID })
	sort.Strings(d.Duplicates)
	d.withholdStatuses()
	d.byID = map[string]*Obligation{}
	for i := range d.Obligations {
		d.byID[d.Obligations[i].ID] = &d.Obligations[i]
	}
}

// withholdStatuses reads the status of every declared id and keeps only the
// ids that yield an obligation in Obligations and Served (section 4.1).
func (d *Design) withholdStatuses() {
	d.declared = nil
	for _, s := range d.Served {
		d.declared = append(d.declared, s.ID)
	}
	for _, o := range d.Obligations {
		d.declared = append(d.declared, o.ID)
	}
	sort.Strings(d.declared)
	var problems []string
	d.statuses, problems = resolveStatus(d.P.Cfg.Design.Status, d.StatusList, d.declared)
	d.StatusProblems = append(d.StatusProblems, problems...)
	if len(d.statuses) == 0 {
		return
	}
	obls := d.Obligations[:0:0]
	for _, o := range d.Obligations {
		if d.statuses[o.ID].Status == "" {
			obls = append(obls, o)
		}
	}
	served := d.Served[:0:0]
	for _, s := range d.Served {
		if d.statuses[s.ID].Status == "" {
			served = append(served, s)
		}
	}
	d.Obligations, d.Served = obls, served
}

// NoneLine says that the risk file states that no area is tiered, and why:
// the reason stages risk and formal are not applicable (sections 16.9 and 23).
func (d *Design) NoneLine() string {
	return d.P.Cfg.Design.Risk + " states that no area is tiered: " + d.None
}

// ScenarioIDs maps the name of every model scenario to its sc id.
func (d *Design) ScenarioIDs() map[string]string {
	res := map[string]string{}
	for _, m := range d.Models {
		for _, s := range m.Scenarios {
			res[s.Name] = "sc:" + Slug(s.Name)
		}
	}
	return res
}

// HasFailureModes reports whether failure modes are configured, native or
// imported.
func (d *Design) HasFailureModes() bool { return d.HasFM || d.ImportsFM }

// FailureModeTarget names where a missing failure mode is declared: the
// native file, else the links file of the import (section 6.6).
func (d *Design) FailureModeTarget() string {
	if f := d.P.Cfg.Design.FailureModes; f != "" {
		return f
	}
	if im := d.P.Cfg.ImportedFailureModes(); im != nil && im.Links != "" {
		return im.Links
	}
	return "a links file (import.failure_modes.links)"
}

// Plain strips the backticks Modelith text uses around entity names.
func Plain(s string) string { return strings.ReplaceAll(s, "`", "") }

// Obligation returns the obligation with the id, or nil.
func (d *Design) Obligation(id string) *Obligation { return d.byID[id] }

// IsAct reports whether id is a model action, whatever its status.
func (d *Design) IsAct(id string) bool { return d.acts[id] }

// Known reports whether id is an obligation or an action that yields an
// obligation: a proposed or retired id is not known here (section 4.1).
func (d *Design) Known(id string) bool {
	return d.byID[id] != nil || (d.acts[id] && d.Status(id) == "")
}

// AllIDs lists every act and obligation id that yields an obligation, sorted.
func (d *Design) AllIDs() []string {
	var ids []string
	for _, s := range d.Served {
		ids = append(ids, s.ID)
	}
	for _, o := range d.Obligations {
		ids = append(ids, o.ID)
	}
	sort.Strings(ids)
	return ids
}

// Tier returns the tier of an id and the areas that give it.
//
// An fv or pf id has the tier of the area it names. A cx id has the highest
// tier among the areas its formal model covers.
func (d *Design) Tier(id string) (string, []Area) {
	var names []string
	switch {
	case strings.HasPrefix(id, "ck:"):
		if o := d.Obligation(id); o != nil {
			return TierWithSubject(d.Areas, id, o.Subject)
		}
	case strings.HasPrefix(id, "fv:"):
		names = []string{strings.TrimPrefix(id, "fv:")}
	case strings.HasPrefix(id, "pf:"):
		if parts := strings.SplitN(id, ":", 3); len(parts) == 3 {
			names = []string{parts[1]}
		}
	case strings.HasPrefix(id, "cx:"):
		if parts := strings.SplitN(id, ":", 3); len(parts) == 3 {
			names = d.specAreas()[parts[1]]
		}
	default:
		return TierOf(d.Areas, id)
	}
	// an area may also list the id itself
	tier, in := TierOf(d.Areas, id)
	for _, a := range d.Areas {
		for _, n := range names {
			if a.Name != n {
				continue
			}
			dup := false
			for _, have := range in {
				dup = dup || have.Name == a.Name
			}
			if !dup {
				in = append(in, a)
			}
			if TierRank(a.Tier) > TierRank(tier) {
				tier = a.Tier
			}
		}
	}
	return tier, in
}

// specAreas maps each formal spec to the risk areas its manifest lists.
func (d *Design) specAreas() map[string][]string {
	if d.specs != nil {
		return d.specs
	}
	d.specs = map[string][]string{}
	files, _ := d.P.Glob([]string{strings.TrimSuffix(d.P.Cfg.Design.Formal, "/") + "/*.spec.yaml"})
	for _, f := range files {
		data, err := d.P.Read(f)
		if err != nil {
			continue
		}
		var m struct {
			Spec  string   `yaml:"spec"`
			Areas []string `yaml:"areas"`
		}
		if yaml.Unmarshal(data, &m) == nil && m.Spec != "" {
			d.specs[m.Spec] = m.Areas
		}
	}
	return d.specs
}

// OwedSet returns the owed ids.
func (d *Design) OwedSet() map[string]OwedEntry {
	res := map[string]OwedEntry{}
	for _, e := range d.Owed {
		res[e.ID] = e
	}
	return res
}

// ProjectAdopted reports whether the project was brought in by machinery adopt
// (section 14): its configuration sets tests.baseline, or its owed list holds
// an entry adopt wrote.
func ProjectAdopted(p *project.Project, d *Design) bool {
	return Adopted(d.Owed) || (p.Cfg.Tests != nil && p.Cfg.Tests.Baseline != "")
}

// MachineByID returns the machine with the given machine id.
func (d *Design) MachineByID(id string) *machine.Machine {
	for _, m := range d.Machines {
		if m.ID == id {
			return m
		}
	}
	return nil
}

// LifecycleEntity returns the entity a machine is the lifecycle of, or "".
func (d *Design) LifecycleEntity(m *machine.Machine) string {
	if m.LifecycleOf != "" {
		return m.LifecycleOf
	}
	if m.Role == "operational" {
		return ""
	}
	if e, _ := FindEntity(d.Models, m.Base); e != nil {
		return e.Name
	}
	return ""
}

// MachineOfCase returns the machine that owns a tc id.
func (d *Design) MachineOfCase(id string) *machine.Machine {
	for _, m := range d.Machines {
		for _, c := range m.Table.Cases() {
			if c.ID == id {
				return m
			}
		}
	}
	return nil
}

// ContractFiles lists the design sources that make up the contract hash
// (section 15.4), sorted.
func (d *Design) ContractFiles() []string {
	c := d.P.Cfg
	set := map[string]bool{}
	for _, m := range c.Design.Models {
		set[m] = true
	}
	for _, m := range d.Machines {
		set[m.Path] = true
	}
	files := []string{c.Design.FailureModes, c.Design.Risk, c.Design.Status, c.Design.Facts, c.ImportedMachines().RegisterFile()}
	if im := c.ImportedFailureModes(); im != nil {
		files = append(files, im.File, im.Links)
	}
	for _, f := range files {
		if f != "" && d.P.Exists(f) {
			set[f] = true
		}
	}
	for _, ct := range c.Contracts {
		set[ct.Path] = true
	}
	for _, ck := range c.Checkers {
		set[ck.Evidence] = true
	}
	var res []string
	for f := range set {
		res = append(res, f)
	}
	sort.Strings(res)
	return res
}
