package cli

import (
	"fmt"

	"github.com/RamXX/machinery/v2/internal/affected"
	"github.com/RamXX/machinery/v2/internal/backlog"
	"github.com/RamXX/machinery/v2/internal/evidence"
	"github.com/RamXX/machinery/v2/internal/pm"
	"github.com/RamXX/machinery/v2/internal/report"
	"github.com/RamXX/machinery/v2/internal/stages"
)

func init() {
	Register(&Command{Name: "verify", Summary: "Join the obligations to the evidence at this commit.", Run: runVerify})
}

func runVerify(e *Env, args []string) int {
	fs := e.Flags("verify")
	allowDirty := fs.Bool("allow-dirty", false, "use evidence from a dirty tree")
	targeted := fs.Bool("affected", false, "report unproven only for the ids a change touches")
	base := fs.String("base", "", "git ref for --affected")
	story := fs.String("story", "", "judge only the ids of a backlog story")
	partly := fs.Bool("partly", false, "name every claimant without a pass of a partly run id, and the tests whose subtests differ between runs")
	inconsistent := fs.Bool("inconsistent", false, "name every id that one run fails and another passes, not only the first ten")
	if !e.Parse(fs, args) {
		return 2
	}
	if fs.NArg() > 0 {
		return e.Usage("machinery verify takes no arguments")
	}
	if *targeted != (*base != "") {
		return e.Usage("--affected and --base go together: machinery verify --affected --base <ref>")
	}
	if *targeted && *story != "" {
		return e.Usage("--affected and --story do not combine")
	}
	if *story != "" && noBacklog(false) {
		return e.Usage("%s", storyNeedsBacklog)
	}
	p, ok := e.Project()
	if !ok {
		return 2
	}
	ctx := &stages.Context{P: p}
	switch {
	case *targeted:
		if !e.CheckRef(p, *base) {
			return 2
		}
		d := ctx.Design()
		selection, err := selectAffected(e, p, d, *base)
		if err != nil {
			return e.Fail(err)
		}
		ev, err := evidence.Evaluate(p, d, *allowDirty)
		if err != nil {
			return e.Fail(err)
		}
		ids := selection.IDs
		only := map[string]bool{}
		for _, id := range ids {
			only[id] = true
		}
		hints(e, ev, only, *partly)
		return report.PrintAll(e.Stdout, "verify", []*report.Stage{stages.VerifyStage(affected.Restrict(ev, ids), only, *partly, *inconsistent)})
	case *story != "":
		c, err := backlog.New(p, "")
		if err != nil {
			return e.Fail(err)
		}
		is, code := showStory(e, c, *story)
		if is == nil {
			return code
		}
		d := ctx.Design()
		ids := backlog.ParseTags(is).IDs
		if len(ids) == 0 {
			return report.PrintAll(e.Stdout, "verify", []*report.Stage{report.New("verify").NotDemonstrated("story names no design ids")})
		}
		ev, err := evidence.Evaluate(p, d, *allowDirty)
		if err != nil {
			s := report.New("verify")
			s.Errorf("%v", err)
			return report.PrintAll(e.Stdout, "verify", []*report.Stage{s})
		}
		only := map[string]bool{}
		for _, id := range ids {
			only[id] = true
		}
		hints(e, ev, only, *partly)
		return report.PrintAll(e.Stdout, "verify", []*report.Stage{pm.StoryVerify(d, ev, ids, *partly, *inconsistent)})
	}
	ev, err := evidence.Evaluate(p, ctx.Design(), *allowDirty)
	if err != nil {
		s := report.New("verify")
		s.Errorf("%v", err)
		return report.PrintAll(e.Stdout, "verify", []*report.Stage{s})
	}
	hints(e, ev, nil, *partly)
	return report.PrintAll(e.Stdout, "verify", []*report.Stage{stages.VerifyStage(ev, nil, *partly, *inconsistent)})
}

// hints prints, with --partly, the tests whose subtest count differs between
// runs at the commit, on stderr: a hint, not a finding (section 12).
func hints(e *Env, ev *evidence.Evaluation, only map[string]bool, partly bool) {
	if !partly {
		return
	}
	if len(only) == 0 {
		only = nil
	}
	for _, h := range ev.SubtestHints(only) {
		fmt.Fprintf(e.Stderr, "machinery verify: hint: %s\n", h)
	}
}
