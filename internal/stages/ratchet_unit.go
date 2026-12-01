package stages

import (
	"path"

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
	inherited, err := unitTestAt(base, ref, unit.Paths)
	if err != nil {
		s.Errorf("ratchet: cannot list test files at %s: %v", ref, err)
		return
	}
	if !inherited {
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

// unitTestAt checks the base's test-file classification against the current allowlist.
func unitTestAt(base *project.Project, ref string, paths []string) (bool, error) {
	files, err := gitx.RegularFilesAt(base.Root, ref)
	if err != nil {
		return false, err
	}
	patterns, _ := testpolicy.Policy(base)
	roots := base.TestRoots()
filesAtBase:
	for _, file := range files {
		if !project.Match(paths, file) || !project.Match(patterns, file) || !base.InScope(file) || project.Match(roots, file) {
			continue
		}
		for dir := path.Dir(file); dir != "."; dir = path.Dir(dir) {
			if project.SkipDir(path.Base(dir)) {
				continue filesAtBase
			}
		}
		return true, nil
	}
	return false, nil
}
