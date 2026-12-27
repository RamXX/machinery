package pm

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/RamXX/machinery/v2/internal/design"
)

const outcomeTitle = "Outcome: "

// An override only changes the grouping key. The existing planner still owns
// enumeration, tiering, acceptance criteria and edges for every ID.
func assignments(d *design.Design, ids []string, wired map[string][]string, groups []string) (map[string]string, error) {
	if len(groups) == 0 {
		return nil, nil
	}
	eligible := setOf(ids)
	owed := d.OwedSet()
	titles := map[string]bool{}
	result := map[string]string{}
	for _, group := range groups {
		name, list, ok := strings.Cut(group, "=")
		name = strings.TrimSpace(name)
		if strings.Contains(name, "machinery:") || strings.ContainsAny(name, "\u2028\u2029") {
			return nil, fmt.Errorf("group: use a single line without machinery: tags in the title")
		}
		if !ok || name == "" || strings.IndexFunc(group, unicode.IsControl) >= 0 || !strings.Contains(list, ",") {
			return nil, fmt.Errorf("group: use --group \"title=id,id,...\" with a single-line title and at least two IDs")
		}
		if titles[name] {
			return nil, fmt.Errorf("group: repeated title %q: list its IDs together", name)
		}
		titles[name] = true
		for part := range strings.SplitSeq(list, ",") {
			id := strings.TrimSpace(part)
			switch {
			case !eligible[id]:
				return nil, fmt.Errorf("group: %q is outside this plan: use an exact ID from the preview", id)
			case result[id] != "":
				return nil, fmt.Errorf("group: %s appears twice: assign it once", id)
			case owed[id].Story != "":
				return nil, fmt.Errorf("group: %s already belongs to %s: keep its assignment", id, owed[id].Story)
			case strings.HasPrefix(id, "fv:"), len(wired[id]) > 0:
				return nil, fmt.Errorf("group: %s needs its own model or wire-evidence story: leave it out", id)
			}
			result[id] = outcomeTitle + name
		}
	}
	return result, nil
}

// Grouping otherwise independent chains can introduce a cycle.
func (plan *Plan) checkGroups(d *design.Design) error {
	owed := d.OwedSet()
	linked := map[string]bool{}
	blockers := map[string][]string{}
	var keys []string
	for _, s := range plan.Stories {
		keys = append(keys, s.Key)
		for _, id := range s.IDs {
			if owed[id].Story != "" {
				linked[s.Key] = true
			}
		}
		if linked[s.Key] {
			for _, id := range s.IDs {
				if owed[id].Story == "" {
					return fmt.Errorf("group: mixed ownership in %s: separate assigned and unassigned IDs", s.Title)
				}
			}
		}
	}
	for _, edge := range plan.Edges {
		if linked[edge.FromKey] != linked[edge.ToKey] {
			return fmt.Errorf("group: dependency %s -> %s crosses an existing assignment: keep the original plan", edge.FromKey, edge.ToKey)
		}
		blockers[edge.FromKey] = append(blockers[edge.FromKey], edge.ToKey)
	}
	if c := cycles(keys, blockers, nil); len(c) > 0 {
		return fmt.Errorf("group: dependency cycle %s: change the grouping", strings.Join(c[0], " -> "))
	}
	return nil
}
