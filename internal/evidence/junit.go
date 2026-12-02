package evidence

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/RamXX/machinery/v2/internal/design"
	"github.com/RamXX/machinery/v2/internal/project"
	"github.com/RamXX/machinery/v2/internal/tags"
	"github.com/RamXX/machinery/v2/internal/testpolicy"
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

	files []string // the files under trace.tests, longest path first
	units []claimUnit
	// declared: what each claimant file declares, by file (section 2)
	declared map[string]junitDeclared
	effects  map[string]bool
	replay   map[string]bool
	doubles  []string

	exit    int
	reports int
	noneRun bool // no report was found, and that is allowed
	cases   int
	inFiles int
	// byFile: the test cases that belong to a file, and how they went
	byFile map[string]*junitTally
	// stray names what did not pass and belongs to no file: a test case, or a
	// testsuite with an error that holds none and names no file
	stray []string

	wrote    int
	summary  []string
	receipts [][]byte
}

// junitDeclared is the number of tests a claimant file declares: the greatest
// count among the entries of evidence.junit.declares that match it, and how
// many entries match (none: the floor cannot be judged).
type junitDeclared struct {
	entries, tests int
}

// junitTally is what a file got: its test cases, how many failed (a failure
// element of their own, or of a testsuite they are in) and how many only
// skipped, and whether a testsuite that names the file has an error of its own.
type junitTally struct {
	total, failed, skipped int
	suiteError             bool
}

// verdict is the verdict of the file: the worst of its test cases (section 10.6).
func (t *junitTally) verdict() string {
	switch {
	case t.failed > 0 || t.suiteError:
		return Fail
	case t.skipped > 0:
		return Skip
	}
	return Pass
}

// failElements are the children of a testcase that make it fail.
var failElements = []string{"failure", "error", "flakyFailure", "flakyError", "rerunFailure", "rerunError"}

// incompleteXML is what a report that is not well-formed is: cut, or not XML.
const incompleteXML = "not a complete JUnit XML document"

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
	if a.declared, err = declaredTests(p, a.units); err != nil {
		return nil, err
	}
	return a, nil
}

// declaredTests counts the tests each claimant file declares, from the file in
// the work tree and the entries of evidence.junit.declares (section 2).
func declaredTests(p *project.Project, units []claimUnit) (map[string]junitDeclared, error) {
	entries := testpolicy.Declares(&p.Cfg)
	res := map[string]junitDeclared{}
	for _, u := range units {
		if _, done := res[u.File]; done {
			continue
		}
		var got junitDeclared
		var lines []string
		for _, e := range entries {
			if !project.Match([]string{e.Glob}, u.File) {
				continue
			}
			if got.entries == 0 {
				data, err := os.ReadFile(filepath.Join(p.Root, filepath.FromSlash(u.File)))
				if err != nil {
					return nil, err
				}
				lines = strings.Split(string(data), "\n")
			}
			re, err := regexp.Compile(e.Pattern)
			if err != nil {
				return nil, project.Errf("evidence.junit.declares: %q: %q is not a valid pattern", e.Glob, e.Pattern)
			}
			n := 0
			for _, l := range lines {
				if re.MatchString(strings.TrimSuffix(l, "\r")) {
					n++
				}
			}
			got.entries++
			got.tests = max(got.tests, n)
		}
		res[u.File] = got
	}
	return res, nil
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

// holds reports whether an element of the name is anywhere below the node.
func (n xmlNode) holds(name string) bool {
	for _, k := range n.Kids {
		if k.XMLName.Local == name || k.holds(name) {
			return true
		}
	}
	return false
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
		return root, fmt.Errorf(incompleteXML)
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
		s := junitSuite{n.attr("name"), n.attr("file"), n.has("failure", "error")}
		if s.bad {
			a.suiteError(n, s)
		}
		suites = append(suites[:len(suites):len(suites)], s)
	case "testcase":
		a.tally(n, suites)
		return
	}
	for _, k := range n.Kids {
		a.walk(k, suites)
	}
}

// suiteError records a testsuite with a failure or an error of its own: the
// file it names fails even when no test case of it is in the report, and one
// that names no file and holds no test case may be about any file.
func (a *JUnit) suiteError(n xmlNode, s junitSuite) {
	if file := a.fileOf([]string{s.file, s.name}); file != "" {
		a.of(file).suiteError = true
		return
	}
	if !n.holds("testcase") {
		name := s.name
		if name == "" {
			name = "(unnamed)"
		}
		a.stray = append(a.stray, "testsuite "+name)
	}
}

// of returns the tally of a file.
func (a *JUnit) of(file string) *junitTally {
	t := a.byFile[file]
	if t == nil {
		t = &junitTally{}
		a.byFile[file] = t
	}
	return t
}

// tally counts one test case for the file it belongs to.
func (a *JUnit) tally(tc xmlNode, suites []junitSuite) {
	failed := tc.has(failElements...)
	for _, s := range suites {
		failed = failed || s.bad
	}
	skipped := !failed && tc.has("skipped")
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
		if failed || skipped {
			name := tc.attr("name")
			if c := tc.attr("classname"); c != "" {
				name = c + "::" + name
			}
			a.stray = append(a.stray, "test case "+name)
		}
		return
	}
	a.inFiles++
	t := a.of(file)
	t.total++
	switch {
	case failed:
		t.failed++
	case skipped:
		t.skipped++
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
	// a pass of the run counts only when the command exited 0 and nothing that
	// did not pass may belong to any file; a fail or a skip is always written
	counts := a.exit == 0 && len(a.stray) == 0
	ran := map[string]bool{} // ids with a verdict of one of their files
	claimed := map[string]bool{}
	notPass := map[string]bool{} // files that claim and did not pass
	held := map[string]string{}  // files whose pass the floor holds back, and the summary line of each
	wrote := map[string]int{}
	var lines [][]byte
	for _, u := range a.units {
		claimed[u.ID] = true
		t := a.byFile[u.File]
		if t == nil {
			continue
		}
		ran[u.ID] = true
		verdict := t.verdict()
		var observed string
		switch verdict {
		case Pass:
			if !counts {
				continue
			}
			if why := a.floor(u.File, t.total); why != "" {
				held[u.File] = why
				continue
			}
			observed = fmt.Sprintf("junit-xml: all %d test case(s) of the file passed", t.total)
		case Fail:
			notPass[u.File] = true
			observed = fmt.Sprintf("junit-xml: %d of %d test case(s) of the file failed", t.failed, t.total)
			if t.total == 0 {
				observed = "junit-xml: a testsuite that names the file has an error"
			}
		case Skip:
			notPass[u.File] = true
			observed = fmt.Sprintf("junit-xml: %d of %d test case(s) of the file skipped", t.skipped, t.total)
		}
		wrote[verdict]++
		lines = append(lines, jsonLine(junitReceipt{V: 1, Type: "receipt", ID: u.ID, Outcome: verdict, Test: u.File,
			Observed: observed, Source: JUnitXML, Granularity: project.GranularityFile}))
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
		fmt.Sprintf("adapter: receipts written: %d pass, %d fail, %d skip", wrote[Pass], wrote[Fail], wrote[Skip]),
		fmt.Sprintf("adapter: claimed, not run: %d id(s)", notRun))
	if a.exit != 0 {
		a.summary = append(a.summary, fmt.Sprintf("adapter: the command exited %d: no pass of this run counts", a.exit))
	}
	stray := sortedKeys(setOf(a.stray))
	for i, s := range stray {
		if i == maxStrayLines {
			a.summary = append(a.summary, fmt.Sprintf("adapter: and %d more that did not pass and name no file under trace.tests: no pass of this run counts", len(stray)-i))
			break
		}
		a.summary = append(a.summary, fmt.Sprintf("adapter: %s did not pass and names no file under trace.tests: no pass of this run counts", s))
	}
	for _, f := range sortedKeys(notPass) {
		t := a.byFile[f]
		switch {
		case t.verdict() == Skip:
			a.summary = append(a.summary, fmt.Sprintf("adapter: %s: skip: %d of its %d test case(s) skipped", f, t.skipped, t.total))
		case t.total == 0:
			a.summary = append(a.summary, fmt.Sprintf("adapter: %s: fail: a testsuite that names the file has an error", f))
		default:
			a.summary = append(a.summary, fmt.Sprintf("adapter: %s: fail: %d of its %d test case(s) failed", f, t.failed, t.total))
		}
	}
	for _, f := range sortedKeys(held) {
		a.summary = append(a.summary, fmt.Sprintf("adapter: %s: %s", f, held[f]))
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

// floor returns why the pass of a file is held back, "" when the report lists
// as many test cases of it as it declares (section 10.6).
func (a *JUnit) floor(file string, reported int) string {
	d := a.declared[file]
	switch {
	case d.entries == 0:
		return "no entry of evidence.junit.declares matches it; add one, or have the test emit its receipt"
	case d.tests == 0:
		return "evidence.junit.declares counts 0 declared tests in it; no receipt: correct the pattern, or have the test emit its receipt"
	case reported < d.tests:
		return fmt.Sprintf("%d of %d declared tests reported; no receipt: run the whole file", reported, d.tests)
	}
	return ""
}

// maxStrayLines is how many test cases that name no file the summary names.
const maxStrayLines = 10
