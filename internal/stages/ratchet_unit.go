package stages

import (
	"fmt"
	"maps"
	"path"
	"slices"

	"github.com/RamXX/machinery/v2/internal/baseline"
	"github.com/RamXX/machinery/v2/internal/gitx"
	"github.com/RamXX/machinery/v2/internal/project"
	"github.com/RamXX/machinery/v2/internal/report"
	"github.com/RamXX/machinery/v2/internal/testpolicy"
)

func ratchetUnit(s *report.Stage, p, base *project.Project, ref string) {
	if p.Cfg.Tests == nil || p.Cfg.Tests.Unit == nil {
		return
	}
	unit := p.Cfg.Tests.Unit
	inherited, err := unitTestsAt(base, ref, unit.Paths)
	if err != nil {
		s.Errorf("ratchet: cannot list test files at %s: %v", ref, err)
		return
	}
	if len(inherited) == 0 {
		s.Errorf("ratchet: unit tests allowed in a project that had none at %s; a project without unit tests keeps none: write the test end to end under an e2e root and remove tests.unit", ref)
		return
	}
	seen := map[string]bool{}
	if base.Cfg.Tests != nil && base.Cfg.Tests.Unit != nil {
		seen = set(base.Cfg.Tests.Unit.Paths)
	}
	for _, glob := range unit.Paths {
		if !seen[glob] {
			s.Warnf("ratchet: unit tests allowed since %s: %q (%s)", ref, glob, unit.Reason)
			seen[glob] = true
		}
	}
}

func ratchetE2E(s *report.Stage, p, base *project.Project, ref string, baseTests []baseline.Entry, baseAdopted bool) {
	seen := set(base.TestRoots().Paths)
	var added []string
	for _, glob := range p.TestRoots().Paths {
		if !seen[glob] {
			added = append(added, glob)
			seen[glob] = true
		}
	}
	if len(added) == 0 {
		return
	}

	unitFiles := map[string]bool{}
	for _, e := range baseTests {
		if e.Rule == "unit-test" && e.Subject != "" {
			unitFiles[e.Subject] = true
		}
	}
	if t := base.Cfg.Tests; baseAdopted && t != nil && t.Unit != nil {
		allowed, err := unitTestsAt(base, ref, t.Unit.Paths)
		if err != nil {
			s.Errorf("ratchet: cannot list test files at %s: %v", ref, err)
			return
		}
		for _, file := range allowed {
			unitFiles[file] = true
		}
	}
	files := slices.Sorted(maps.Keys(unitFiles))
	for _, glob := range added {
		root := project.TestRoots{Paths: []string{glob}}
		first, count := "", 0
		for _, file := range files {
			match, _ := root.Match(file, nil) // a path-only root never reads the file
			if match.Included() {
				if count == 0 {
					first = file
				}
				count++
			}
		}
		if count == 0 {
			s.Warnf("ratchet: e2e roots widened since %s: %q", ref, glob)
			continue
		}
		if count > 1 {
			first += fmt.Sprintf(" (and %d more)", count-1)
		}
		s.Errorf("ratchet: e2e roots widened: %q takes in unit tests of %s: %s; a unit test does not become end to end by configuration: move the tests, or allow the path in tests.unit", glob, ref, first)
	}
}

// unitTestsAt finds unit test files at the base that match the given paths.
func unitTestsAt(base *project.Project, ref string, paths []string) ([]string, error) {
	files, err := gitx.RegularFilesAt(base.Root, ref)
	if err != nil {
		return nil, err
	}
	patterns, _ := testpolicy.Policy(base)
	roots := base.TestRoots()
	var matches []string
filesAtBase:
	for _, file := range files {
		if !project.Match(paths, file) || !project.Match(patterns, file) || !base.InScope(file) {
			continue
		}
		for dir := path.Dir(file); dir != "."; dir = path.Dir(dir) {
			if project.SkipDir(path.Base(dir)) {
				continue filesAtBase
			}
		}
		root, err := roots.Match(file, func() ([]byte, error) {
			data, ok, err := gitx.Show(base.Root, ref, file)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", file, err)
			}
			if !ok {
				return nil, fmt.Errorf("%s: missing from the committed tree", file)
			}
			return data, nil
		})
		if err != nil {
			return nil, err
		}
		if !root.Included() {
			matches = append(matches, file)
		}
	}
	return matches, nil
}
