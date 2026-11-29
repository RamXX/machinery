package evidence

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/RamXX/machinery/v2/internal/design"
	"github.com/RamXX/machinery/v2/internal/gitx"
	"github.com/RamXX/machinery/v2/internal/project"
)

// NotOnEveryPlatform is the state of an id that is unproven on a platform of
// evidence.platforms while some run holds evidence of it (section 10.4):
// neither proven nor failed.
const NotOnEveryPlatform = "not on every platform"

// UnknownPlatform is the platform of a run whose header records none.
const UnknownPlatform = "unknown"

// PlatformState is the state of an id judged over the runs of one listed
// platform alone (section 10.4), with what is missing when it is partly run.
type PlatformState struct {
	Platform, State string
	Partly          Partly
}

// PlatformGap is an id that the judgment per platform leaves neither proven
// nor failed: its state, and its state on every listed platform, sorted.
type PlatformGap struct {
	State string
	On    []PlatformState
}

// Judged is "<state> on <platform>[ (<n> of <m> claimants passed)], ..." (section 10.4).
func (g PlatformGap) Judged() string {
	parts := make([]string, len(g.On))
	for i, s := range g.On {
		parts[i] = s.State + " on " + s.Platform
		if s.State == PartlyRun {
			parts[i] += " (" + s.Partly.Text() + ")"
		}
	}
	return strings.Join(parts, ", ")
}

// NotProven returns the listed platforms on which the id is not proven.
func (g PlatformGap) NotProven() []string {
	var res []string
	for _, s := range g.On {
		if s.State != Proven {
			res = append(res, s.Platform)
		}
	}
	return res
}

// Finding is the line verify and the story gate print for the id (section 10.4).
func (g PlatformGap) Finding(id string, c *project.Config) string {
	where := strings.Join(g.NotProven(), ", ")
	var todo string
	switch g.State {
	case PartlyRun:
		todo = fmt.Sprintf("run the claimants without a pass on %s at this commit, or excuse those that cannot run there in %s", where, c.ExcusedPlace())
	case Partial:
		todo = fmt.Sprintf("observe every effect of the case on %s at this commit", where)
	default:
		todo = fmt.Sprintf("run its tests on %s at this commit through machinery run", where)
	}
	return fmt.Sprintf("%s: %s: %s: %s", g.State, id, g.Judged(), todo)
}

// OwedReason is the reason owed sync gives the id (section 11.2): for an id
// not on every platform that every other listed platform proves, "no pass on
// <platforms> at <short sha>", the platforms those on which it is unproven;
// false for any other id.
func (g PlatformGap) OwedReason(head string) (string, bool) {
	if g.State != NotOnEveryPlatform {
		return "", false
	}
	var none []string
	for _, s := range g.On {
		switch s.State {
		case Proven:
		case Unproven:
			none = append(none, s.Platform)
		default:
			return "", false
		}
	}
	return "no pass on " + strings.Join(none, ", ") + " at " + gitx.Short(head), true
}

// owedReasonRe is the shape of the reason OwedReason writes.
var owedReasonRe = regexp.MustCompile(`^no pass on (.+) at ([0-9a-f]{7,40})$`)

// OwedPlatforms reads a reason of exactly the shape OwedReason writes
// (section 11.3): one or more valid platform names separated by ", ",
// sorted and each once, then the hex of a commit. It returns the platforms
// and the commit, and false for any other reason. Whether the commit is one
// of the repository the caller asks.
func OwedPlatforms(reason string) (platforms []string, commit string, ok bool) {
	m := owedReasonRe.FindStringSubmatch(reason)
	if m == nil {
		return nil, "", false
	}
	names := strings.Split(m[1], ", ")
	for i, n := range names {
		if project.PlatformProblem(n) != "" || (i > 0 && names[i-1] >= n) {
			return nil, "", false
		}
	}
	return names, m[2], true
}

// PlatformGap returns the per-platform judgment of an id that it leaves
// neither proven nor failed (section 10.4).
func (e *Evaluation) PlatformGap(id string) (PlatformGap, bool) {
	g, ok := e.gaps[id]
	return g, ok
}

// PlatformFinding returns the line of an id that the judgment per platform
// leaves not proven, for every kind of id the story gate judges (section 15.6).
func (e *Evaluation) PlatformFinding(id string) (string, bool) {
	g, ok := e.gaps[id]
	if !ok {
		return "", false
	}
	return g.Finding(id, &e.d.P.Cfg), true
}

// PlatformGapIDs returns the ids not on every platform, sorted.
func (e *Evaluation) PlatformGapIDs() []string {
	var res []string
	for _, id := range sortedKeys(e.gaps) {
		if e.gaps[id].State == NotOnEveryPlatform {
			res = append(res, id)
		}
	}
	return res
}

// platformOf names the platform of a run, unknown for none.
func platformOf(r RunInfo) string {
	if r.Platform == "" {
		return UnknownPlatform
	}
	return r.Platform
}

// sortPlatforms sorts platform names, unknown last.
func sortPlatforms(ps []string) {
	sort.Slice(ps, func(i, j int) bool {
		if (ps[i] == UnknownPlatform) != (ps[j] == UnknownPlatform) {
			return ps[j] == UnknownPlatform
		}
		return ps[i] < ps[j]
	})
}

// PlatformsLine says where the runs used were made (section 10.4).
func (e *Evaluation) PlatformsLine() string {
	runs, stated := map[string]int{}, map[string]int{}
	for _, r := range e.Runs {
		runs[platformOf(r)]++
		if r.Stated {
			stated[platformOf(r)]++
		}
	}
	names := make([]string, 0, len(runs))
	for name := range runs {
		names = append(names, name)
	}
	sortPlatforms(names)
	parts := make([]string, len(names))
	for i, name := range names {
		parts[i] = fmt.Sprintf("%s (%d run(s))", name, runs[name])
		if k := stated[name]; k > 0 {
			parts[i] = fmt.Sprintf("%s (%d run(s), %d stated)", name, runs[name], k)
		}
	}
	return "platforms: " + strings.Join(parts, ", ")
}

// stateRank orders the states an id may have on a platform, the weakest first.
func stateRank(st string) int {
	switch st {
	case Failed:
		return -1
	case Unproven:
		return 0
	case Partial, PartlyRun:
		return 1
	}
	return 2
}

// everyPlatform applies evidence.platforms (section 10.4): the judgment is made
// once for each listed platform, over the runs of that platform only, and an
// id, of any kind but fv, is proven only when it is proven on every listed
// platform. One failed over all the runs stays failed; any other is in its
// weakest state on a listed platform, and one unproven there while some run
// holds evidence of it is not on every platform.
func (ev *Evaluation) everyPlatform(p *project.Project, d *design.Design, cl *claims, cs *claimants, claimed []Receipt) {
	ev.gaps = map[string]PlatformGap{}
	listed := append([]string(nil), p.Cfg.EvidencePlatforms()...)
	if len(listed) == 0 {
		return
	}
	sort.Strings(listed)
	of := map[string]string{} // receipts file -> platform of its run
	for _, r := range ev.Runs {
		of[r.File] = platformOf(r)
	}
	per := map[string]*verdict{}
	for _, name := range listed {
		var runs []RunInfo
		for _, r := range ev.Runs {
			if platformOf(r) == name {
				runs = append(runs, r)
			}
		}
		var recs []Receipt
		for _, r := range claimed {
			if of[r.File] == name {
				recs = append(recs, r)
			}
		}
		per[name] = judgeRuns(p, d, cl, cs, recs, runs)
	}
	for i := range d.Obligations {
		o := &d.Obligations[i]
		all := ev.states[o.ID]
		if o.Kind == "fv" || all == Failed || all == Settling { // section 10.5: decided over every run
			continue
		}
		g := PlatformGap{State: Proven}
		var sum Partly // the claimants of every platform on which it is partly run
		excused := 0
		for _, name := range listed {
			v := per[name]
			s := PlatformState{Platform: name, State: v.states[o.ID]}
			if s.State == PartlyRun {
				s.Partly = v.partly[o.ID]
				sum.Passed, sum.Of, sum.Excused = sum.Passed+s.Partly.Passed, sum.Of+s.Partly.Of, sum.Excused+s.Partly.Excused
			}
			if stateRank(s.State) < stateRank(g.State) {
				g.State = s.State
			}
			excused = max(excused, v.excusedOK[o.ID])
			g.On = append(g.On, s)
		}
		delete(ev.partly, o.ID)
		delete(ev.excusedOK, o.ID)
		switch {
		case g.State == Proven: // proven on every listed platform
			ev.states[o.ID] = Proven
			delete(ev.noClaimant, o.ID)
			if excused > 0 {
				ev.excusedOK[o.ID] = excused
			}
			continue
		case g.State == Unproven && all == Unproven: // no evidence on any platform
			continue
		case g.State == Unproven:
			g.State = NotOnEveryPlatform
		}
		delete(ev.noClaimant, o.ID)
		ev.states[o.ID] = g.State
		ev.gaps[o.ID] = g
		if g.State == PartlyRun {
			ev.partly[o.ID] = sum
		}
	}
}
