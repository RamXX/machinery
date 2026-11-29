package stages

import (
	"github.com/RamXX/machinery/v2/internal/design"
	"github.com/RamXX/machinery/v2/internal/formal"
	"github.com/RamXX/machinery/v2/internal/report"
	"github.com/RamXX/machinery/v2/internal/tiers"
)

func init() { Bind("formal", Formal) }

// Formal is stage formal (section 16.9). It is pure: it runs no tool.
func Formal(ctx *Context) *report.Stage {
	d := ctx.Design()
	j, err := formal.Judge(d)
	if err != nil {
		s := report.New("formal")
		s.Errorf("%v", err)
		return s
	}
	if !j.Applicable {
		if s := untiered(d); s != nil {
			return s
		}
	}
	return j.Stage()
}

// untiered is stage formal with no manifest and no critical area, when the
// tier declaration decides it (section 16.9): a risk file that states that no
// area is tiered says so, and a project without design.risk is not
// demonstrated while the design has a tier candidate. nil leaves it to the
// judgement.
func untiered(d *design.Design) *report.Stage {
	s := report.New("formal")
	if d.HasNone {
		return s.NotApplicable(d.NoneLine())
	}
	if d.HasRisk {
		return nil
	}
	cands := tiers.Candidates(d)
	if len(cands) == 0 {
		return nil
	}
	s.Count(len(cands), "tier candidates")
	s.Warnf("%s", tiers.Finding(cands))
	return s.NotDemonstrated(tiers.Reason(len(cands)))
}
