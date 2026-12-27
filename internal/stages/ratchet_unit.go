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
	if unit.Supplementary && (base.Cfg.Tests == nil || base.Cfg.Tests.Unit == nil || !base.Cfg.Tests.Unit.Supplementary) {
		s.Warnf("ratchet: supplementary tests enabled since %s (%s)", ref, unit.Reason)
	}
	if !unit.Supplementary && len(inherited) == 0 {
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
	baseRoots, nowRoots := base.TestRoots(), p.TestRoots()
	seen := set(baseRoots.Paths)
	var added []string
	for _, glob := range nowRoots.Paths {
		if !seen[glob] {
			added = append(added, glob)
			seen[glob] = true
		}
	}
	addedMarked, retained := markedRootChanges(baseRoots.Marked, nowRoots.Marked)
	if len(added)+len(addedMarked.Marked) > 0 {
		files, err := baseUnitFiles(base, ref, baseTests, baseAdopted)
		if err != nil {
			s.Errorf("ratchet: cannot list test files at %s: %v", ref, err)
			return
		}
		for _, glob := range added {
			root := project.TestRoots{Paths: []string{glob}}
			var matches []string
			for _, file := range files {
				match, _ := root.Match(file, nil) // a path-only root never reads the file
				if match.Included() {
					matches = append(matches, file)
				}
			}
			widenedE2ERoot(s, ref, fmt.Sprintf("%q", glob), matches)
		}
		if len(addedMarked.Marked) > 0 {
			if err := ratchetAddedMarked(s, p, ref, addedMarked, files); err != nil {
				s.Errorf("ratchet: cannot compare marked e2e roots at %s: %v", ref, err)
				return
			}
		}
	}
	if len(retained.Marked) > 0 {
		retained.Paths = nowRoots.Paths
		if err := ratchetMarkedFiles(s, p, base, ref, retained); err != nil {
			s.Errorf("ratchet: cannot compare marked e2e roots at %s: %v", ref, err)
		}
	}
}

func baseUnitFiles(base *project.Project, ref string, baseTests []baseline.Entry, baseAdopted bool) ([]string, error) {
	unitFiles := map[string]bool{}
	for _, e := range baseTests {
		if e.Rule == "unit-test" && e.Subject != "" {
			unitFiles[e.Subject] = true
		}
	}
	if t := base.Cfg.Tests; t != nil && t.Unit != nil && (baseAdopted || t.Unit.Supplementary) {
		allowed, err := unitTestsAt(base, ref, t.Unit.Paths)
		if err != nil {
			return nil, err
		}
		for _, file := range allowed {
			unitFiles[file] = true
		}
	}
	return slices.Sorted(maps.Keys(unitFiles)), nil
}

// widenedE2ERoot expects matches in path order.
func widenedE2ERoot(s *report.Stage, ref, root string, matches []string) {
	if len(matches) == 0 {
		s.Warnf("ratchet: e2e roots widened since %s: %s", ref, root)
		return
	}
	s.Errorf("ratchet: e2e roots widened: %s takes in unit tests of %s: %s; a unit test does not become end to end by configuration: move the tests, or allow the path in tests.unit", root, ref, firstTestPath(matches))
}

func firstTestPath(files []string) string {
	if len(files) == 1 {
		return files[0]
	}
	return fmt.Sprintf("%s (and %d more)", files[0], len(files)-1)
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
	for _, file := range files {
		if !project.Match(paths, file) || !project.Match(patterns, file) || !base.InScope(file) || skippedTestPath(file) {
			continue
		}
		root, err := roots.Match(file, func() ([]byte, error) {
			return readTestAt(base.Root, ref, file)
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

func skippedTestPath(file string) bool {
	for dir := path.Dir(file); dir != "."; dir = path.Dir(dir) {
		if project.SkipDir(path.Base(dir)) {
			return true
		}
	}
	return false
}

func readTestAt(root, ref, file string) ([]byte, error) {
	data, ok, err := gitx.Show(root, ref, file)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	if !ok {
		return nil, fmt.Errorf("%s: missing from the committed tree", file)
	}
	return data, nil
}
