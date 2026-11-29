package stages

import (
	"github.com/RamXX/machinery/v2/internal/backlog"
	"github.com/RamXX/machinery/v2/internal/pm"
	"github.com/RamXX/machinery/v2/internal/report"
)

func init() { Bind("intake", Intake) }

// Intake is stage intake (section 15.7): warnings about open intake items
// whose design changed without planned stories, about delivered ones still
// open, and one about the closed stories whose acceptance is void at HEAD
// (section 14). It reads the backlog once, and only when bd can run.
func Intake(ctx *Context) *report.Stage {
	s := report.New("intake")
	if ctx.P.Cfg.Backlog == nil {
		return s.NotApplicable("no backlog configured")
	}
	if ctx.NoBacklog != "" {
		return s.NotApplicable(ctx.NoBacklog)
	}
	c, err := backlog.New(ctx.P, "")
	if err != nil {
		return s.NotApplicable("bd not runnable")
	}
	issues, err := c.List()
	if err != nil {
		return s.NotApplicable("the backlog cannot be read")
	}
	open := pm.OpenIntakes(issues)
	voided, judged, err := pm.VoidedStories(ctx.P, issues)
	if err != nil {
		s.Errorf("%v", err)
		return s.Count(len(open), "intake items")
	}
	if len(open) == 0 && judged == 0 {
		return s.NotApplicable("no open intake item and no closed story accepted in the history of HEAD")
	}
	if len(open) > 0 {
		contract := pm.ContractOf(ctx.Design()).Hash
		for _, in := range open {
			for _, msg := range pm.IntakeFindings(in, contract, issues) {
				s.Warnf("%s", msg)
			}
		}
	}
	if len(voided) > 0 {
		s.Warnf("%s%s; machinery status --voided says what voids each", pm.VoidedPrefix, pm.VoidedSummary(voided))
	}
	return s.Count(len(open), "intake items").Count(judged, "closed stories")
}
