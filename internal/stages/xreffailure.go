package stages

import (
	"fmt"
	"sort"
	"strings"

	"github.com/RamXX/machinery/v2/internal/design"
	"github.com/RamXX/machinery/v2/internal/project"
	"github.com/RamXX/machinery/v2/internal/report"
)

func init() { Bind("xref-failure", XrefFailure) }

var xrefFailureRules = []string{"subject-resolves", "invoke-failure-mode", "dependency-failure-mode", ruleTieredActionAbuse,
	ruleFailureState, ruleFailureEvent, project.RuleUnlinked}

// The subject rules that apply without a failure-mode file.
const (
	ruleTieredActionAbuse = "tiered-action-abuse"
	ruleFailureState      = "failure-state-mode"
	ruleFailureEvent      = "failure-event-mode"
)

// XrefFailure is stage xref-failure (section 6.6).
func XrefFailure(ctx *Context) *report.Stage {
	s := report.New("xref-failure")
	p := ctx.P
	d := ctx.Design()
	fstates, fevents := failureSubjects(d)
	if !d.HasFailureModes() {
		abuseWaivers := waiversFor(p, ruleTieredActionAbuse)
		tiered := tieredActionGaps(s, abuseWaivers, d, nil)
		if tiered == 0 && len(fstates) == 0 && len(fevents) == 0 {
			w := waiversFor(p, project.RuleUnlinked)
			w.refuseUnlinked(s, p, d)
			w.stale(s)
			return s.NotApplicable("no design.failure_modes configured")
		}
		if tiered > 0 {
			abuseWaivers.stale(s)
			s.Count(tiered, "tiered actions")
		}
		w := waiversFor(p, ruleFailureState, ruleFailureEvent, project.RuleUnlinked)
		w.refuseUnlinked(s, p, d)
		failureGaps(s, w, fstates, fevents, nil, func(_, what, when string) string {
			return "no failure mode names this " + what + "; configure design.failure_modes and declare what the system must do when it " + when
		})
		w.stale(s)
		return s.Count(len(fstates), "failure states").Count(len(fevents), "failure events")
	}
	w := waiversFor(p, xrefFailureRules...)
	adopted := w.refuseUnlinked(s, p, d)
	a := ctx.failureAccount()
	invokes, deps, named, abused := a.invokes, a.deps, a.named, a.abused
	for _, u := range a.unresolved {
		if u.system {
			// not a subject-resolves finding: no waiver covers an unknown system
			s.Errorf("unknown-system: %s: failure mode %s: %s; declare it under systems in machinery.yaml (no waiver covers an unknown system)",
				u.subject, u.fm, u.why)
			continue
		}
		w.find(s, "subject-resolves", u.subject, "failure mode %s: %s", u.fm, u.why)
	}
	for _, id := range sortedSet(invokes) {
		if !named[id] {
			w.find(s, "invoke-failure-mode", id, "%s", a.gap(p, d, id, "invoke", "declare what happens when it fails in "+d.FailureModeTarget()))
		}
	}
	for _, id := range sortedSet(deps) {
		if !named[id] {
			w.find(s, "dependency-failure-mode", id, "%s", a.gap(p, d, id, "dependency", "declare what happens when it fails in "+d.FailureModeTarget()))
		}
	}
	tiered := tieredActionGaps(s, w, d, abused)
	failureGaps(s, w, fstates, fevents, named, func(id, what, when string) string {
		return a.gap(p, d, id, what, "declare what the system must do when it "+when+" in "+d.FailureModeTarget())
	})
	unwaived, imported, noRequired := 0, false, 0
	for _, row := range a.unlinked {
		if adopted && w.waive(s, project.RuleUnlinked, "fm:"+row.mode.ID, row.mode.Failure) {
			continue
		}
		unwaived++
		imported = imported || row.mode.Imported
		if row.noRequired {
			noRequired++
		}
	}
	w.stale(s)
	s.Count(len(d.FailureModes), "failure modes")
	a.count(s, d.ImportsFM)
	s.Count(len(invokes), "invokes").Count(len(deps), "dependencies").Count(tiered, "tiered actions").
		Count(len(fstates), "failure states").Count(len(fevents), "failure events")
	if len(d.FailureModes) == 0 && len(invokes) == 0 && len(deps) == 0 && tiered == 0 && len(fstates) == 0 && len(fevents) == 0 && len(d.FMProblems) == 0 {
		s.NotDemonstrated("nothing to check")
	}
	switch {
	case unwaived > 0:
		// a row that names nothing and does not say why was not compared
		// with the design: one linked row among many is no pass
		todo := "give each a subject in " + d.FailureModeTarget()
		if imported {
			todo = "link each in " + linksTarget(p)
		}
		reason := fmt.Sprintf("%d of %d failure modes name no subject; %s or declare it there with no_subject and a reason",
			unwaived, len(d.FailureModes), todo)
		if noRequired > 0 {
			reason += fmt.Sprintf("; %d of them name a subject and no required value: add required to each", noRequired)
		}
		s.NotDemonstrated(reason)
	case len(d.FailureModes) > 0 && a.linked == 0:
		// every row is subject-less or waived: none was compared
		s.NotDemonstrated("no failure mode names a subject; link a failure mode to a subject (docs/formats.md section 6.6)")
	}
	return s
}

// tieredActionGaps checks abuse coverage and counts the actions it checked.
func tieredActionGaps(s *report.Stage, w *waivers, d *design.Design, abused map[string]bool) int {
	tiered := 0
	for _, sv := range d.Served {
		tier, areas := d.Tier(sv.ID)
		if tier == design.Routine {
			continue
		}
		tiered++
		if abused[sv.ID] {
			continue
		}
		var names []string
		for _, a := range areas {
			names = append(names, a.Name)
		}
		sort.Strings(names)
		w.find(s, ruleTieredActionAbuse, sv.ID,
			"%s action (area %s) has no failure mode of kind abuse; add one with subject %s or waive this rule for the action with a reason (docs/formats.md section 6.7)",
			tier, strings.Join(names, ", "), sv.ID)
	}
	return tiered
}

// linksTarget names where an imported row is linked or declared subject-less.
func linksTarget(p *project.Project) string {
	if im := p.Cfg.ImportedFailureModes(); im != nil && im.Links != "" {
		return im.Links
	}
	return "a links file (import.failure_modes.links)"
}

// failureSubjects returns the subject of every failure state
// (state:<machine id>.<path>) and of every failure event
// (event:<machine id>.<event>) of the machines.
func failureSubjects(d *design.Design) (states, events map[string]bool) {
	states, events = map[string]bool{}, map[string]bool{}
	for _, m := range d.Machines {
		for _, p := range m.FailureStates() {
			states["state:"+m.ID+"."+p] = true
		}
		for _, e := range m.FailureEvents() {
			events["event:"+m.ID+"."+e] = true
		}
	}
	return states, events
}

// failureGaps reports every failure state and failure event no failure mode
// names; say gives the message for the subject, what it is and when the
// failure happens.
func failureGaps(s *report.Stage, w *waivers, states, events, named map[string]bool, say func(id, what, when string) string) {
	for _, id := range sortedSet(states) {
		if !named[id] {
			w.find(s, ruleFailureState, id, "%s", say(id, "failure state", "is entered"))
		}
	}
	for _, id := range sortedSet(events) {
		if !named[id] {
			w.find(s, ruleFailureEvent, id, "%s", say(id, "failure event", "arrives"))
		}
	}
}

// gap is the message of a rule that asks for a failure mode of the subject
// id, a what: that none names it and what to do, or, when the failure modes
// that name it all name no required value, which they are and where to add
// it (section 6.6).
func (a *failureAccount) gap(p *project.Project, d *design.Design, id, what, todo string) string {
	rows := a.waiting[id]
	if len(rows) == 0 {
		return "no failure mode names this " + what + "; " + todo
	}
	var ids, files []string
	seen := map[string]bool{}
	for _, fm := range rows {
		ids = append(ids, fm.ID)
		file := d.FailureModeTarget()
		if fm.Imported {
			file = linksTarget(p)
		}
		if !seen[file] {
			seen[file] = true
			files = append(files, file)
		}
	}
	where := strings.Join(files, " and ")
	given := false // a required value is written and is none of the four
	var has []string
	for _, fm := range rows {
		if fm.Required != "" {
			given = true
			has = append(has, fmt.Sprintf("%s has %q", fm.ID, fm.Required))
		} else {
			has = append(has, fm.ID+" has none")
		}
	}
	switch {
	case len(ids) == 1 && !given:
		return fmt.Sprintf("failure mode %s names this %s and has no required value: add required to it in %s", ids[0], what, where)
	case len(ids) == 1:
		return fmt.Sprintf("failure mode %s names this %s and its required value %q is not one of %s: correct it in %s", ids[0], what, rows[0].Required, requiredWords, where)
	case !given:
		return fmt.Sprintf("failure modes %s name this %s and have no required value: add required to each in %s", strings.Join(ids, ", "), what, where)
	}
	return fmt.Sprintf("failure modes %s name this %s and none has a valid required value (%s): required is one of %s; set it in %s",
		strings.Join(ids, ", "), what, strings.Join(has, ", "), requiredWords, where)
}

// requiredWords are the required values of a failure mode, as stage
// failure-modes words them (section 5.4).
const requiredWords = "fail-closed, retry-bounded, surface or refuse"

// UnmodeledFailures returns the findings of failure-state-mode and
// failure-event-mode that no waiver covers, as waivers without a reason,
// sorted by rule and subject (section 17.2). It returns none while the
// failure-mode file has problems: what it names is then unknown.
func UnmodeledFailures(ctx *Context) []project.Waiver {
	d := ctx.Design()
	if len(d.FMProblems) > 0 {
		return nil
	}
	a := ctx.failureAccount()
	states, events, named := a.fstates, a.fevents, a.named
	waived := map[string]bool{}
	for _, wv := range ctx.P.Cfg.Waivers {
		waived[wv.Rule+" "+wv.ID] = true
	}
	var res []project.Waiver
	for _, g := range []struct {
		rule string
		ids  map[string]bool
	}{{ruleFailureEvent, events}, {ruleFailureState, states}} {
		for _, id := range sortedSet(g.ids) {
			if !named[id] && !waived[g.rule+" "+id] {
				res = append(res, project.Waiver{Rule: g.rule, ID: id})
			}
		}
	}
	return res
}

// unresolved says why a well-formed subject names nothing, or "".
// Malformed subjects are the failure-modes stage's finding.
func unresolved(d *design.Design, subject string, invokes, deps, fstates, fevents map[string]bool) string {
	kind, name, ok := strings.Cut(subject, ":")
	if !ok {
		return ""
	}
	switch kind {
	case "invoke":
		if invokes[subject] {
			return ""
		}
		mid, _, _ := strings.Cut(name, ".")
		if d.MachineByID(mid) == nil {
			return fmt.Sprintf("no machine has the id %s", mid)
		}
		return fmt.Sprintf("machine %s has no invoke with that src", mid)
	case "dependency":
		if !deps[subject] {
			return fmt.Sprintf("%s is not a configured dependency", name)
		}
	case "act":
		if !d.IsAct(subject) {
			return fmt.Sprintf("%s is not an action of the model", name)
		}
	case "entity":
		if e, _ := design.FindEntity(d.Models, name); e == nil {
			return fmt.Sprintf("%s is not an entity of the model", name)
		}
	case "state":
		if fstates[subject] {
			return ""
		}
		mid, path, _ := strings.Cut(name, ".")
		m := d.MachineByID(mid)
		switch {
		case m == nil:
			return fmt.Sprintf("no machine has the id %s", mid)
		case !m.Resolver.PathSet[path]:
			return fmt.Sprintf("machine %s has no state %s", mid, path)
		}
		return fmt.Sprintf("state %s of machine %s is not tagged failure", path, mid)
	case "event":
		if fevents[subject] {
			return ""
		}
		mid, ev, _ := strings.Cut(name, ".")
		m := d.MachineByID(mid)
		if m == nil {
			return fmt.Sprintf("no machine has the id %s", mid)
		}
		if _, refusal := m.RefusalEvents()[ev]; refusal {
			// a declared refusal: a failure mode may name it, none is asked for
			return ""
		}
		return fmt.Sprintf("%s is not in the _failure_events of machine %s (nor in its _refusal_events)", ev, mid)
	case "machine":
		// the machine as a whole, bound to the model or not
		if d.MachineByID(name) == nil {
			return fmt.Sprintf("no machine has the id %s", name)
		}
	}
	return ""
}

func sortedSet(m map[string]bool) []string {
	res := make([]string, 0, len(m))
	for k := range m {
		res = append(res, k)
	}
	sort.Strings(res)
	return res
}
