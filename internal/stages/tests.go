package stages

import (
	"github.com/RamXX/machinery/v2/internal/baseline"
	"github.com/RamXX/machinery/v2/internal/report"
	"github.com/RamXX/machinery/v2/internal/testpolicy"
)

func init() { Bind("tests", Tests) }

// Tests is stage tests (section 9.4).
func Tests(ctx *Context) *report.Stage {
	s := report.New("tests")
	p := ctx.P
	if !testpolicy.Applies(p) {
		return s.NotApplicable("no tests or trace.tests configured")
	}
	inspection, err := testpolicy.Inspect(p)
	if err != nil {
		s.Errorf("cannot read test files: %v", err)
		return s
	}
	entries, problems := baseline.Load(p, testpolicy.BaselinePath(p))
	for _, msg := range problems {
		s.Errorf("%s", msg)
	}
	baseline.Apply(s, entries, inspection.Violations)
	if inspection.UnitRefused {
		s.Errorf("tests.unit: this setting is for a project brought in by machinery adopt; a project started with machinery keeps no unit tests: remove tests.unit and write the test end to end under an e2e root")
	}
	for _, glob := range inspection.UnusedUnitPaths {
		s.Errorf("tests.unit: %q matches no unit test file; remove the glob (docs/formats.md section 9.4)", glob)
	}
	s.Count(inspection.TestFiles, "test files").Count(inspection.E2EFiles, "files under e2e roots").Count(inspection.Markers, "markers")
	if p.Cfg.Tests != nil && p.Cfg.Tests.Unit != nil {
		s.Count(inspection.AllowedUnitFiles, "allowed unit test files")
	}
	if inspection.TestFiles == 0 && inspection.E2EFiles == 0 && s.Blocking() == 0 {
		s.NotDemonstrated("nothing to check")
	}
	return s
}
