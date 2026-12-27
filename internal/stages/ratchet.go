package stages

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/RamXX/machinery/v2/internal/arch"
	"github.com/RamXX/machinery/v2/internal/baseline"
	"github.com/RamXX/machinery/v2/internal/design"
	"github.com/RamXX/machinery/v2/internal/evidence"
	"github.com/RamXX/machinery/v2/internal/formal"
	"github.com/RamXX/machinery/v2/internal/gitx"
	"github.com/RamXX/machinery/v2/internal/project"
	"github.com/RamXX/machinery/v2/internal/report"
	"github.com/RamXX/machinery/v2/internal/testpolicy"
)

func init() { Bind("ratchet", Ratchet) }

// baseInventory is what obligations.json at the base holds.
type baseInventory struct {
	Obligations []struct {
		ID string `json:"id"`
	} `json:"obligations"`
	Served []struct {
		ID string `json:"id"`
	} `json:"served"`
}

// Ratchet is stage ratchet (section 11.3): nothing established at the base
// ref may quietly stop being established.
func Ratchet(ctx *Context) *report.Stage {
	s := report.New("ratchet")
	if ctx.Base == "" {
		return s.NotDemonstrated("no base ref; run machinery check --base <ref>")
	}
	p, ref := ctx.P, ctx.Base
	raw, ok, err := gitx.Show(p.Root, ref, project.ConfigName)
	if err != nil {
		s.Errorf("cannot read %s at %s: %v", project.ConfigName, ref, err)
		return s
	}
	if !ok {
		// the project did not exist at the base: nothing was established there
		return s.NotApplicable("no " + project.ConfigName + " at " + ref + ": nothing was established there")
	}
	// the configuration at the base is its two files merged (section 2.1)
	bcfg, err := project.ParseWith(raw, project.Present(show(s, p.Root, ref, project.AdoptionName)))
	if err != nil {
		s.Errorf("cannot read %s at %s: %v", project.ConfigName, ref, err)
		return s
	}
	if data, ok := show(s, p.Root, ref, project.ExcusedName); ok { // section 2.2
		if bcfg.ExcusedFile, err = project.ParseExcused(data); err != nil {
			s.Errorf("cannot read %s at %s: %v", project.ExcusedName, ref, err)
			return s
		}
	}
	bp := &project.Project{Root: p.Root, Cfg: *bcfg}
	d := ctx.Design()

	var inv baseInventory
	var baseIDs map[string]bool
	if data, ok := show(s, p.Root, ref, strings.TrimSuffix(bcfg.Design.Gen, "/")+"/obligations.json"); ok {
		if err := json.Unmarshal(data, &inv); err != nil {
			s.Errorf("obligations.json at %s: %v", ref, err)
		} else {
			baseIDs = make(map[string]bool, len(inv.Obligations))
			for _, o := range inv.Obligations {
				baseIDs[o.ID] = true
			}
		}
	}
	var baseDesign design.Design
	if data, ok := show(s, p.Root, ref, bcfg.Design.Owed); ok {
		baseDesign.Owed, _ = design.ParseOwed(bcfg.Design.Owed, data)
	}
	baseOwed := baseDesign.OwedSet()
	baseAdopted := design.ProjectAdopted(bp, &baseDesign)
	adoptedSince := design.ProjectAdopted(p, d) && !baseAdopted
	if adoptedSince {
		s.Warnf("ratchet: adopted since %s: the owed list and the baselines were first recorded by adoption and are not compared", ref)
		baseIDs = nil // the pre-adoption inventory does not restrict unlinked waivers
	}

	// proven-to-owed, obligation-removed, demoted, retired
	nowOwed := d.OwedSet()
	for _, a := range inv.Served {
		_, wasOwed := baseOwed[a.ID]
		ratchetStatus(s, d, a.ID, wasOwed)
	}
	if !adoptedSince {
		if err := ratchetServed(s, d, bp, ref, baseOwed, nowOwed); err != nil {
			s.Errorf("ratchet: %v", err)
		}
	}
	for _, o := range inv.Obligations {
		_, wasOwed := baseOwed[o.ID]
		if ratchetStatus(s, d, o.ID, wasOwed) {
			continue
		}
		if !d.Known(o.ID) {
			s.Warnf("ratchet: obligation removed since %s: %s", ref, o.ID)
			continue
		}
		if !adoptedSince && !wasOwed {
			if e, owed := nowOwed[o.ID]; owed {
				added, ok, err := addedPlatforms(p.Root, e.Reason, bcfg, &p.Cfg) // section 10.4
				if err != nil {
					s.Errorf("%v", err)
					continue
				}
				if ok {
					s.Warnf("ratchet: %s was proven at %s and is owed now for a platform added since: %s", o.ID, ref, strings.Join(added, ", "))
					continue
				}
				s.Errorf("ratchet: %s was proven at %s and is owed now; remove the entry from the owed file (docs/formats.md section 11.1)", o.ID, ref)
			}
		}
	}

	// stage-disabled: a stage that applied at the base still applies
	for _, st := range stageKeys(bcfg) {
		if st.on && !stageOn(&p.Cfg, st.stage) {
			s.Errorf("ratchet: stage disabled: %s applied at %s and %s is gone now", st.stage, ref, st.key)
		}
	}

	// review-off: a review gate the base required is reported when it is off now
	for _, kind := range []string{"backlog", "design"} {
		if bcfg.ReviewOn(kind) && !p.Cfg.ReviewOn(kind) {
			s.Warnf("ratchet: review switched off: review.%s was required at %s and is off now", kind, ref)
		}
	}

	// rendering-off: a rendering the tool compared at the base (design.rendering, section 5.1)
	if bcfg.ToolRenders() && !p.Cfg.ToolRenders() {
		s.Warnf("ratchet: rendering switched off: design.rendering was %s at %s and is %s now", project.RenderingTool, ref, p.Cfg.Design.Rendering)
	}

	ratchetAdapter(s, bcfg, &p.Cfg)
	ratchetDeclares(s, bcfg, &p.Cfg)
	if err := ratchetExcused(s, bcfg, p, d); err != nil {
		s.Errorf("%v", err)
	}
	ratchetExempt(s, bcfg, &p.Cfg, d)
	ratchetPlatforms(s, bcfg, &p.Cfg, d)
	ratchetSettle(s, bcfg, &p.Cfg, d)

	// scope-narrowed
	nowScope := set(p.Cfg.Scope)
	for _, g := range bcfg.Scope {
		if !nowScope[g] {
			s.Errorf("ratchet: scope narrowed: %s", g)
		}
	}
	baseScope := set(bcfg.Scope)
	var widened []string // scope globs the base did not have
	for _, g := range p.Cfg.Scope {
		if !baseScope[g] {
			widened = append(widened, g)
		}
	}

	// tier-lowered and vital-weakened
	base := loadBaseRisk(s, bp, ref)
	var lowered []design.Lowering
	if rel := p.Cfg.Design.Risk; rel != "" {
		if now, err := p.Read(rel); err == nil {
			lowered = design.ParseLowered(now)
		}
	}
	subjects := map[string]string{}
	for _, ck := range bcfg.Checkers {
		if data, ok := show(s, p.Root, ref, ck.Evidence); ok {
			for _, o := range design.CheckerObligations(ck, data) {
				subjects[o.ID] = o.Subject
			}
		}
	}
	tiered := ratchetTiers(s, d, base, lowered, inv, subjects)
	ratchetDeclaration(s, d, base, ref)
	vital := ratchetVital(s, d, base, lowered, inv)

	// baseline-grew
	baseTests := baselineAt(s, bp, ref, testpolicy.BaselinePath(bp))
	entries := ratchetBaselines(s, p, bp, ref, widened, adoptedSince, baseTests)
	ratchetUnit(s, p, bp, ref)
	ratchetE2E(s, p, bp, ref, baseTests, baseAdopted)

	// spec-weakened
	entries += ratchetSpecs(s, p, bp, ref)
	ratchetWaivers(s, bcfg.Waivers, p.Cfg.Waivers, ref, baseIDs)

	s.Count(len(inv.Obligations), "obligations").Count(len(bcfg.Scope), "scope globs").
		Count(tiered, "tiered ids").Count(entries, "baseline entries")
	if vital > 0 {
		s.Count(vital, "vital areas")
	}
	return s
}

// ratchetWaivers compares merged waivers by rule and id (section 11.3).
func ratchetWaivers(s *report.Stage, base, now []project.Waiver, ref string, baseIDs map[string]bool) {
	type waiverKey struct{ rule, id string }
	had := make(map[waiverKey]bool, len(base))
	for _, w := range base {
		had[waiverKey{w.Rule, w.ID}] = true
	}
	prefix := fmt.Sprintf("ratchet: waiver added since %s: ", ref)
	for _, w := range now {
		if had[waiverKey{w.Rule, w.ID}] {
			continue
		}
		if w.Rule == project.RuleUnlinked && baseIDs != nil && !baseIDs[w.ID] {
			msg := fmt.Sprintf("ratchet: unlinked waiver for a new failure mode since %s: %s; link it or declare it with no_subject and a reason: only a failure mode the base already had may be waived", ref, w.ID)
			s.Errorf("%s", waiverLine.Replace(msg))
			continue
		}
		key := prefix + w.Rule + " " + w.ID
		s.Findings = append(s.Findings, report.Finding{
			Sev: report.Warn,
			Msg: waiverLine.Replace(key + " (" + w.Reason + ")"),
			Key: key,
		})
	}
}

// ratchetStatus reports an id of the base that has a status now (section
// 4.1): demoted to proposed is an error, retiring what was proven is
// reported. It returns true when the id has a status.
func ratchetStatus(s *report.Stage, d *design.Design, id string, wasOwed bool) bool {
	switch d.Status(id) {
	case design.Proposed:
		s.Errorf("ratchet: demoted to proposed: %s; proposed is for candidates, not a way out of an obligation", id)
	case design.Retired:
		if !wasOwed {
			s.Warnf("ratchet: retired: %s (%s)", id, strings.TrimSpace(d.StatusEntryOf(id).Reason))
		}
	default:
		return false
	}
	return true
}

type stageKey struct {
	stage, key string
	on         bool
}

// stageKeys lists, for the stages whose applicability is a config key, whether
// the key is present in a config.
func stageKeys(c *project.Config) []stageKey {
	return []stageKey{
		{"model", "design.models", len(c.Design.Models) > 0},
		{"machines", machinesKey(c), c.HasMachines()},
		{"failure-modes", failureModesKey(c), c.HasFailureModes()},
		{"risk", "design.risk", c.Design.Risk != ""},
		{"xref-contract", "contracts", len(c.Contracts) > 0},
		{"xstate", "tools.xstate", c.Tools.XState},
		{"checkers", "checkers", len(c.Checkers) > 0 || c.Design.Facts != ""},
		{"arch", "constraints", c.Constraints != nil},
		{"tests", "tests or trace.tests", c.Tests != nil || (c.Trace != nil && len(c.Trace.Tests) > 0)},
		{"trace", "trace", c.Trace != nil},
	}
}

// machinesKey names the key that makes stage machines apply.
func machinesKey(c *project.Config) string {
	if c.ImportedMachines() != nil {
		return "import.machines"
	}
	return "design.machines"
}

// failureModesKey names the key that makes stage failure-modes apply.
func failureModesKey(c *project.Config) string {
	if c.Design.FailureModes == "" && c.ImportedFailureModes() != nil {
		return "import.failure_modes"
	}
	return "design.failure_modes"
}

func stageOn(c *project.Config, stage string) bool {
	for _, st := range stageKeys(c) {
		if st.stage == stage {
			return st.on
		}
	}
	return false
}

// subjectFile returns the file a baseline subject names ("file", "file:
// marker", "file -> target", "file:Func").
func subjectFile(subject string) string {
	if i := strings.Index(subject, " -> "); i >= 0 {
		subject = subject[:i]
	}
	if i := strings.Index(subject, ":"); i >= 0 {
		subject = subject[:i]
	}
	return strings.TrimSpace(subject)
}

func set(xs []string) map[string]bool {
	m := map[string]bool{}
	for _, x := range xs {
		m[x] = true
	}
	return m
}

// show reads a file at the base ref. A git failure is an ERROR of the stage,
// so nothing it hides reads as "nothing was established" (section 10.1).
func show(s *report.Stage, root, ref, rel string) ([]byte, bool) {
	data, ok, err := gitx.Show(root, ref, rel)
	if err != nil {
		s.Errorf("cannot read %s at %s: %v", rel, ref, err)
		return nil, false
	}
	return data, ok
}

// baseRisk is the risk file at the base: its areas, its dismissals, and
// whether it stated that no area is tiered.
type baseRisk struct {
	areas    []design.Area
	notVital []design.Dismissal
	none     bool
}

// loadBaseRisk reads the risk file of the base; empty when it had none.
func loadBaseRisk(s *report.Stage, bp *project.Project, ref string) baseRisk {
	if bp.Cfg.Design.Risk == "" {
		return baseRisk{}
	}
	data, ok := show(s, bp.Root, ref, bp.Cfg.Design.Risk)
	if !ok {
		return baseRisk{}
	}
	areas, _, _ := design.ParseRisk(bp.Cfg.Design.Risk, data)
	_, none := design.ParseNone(data)
	return baseRisk{areas: areas, notVital: design.ParseNotVital(data), none: none}
}

// baseIDs lists the obligations and actions of the base, sorted.
func baseIDs(inv baseInventory) []string {
	var ids []string
	for _, o := range inv.Obligations {
		ids = append(ids, o.ID)
	}
	for _, a := range inv.Served {
		ids = append(ids, a.ID)
	}
	sort.Strings(ids)
	return ids
}

// ratchetTiers reports lowered tiers and returns how many ids had a tier above
// routine at the base.
func ratchetTiers(s *report.Stage, d *design.Design, base baseRisk, lowered []design.Lowering, inv baseInventory, subjects map[string]string) int {
	if len(base.areas) == 0 {
		return 0
	}
	tiered := 0
	for _, id := range baseIDs(inv) {
		old, _ := design.TierWithSubject(base.areas, id, subjects[id])
		if old == design.Routine {
			continue
		}
		tiered++
		if !d.Known(id) {
			continue
		}
		cur, _ := d.Tier(id)
		if design.TierRank(cur) >= design.TierRank(old) {
			continue
		}
		reason := ""
		for _, l := range lowered {
			if l.From == old && design.MatchAny(l.IDs, id) {
				reason = l.Reason
				break
			}
		}
		if reason != "" {
			s.Warnf("ratchet: tier lowered: %s %s -> %s (%s)", id, old, cur, strings.TrimSpace(reason))
		} else {
			s.Errorf("ratchet: tier lowered: %s %s -> %s; record it under lowered: in the risk file with a reason", id, old, cur)
		}
	}
	return tiered
}

// ratchetDeclaration is rule tiers-weakened (section 11.3): the base declared
// its tiers, by areas or by the statement that no area is tiered, and the
// project declares less now. Areas replaced by the statement are reported
// with its reason; the ids that lose a tier are rule tier-lowered's.
func ratchetDeclaration(s *report.Stage, d *design.Design, base baseRisk, ref string) {
	switch {
	case len(d.Areas) > 0:
	case len(base.areas) > 0 && d.HasNone:
		s.Warnf("ratchet: tiers weakened: %d area(s) declared at %s, and %s states now that no area is tiered (%s)", len(base.areas), ref, d.P.Cfg.Design.Risk, d.None)
	case len(base.areas) > 0:
		s.Errorf("ratchet: tiers weakened: %d area(s) declared at %s and no tier declaration now; declare the areas again, or state in the risk file that no area is tiered (none: \"<why>\")", len(base.areas), ref)
	case base.none && !d.HasNone:
		s.Errorf("ratchet: tiers weakened: the statement at %s that no area is tiered is gone and nothing replaces it; restore it, or declare the areas", ref)
	}
}

func baselineAt(s *report.Stage, p *project.Project, ref, rel string) []baseline.Entry {
	if rel != "" {
		if data, ok := show(s, p.Root, ref, rel); ok {
			entries, _ := baseline.Parse(rel, data)
			return entries
		}
	}
	return nil
}

// ratchetBaselines compares the arch and tests baselines with the base's and
// returns the number of entries looked at.
func ratchetBaselines(s *report.Stage, p, bp *project.Project, ref string, widened []string, adoptedSince bool, baseTests []baseline.Entry) int {
	n := 0
	for _, pair := range []struct {
		base []baseline.Entry
		now  string
	}{
		{baselineAt(s, bp, ref, arch.BaselinePath(bp)), arch.BaselinePath(p)},
		{baseTests, testpolicy.BaselinePath(p)},
	} {
		had := make(map[baseline.Entry]bool, len(pair.base))
		for _, e := range pair.base {
			had[e] = true
		}
		now, _ := baseline.Load(p, pair.now)
		for _, e := range now {
			n++
			if had[e] {
				continue
			}
			file := subjectFile(e.Subject)
			if adoptedSince {
				if _, present := show(s, p.Root, ref, file); present {
					continue
				}
			} else if project.Match(widened, file) && !project.Match(bp.Cfg.Scope, file) {
				continue
			}
			remedy := "remove the new baseline entry"
			if e.Rule == "unit-test" {
				remedy += ": the baseline holds the tests the project had at adoption; a new unit test goes under a path of tests.unit, or end to end under an e2e root"
			}
			s.Errorf("ratchet: baseline grew: %s %s; %s (docs/formats.md section 11.3)", e.Rule, e.Subject, remedy)
		}
	}
	return n
}

// ratchetSpecs warns about formal acceptances the base did not have and
// returns the number of acceptances looked at.
func ratchetSpecs(s *report.Stage, p, bp *project.Project, ref string) int {
	var raw []byte
	var rerr error = errors.New("missing")
	if data, ok := show(s, p.Root, ref, formal.BaselinePath(bp)); ok {
		raw, rerr = data, nil
	}
	base, err := formal.ParseBaseline(raw, rerr)
	if err != nil {
		s.Errorf("formal baseline at %s: %v", ref, err)
		return 0
	}
	now, err := formal.LoadBaseline(p)
	if err != nil {
		s.Errorf("%v", err)
		return 0
	}
	had := map[formal.Acceptance]bool{}
	for _, sb := range base.Specs {
		for _, a := range sb.Accepted {
			had[a] = true
		}
	}
	for _, a := range base.Removed {
		had[a] = true
	}
	n := 0
	names := make([]string, 0, len(now.Specs))
	for name := range now.Specs {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		for _, a := range now.Specs[name].Accepted {
			n++
			if !had[a] {
				s.Warnf("ratchet: weakened since %s: %s: %s (%s)", ref, name, a.Change, a.Reason)
			}
		}
	}
	for _, a := range now.Removed {
		n++
		if had[a] {
			continue
		}
		spec, change := removedSpec(a.Change)
		s.Warnf("ratchet: weakened since %s: %s: %s (%s)", ref, spec, change, a.Reason)
	}
	return n
}

// removedSpec splits "spec <name> removed" into the spec name and "spec removed".
func removedSpec(change string) (spec, what string) {
	if rest, ok := strings.CutPrefix(change, "spec "); ok {
		if name, ok := strings.CutSuffix(rest, " removed"); ok {
			return name, "spec removed"
		}
	}
	return "-", change
}

// ratchetAdapter is rule adapter-widened (section 11.3): the policy
// evidence.adapter lets adapter evidence prove more than at the base. The
// policies are compared by what they admit: for each tier and kind, the least
// granularity an adapter pass needs, or never. Ids of a critical or vital area
// that become provable are an error; every other widening is named.
func ratchetAdapter(s *report.Stage, base, now *project.Config) {
	bNeed, nNeed := admits(base), admits(now)
	changes := [][2]string{{never, project.GranularityFunction}, {never, project.GranularityFile}, {project.GranularityFunction, project.GranularityFile}}
	for _, tier := range []string{design.Routine, design.Consequential, design.Critical, design.Vital} {
		for _, c := range changes {
			var kinds []string
			for _, k := range project.AdapterKinds {
				if bNeed[[2]string{tier, k}] == c[0] && nNeed[[2]string{tier, k}] == c[1] {
					kinds = append(kinds, k)
				}
			}
			if len(kinds) == 0 {
				continue
			}
			what := fmt.Sprintf("ratchet: adapter widened: %s %s ids: %s -> %s", tier, strings.Join(kinds, ", "), c[0], c[1])
			if c[0] == never && (tier == design.Critical || tier == design.Vital) {
				s.Errorf("%s; an id of a critical or vital area needs a receipt its test emits after its own assertions", what)
			} else {
				s.Warnf("%s", what)
			}
		}
	}
	// claims: any lets one claimant prove an id several claim, for every tier
	// adapter evidence may prove an id of
	if base.AdapterClaimsAll() && !now.AdapterClaimsAll() {
		for _, tier := range []string{design.Routine, design.Consequential, design.Critical, design.Vital} {
			var kinds []string
			for _, k := range project.AdapterKinds {
				if nNeed[[2]string{tier, k}] != never {
					kinds = append(kinds, k)
				}
			}
			if len(kinds) == 0 {
				continue
			}
			what := fmt.Sprintf("ratchet: adapter widened: %s %s ids: claims all -> any", tier, strings.Join(kinds, ", "))
			if tier == design.Critical || tier == design.Vital {
				s.Errorf("%s; an id of a critical or vital area needs a receipt its test emits after its own assertions", what)
			} else {
				s.Warnf("%s", what)
			}
		}
	}
	// sources, as pairs of a package glob and a files glob
	had := map[[2]string]bool{}
	for _, e := range base.AdapterSources() {
		for _, f := range e.Maps() {
			had[[2]string{e.Package, f}] = true
		}
	}
	var pkgs []string
	added := map[string][]string{}
	for _, e := range now.AdapterSources() {
		for _, f := range e.Maps() {
			key := [2]string{e.Package, f}
			if had[key] {
				continue
			}
			had[key] = true
			if added[e.Package] == nil {
				pkgs = append(pkgs, e.Package)
			}
			added[e.Package] = append(added[e.Package], f)
		}
	}
	for _, p := range pkgs {
		s.Warnf("ratchet: adapter widened: evidence.adapter.sources: %s <- %s added", p, strings.Join(added[p], ", "))
	}
}

const never = "never"

// ratchetDeclares is rule adapter-widened for evidence.junit.declares (section
// 11.3): an entry in force at the base whose pattern is different now, or that
// is gone, may count fewer declared tests, so a partial run may pass. A glob
// the base did not have lets a file pass that no entry matched before.
func ratchetDeclares(s *report.Stage, base, now *project.Config) {
	nowBy := map[string]string{}
	for _, e := range testpolicy.Declares(now) {
		nowBy[e.Glob] = e.Pattern
	}
	baseHad := map[string]bool{}
	for _, e := range testpolicy.Declares(base) {
		baseHad[e.Glob] = true
		if pattern, ok := nowBy[e.Glob]; !ok || pattern != e.Pattern {
			s.Warnf("ratchet: adapter widened: evidence.junit.declares: %q changed", e.Glob)
		}
	}
	var added []string
	for glob := range nowBy {
		if !baseHad[glob] {
			added = append(added, glob)
		}
	}
	sort.Strings(added)
	for _, glob := range added {
		s.Warnf("ratchet: adapter widened: evidence.junit.declares: %q added", glob)
	}
}

// ratchetExcused is rule adapter-widened for evidence.adapter.excused
// (section 11.3): entries are compared as pairs of a tests glob and a
// functions pattern ("" for every function). An entry with a pair the base
// did not have is widened when the base had a pair of one of its tests
// globs, and added otherwise; it is an
// ERROR when its new pairs cover a claimant of an id of a critical or vital
// area, and a warn otherwise.
func ratchetExcused(s *report.Stage, base *project.Config, p *project.Project, d *design.Design) error {
	had, hadTests := map[[2]string]bool{}, map[string]bool{}
	for _, e := range base.AdapterExcused() {
		for _, pair := range excusedPairs(e) {
			had[pair], hadTests[pair[0]] = true, true
		}
	}
	var covered func(project.AdapterExcused) []string
	for _, e := range p.Cfg.AdapterExcused() {
		var added [][2]string
		old := false // the base excused some of the files of a tests glob of it
		for _, pair := range excusedPairs(e) {
			old = old || hadTests[pair[0]]
			if had[pair] {
				continue
			}
			had[pair] = true
			added = append(added, pair)
		}
		if len(added) == 0 {
			continue
		}
		what := "added"
		if old {
			what = "widened"
		}
		var texts []string
		for _, pair := range added {
			text := "tests " + pair[0]
			if pair[1] != "" {
				text += ", functions " + pair[1]
			}
			texts = append(texts, text)
		}
		msg := fmt.Sprintf("ratchet: adapter widened: %s %s: %s: %s", e.Key(), what, strings.Join(texts, "; "), e.Reason)
		if covered == nil {
			var err error
			if covered, err = evidence.CoveredIDs(p, d); err != nil {
				return err
			}
		}
		if id, tier, areas, ok := tieredCover(d, covered, added); ok {
			s.Errorf("%s; it covers a claimant of %s, in a %s area (%s)", msg, id, tier, strings.Join(areas, ", "))
		} else {
			s.Warnf("%s", msg)
		}
	}
	return nil
}

// ratchetExempt is rule exempt-widened (section 11.3): a glob of
// evidence.exempt the base did not have. It is widened when it takes the
// place of a glob of the base that is gone now and whose fixed prefix lies
// within its own, and added otherwise; an ERROR while the risk file has a
// critical or vital area, and a warn otherwise.
func ratchetExempt(s *report.Stage, base, now *project.Config, d *design.Design) {
	had, still := set(base.EvidenceExempt()), set(now.EvidenceExempt())
	var gone []string
	for _, g := range base.EvidenceExempt() {
		if !still[g] {
			gone = append(gone, g)
		}
	}
	areas := tieredAreas(d)
	for _, g := range now.EvidenceExempt() {
		if had[g] {
			continue
		}
		had[g] = true
		what := fmt.Sprintf("added: %q", g)
		for _, b := range gone {
			if strings.HasPrefix(project.GlobPrefix(b), project.GlobPrefix(g)) {
				what = fmt.Sprintf("widened: %q -> %q", b, g)
				break
			}
		}
		msg := "ratchet: evidence exempt " + what + ": a run stays valid across a change to the files it matches"
		if len(areas) > 0 {
			s.Errorf("%s; the risk file has a critical or vital area (%s)", msg, strings.Join(areas, ", "))
		} else {
			s.Warnf("%s", msg)
		}
	}
}

// tieredAreas returns the critical and vital areas of the risk file, in its
// order.
func tieredAreas(d *design.Design) []string {
	var areas []string
	for _, a := range d.Areas {
		if a.Tier == design.Critical || a.Tier == design.Vital {
			areas = append(areas, a.Name)
		}
	}
	return areas
}

// addedPlatforms returns the platforms of an owed reason of exactly the shape
// owed sync gives an id not on every platform (section 11.2), when
// evidence.platforms lists each of them now and listed none of them at the
// base, and its commit is one of this repository: the id lacks only platforms
// the base did not ask for (section 11.3). It reads the reason, not evidence.
func addedPlatforms(root, reason string, base, now *project.Config) ([]string, bool, error) {
	names, commit, ok := evidence.OwedPlatforms(reason)
	if !ok {
		return nil, false, nil
	}
	had, has := set(base.EvidencePlatforms()), set(now.EvidencePlatforms())
	for _, name := range names {
		if had[name] || !has[name] {
			return nil, false, nil
		}
	}
	if ok, err := gitx.Exists(root, commit); !ok || err != nil {
		return nil, false, err
	}
	return names, true, nil
}

// ratchetPlatforms is rule platform-removed (section 11.3): a platform the
// base listed in evidence.platforms that is not listed now; an ERROR while
// the risk file has a critical or vital area, and a warn otherwise.
func ratchetPlatforms(s *report.Stage, base, now *project.Config, d *design.Design) {
	has := set(now.EvidencePlatforms())
	areas := tieredAreas(d)
	for _, name := range base.EvidencePlatforms() {
		if has[name] {
			continue
		}
		msg := "ratchet: evidence platform removed: " + name + ": an id is now proven without being proven on it"
		if len(areas) > 0 {
			s.Errorf("%s; the risk file has a critical or vital area (%s)", msg, strings.Join(areas, ", "))
		} else {
			s.Warnf("%s", msg)
		}
	}
}

// ratchetSettle is rule settle-changed (section 11.3): evidence.settle lower
// than at the base, or set where the base had none, is a weakening: a warn,
// and an ERROR while the risk file has a critical or vital area and the change
// lowers what an id of such an area needs (the larger of the value and
// evidence.SettleFloor). Higher, or removed, warns that ids may be owed again.
func ratchetSettle(s *report.Stage, base, now *project.Config, d *design.Design) {
	old, cur := base.EvidenceSettle(), now.EvidenceSettle()
	if old == cur {
		return
	}
	// a missing key is a fail that stands: more than any number
	rank := func(n int) int {
		if n == 0 {
			return math.MaxInt
		}
		return n
	}
	name := func(n int) string {
		if n == 0 {
			return "unset"
		}
		return strconv.Itoa(n)
	}
	if rank(cur) > rank(old) {
		s.Warnf("ratchet: evidence settle raised: %s -> %s: ids may be owed again: more passing runs must follow a fail at a commit", name(old), name(cur))
		return
	}
	msg := fmt.Sprintf("ratchet: evidence settle weakened: %s -> %s: fewer passing runs outweigh a fail at a commit", name(old), name(cur))
	areas := tieredAreas(d)
	if len(areas) > 0 && max(rank(cur), evidence.SettleFloor) < max(rank(old), evidence.SettleFloor) {
		s.Errorf("%s; the risk file has a critical or vital area (%s)", msg, strings.Join(areas, ", "))
		return
	}
	s.Warnf("%s", msg)
}

// tieredCover returns the first id, sorted, of a critical or vital area a
// claimant of which the pairs cover.
func tieredCover(d *design.Design, covered func(project.AdapterExcused) []string, pairs [][2]string) (id, tier string, areas []string, ok bool) {
	ids := map[string]bool{}
	for _, pair := range pairs {
		e := project.AdapterExcused{Tests: []string{pair[0]}}
		if pair[1] != "" {
			e.Functions = []string{pair[1]}
		}
		for _, id := range covered(e) {
			ids[id] = true
		}
	}
	for _, id := range sortedIDs(ids) {
		if tier, areas := evidence.TierOf(d, id); tier == design.Critical || tier == design.Vital {
			return id, tier, areas, true
		}
	}
	return "", "", nil, false
}

func sortedIDs(m map[string]bool) []string {
	res := make([]string, 0, len(m))
	for k := range m {
		res = append(res, k)
	}
	sort.Strings(res)
	return res
}

// excusedPairs returns the pairs of an entry of evidence.adapter.excused.
func excusedPairs(e project.AdapterExcused) [][2]string {
	var res [][2]string
	for _, g := range e.Tests {
		if len(e.Functions) == 0 {
			res = append(res, [2]string{g, ""})
		}
		for _, f := range e.Functions {
			res = append(res, [2]string{g, f})
		}
	}
	return res
}

// admits returns, for each tier and kind an adapter pass may prove, the
// least granularity it needs: function, file or never (section 10.3).
func admits(c *project.Config) map[[2]string]string {
	kinds, tiers, min := c.AdapterPolicy()
	in := func(list []string, s string) bool {
		for _, v := range list {
			if v == s {
				return true
			}
		}
		return false
	}
	res := map[[2]string]string{}
	for _, tier := range []string{design.Routine, design.Consequential, design.Critical, design.Vital} {
		for _, k := range project.AdapterKinds {
			need := never
			if in(kinds, k) && in(tiers, tier) {
				need = project.GranularityFile
				if min.Default == project.GranularityFunction || min.By[k] == project.GranularityFunction || min.By[tier] == project.GranularityFunction {
					need = project.GranularityFunction
				}
			}
			res[[2]string{tier, k}] = need
		}
	}
	return res
}
