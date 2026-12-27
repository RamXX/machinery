package stages

import (
	"fmt"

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
		s.Errorf("tests.unit: set tests.unit.supplementary to true to opt in, or remove tests.unit and exercise the real system")
	}
	for _, glob := range inspection.UnusedUnitPaths {
		s.Errorf("tests.unit: %q matches no unit test file; remove the glob (docs/formats.md section 9.4)", glob)
	}
	for i, used := range inspection.MarkedRootUsed {
		if !used {
			s.Errorf("tests.e2e_marked: entry %d marks no file; remove it", i+1)
		}
	}
	roots := "files under e2e roots"
	if len(inspection.MarkedRootUsed) > 0 {
		roots += fmt.Sprintf(" (%d by path, %d by marker)", inspection.E2EFiles-inspection.MarkerRootFiles, inspection.MarkerRootFiles)
	}
	s.Count(inspection.TestFiles, "test files").Count(inspection.E2EFiles, roots).Count(inspection.Markers, "markers")
	if p.Cfg.Tests != nil && p.Cfg.Tests.Unit != nil {
		s.Count(inspection.AllowedUnitFiles, "allowed unit test files")
	}
	if inspection.OutsideScope > 0 {
		s.Warnf("%s", testpolicy.OutsideScopeLine(inspection.OutsideScope))
	}
	if inspection.TestFiles == 0 && inspection.E2EFiles == 0 && s.Blocking() == 0 {
		s.NotDemonstrated("nothing to check")
	}
	return s
}
