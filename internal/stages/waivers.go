package stages

import (
	"fmt"
	"sort"
	"strings"

	"github.com/RamXX/machinery/v2/internal/design"
	"github.com/RamXX/machinery/v2/internal/project"
	"github.com/RamXX/machinery/v2/internal/report"
)

var waiverLine = strings.NewReplacer("\n", `\n`, "\r", `\r`)

// FindingWaiver identifies the rule and subject of a waivable cross-reference error.
func FindingWaiver(f report.Finding) (project.Waiver, bool) {
	if f.Sev == report.Error {
		parts := strings.SplitN(f.Msg, ": ", 3)
		if len(parts) == 3 && project.WaivableRules[parts[0]] {
			return project.Waiver{Rule: parts[0], ID: parts[1]}, true
		}
	}
	return project.Waiver{}, false
}

// FoundWaivers lists the remaining waivable cross-reference errors for step 6.
func FoundWaivers(ctx *Context) []project.Waiver {
	seen := map[project.Waiver]bool{}
	var found []project.Waiver
	for _, s := range Run(ctx, []string{"xref-model-machine", "xref-contract", "xref-failure"}) {
		for _, f := range s.Findings {
			w, ok := FindingWaiver(f)
			if ok && w.Rule != project.RuleUnlinked && !seen[w] {
				seen[w] = true
				found = append(found, w)
			}
		}
	}
	sort.Slice(found, func(i, j int) bool {
		if found[i].Rule != found[j].Rule {
			return found[i].Rule < found[j].Rule
		}
		return found[i].ID < found[j].ID
	})
	return found
}

// UnlinkedWaivers lists unlinked failure modes without a waiver for step 6.
func UnlinkedWaivers(ctx *Context) []project.Waiver {
	have, missing := map[string]bool{}, map[string]bool{}
	for _, w := range waiversFor(ctx.P, project.RuleUnlinked).list {
		have[w.ID] = true
	}
	for _, row := range ctx.failureAccount().unlinked {
		id := "fm:" + row.mode.ID
		if project.FailureModeID.MatchString(row.mode.ID) && !have[id] {
			missing[id] = true
		}
	}
	var found []project.Waiver
	for _, id := range sortedSet(missing) {
		found = append(found, project.Waiver{Rule: project.RuleUnlinked, ID: id})
	}
	return found
}

// waivers applies the waivers of machinery.yaml (section 6.7) to the findings
// of the rules one stage owns.
type waivers struct {
	list []project.Waiver
	used []bool
}

// waiversFor returns the waivers that name one of the rules.
func waiversFor(p *project.Project, rules ...string) *waivers {
	own := map[string]bool{}
	for _, r := range rules {
		own[r] = true
	}
	w := &waivers{}
	for _, wv := range p.Cfg.Waivers {
		if own[wv.Rule] {
			w.list = append(w.list, wv)
		}
	}
	w.used = make([]bool, len(w.list))
	return w
}

// find reports a finding "<rule>: <subject>: <what>". A waiver naming the rule
// and the subject turns it into a warning that carries the reason.
func (w *waivers) find(s *report.Stage, rule, subject, format string, a ...any) {
	what := fmt.Sprintf(format, a...)
	if !w.waive(s, rule, subject, what) {
		s.Errorf("%s: %s: %s", rule, subject, what)
	}
}

// waive reports a matching waiver and marks it used.
func (w *waivers) waive(s *report.Stage, rule, subject, what string) bool {
	for i, wv := range w.list {
		if wv.Rule == rule && wv.ID == subject {
			w.used[i] = true
			msg := fmt.Sprintf("waived: %s: %s: %s (%s)", rule, subject, what, wv.Reason)
			if rule == project.RuleUnlinked {
				msg = waiverLine.Replace(msg)
			}
			s.Warnf("%s", msg)
			return true
		}
	}
	return false
}

// refuseUnlinked takes no effect for the waivers of rule unlinked in a project
// that machinery adopt did not bring in (section 6.7): each is an ERROR and none
// is stale. It reports whether the project is adopted.
func (w *waivers) refuseUnlinked(s *report.Stage, p *project.Project, d *design.Design) bool {
	if design.ProjectAdopted(p, d) {
		return true
	}
	for i, wv := range w.list {
		if wv.Rule == project.RuleUnlinked {
			w.used[i] = true
			s.Errorf("%s", waiverLine.Replace(fmt.Sprintf("%s: %s: this rule is for a project brought in by machinery adopt; link the row or declare it with no_subject and a reason", wv.Rule, wv.ID)))
		}
	}
	return false
}

// stale reports every waiver that matched no finding.
func (w *waivers) stale(s *report.Stage) {
	for i, wv := range w.list {
		if !w.used[i] {
			s.Errorf("stale waiver: %s %s; remove the entry from waivers (docs/formats.md section 6.7)", wv.Rule, wv.ID)
		}
	}
}
