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
	OutsideScope     int // test files excluded by scope and the e2e roots
	E2EFiles         int // files under the e2e roots
	MarkerRootFiles  int // files under an e2e root by marker alone
	Markers          int // test-double markers looked for
	AllowedUnitFiles int
	Violations       []Violation
	UnusedUnitPaths  []string
	MarkedRootUsed   []bool // in configuration order
	UnitRefused      bool
}

// defaultFiles holds the default test-file patterns, each with the line
// pattern that counts the tests a file of it declares (section 10.6); a Go
// file has none, for the adapter go-test-json judges it.
var defaultFiles = []Declare{
	{"**/*_test.go", ""},
	{"**/*.{test,spec}.{js,jsx,ts,tsx,mjs,cjs}", `^\s*(it|test)(\.(only|skip|concurrent|each))?\s*\(`},
	{"**/test_*.py", `^\s*(async\s+)?def test_`},
	{"**/*_test.py", `^\s*(async\s+)?def test_`},
	{"**/*_test.exs", `^\s*test\s+"`},
	{"**/*_test.rs", `^\s*#\[(\w+::)*test\b`},
}

// DefaultFiles are the test-file patterns used when tests.files is empty.
var DefaultFiles = func() []string {
	var globs []string
	for _, d := range defaultFiles {
		globs = append(globs, d.Glob)
	}
	return globs
}()

// Declare maps a glob of test files to the line pattern that counts the tests
// a file of it declares (evidence.junit.declares, section 2).
type Declare struct {
	Glob    string
	Pattern string
}

// Declares returns the entries of evidence.junit.declares in force, sorted by
// glob: the defaults, an entry of the configuration with the glob of a default
// taking its place (section 2). The defaults are those of DefaultFiles whatever
// tests.files says.
func Declares(c *project.Config) []Declare {
	by := map[string]string{}
	for _, d := range defaultFiles {
		if d.Pattern != "" {
			by[d.Glob] = d.Pattern
		}
	}
	for g, pattern := range c.JUnitDeclares() {
		by[g] = pattern
	}
	res := make([]Declare, 0, len(by))
	for g, pattern := range by {
		res = append(res, Declare{g, pattern})
	}
	sort.Slice(res, func(i, j int) bool { return res[i].Glob < res[j].Glob })
	return res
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

// ClassifyFile distinguishes the test files judged by the policy from test
// files excluded by scope. A marked root can identify a test by itself.
func ClassifyFile(p *project.Project, patterns []string, file string, root project.TestRootMatch) (judged, outsideScope bool) {
	if len(root.MarkedEntries) > 0 {
		return true, false
	}
	if !project.Match(patterns, file) {
		return false, false
	}
	judged = root.ByPath || p.InScope(file)
	return judged, !judged
}

// DoubleMarkers returns the configured test-double markers present in a
// file. Callers apply this to test files under the e2e roots.
func DoubleMarkers(text string, markers []string) []string {
	var found []string
	for _, marker := range markers {
		if strings.Contains(text, marker) {
			found = append(found, marker)
		}
	}
	return found
}

// OutsideScopeLine describes test files that a wider scope would include.
func OutsideScopeLine(n int) string {
	return fmt.Sprintf("test files outside scope: %d; add their directories to scope so they are judged", n)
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
	allowedUnits := projectAdopted(p) || (p.Cfg.Tests != nil && p.Cfg.Tests.Unit != nil && p.Cfg.Tests.Unit.Supplementary)
	rootRemedy := "under an e2e root (" + roots.ConfigKeys() + ")"
	unitErrorSuffix := "; tests are end to end: move it " + rootRemedy + " or delete it (docs/formats.md section 9.4)"
	if allowedUnits {
		unitErrorSuffix = "; move it " + rootRemedy + " or under a path of tests.unit (docs/formats.md section 9.4)"
	}
	result := Inspection{Markers: len(markers), MarkedRootUsed: make([]bool, len(roots.Marked))}
	var globs []string
	if t := p.Cfg.Tests; t != nil && t.Unit != nil {
		if allowedUnits {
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
		judged, outsideScope := ClassifyFile(p, patterns, f, root)
		if outsideScope {
			result.OutsideScope++
		}
		if !judged {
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
		for _, m := range DoubleMarkers(string(data), markers) {
			subject := fmt.Sprintf("%s: %s", f, m)
			result.Violations = append(result.Violations, Violation{Rule: "test-double", Subject: subject, Message: "test-double: " + subject})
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
