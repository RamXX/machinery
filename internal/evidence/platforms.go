package evidence

import (
	"fmt"
	"sort"
	"strings"
)

// UnknownPlatform is the platform of a run whose header records none.
const UnknownPlatform = "unknown"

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
