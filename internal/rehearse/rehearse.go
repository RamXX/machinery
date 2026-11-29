// Package rehearse adopts a snapshot of a project outside it and reports what
// adoption would take and what blocks it (docs/formats.md section 17.3). It
// writes only below its out directory and never runs the backlog tool.
package rehearse

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/RamXX/machinery/v2/internal/adopt"
	"github.com/RamXX/machinery/v2/internal/arch"
	"github.com/RamXX/machinery/v2/internal/assess"
	"github.com/RamXX/machinery/v2/internal/baseline"
	"github.com/RamXX/machinery/v2/internal/design"
	"github.com/RamXX/machinery/v2/internal/evidence"
	"github.com/RamXX/machinery/v2/internal/gitx"
	"github.com/RamXX/machinery/v2/internal/pm"
	"github.com/RamXX/machinery/v2/internal/project"
	"github.com/RamXX/machinery/v2/internal/report"
	"github.com/RamXX/machinery/v2/internal/stages"
	"github.com/RamXX/machinery/v2/internal/tags"
	"github.com/RamXX/machinery/v2/internal/testpolicy"
)

const verb = "adopt --rehearse"

// noBacklog is why stage intake does not run in a rehearsal.
const noBacklog = "a rehearsal never reads the backlog"

// firstFindings is how many findings of a blocking stage the report lists.
const firstFindings = 5

// fixFirstStages are the stages whose ERROR no waiver covers.
var fixFirstStages = map[string]bool{"model": true, "machines": true, "failure-modes": true, "risk": true}

// owedKinds orders the kinds of the owed list.
var owedKinds = []string{"tc", "sc", "inv", "fm", "fv", "cx", "ck", "act"}

// wireKind is the kind the plan table gives a wire-evidence story, after
// the kinds of ids (section 15.2).
const wireKind = "wire"

// Options are the arguments of machinery adopt --rehearse.
type Options struct {
	ProjectFlag string
	Config      string
	Out         string
	Paths, E2E  []string
	Stdout      io.Writer
	Gen         adopt.GenFunc
}

type file struct {
	Path  string
	Bytes int64
}

type count struct {
	Key   string
	Count int
}

type finding struct {
	Severity, Message, Disposition, Waiver string
}

type block struct {
	Stage, Outcome string
	Findings       []finding
	More           int
}

type rehearsal struct {
	name, head, cfgLabel string
	changed, untracked   int
	outside              []string
	files                []file
	waivers              []count
	baselines            []count
	owed                 []count
	owedTotal            int
	claims               tags.Split // the owed ids by claim (section 14)
	planWire             string     // how many stories wire evidence, or ""
	wireStories, wireIDs int
	wireBy               string
	plannedIDs           int // ids planned at adoption: they keep the project's story and get none
	mayExist             int // stories every id of which carries a story already
	blocked              []string
	checkLine            string
	stageOutcomes        []count // Key: stage, outcome in waiverOf
	outcomes             map[string]string
	planStories          []planCount
	planTotal, planEdges int
	planError            string
	blocks               []block
	fixFirst             [][2]string
	adoptLine            string
	backlogLine          string
	gates                []assess.Gate // lines of the gate files that need the backlog (section 18.8)
	gateFiles            int
	// notes: the renderings adopt left to the project (section 17.2), and
	// leftDrift the DRIFT of stage model that each is; it blocks nothing
	notes     []string
	leftDrift map[string]bool
	leftOnly  bool // stage model failed on those renderings alone
}

type planCount struct {
	Kind, Tier string
	Count      int
}

// Run rehearses the adoption. A *UsageError or a config error means nothing
// was written; any other error means the snapshot could not be taken.
func Run(o Options) error {
	os.Setenv("GIT_OPTIONAL_LOCKS", "0")
	root, err := assess.ResolveRoot(o.ProjectFlag)
	if err != nil {
		return err
	}
	for _, g := range append(append([]string{}, o.Paths...), o.E2E...) {
		if err := project.CheckPath("glob", g); err != nil {
			return err
		}
		if !project.ValidGlob(g) {
			return project.Errf("%q is not a valid glob", g)
		}
	}
	r := &rehearsal{name: filepath.Base(root), cfgLabel: "none", outcomes: map[string]string{}}
	var cfg []byte
	if o.Config != "" {
		data, rerr := os.ReadFile(o.Config)
		if rerr != nil {
			return project.Errf("--config %s: cannot read: %v", o.Config, shortErr(rerr))
		}
		cfg, r.cfgLabel = data, "--config "+filepath.Base(o.Config)
	} else if data, rerr := os.ReadFile(filepath.Join(root, project.ConfigName)); rerr == nil {
		cfg, r.cfgLabel = data, project.ConfigName
	}
	// the project's design/adoption.yaml goes with either config (section 17.3)
	adoption, err := project.ReadAdoption(root)
	if err != nil {
		return err
	}
	if cfg != nil {
		if _, perr := project.ParseWith(cfg, adoption); perr != nil {
			return perr
		}
	}
	if r.head, err = assess.HeadOf(root, verb); err != nil {
		return err
	}
	out, err := assess.PrepareOut(root, o.Out, verb)
	if err != nil {
		return err
	}
	w := o.Stdout
	fmt.Fprintf(w, "out: %s\n", out)
	snap, outside, err := assess.TakeSnapshot(root, out, r.head, cfg, adoption)
	if err != nil {
		return fmt.Errorf("%s: cannot take the snapshot: %v", verb, err)
	}
	r.outside = outside
	if r.changed, r.untracked, err = gitx.StatusCounts(root); err != nil {
		return err
	}
	if err := r.rehearse(o, root, out, snap); err != nil {
		return fmt.Errorf("%s: %v", verb, err)
	}
	fmt.Fprintf(w, "project: %s at %s\n", r.name, r.head)
	if r.changed > 0 || r.untracked > 0 {
		fmt.Fprintf(w, "dirty: %d changed, %d untracked file(s) are not rehearsed\n", r.changed, r.untracked)
	}
	if len(r.outside) > 0 {
		fmt.Fprintf(w, "outside links: %d symbolic link(s) leave the project and are not in the snapshot: %s\n", len(r.outside), strings.Join(r.outside, ", "))
	}
	fmt.Fprintln(w, r.adoptLine)
	if len(r.gates) > 0 {
		fmt.Fprintln(w, assess.GateLines(r.gates, r.gateFiles)[0])
	}
	fmt.Fprintf(w, "check: %s\n", r.checkLine)
	if r.planError != "" {
		fmt.Fprintf(w, "plan: %s\n", r.planError)
	} else {
		fmt.Fprintf(w, "plan: %s\n", r.planLine())
	}
	if r.planWire != "" {
		fmt.Fprintln(w, r.planWire)
	}
	if len(r.blocks) == 0 {
		fmt.Fprintln(w, "blocks adoption: nothing")
	} else {
		var names []string
		for _, b := range r.blocks {
			names = append(names, b.Stage)
		}
		fmt.Fprintf(w, "blocks adoption: %d stage(s): %s\n", len(r.blocks), strings.Join(names, ", "))
	}
	for _, n := range r.notes {
		fmt.Fprintf(w, "note: %s\n", n)
	}
	if len(r.fixFirst) > 0 {
		fmt.Fprintf(w, "fix in the project first: %d finding(s)\n", len(r.fixFirst))
	}
	if err := r.write(out); err != nil {
		return fmt.Errorf("%s: cannot write the report: %v", verb, err)
	}
	fmt.Fprintln(w, "rehearse: rehearsal.md, rehearsal.json")
	return nil
}

func shortErr(err error) string {
	s := err.Error()
	if i := strings.LastIndex(s, ": "); i >= 0 {
		return s[i+2:]
	}
	return s
}

// rehearse adopts the snapshot, checks it and builds the plan.
func (r *rehearsal) rehearse(o Options, root, out, snap string) error {
	gates, files, err := assess.BacklogGates(snap)
	if err != nil {
		return err
	}
	r.gates, r.gateFiles = gates, files
	before := waiverCounts(snap)
	res, err := adopt.Run(adopt.Options{Root: snap, Paths: o.Paths, E2E: o.E2E, Write: true, Gen: o.Gen, NoBacklog: true, Commit: r.head})
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	res.Print(&buf)
	if err := save(out, "stages/adopt.txt", buf.Bytes()); err != nil {
		return err
	}
	for _, f := range res.Written {
		info, serr := os.Stat(filepath.Join(snap, filepath.FromSlash(f)))
		if serr == nil {
			r.files = append(r.files, file{f, info.Size()})
		}
	}
	after := waiverCounts(snap)
	added := 0
	for _, rule := range sortedKeys(after) {
		if n := after[rule] - before[rule]; n > 0 {
			r.waivers = append(r.waivers, count{rule, n})
			added += n
		}
	}
	r.blocked = res.BlockedLines()
	r.backlogLine = res.Backlog.Line()
	r.leftDrift = map[string]bool{}
	for _, l := range res.Left {
		if l.Missing {
			r.notes = append(r.notes, l.Path+": missing rendering, the project generates it")
			r.leftDrift[l.Path+": missing; run machinery gen"] = true
		} else {
			r.notes = append(r.notes, l.Path+": stale rendering, the project regenerates it")
			r.leftDrift[l.Path+": stale; run machinery gen"] = true
		}
	}
	if err := gitx.CommitAll(snap, "rehearsed adoption"); err != nil {
		return err
	}
	p, err := project.Load(snap)
	if err != nil {
		return err
	}
	if d := p.Cfg.Tools.Dir; d != "" && !filepath.IsAbs(d) {
		p.Cfg.Tools.Dir = filepath.Join(root, filepath.FromSlash(d))
	}
	ctx := &stages.Context{P: p, NoBacklog: noBacklog}
	sts := stages.Run(ctx, stages.CheckStages)
	buf.Reset()
	report.PrintAll(&buf, "check", sts)
	if err := save(out, "stages/check.txt", buf.Bytes()); err != nil {
		return err
	}
	var sum bytes.Buffer
	report.Summary(&sum, "check", sts)
	r.checkLine = strings.TrimSpace(sum.String())
	d := ctx.Design()
	r.findings(sts)
	r.counts(p, d)
	claims, err := tags.Read(p, d)
	if err != nil {
		return err
	}
	// a snapshot holds no receipts, but the count is the one status makes
	ev, err := evidence.Evaluate(p, d, true)
	if err != nil {
		return err
	}
	r.claims = claims.SplitOwed(d, func(id string) bool { return ev.State(id) == evidence.Proven })
	if len(r.blocked) > 0 {
		r.adoptLine = fmt.Sprintf("adopt: blocked: machinery gen refuses while %d finding(s) stand; nothing is owed", blockedCount(r.blocked))
	} else {
		r.adoptLine = fmt.Sprintf("adopt: wrote %d file(s), %d waiver(s), %d owed", len(r.files), added, r.owedTotal)
	}
	return r.plan(out, d)
}

// planLine counts the stories of the plan. The count is exact unless a
// story's ids all carry a story already: --apply creates none of those whose
// story is in the backlog, which a rehearsal never reads.
func (r *rehearsal) planLine() string {
	if r.mayExist > 0 {
		return fmt.Sprintf("up to %d stories, %d edge(s); %d may exist already: a rehearsal never reads the backlog", r.planTotal, r.planEdges, r.mayExist)
	}
	return fmt.Sprintf("%d stories, %d edge(s)", r.planTotal, r.planEdges)
}

// blockedCount reads the count of the first line of adopt's blocked report.
func blockedCount(lines []string) int {
	return len(lines) - 1 - boolInt(strings.HasPrefix(lines[len(lines)-1], "fix in the project first"))
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// waiverCounts counts the waivers of the snapshot's configuration by rule.
func waiverCounts(snap string) map[string]int {
	res := map[string]int{}
	p, err := project.Load(snap)
	if err != nil {
		return res
	}
	for _, w := range p.Cfg.Waivers {
		res[w.Rule]++
	}
	return res
}

// counts fills the baselines and the owed list by kind.
func (r *rehearsal) counts(p *project.Project, d *design.Design) {
	for _, rel := range []string{testpolicy.BaselinePath(p), arch.BaselinePath(p)} {
		if rel == "" || !p.Exists(rel) {
			continue
		}
		entries, _ := baseline.Load(p, rel)
		r.baselines = append(r.baselines, count{rel, len(entries)})
	}
	byKind := map[string]int{}
	for _, o := range d.Owed {
		kind, _, _ := strings.Cut(o.ID, ":")
		byKind[kind]++
		r.owedTotal++
	}
	for _, k := range owedKinds {
		if byKind[k] > 0 {
			r.owed = append(r.owed, count{k, byKind[k]})
		}
	}
}

// findings records the outcome of each stage, what blocks and what to fix in
// the project first.
func (r *rehearsal) findings(sts []*report.Stage) {
	for _, s := range sts {
		outcome := pm.OutcomeLine(s)
		r.stageOutcomes = append(r.stageOutcomes, count{s.Name, 0})
		r.outcomes[s.Name] = outcome
		if fixFirstStages[s.Name] {
			for _, f := range s.Sorted() {
				if f.Sev == report.Error {
					r.fixFirst = append(r.fixFirst, [2]string{s.Name, f.Msg})
				}
			}
		}
		if s.OK() {
			continue
		}
		if r.onlyLeft(s) {
			r.leftOnly = true
			continue
		}
		b := block{Stage: s.Name, Outcome: outcome}
		for _, f := range s.Sorted() {
			if f.Sev == report.Warn || r.left(s, f) {
				continue
			}
			if len(b.Findings) == firstFindings {
				b.More++
				continue
			}
			fd := finding{Severity: report.Label(f.Sev), Message: f.Msg}
			fd.Disposition, fd.Waiver = disposition(s.Name, f, r.head)
			b.Findings = append(b.Findings, fd)
		}
		r.blocks = append(r.blocks, b)
	}
}

// left reports a DRIFT of stage model about a rendering adopt left to the
// project: a note, not a finding of what blocks (section 17.3).
func (r *rehearsal) left(s *report.Stage, f report.Finding) bool {
	return s.Name == "model" && f.Sev == report.Drift && r.leftDrift[f.Msg]
}

// onlyLeft reports a stage that would pass but for the renderings adopt
// left: adopt --write does not stop on them, and the project regenerates them.
func (r *rehearsal) onlyLeft(s *report.Stage) bool {
	for _, f := range s.Findings {
		if f.Sev != report.Warn && !r.left(s, f) {
			return false
		}
	}
	return s.NA == "" && s.ND == "" && len(s.Checked) > 0
}

// disposition says what to do about a blocking finding: fix it in the
// project, or the waiver a cross-reference rule takes (offered, never written).
func disposition(stage string, f report.Finding, sha string) (string, string) {
	if f.Sev != report.Error {
		return "", ""
	}
	if fixFirstStages[stage] {
		return "fix in the project first", ""
	}
	parts := strings.SplitN(f.Msg, ": ", 3)
	if len(parts) == 3 && project.WaivableRules[parts[0]] {
		waiver := fmt.Sprintf("- {rule: %s, id: %q, reason: \"found at adoption (%s)\"}", parts[0], parts[1], sha)
		return "waivable: " + waiver, waiver
	}
	return "", ""
}

// plan builds what machinery plan would print, writes it to plan.md and
// counts its stories.
func (r *rehearsal) plan(out string, d *design.Design) error {
	plan, err := pm.BuildPlan(d)
	if err != nil {
		r.planError = "refused: " + err.Error()
		return nil
	}
	var buf bytes.Buffer
	plan.Markdown(&buf)
	if err := save(out, "plan.md", buf.Bytes()); err != nil {
		return err
	}
	counts := map[[2]string]int{}
	r.plannedIDs, r.mayExist = len(plan.Supplied), plan.MayExist(d)
	for _, s := range plan.Stories {
		counts[[2]string{s.Kind(), s.Tier}]++
	}
	r.planWire = plan.WireLine()
	r.wireStories, r.wireIDs = plan.WireCounts()
	r.wireBy = plan.WireBy
	for k, n := range counts {
		r.planStories = append(r.planStories, planCount{k[0], k[1], n})
	}
	rank := map[string]int{wireKind: len(owedKinds)}
	for i, k := range owedKinds {
		rank[k] = i
	}
	sort.Slice(r.planStories, func(i, j int) bool {
		a, b := r.planStories[i], r.planStories[j]
		if a.Kind != b.Kind {
			return rank[a.Kind] < rank[b.Kind]
		}
		return design.TierRank(a.Tier) < design.TierRank(b.Tier)
	})
	r.planTotal, r.planEdges = len(plan.Stories), len(plan.Edges)
	return nil
}

func save(out, rel string, data []byte) error {
	path := filepath.Join(out, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

func sortedKeys(m map[string]int) []string {
	var res []string
	for k := range m {
		res = append(res, k)
	}
	sort.Strings(res)
	return res
}
