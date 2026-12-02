package evidence

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/RamXX/machinery/v2/internal/design"
	"github.com/RamXX/machinery/v2/internal/project"
	"github.com/RamXX/machinery/v2/internal/tags"
)

// JUnitXML is the name of the run adapter for JUnit XML reports, and the
// source of the receipts it writes (section 10.6).
const JUnitXML = "junit-xml"

// JUnitEnv names the directory a command leaves its JUnit reports in.
const JUnitEnv = "MACHINERY_JUNIT_XML"

// sourceOfAdapter returns the source the receipts of a run adapter carry,
// "" for a header that names none.
func sourceOfAdapter(name any) string {
	switch name {
	case GoTestJSON:
		return SourceAdapter
	case JUnitXML:
		return JUnitXML
	}
	return ""
}

// NoReport is a run of the adapter whose command left no report: nothing of
// the run is kept (section 10.6).
type NoReport struct{}

func (*NoReport) Error() string {
	return "--adapter " + JUnitXML + ": no report in " + JUnitEnv + ": have the runner write its JUnit XML there, or pass --allow-no-streams"
}

// JUnit is the run adapter junit-xml: it reads the JUnit XML reports a
// command leaves and writes the receipts of the ids the non-Go test files
// claim (section 10.6).
type JUnit struct {
	// AllowNoStreams: a command that leaves no report is no failure
	AllowNoStreams bool

	files   []string // the files under trace.tests, longest path first
	units   []claimUnit
	effects map[string]bool
	replay  map[string]bool
	doubles []string

	exit    int
	reports int
	noneRun bool // no report was found, and that is allowed
	cases   int
	inFiles int
	// byFile: the test cases that belong to a file, and how many did not pass
	byFile map[string]*junitTally
	// stray counts the test cases that did not pass and belong to no file
	stray int

	wrote    int
	summary  []string
	receipts [][]byte
}

type junitTally struct{ total, bad int }

// NewJUnit reads the claims of the test files that are not Go files and
// refuses what the adapter cannot join (section 10.6).
func NewJUnit(p *project.Project, d *design.Design) (*JUnit, error) {
	if p.Cfg.Trace == nil || len(p.Cfg.Trace.Tests) == 0 {
		return nil, refuseFor(JUnitXML, "trace.tests is not set: the adapter joins the run to the claims of the test files; list them in machinery.yaml")
	}
	list, err := tags.TestFiles(p)
	if err != nil {
		return nil, err
	}
	a := &JUnit{byFile: map[string]*junitTally{}, files: append([]string{}, list...)}
	sort.Slice(a.files, func(i, j int) bool {
		if len(a.files[i]) != len(a.files[j]) {
			return len(a.files[i]) > len(a.files[j])
		}
		return a.files[i] < a.files[j]
	})
	var claiming []string // a Go test file is judged by go-test-json
	for _, f := range list {
		if !strings.HasSuffix(f, ".go") {
			claiming = append(claiming, f)
		}
	}
	scan, err := tags.ScanWithRejectedClaims(p, claiming)
	if err != nil {
		return nil, err
	}
	a.units, _, a.effects, a.replay = readClaims(d, nil, scan.Found)
	a.doubles = testDoubleFiles(d, scan)
	return a, nil
}

// Name is the name the run header records.
func (a *JUnit) Name() string { return JUnitXML }

// StreamsVar is the variable that names the directory of the reports.
func (a *JUnit) StreamsVar() string { return JUnitEnv }

// Consume is not used: the command's output is not read.
func (a *JUnit) Consume(stream io.Reader, out io.Writer) error {
	_, err := io.Copy(out, stream)
	return err
}

// Environment is nil: machinery records no environment of the command.
func (a *JUnit) Environment() any { return nil }

// Sets is nil: no file is judged by a set.
func (a *JUnit) Sets() []string { return nil }

// Platform is "": machinery does not know where the command ran its tests.
func (a *JUnit) Platform() string { return "" }

// Exited records the exit code of the command, before the reports are read.
func (a *JUnit) Exited(code int) { a.exit = code }

// Wrote is the number of receipts the adapter wrote, after Receipts.
func (a *JUnit) Wrote() int { return a.wrote }

// Summary is the summary of the run, after Receipts.
func (a *JUnit) Summary() []string { return a.summary }

// ReadStreams reads every regular file directly in dir whose name ends in
// .xml, in the order of their names, as a JUnit report. A file that is not a
// report leaves the run incomplete. keep is not used: the command line
// refuses --keep-streams for this adapter.
func (a *JUnit) ReadStreams(dir, keep, label string) error {
	entries, err := os.ReadDir(dir) // sorted by name
	if err != nil {
		return err
	}
	for _, e := range entries {
		name := e.Name()
		if !e.Type().IsRegular() || !strings.HasSuffix(name, ".xml") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return err
		}
		root, err := parseReport(data)
		if err != nil {
			return &Incomplete{What: "report " + name + ": " + err.Error(), Todo: "fix what writes the report"}
		}
		a.reports++
		a.walk(root, nil)
	}
	if a.reports == 0 {
		if !a.AllowNoStreams {
			return &NoReport{}
		}
		a.noneRun = true
	}
	return nil
}

// xmlNode is any element of a report.
type xmlNode struct {
	XMLName xml.Name
	Attrs   []xml.Attr `xml:",any,attr"`
	Kids    []xmlNode  `xml:",any"`
}

func (n xmlNode) attr(name string) string {
	for _, at := range n.Attrs {
		if at.Name.Local == name {
			return at.Value
		}
	}
	return ""
}

func (n xmlNode) has(names ...string) bool {
	for _, k := range n.Kids {
		for _, name := range names {
			if k.XMLName.Local == name {
				return true
			}
		}
	}
	return false
}

// parseReport reads one report: well-formed XML whose root is testsuites or
// testsuite.
func parseReport(data []byte) (xmlNode, error) {
	var root xmlNode
	if len(bytes.TrimSpace(data)) == 0 {
		return root, fmt.Errorf("the file is empty")
	}
	if err := xml.Unmarshal(data, &root); err != nil {
		return root, err
	}
	if root.XMLName.Local != "testsuites" && root.XMLName.Local != "testsuite" {
		return root, fmt.Errorf("the root element is %s, not testsuites or testsuite", root.XMLName.Local)
	}
	return root, nil
}

// junitSuite is an enclosing testsuite of a test case.
type junitSuite struct {
	name, file string
	bad        bool // it has a failure or an error of its own
}

// walk tallies the test cases below a node; suites are the enclosing
// testsuite elements, outermost first.
func (a *JUnit) walk(n xmlNode, suites []junitSuite) {
	switch n.XMLName.Local {
	case "testsuite":
		suites = append(suites[:len(suites):len(suites)], junitSuite{n.attr("name"), n.attr("file"), n.has("failure", "error")})
	case "testcase":
		a.tally(n, suites)
		return
	}
	for _, k := range n.Kids {
		a.walk(k, suites)
	}
}

// tally counts one test case for the file it belongs to.
func (a *JUnit) tally(tc xmlNode, suites []junitSuite) {
	bad := tc.has("failure", "error", "skipped", "flakyFailure", "flakyError", "rerunFailure", "rerunError")
	for _, s := range suites {
		bad = bad || s.bad
	}
	// the file of the test case, then of its suites, then the class of the test case, then the suites' names
	var values []string
	values = append(values, tc.attr("file"))
	for i := len(suites) - 1; i >= 0; i-- {
		values = append(values, suites[i].file)
	}
	values = append(values, tc.attr("classname"))
	for i := len(suites) - 1; i >= 0; i-- {
		values = append(values, suites[i].name)
	}
	a.cases++
	file := a.fileOf(values)
	if file == "" {
		if bad {
			a.stray++
		}
		return
	}
	a.inFiles++
	t := a.byFile[file]
	if t == nil {
		t = &junitTally{}
		a.byFile[file] = t
	}
	t.total++
	if bad {
		t.bad++
	}
}

// fileOf returns the first of the values that names a file under
// trace.tests: the project-relative path, or a path that ends with / and
// that path, the longest winning.
func (a *JUnit) fileOf(values []string) string {
	for _, v := range values {
		if v == "" {
			continue
		}
		v = path.Clean(v)
		for _, f := range a.files {
			if v == f || strings.HasSuffix(v, "/"+f) {
				return f
			}
		}
	}
	return ""
}

// Receipts joins the reports to the claims and returns the receipt lines,
// sorted by id and file. Call it once, after ReadStreams.
func (a *JUnit) Receipts() [][]byte {
	type junitReceipt struct {
		V           int    `json:"v"`
		Type        string `json:"type"`
		ID          string `json:"id"`
		Outcome     string `json:"outcome"`
		Test        string `json:"test"`
		Observed    string `json:"observed"`
		Source      string `json:"source"`
		Granularity string `json:"granularity"`
	}
	counts := a.exit == 0 && a.stray == 0 // a run whose pass may be written
	ran := map[string]bool{}              // ids with a test case of one of their files
	claimed := map[string]bool{}
	notPass := map[string]bool{} // files that claim and did not pass
	var lines [][]byte
	for _, u := range a.units {
		claimed[u.ID] = true
		t := a.byFile[u.File]
		switch {
		case t == nil:
			continue
		case t.bad > 0:
			ran[u.ID], notPass[u.File] = true, true
			continue
		}
		ran[u.ID] = true
		if !counts {
			continue
		}
		lines = append(lines, jsonLine(junitReceipt{V: 1, Type: "receipt", ID: u.ID, Outcome: Pass, Test: u.File,
			Observed: fmt.Sprintf("junit-xml: all %d test case(s) of the file passed", t.total), Source: JUnitXML, Granularity: project.GranularityFile}))
	}
	a.wrote = len(lines)
	notRun := 0
	for id := range claimed {
		if !ran[id] {
			notRun++
		}
	}
	a.summary = nil
	if a.noneRun {
		a.summary = append(a.summary, fmt.Sprintf("adapter %s: no report in %s: the command ran nothing the adapter can read, and nothing is proven", JUnitXML, JUnitEnv))
	} else {
		a.summary = append(a.summary, fmt.Sprintf("adapter %s: %d report(s), %d test case(s), %d of them in files under trace.tests", JUnitXML, a.reports, a.cases, a.inFiles))
	}
	a.summary = append(a.summary,
		fmt.Sprintf("adapter: receipts written: %d pass, 0 fail, 0 skip", a.wrote),
		fmt.Sprintf("adapter: claimed, not run: %d id(s)", notRun))
	if a.exit != 0 {
		a.summary = append(a.summary, fmt.Sprintf("adapter: the command exited %d: no pass is written from this run", a.exit))
	}
	if a.stray > 0 {
		a.summary = append(a.summary, fmt.Sprintf("adapter: %d test case(s) did not pass and name no file under trace.tests: no pass is written from this run", a.stray))
	}
	for _, f := range sortedKeys(notPass) {
		t := a.byFile[f]
		a.summary = append(a.summary, fmt.Sprintf("adapter: %s: no pass written: %d of its %d test case(s) did not pass", f, t.bad, t.total))
	}
	if len(a.effects) > 0 {
		a.summary = append(a.summary, fmt.Sprintf("adapter: needs a receipt with effects: %d tc id(s)", len(a.effects)))
	}
	if len(a.replay) > 0 {
		a.summary = append(a.summary, fmt.Sprintf("adapter: needs a receipt with a replay: %d cx id(s)", len(a.replay)))
	}
	for _, f := range a.doubles {
		a.summary = append(a.summary, fmt.Sprintf("adapter: %s: no receipts written; the file uses a test double (docs/formats.md section 9.4)", f))
	}
	return lines
}
