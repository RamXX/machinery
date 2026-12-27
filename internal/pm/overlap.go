package pm

import (
	"fmt"
	"sort"

	"github.com/RamXX/machinery/v2/internal/design"
	"github.com/RamXX/machinery/v2/internal/gitx"
	"github.com/RamXX/machinery/v2/internal/project"
)

// WorktreeOverlap reports shared commitments independently of how work was assigned.
type WorktreeOverlap struct {
	Version  int      `json:"version"`
	Base     string   `json:"base"`
	Current  string   `json:"current"`
	Peer     string   `json:"peer"`
	Paths    []string `json:"paths"`
	IDs      []string `json:"ids"`
	Areas    []string `json:"areas"`
	Unknown  []string `json:"unknown"`
	Decision string   `json:"decision"`
}

// CompareWorktrees computes an advisory snapshot. It never changes shared state.
func CompareWorktrees(current, peer *project.Project, base string) (*WorktreeOverlap, error) {
	if current.Root == peer.Root {
		return nil, fmt.Errorf("overlap: choose a different checkout")
	}
	a, err := gitx.Prefix(current.Root)
	if err != nil {
		return nil, err
	}
	b, err := gitx.Prefix(peer.Root)
	if err != nil {
		return nil, err
	}
	if a != b {
		return nil, fmt.Errorf("overlap: the project paths inside git differ")
	}
	left, right := design.Load(current), design.Load(peer)
	l, err := ScopeOutcome(left, base, "", nil)
	if err != nil {
		return nil, err
	}
	r, err := ScopeOutcome(right, base, "", nil)
	if err != nil {
		return nil, fmt.Errorf("peer: %w", err)
	}
	o := &WorktreeOverlap{Version: 1, Base: base, Current: l.Commit, Peer: r.Commit, Decision: "disjoint", Unknown: []string{},
		Paths: shared(l.selection.Paths, r.selection.Paths), IDs: shared(l.ids, r.ids), Areas: shared(areaNames(left, l.ids), areaNames(right, r.ids))}
	o.unknown("current", left, l)
	o.unknown("peer", right, r)
	sort.Strings(o.Unknown)
	if len(o.Paths)+len(o.IDs)+len(o.Areas)+len(o.Unknown) > 0 {
		o.Decision = "coordinate"
	}
	return o, nil
}

func (o *WorktreeOverlap) unknown(side string, d *design.Design, s *Outcome) {
	for _, problems := range [][]string{d.ModelProblems, d.MachineProblems, d.RiskProblems, d.StatusProblems, d.FMProblems, d.OwedProblems, d.Duplicates} {
		if len(problems) > 0 {
			o.Unknown = append(o.Unknown, side+": invalid design inventory")
			break
		}
	}
	if s.FullReason != "" {
		o.Unknown = append(o.Unknown, side+": full selection: "+s.FullReason)
		return
	}
	for _, f := range s.selection.Paths {
		if !s.selection.Mapped[f] {
			o.Unknown = append(o.Unknown, side+": unmapped: "+f)
		}
	}
	if len(s.ids) == 0 {
		o.Unknown = append(o.Unknown, side+": no mapped work")
	}
}

func shared(a, b []string) []string {
	keep := setOf(a)
	result := []string{}
	for _, key := range b {
		if keep[key] {
			result = append(result, key)
		}
	}
	return result
}

func areaNames(d *design.Design, ids []string) []string {
	areas := map[string]bool{}
	for _, id := range ids {
		_, in := d.Tier(id)
		for _, a := range in {
			areas[a.Name] = true
		}
	}
	selected := setOf(ids)
	for _, a := range d.Areas {
		for _, assumption := range a.Assumes {
			for _, id := range assumption.Evidence {
				if selected[id] {
					areas[a.Name] = true
				}
			}
		}
	}
	return sortedKeys(areas)
}
