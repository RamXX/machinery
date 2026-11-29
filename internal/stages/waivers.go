package stages

import (
	"fmt"
	"strings"

	"github.com/RamXX/machinery/v2/internal/design"
	"github.com/RamXX/machinery/v2/internal/project"
	"github.com/RamXX/machinery/v2/internal/report"
)

var waiverLine = strings.NewReplacer("\n", `\n`, "\r", `\r`)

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
			s.Errorf("stale waiver: %s %s", wv.Rule, wv.ID)
		}
	}
}
