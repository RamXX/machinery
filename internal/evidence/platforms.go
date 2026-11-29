package evidence

import (
	"fmt"
	"sort"
	"strings"

	"github.com/RamXX/machinery/v2/internal/design"
	"github.com/RamXX/machinery/v2/internal/gitx"
	"github.com/RamXX/machinery/v2/internal/project"
)

// NotOnEveryPlatform is the state of an id that would be proven and that a
// platform of evidence.platforms has no pass of (section 10.4): neither
// proven nor failed.
const NotOnEveryPlatform = "not on every platform"

// UnknownPlatform is the platform of a run whose header records none.
const UnknownPlatform = "unknown"

// PlatformGap is what an id not on every platform has and lacks: the
// platforms of the runs with a receipt that proves it on its own, and the
// listed platforms without one, each sorted, unknown last.
type PlatformGap struct{ Has, Lacks []string }

// Finding is the line verify prints for the id (section 10.4).
func (g PlatformGap) Finding(id string) string {
	lacks := strings.Join(g.Lacks, ", ")
	return fmt.Sprintf("%s: %s: passed on %s; no pass on %s: run its tests on %s at this commit through machinery run",
		NotOnEveryPlatform, id, strings.Join(g.Has, ", "), lacks, lacks)
}

// OwedReason is the reason owed sync gives the id (section 11.2).
func (g PlatformGap) OwedReason(head string) string {
	return "no pass on " + strings.Join(g.Lacks, ", ") + " at " + gitx.Short(head)
}

// OwedPlatforms returns the platforms an owed reason of OwedReason names, and
// false for any other reason (section 11.3).
func OwedPlatforms(reason string) ([]string, bool) {
	rest, ok := strings.CutPrefix(reason, "no pass on ")
	if !ok {
		return nil, false
	}
	i := strings.LastIndex(rest, " at ")
	if i <= 0 {
		return nil, false
	}
	return strings.Split(rest[:i], ", "), true
}

// PlatformGap returns what an id not on every platform has and lacks.
func (e *Evaluation) PlatformGap(id string) (PlatformGap, bool) {
	g, ok := e.gaps[id]
	return g, ok
}

// PlatformGapIDs returns the ids not on every platform, sorted.
func (e *Evaluation) PlatformGapIDs() []string { return sortedKeys(e.gaps) }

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

// everyPlatform applies evidence.platforms (section 10.4): an id the rest of
// the judgment proves, of any kind but fv, is proven only when every listed
// platform has a run used at the commit with a receipt that proves it on its
// own; otherwise it is not on every platform.
func (ev *Evaluation) everyPlatform(p *project.Project, d *design.Design) {
	ev.gaps = map[string]PlatformGap{}
	listed := p.Cfg.EvidencePlatforms()
	if len(listed) == 0 {
		return
	}
	of := map[string]string{} // receipts file -> platform of its run
	for _, r := range ev.Runs {
		of[r.File] = platformOf(r)
	}
	expect := map[string]string{}
	for _, t := range d.Traces {
		expect[t.ID] = t.Expect
	}
	for i := range d.Obligations {
		o := &d.Obligations[i]
		if o.Kind == "fv" || ev.states[o.ID] != Proven {
			continue
		}
		has := map[string]bool{}
		for _, r := range ev.receipts[o.ID] {
			if provesAlone(o, r, expect[o.ID]) {
				has[of[r.File]] = true
			}
		}
		var g PlatformGap
		for name := range has {
			g.Has = append(g.Has, name)
		}
		for _, name := range listed {
			if !has[name] {
				g.Lacks = append(g.Lacks, name)
			}
		}
		if len(g.Lacks) == 0 {
			continue
		}
		sortPlatforms(g.Has)
		sortPlatforms(g.Lacks)
		ev.states[o.ID] = NotOnEveryPlatform
		ev.gaps[o.ID] = g
		delete(ev.excusedOK, o.ID) // not proven, so not proven with claimants excused
	}
}

// provesAlone reports whether one receipt the judgment uses proves its id on
// its own (section 12): a pass, for a tc id with every effect of the case,
// for a cx id a replay equal to the trace's expect.
func provesAlone(o *design.Obligation, r Receipt, expect string) bool {
	if o.Kind == "cx" {
		return r.Outcome != Fail && r.Replay != "" && r.Replay == expect && expect != Undetermined
	}
	return FullyObserved(o, r)
}
