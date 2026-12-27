// Package landing is the end gate (docs/formats.md section 12.2): check with
// the ratchet, the whole suite through run, then verify.
package landing

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/RamXX/machinery/v2/internal/checkrecord"
	"github.com/RamXX/machinery/v2/internal/design"
	"github.com/RamXX/machinery/v2/internal/evidence"
	"github.com/RamXX/machinery/v2/internal/formal"
	"github.com/RamXX/machinery/v2/internal/gitx"
	"github.com/RamXX/machinery/v2/internal/pm"
	"github.com/RamXX/machinery/v2/internal/probe"
	"github.com/RamXX/machinery/v2/internal/project"
	"github.com/RamXX/machinery/v2/internal/report"
	"github.com/RamXX/machinery/v2/internal/stages"
)

// MaxFixForward is how many fix-forwards a landing gets before it must stop.
const MaxFixForward = 2

// Options configures Run.
type Options struct {
	Base           string
	Review, Intent string
	Stack          string
	Command        []string // after --; empty means commands.e2e
	Probe          bool     // also probe the proven transition cases
	ProbeMax       int      // with Probe: keep the first n mutations (0: all)
	Workers        int      // TLC worker threads for the formal re-run
	Repair         bool     // land at another head while the branch is red
	Stdout, Stderr io.Writer
}

// Attempt is the count of one landing attempt.
type Attempt struct{ N, FixForward int }

type record struct {
	Attempts   int    `json:"attempts"`
	FixForward int    `json:"fix_forward"`
	Head       string `json:"head"`
	Outcome    string `json:"outcome"`
}

type store struct {
	Version  int               `json:"version"`
	Branches map[string]record `json:"branches"`
}

func storePath(p *project.Project) (string, error) {
	dir, err := gitx.CommonDir(p.Root)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "machinery", "landing.json"), nil
}

func load(path string) (*store, error) {
	st := &store{Version: 1, Branches: map[string]record{}}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return st, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, st); err != nil {
		return nil, fmt.Errorf("%s: %v", path, err)
	}
	if st.Branches == nil {
		st.Branches = map[string]record{}
	}
	return st, nil
}

func branchKey(p *project.Project) (string, error) {
	b, err := gitx.Branch(p.Root)
	if err != nil {
		return "", err
	}
	if b == "" {
		return "(detached)", nil
	}
	return b, nil
}

// Begin counts the attempt about to run at head: an attempt at a new head
// after a failed one is a fix-forward.
func Begin(p *project.Project, head string) (Attempt, error) {
	path, err := storePath(p)
	if err != nil {
		return Attempt{}, err
	}
	st, err := load(path)
	if err != nil {
		return Attempt{}, err
	}
	key, err := branchKey(p)
	if err != nil {
		return Attempt{}, err
	}
	rec, ok := st.Branches[key]
	if !ok {
		return Attempt{N: 1}, nil
	}
	a := Attempt{N: rec.Attempts + 1, FixForward: rec.FixForward}
	if rec.Outcome == "failed" && rec.Head != head {
		a.FixForward++
	}
	return a, nil
}

// Finish records the outcome; a passed landing resets the count.
func Finish(p *project.Project, a Attempt, head string, passed bool) error {
	path, err := storePath(p)
	if err != nil {
		return err
	}
	st, err := load(path)
	if err != nil {
		return err
	}
	key, err := branchKey(p)
	if err != nil {
		return err
	}
	if passed {
		delete(st.Branches, key)
	} else {
		st.Branches[key] = record{Attempts: a.N, FixForward: a.FixForward, Head: head, Outcome: "failed"}
	}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return project.WriteFileAtomic(path, append(data, '\n'))
}

// Run is machinery landing. It returns the exit code; err is a config or
// usage error (exit 2) found before anything ran.
func Run(p *project.Project, o Options) (exit int, err error) {
	argv := o.Command
	if len(argv) == 0 {
		argv = p.Cfg.Commands.E2E
	}
	if len(argv) == 0 {
		return 2, project.Errf("no end-to-end command: pass one after -- or set commands.e2e in %s", project.ConfigName)
	}
	head, err := gitx.Head(p.Root)
	if err != nil {
		return 1, fmt.Errorf("cannot read the current commit (landing needs a git repository with a commit): %v", err)
	}
	red, err := LoadRed(p)
	if err != nil {
		return 1, err
	}
	if red != nil && red.Commit != head && !o.Repair {
		fmt.Fprintln(o.Stdout, red.Refusal())
		return 1, nil
	}
	if ok, err := reviewTests(p, o, head); err != nil || !ok {
		return 1, err
	}
	att, err := Begin(p, head)
	if err != nil {
		return 1, err
	}
	failed := gate(p, o, argv)
	passed := len(failed) == 0
	if err := Finish(p, att, head, passed); err != nil {
		return 1, err
	}
	if passed {
		if _, err := ClearRed(p); err != nil {
			return 1, err
		}
	} else if err := writeRed(p, Red{Commit: head, Base: o.Base, Stages: failed}); err != nil {
		return 1, err
	}
	state := "failed"
	if passed {
		state = "passed"
	}
	fmt.Fprintf(o.Stdout, "landing: %s at %s (attempt %d, fix-forward %d of %d)\n", state, gitx.Short(head), att.N, att.FixForward, MaxFixForward)
	if !passed && att.FixForward > MaxFixForward {
		fmt.Fprintln(o.Stdout, "stop: two fix-forwards used; return the failing stories to the backlog")
	}
	if !passed {
		return 1, nil
	}
	return 0, nil
}

// gate runs the steps in order, stops at the first that does not pass and
// returns the stages that failed or were not demonstrated; none when the
// landing passed. The end-to-end suite is the stage "run". The check step
// records its verdict as machinery check does (section 14).
func gate(p *project.Project, o Options, argv []string) []string {
	names := append(append([]string{}, stages.CheckStages...), "ratchet")
	failed := printStep(o, "check", stages.Run(&stages.Context{P: p, Base: o.Base}, names))
	if msg := checkrecord.Record(p, len(failed) == 0); msg != "" {
		fmt.Fprintln(o.Stderr, msg)
	}
	if len(failed) > 0 {
		return failed
	}
	return steps(p, o, argv)
}

// reviewTests is an admission check. Missing review has no effect on the
// landing attempt count or on a red marker from an earlier failure.
func reviewTests(p *project.Project, o Options, head string) (bool, error) {
	base, ok, err := gitx.Commit(p.Root, o.Base)
	if err != nil {
		return false, err
	}
	if !ok {
		return false, fmt.Errorf("unknown landing base %s", o.Base)
	}
	outcome, err := pm.ScopeOutcome(design.Load(p), base, o.Intent, nil)
	if err != nil {
		return false, err
	}
	if len(outcome.RevisedTests) == 0 && o.Review == "" {
		return true, nil
	}
	if outcome.Dirty || outcome.Commit != head {
		return false, fmt.Errorf("landing: use a clean, unchanged revision for review")
	}
	for _, path := range outcome.RevisedTests {
		fmt.Fprintln(o.Stdout, "test revised:", path)
	}
	var review io.Reader
	if o.Review != "" {
		f, err := os.Open(o.Review)
		if err != nil {
			return false, err
		}
		defer f.Close()
		review = f
	}
	return report.PrintAll(o.Stdout, "review", []*report.Stage{outcome.Review(review)}) == 0, nil
}

// steps runs what follows the check: the formal re-run, the suite, verify
// and the probe.
func steps(p *project.Project, o Options, argv []string) []string {
	// committed formal results are only data until the tools reproduce them
	if specs, err := formal.Load(p); err == nil && len(specs) > 0 {
		workers := o.Workers
		if workers <= 0 {
			workers = 2
		}
		st := formal.VerifyStage(p, design.Load(p), specs, workers)
		if failed := printStep(o, "formal check", []*report.Stage{st}); len(failed) > 0 {
			return failed
		}
	}
	exit, file, err := evidence.Run(p, evidence.RunOptions{Stack: o.Stack, Stdout: o.Stdout, Stderr: o.Stderr}, argv)
	if err != nil {
		fmt.Fprintf(o.Stderr, "machinery: run: %v\n", err)
		return []string{"run"}
	}
	fmt.Fprintf(o.Stderr, "machinery run: %s (exit %d)\n", p.Rel(file), exit)
	if exit != 0 {
		return []string{"run"}
	}
	ctx := &stages.Context{P: p}
	if failed := printStep(o, "verify", []*report.Stage{stages.Verify(ctx, false, false)}); len(failed) > 0 || !o.Probe {
		return failed
	}
	st := stages.Probe(ctx, probe.Options{Max: o.ProbeMax, Argv: argv, Stack: o.Stack, Stdout: o.Stdout, Stderr: o.Stderr})
	return printStep(o, "probe", []*report.Stage{st})
}

// printStep prints the stages of one step and returns those that failed or were
// not demonstrated, in order.
func printStep(o Options, command string, ss []*report.Stage) []string {
	if report.PrintAll(o.Stdout, command, ss) == 0 {
		return nil
	}
	var failed []string
	for _, s := range ss {
		if out := s.Outcome(); out == report.Failed || out == report.NotDemonstrated {
			failed = append(failed, s.Name)
		}
	}
	if len(failed) == 0 {
		failed = []string{command}
	}
	return failed
}
