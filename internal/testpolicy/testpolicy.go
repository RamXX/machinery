// Package testpolicy enforces the rules for end-to-end and unit test files
// (docs/formats.md section 9.4).
package testpolicy

import (
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/RamXX/machinery/v2/internal/baseline"
	"github.com/RamXX/machinery/v2/internal/design"
	"github.com/RamXX/machinery/v2/internal/project"
)

// Violation is one finding that the tests baseline can record.
type Violation = baseline.Violation

// Inspection is what the stage looked at and what it found.
type Inspection struct {
	TestFiles        int // test files in scope or under an e2e root
	E2EFiles         int // files under the e2e roots
	MarkerRootFiles  int // files under an e2e root by marker alone
	Markers          int // test-double markers looked for
	AllowedUnitFiles int
	Violations       []Violation
	UnusedUnitPaths  []string
	MarkedRootUsed   []bool // in configuration order
	UnitRefused      bool
}

// DefaultFiles are the test-file patterns used when tests.files is empty.
var DefaultFiles = []string{
	"**/*_test.go",
	"**/*.{test,spec}.{js,jsx,ts,tsx,mjs,cjs}",
	"**/test_*.py",
	"**/*_test.py",
	"**/*_test.exs",
	"**/*_test.rs",
}

// DefaultMarkers are the plain substrings that mark a test double.
var DefaultMarkers = []string{
	"gomock", "testify/mock", "sqlmock", "httpmock", "unittest.mock", "MagicMock",
	"jest.mock(", "vi.mock(", "sinon", "nock(", "Mox.", "mockall",
}

// Policy returns the test-file patterns and markers in force.
func Policy(p *project.Project) (files, markers []string) {
	files, markers = DefaultFiles, DefaultMarkers
	if t := p.Cfg.Tests; t != nil {
		if len(t.Files) > 0 {
			files = t.Files
		}
		if len(t.Doubles) > 0 {
			markers = t.Doubles
		}
	}
	return files, markers
}

// Applies reports whether the project configures the policy: a tests block or
// trace.tests.
func Applies(p *project.Project) bool {
	return p.Cfg.Tests != nil || (p.Cfg.Trace != nil && len(p.Cfg.Trace.Tests) > 0)
}

// BaselinePath is the configured baseline file, or "".
func BaselinePath(p *project.Project) string {
	if p.Cfg.Tests == nil {
		return ""
	}
	return p.Cfg.Tests.Baseline
}

// Inspect scans test files. Violations are sorted by rule, then subject.
// Problems with tests.unit are kept separate from baseline violations.
func Inspect(p *project.Project) (Inspection, error) {
	patterns, markers := Policy(p)
	roots := p.TestRoots()
	all, err := p.Files()
	if err != nil {
		return Inspection{}, err
	}
	adopted := projectAdopted(p)
	rootRemedy := "under an e2e root (" + roots.ConfigKeys() + ")"
	unitErrorSuffix := "; tests are end to end: move it " + rootRemedy + " or delete it (docs/formats.md section 9.4)"
	if adopted {
		unitErrorSuffix = "; move it " + rootRemedy + " or under a path of tests.unit (docs/formats.md section 9.4)"
	}
	result := Inspection{Markers: len(markers), MarkedRootUsed: make([]bool, len(roots.Marked))}
	var globs []string
	if t := p.Cfg.Tests; t != nil && t.Unit != nil {
		if adopted {
			globs = t.Unit.Paths
		} else {
			result.UnitRefused = true
		}
	}
	matched := make(map[string]bool, len(globs))
	for _, glob := range globs {
		matched[glob] = false
	}
	for _, f := range all {
		read := sync.OnceValues(func() ([]byte, error) { return p.Read(f) })
		root, err := roots.Match(f, read)
		if err != nil {
			return Inspection{}, err
		}
		for _, i := range root.MarkedEntries {
			result.MarkedRootUsed[i] = true
		}
		underRoot := root.Included()
		if underRoot {
			result.E2EFiles++
			if !root.ByPath {
				result.MarkerRootFiles++
			}
		}
		if len(root.MarkedEntries) == 0 && !(project.Match(patterns, f) && (underRoot || p.InScope(f))) {
			continue
		}
		result.TestFiles++
		if !underRoot {
			allowed := false
			for glob := range matched {
				if project.Match([]string{glob}, f) {
					matched[glob] = true
					allowed = true
				}
			}
			if allowed {
				result.AllowedUnitFiles++
			} else {
				result.Violations = append(result.Violations, Violation{
					Rule: "unit-test", Subject: f, Message: "unit-test: " + f, ErrorSuffix: unitErrorSuffix,
				})
			}
			continue
		}
		data, err := read()
		if err != nil {
			return Inspection{}, err
		}
		for _, m := range markers {
			if strings.Contains(string(data), m) {
				subject := fmt.Sprintf("%s: %s", f, m)
				result.Violations = append(result.Violations, Violation{Rule: "test-double", Subject: subject, Message: "test-double: " + subject})
			}
		}
	}
	for glob, hit := range matched {
		if !hit {
			result.UnusedUnitPaths = append(result.UnusedUnitPaths, glob)
		}
	}
	sort.Strings(result.UnusedUnitPaths)
	sort.Slice(result.Violations, func(i, j int) bool {
		if result.Violations[i].Rule != result.Violations[j].Rule {
			return result.Violations[i].Rule < result.Violations[j].Rule
		}
		return result.Violations[i].Subject < result.Violations[j].Subject
	})
	return result, nil
}

func projectAdopted(p *project.Project) bool {
	var d design.Design
	if BaselinePath(p) == "" {
		d.Owed, _ = design.LoadOwed(p)
	}
	return design.ProjectAdopted(p, &d)
}

// WriteBaseline records the violations in the configured baseline file.
func WriteBaseline(p *project.Project, vs []Violation) error {
	rel := BaselinePath(p)
	if rel == "" {
		return project.Errf("tests.baseline is not set: --write-baseline needs a baseline file in machinery.yaml")
	}
	return baseline.Write(p, rel, vs)
}
