package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/RamXX/machinery/v2/internal/backlog"
	"github.com/RamXX/machinery/v2/internal/gitx"
	"github.com/RamXX/machinery/v2/internal/pm"
	"github.com/RamXX/machinery/v2/internal/report"
	"github.com/RamXX/machinery/v2/internal/stages"
)

func init() {
	Register(&Command{Name: "outcome", Summary: "Preview or gate a change without a tracker.", Run: runOutcome})
}

func runOutcome(e *Env, args []string) int {
	fs := e.Flags("outcome")
	base := fs.String("base", "", "accepted git revision")
	intent := fs.String("intent", "", "the requested behavior")
	gate := fs.Bool("gate", false, "evaluate acceptance for this outcome")
	asJSON := fs.Bool("json", false, "print versioned JSON")
	review := fs.String("review", "", "review file for --gate")
	all := fs.Bool("all", false, "select all active design IDs")
	var ids StringList
	fs.Var(&ids, "ids", "additional exact design IDs, comma-separated")
	var a pm.Attestation
	fs.StringVar(&a.Kind, "record", "", "emit one build, predict, accept or reject record")
	fs.StringVar(&a.Actor, "actor", "", "who makes the record")
	fs.StringVar(&a.Observation, "observation", "", "what could disprove the claim")
	fs.StringVar(&a.Expect, "expect", "", "predicted behavior")
	fs.StringVar(&a.Observed, "observed", "", "actual observation")
	if !e.Parse(fs, args) {
		return 2
	}
	record := a.Kind != ""
	if *all && len(ids) > 0 {
		return e.Usage("--all and --ids do not combine")
	}
	for _, list := range ids {
		for _, id := range strings.Split(list, ",") {
			if strings.TrimSpace(id) == "" {
				return e.Usage("--ids needs nonempty design IDs")
			}
		}
	}
	if fs.NArg() != 0 || *base == "" || (*review != "" && !*gate) || (record && (*gate || *asJSON)) || (!record && (a.Actor != "" || a.Expect != "" || a.Observation != "" || a.Observed != "")) {
		return e.Usage("machinery outcome --base <ref> [--ids <ids> | --all] [--intent <text>] [--json] [--gate [--review <file>] | --record <kind> --actor <name> ...]")
	}
	p, ok := e.Project()
	if !ok {
		return 2
	}
	sha, known, err := gitx.Commit(p.Root, *base)
	if err != nil {
		return e.Fail(err)
	}
	if !known {
		return e.Usage("unknown base %s", *base)
	}
	ctx := &stages.Context{P: p, Base: sha, NoBacklog: "outcome reads no backlog"}
	requested := splitIDs(ids)
	if *all {
		requested = ctx.Design().AllIDs()
	}
	o, err := pm.ScopeOutcome(ctx.Design(), sha, *intent, requested)
	if err != nil {
		return e.Fail(err)
	}
	if record {
		who, err := backlog.WhoFromEnv()
		if err != nil {
			return e.Usage("%v", err)
		}
		a.Version, a.Scope, a.Session, a.Agent = o.Version, o.Scope, who.Session, who.Agent
		if err := a.Validate(o.Scope); err != nil {
			return e.Usage("%v", err)
		}
		if o.Dirty {
			return e.Fail(fmt.Errorf("outcome: commit changes before recording a review"))
		}
		if a.Kind != "build" {
			return encodeOutcome(e, a)
		}
	}
	ss, err := o.Assess(ctx.Design(), *gate || record)
	if err != nil {
		return e.Fail(err)
	}
	code := 0
	if *gate || record {
		names := append(append([]string{}, stages.CheckStages...), "ratchet")
		ss = append(stages.Run(ctx, names), ss...)
		if *gate {
			if *review != "" {
				f, err := os.Open(*review)
				if err != nil {
					return e.Fail(err)
				}
				defer f.Close()
				ss = append(ss, o.Review(f))
			} else {
				ss = append(ss, o.Review(nil))
			}
		}
		code = outcomeVerdict(o, ss)
		if record {
			if code != 0 {
				return e.Fail(fmt.Errorf("outcome: automatic checks blocked submission: %s", strings.Join(o.Findings, "\n")))
			}
			return encodeOutcome(e, a)
		}
	}
	return printOutcome(e, o, *asJSON, code)
}

func outcomeVerdict(o *pm.Outcome, ss []*report.Stage) int {
	code := 0
	o.Verdict = "passed"
	for _, s := range ss {
		if !s.OK() {
			o.Verdict = "blocked"
			code = 1
		}
		if s.Outcome() == report.NotDemonstrated {
			o.Findings = append(o.Findings, s.Name+": not demonstrated: "+s.ND)
		}
		for _, f := range s.Sorted() {
			o.Findings = append(o.Findings, fmt.Sprintf("%s: %s %s", s.Name, strings.TrimSpace(report.Label(f.Sev)), f.Msg))
		}
	}
	return code
}

func printOutcome(e *Env, o *pm.Outcome, asJSON bool, code int) int {
	if asJSON {
		if exit := encodeOutcome(e, o); exit != 0 {
			return exit
		}
	} else {
		fmt.Fprintf(e.Stdout, "outcome: %s..%s (dirty=%t)\nscope: %s\ntier: %s, independent review: %t\n", gitx.Short(o.Base), gitx.Short(o.Commit), o.Dirty, o.Scope, o.Tier, o.ReviewRequired)
		if o.Intent != "" {
			fmt.Fprintf(e.Stdout, "intent: %q\n", o.Intent)
		}
		if o.FullReason != "" {
			fmt.Fprintf(e.Stdout, "full selection: %s\n", o.FullReason)
		}
		for _, path := range o.ContractChanges {
			fmt.Fprintln(e.Stdout, "contract changed:", path)
		}
		for _, path := range o.RevisedTests {
			fmt.Fprintln(e.Stdout, "test revised:", path)
		}
		for _, c := range o.Claims {
			state := c.State
			if c.Owed {
				state += ", owed"
			}
			fmt.Fprintf(e.Stdout, "%s  %s  %s\n", c.ID, state, c.Title)
		}
		for _, f := range o.Findings {
			fmt.Fprintln(e.Stdout, f)
		}
		fmt.Fprintln(e.Stdout, "verdict:", o.Verdict)
	}
	return code
}

func encodeOutcome(e *Env, v any) int {
	if err := json.NewEncoder(e.Stdout).Encode(v); err != nil {
		return e.Fail(err)
	}
	return 0
}
