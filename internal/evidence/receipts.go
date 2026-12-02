// Package evidence joins the design to receipts from real test runs
// (docs/formats.md sections 10, 10.1 and 12). Every command that judges
// evidence (verify, owed sync, proof, status, probe) uses this package.
package evidence

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"sort"
	"strings"

	"github.com/RamXX/machinery/v2/internal/gitx"
	"github.com/RamXX/machinery/v2/internal/project"
)

// Outcomes and replay values of a receipt (section 10).
const (
	Pass       = "pass"
	Fail       = "fail"
	Skip       = "skip"
	Reproduced = "reproduced"
	Refuted    = "refuted"
)

// Receipt is one receipt line.
type Receipt struct {
	ID       string
	Outcome  string
	Test     string
	Effects  []string
	Observed string
	Replay   string
	// Source is "adapter" for a receipt a run adapter wrote (the line of the
	// junit-xml adapter says junit-xml and is read as adapter), with its
	// Granularity (function or file) and the build Tags of the run
	// (section 10.3); "" for a receipt a test emitted.
	Source      string
	Granularity string
	Tags        any    // a list of build tags, or "unknown"
	Subtests    int    // the subtests that ran under the claim's functions
	File        string // project-relative receipts file
}

// ValidLine says of a run of an earlier commit how it is valid at the current
// one (sections 10.1, 12 and 14).
func (r RunInfo) ValidLine() string {
	return fmt.Sprintf("run: %s: made at %s, valid at HEAD through %d commit(s)", r.File, gitx.Short(r.Commit), r.Through)
}

// ExemptLine says of a run of an earlier commit how many of the paths changed
// since it a glob of evidence.exempt exempted (sections 10.1 and 12).
func (r RunInfo) ExemptLine(glob string, n int) string {
	return fmt.Sprintf("run: %s: evidence.exempt %q exempted %d path(s) changed since %s", r.File, glob, n, gitx.Short(r.Commit))
}

// RunInfo describes one complete receipts file that was used as evidence.
type RunInfo struct {
	File     string // project-relative
	Commit   string
	Command  []string
	Stack    string
	Exit     int
	Dirty    bool
	Receipts int
	// Adapter is set for a run of the adapter, with the go environment its
	// header recorded (nil for a run through --streams)
	Adapter bool
	Env     *GoEnv
	// Sets are the helpers an adapter run judged by their set, as its end
	// line records them (section 10.3)
	Sets []string
	// Through is how many commits lead from the commit of the run to the
	// current one, every path they change exempt (section 10.1); 0 for a run
	// of the current commit
	Through int
	// Platform is where the run ran, "" when its header records none; Stated
	// says that MACHINERY_PLATFORM stated it (section 10)
	Platform string
	Stated   bool
}

// line is any line of a receipts file.
type line struct {
	V       int      `json:"v"`
	Type    string   `json:"type"`
	Commit  string   `json:"commit"`
	Dirty   bool     `json:"dirty"`
	Command []string `json:"command"`
	Stack   string   `json:"stack"`
	// Platform and PlatformStated are where a run ran (section 10)
	Platform       string   `json:"platform"`
	PlatformStated bool     `json:"platform_stated"`
	ID             string   `json:"id"`
	Outcome        string   `json:"outcome"`
	Test           string   `json:"test"`
	Effects        []string `json:"effects"`
	Observed       string   `json:"observed"`
	Replay         string   `json:"replay"`
	Exit           *int     `json:"exit"`

	Source      string `json:"source"`
	Granularity string `json:"granularity"`
	Tags        any    `json:"tags"`
	Subtests    *int   `json:"subtests"`
	// Adapter names the run adapter in a header; AdapterReceipts counts, on
	// the end line, the lines that adapter wrote right before it (section 10.3)
	Adapter         any      `json:"adapter"`
	AdapterReceipts *int     `json:"adapter_receipts"`
	AdapterSets     []string `json:"adapter_sets"`
	Environment     *GoEnv   `json:"environment"`
}

// fileData is a parsed receipts file.
type fileData struct {
	Rel      string
	Header   *line // nil: not a receipts file
	End      *line // nil: incomplete run
	Receipts []Receipt
	Problems []string
	// Sum is the digest of the whole file, compared with the run ledger
	// (section 10.2).
	Sum string
}

func parseFile(abs, rel string) (*fileData, error) {
	data, err := os.ReadFile(abs)
	if err != nil {
		return nil, err
	}
	fd := &fileData{Rel: rel, Sum: digest(data)}
	type problem struct {
		n   int
		msg string
	}
	var problems []problem
	addProblem := func(n int, format string, a ...any) {
		problems = append(problems, problem{n, fmt.Sprintf("line %d: ", n) + fmt.Sprintf(format, a...)})
	}
	// receipts are kept until the end line says which lines the adapter wrote
	type parsed struct {
		n       int
		r       Receipt
		adapter bool   // has source, granularity or tags
		source  string // the source the line says
	}
	var recs []parsed
	var order []int // the lines after the header that are not blank
	endAt := 0
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 64*1024), 16*1024*1024)
	n := 0
	for sc.Scan() {
		n++
		text := strings.TrimSpace(sc.Text())
		if text == "" {
			continue
		}
		if n > 1 {
			order = append(order, n)
		}
		var l line
		if err := json.Unmarshal([]byte(text), &l); err != nil {
			if n == 1 {
				return fd, nil
			}
			addProblem(n, "not a JSON object")
			continue
		}
		if n == 1 {
			if l.Type != "run" || l.V != 1 {
				return fd, nil
			}
			fd.Header = &l
			continue
		}
		if l.V != 1 {
			addProblem(n, "v must be 1")
			continue
		}
		switch l.Type {
		case "receipt":
			if msg := checkReceipt(&l); msg != "" {
				addProblem(n, "%s", msg)
				continue
			}
			src := l.Source
			if src == JUnitXML { // a receipt of any run adapter is adapter evidence for the judgment
				src = SourceAdapter
			}
			r := Receipt{ID: l.ID, Outcome: l.Outcome, Test: l.Test,
				Effects: l.Effects, Observed: l.Observed, Replay: l.Replay,
				Source: src, Granularity: l.Granularity, Tags: l.Tags, File: rel}
			if l.Subtests != nil {
				r.Subtests = *l.Subtests
			}
			recs = append(recs, parsed{n, r, l.Source != "" || l.Granularity != "" || l.Tags != nil || l.Subtests != nil, l.Source})
		case "end":
			if l.Exit == nil {
				addProblem(n, "end line without exit")
				continue
			}
			end := l
			fd.End = &end
			endAt = n
		default:
			addProblem(n, "unknown type %q", l.Type)
		}
	}
	// the lines the adapter wrote: those its end line counts, right before it,
	// in a run whose header names the adapter (sections 10.3 and 10.6); a line
	// that says its source says that of the adapter the header names
	byAdapter, want := map[int]bool{}, ""
	if fd.Header != nil {
		want = sourceOfAdapter(fd.Header.Adapter)
	}
	if want != "" && fd.End != nil && fd.End.AdapterReceipts != nil {
		var before []int
		for _, k := range order {
			if k < endAt {
				before = append(before, k)
			}
		}
		m := min(max(*fd.End.AdapterReceipts, 0), len(before))
		for _, k := range before[len(before)-m:] {
			byAdapter[k] = true
		}
	}
	for _, p := range recs {
		if p.adapter && (!byAdapter[p.n] || (p.source != "" && p.source != want)) {
			addProblem(p.n, "%s: source, granularity, tags and subtests are written only by the run adapter: a test that emits receipts leaves them out", p.r.ID)
			continue
		}
		fd.Receipts = append(fd.Receipts, p.r)
	}
	sort.SliceStable(problems, func(i, j int) bool { return problems[i].n < problems[j].n })
	for _, p := range problems {
		fd.Problems = append(fd.Problems, p.msg)
	}
	return fd, sc.Err()
}

func checkReceipt(l *line) string {
	switch {
	case l.ID == "":
		return "receipt without id"
	case l.Outcome != Pass && l.Outcome != Fail && l.Outcome != Skip:
		return fmt.Sprintf("%s: outcome must be pass, fail or skip, got %q", l.ID, l.Outcome)
	case l.Test == "":
		return fmt.Sprintf("%s: receipt without test: name the test file in test", l.ID)
	case l.Replay != "" && l.Replay != Reproduced && l.Replay != Refuted:
		return fmt.Sprintf("%s: replay must be reproduced or refuted, got %q", l.ID, l.Replay)
	case l.Source != "" && l.Source != SourceAdapter && l.Source != JUnitXML:
		return fmt.Sprintf("%s: source must be adapter, junit-xml or absent, got %q", l.ID, l.Source)
	case l.Source != "" && l.Granularity != project.GranularityFunction && l.Granularity != project.GranularityFile:
		return fmt.Sprintf("%s: granularity must be function or file, got %q", l.ID, l.Granularity)
	case l.Source == "" && l.Granularity != "":
		return fmt.Sprintf("%s: granularity without source: adapter", l.ID)
	}
	return ""
}

// ReceiptCount returns the number of receipt lines a receipts file holds.
func ReceiptCount(abs string) (int, error) {
	fd, err := parseFile(abs, abs)
	if err != nil {
		return 0, err
	}
	return len(fd.Receipts), nil
}

// Dir returns the project-relative receipts directory without a trailing slash.
func Dir(p *project.Project) string { return strings.TrimSuffix(p.Cfg.Receipts.Dir, "/") }

// receiptFiles lists the *.jsonl files of the receipts directory, sorted by name.
func receiptFiles(p *project.Project) ([]string, error) {
	entries, err := os.ReadDir(p.Abs(Dir(p)))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var res []string
	for _, e := range entries {
		if e.Type().IsRegular() && strings.HasSuffix(e.Name(), ".jsonl") {
			res = append(res, Dir(p)+"/"+e.Name())
		}
	}
	sort.Strings(res)
	return res, nil
}

// VerdictChanges lists, sorted, the paths with uncommitted changes (changed,
// added, deleted or untracked) in files that can change a verdict (section
// 11.2).
func VerdictChanges(p *project.Project) ([]string, error) {
	paths, err := gitx.StatusPaths(p.Root)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var res []string
	for _, rel := range paths {
		if p.Cfg.VerdictFile(rel) && !seen[rel] {
			seen[rel] = true
			res = append(res, rel)
		}
	}
	sort.Strings(res)
	return res, nil
}

// NameList joins names sorted: the first five, then how many more.
func NameList(names []string) string { return nameList(append([]string(nil), names...)) }

// TreeDirty reports whether the working tree has changes outside the receipts
// directory and the owed file (section 10).
func TreeDirty(p *project.Project) (bool, error) {
	paths, err := DirtyPaths(p)
	return len(paths) > 0, err
}

// DirtyPaths lists, sorted, the paths that make the working tree dirty for a
// run (section 10, step 1): every path git status reports but the owed file,
// the receipts files and the property records.
func DirtyPaths(p *project.Project) ([]string, error) {
	paths, err := gitx.StatusPaths(p.Root)
	if err != nil {
		return nil, err
	}
	var res []string
	for _, rel := range paths {
		if !exempt(p, rel) {
			res = append(res, rel)
		}
	}
	return res, nil
}

// exempt reports whether a change to a path leaves evidence valid (sections
// 10 and 10.1): the owed file, a receipts file, or a property record of a
// vital area, whose statuses render the owed file (section 23.4).
func exempt(p *project.Project, rel string) bool {
	return rel == p.Cfg.Design.Owed || isReceipt(p, rel) || isVitalRecord(p, rel)
}

// isVitalRecord reports whether a path is a property record: a .json file
// directly in <gen>/vital.
func isVitalRecord(p *project.Project, rel string) bool {
	return strings.HasSuffix(rel, ".json") && path.Dir(rel) == strings.TrimSuffix(p.Cfg.Design.Gen, "/")+"/vital"
}

// isReceipt reports whether a project-relative path is a receipts file: a
// .jsonl file directly in the receipts directory. Nothing else in that
// directory is exempt from the dirty check or from the validity rule.
func isReceipt(p *project.Project, rel string) bool {
	return strings.HasSuffix(rel, ".jsonl") && path.Dir(rel) == Dir(p)
}

// validity decides, per commit, whether evidence from that commit is valid for
// the head (section 10.1).
type validity struct {
	p     *project.Project
	head  string
	cache map[string]bool
	// count: a valid commit -> the commits from it to the head, 0 for the head
	count map[string]int
	// exempted: a valid commit -> each glob of evidence.exempt -> the paths
	// changed since that commit that it matches
	exempted map[string]map[string]int
	// why: a commit that is not valid -> why not (section 15.6)
	why map[string]string
	// err: the first git failure; a commit it left undecided is not valid,
	// and the caller stops on it (section 10.1)
	err error
}

// fail records the first git failure.
func (v *validity) fail(err error) {
	if v.err == nil {
		v.err = err
	}
}

// through returns how many commits lead from a valid commit to the head.
func (v *validity) through(commit string) int {
	if commit == v.head || !v.valid(commit) {
		return 0
	}
	if n, ok := v.count[commit]; ok {
		return n
	}
	n, err := gitx.CountCommits(v.p.Root, commit, v.head)
	if err != nil {
		v.fail(err)
	}
	v.count[commit] = n
	return n
}

// voids says why a change voids a run of an earlier commit (section 10.1),
// or "" when it leaves the run valid: a file of the tool, or a path a glob of
// evidence.exempt matches that can change no verdict. A submodule pointer is
// never exempt.
func voids(p *project.Project, c gitx.Change, check bool) string {
	if c.Gitlink {
		return project.SubmoduleVoids(c.Path)
	}
	if kind := judged(p, c.Path); check && kind != "" {
		return c.Path + " (" + kind + ") changed since"
	}
	if p.Cfg.ToolOwned(c.Path) {
		return ""
	}
	if kind := p.Cfg.Protected(c.Path); kind != "" {
		return c.Path + " (" + kind + ") changed since"
	}
	if !project.Match(p.Cfg.EvidenceExempt(), c.Path) {
		return c.Path + " (matched by no glob of evidence.exempt) changed since"
	}
	return ""
}

// judged says what a file of the tool is that a check judges itself (section
// 14): the owed list, the adoption file or the excused file; "" for any other
// path.
func judged(p *project.Project, rel string) string {
	switch rel {
	case p.Cfg.Design.Owed:
		return "the owed list"
	case project.AdoptionName:
		return "the adoption file"
	case project.ExcusedName:
		return "the excused file"
	}
	return ""
}

// Voids says why evidence of an earlier commit is void across the given
// changes, the changes from that commit to the head (section 10.1): the first
// path, in their order, that is not exempt; "" when every one is. It is the
// rule the story gate applies to a proof, a prediction and a verdict
// (section 15.6).
func Voids(p *project.Project, changes []gitx.Change) string {
	for _, c := range changes {
		if why := voids(p, c, false); why != "" {
			return why
		}
	}
	return ""
}

// CheckVoids says why a check record does not reach a commit across the
// given changes (section 14), "" when it does: the rule of section 10.1, under
// which the owed list, the adoption file and the excused file void it too.
func CheckVoids(p *project.Project, changes []gitx.Change) string {
	for _, c := range changes {
		if why := voids(p, c, true); why != "" {
			return why
		}
	}
	return ""
}

// CheckDirtyPaths lists, sorted, the uncommitted paths that keep a check from
// being recorded (section 14): every path git status reports but the receipts
// files and the property records.
func CheckDirtyPaths(p *project.Project) ([]string, error) {
	paths, err := gitx.StatusPaths(p.Root)
	if err != nil {
		return nil, err
	}
	var res []string
	for _, rel := range paths {
		if !isReceipt(p, rel) && !isVitalRecord(p, rel) {
			res = append(res, rel)
		}
	}
	return res, nil
}

// Exempted returns, for a valid commit, how many of the paths changed since
// it each glob of evidence.exempt matches, in the order of the globs
// (section 10.1).
func (v *validity) Exempted(commit string) []int {
	globs := v.p.Cfg.EvidenceExempt()
	res := make([]int, len(globs))
	for i, g := range globs {
		res[i] = v.exempted[commit][g]
	}
	return res
}

// ValidFor reports whether evidence of the commit a line names is valid for
// head (sections 10.1 and 15.6), the value resolved as ReachAll resolves it.
func ValidFor(p *project.Project, head, commit string) (bool, error) {
	r, err := ReachAll(p, head, []string{commit})
	return r[commit].Valid, err
}

// Reach is how evidence of the commit a line names reaches the current one
// (sections 10.1 and 15.6): the commit its value resolves to, "" for none;
// whether HEAD descends from it; valid or not, and why not.
type Reach struct {
	Commit  string
	Outside bool // it resolves to a commit HEAD does not descend from
	Valid   bool
	Why     string // not valid: what section 10.1 finds first
}

// isCommitID reports whether a value is a commit id (section 15.6): a full
// sha or a prefix of at least 4 hex digits, in either case.
func isCommitID(v string) bool {
	return len(v) >= 4 && len(v) <= 40 && strings.Trim(v, "0123456789abcdefABCDEF") == ""
}

// Name is how a message names the commit of a line (section 15.6): the short
// sha of the commit it resolves to, a commit id that resolves to none by its
// first seven digits, and any other value as it is written.
func (r Reach) Name(value string) string {
	if r.Commit != "" {
		return gitx.Short(r.Commit)
	}
	if isCommitID(value) {
		return gitx.Short(value)
	}
	return value
}

// ReachAll says how evidence of each commit a line names reaches head
// (sections 10.1, 14 and 15.6), whatever their number, with at most three git
// commands: one cat-file --batch-check resolves every commit id, one rev-list
// from head finds those head descends from, and one diff-tree --stdin
// compares each of them with head. A value that is no commit id (a branch, a
// tag, HEAD, HEAD~1: a name that moves) counts for nothing and is resolved by
// no command; an empty value is no commit and is left out.
func ReachAll(p *project.Project, head string, values []string) (map[string]Reach, error) {
	res := map[string]Reach{}
	var ids []string
	for _, v := range values {
		switch {
		case v == "":
		case isCommitID(v):
			ids = append(ids, v)
		default:
			res[v] = Reach{Why: Reach{}.Name(v) + " is not a commit id: write the sha of the commit"}
		}
	}
	resolved, err := gitx.ResolveCommits(p.Root, ids)
	if err != nil {
		return nil, err
	}
	var commits []string
	for v, x := range resolved {
		if x.Commit != "" && !strings.HasPrefix(x.Commit, strings.ToLower(v)) {
			// a ref of that name shadows the prefix: it names no single commit
			x = gitx.Resolved{Ambiguous: true}
		}
		r := Reach{Commit: x.Commit}
		name := r.Name(v)
		switch {
		case x.Ambiguous:
			r.Why = name + " is ambiguous in this repository"
		case x.NoCommit:
			r.Why = name + " is not a commit"
		case x.Commit == "":
			r.Why = name + " is not in this repository"
		default:
			commits = append(commits, x.Commit)
		}
		res[v] = r
	}
	reached, err := gitx.Reachable(p.Root, head, commits)
	if err != nil {
		return nil, err
	}
	var earlier []string // the distinct commits to compare with HEAD
	seen := map[string]bool{head: true}
	for _, c := range commits {
		if reached[c] && !seen[c] {
			seen[c] = true
			earlier = append(earlier, c)
		}
	}
	sort.Strings(earlier)
	diffs, err := gitx.DiffEach(p.Root, head, earlier)
	if err != nil {
		return nil, err
	}
	for v, r := range res {
		switch {
		case r.Commit == "":
		case !reached[r.Commit]:
			r.Outside, r.Why = true, gitx.Short(r.Commit)+" is not an ancestor of HEAD"
		case r.Commit == head:
			r.Valid = true
		default:
			changes, ok := diffs[r.Commit]
			if !ok {
				return nil, fmt.Errorf("git diff-tree: no comparison of %s with HEAD", gitx.Short(r.Commit))
			}
			r.Why = Voids(p, changes)
			r.Valid = r.Why == ""
		}
		res[v] = r
	}
	return res, nil
}

func newValidity(p *project.Project, head string) *validity {
	return &validity{p: p, head: head, cache: map[string]bool{head: true}, count: map[string]int{},
		exempted: map[string]map[string]int{}, why: map[string]string{}}
}

func (v *validity) valid(commit string) bool {
	if ok, seen := v.cache[commit]; seen {
		return ok
	}
	if commit == "" { // a line that names no commit: its evidence is valid for none
		return false
	}
	why, err := v.across(commit)
	if err != nil {
		v.fail(err)
		return false // undecided: not cached, the caller stops on v.err
	}
	v.cache[commit] = why == ""
	if why != "" {
		v.why[commit] = why
	}
	return why == ""
}

// across decides a commit other than the head and says why it is not valid,
// "" when it is: a run of a commit that is not an ancestor of the head is
// never valid, whatever its tree, and one that is is valid when every path
// changed since is exempt (section 10.1).
func (v *validity) across(commit string) (string, error) {
	if ok, err := gitx.Exists(v.p.Root, commit); !ok || err != nil {
		return gitx.Short(commit) + " is not in this repository", err
	}
	if ok, err := gitx.IsAncestor(v.p.Root, commit, v.head); !ok || err != nil {
		return gitx.Short(commit) + " is not an ancestor of HEAD", err
	}
	changes, err := gitx.DiffChanges(v.p.Root, commit, v.head)
	if err != nil {
		return "", err
	}
	seen, counts := map[string]bool{}, map[string]int{}
	for _, c := range changes {
		if why := voids(v.p, c, false); why != "" {
			return why, nil
		}
		if seen[c.Path] || v.p.Cfg.ToolOwned(c.Path) {
			continue
		}
		seen[c.Path] = true
		for _, g := range v.p.Cfg.EvidenceExempt() {
			if project.Match([]string{g}, c.Path) {
				counts[g]++
			}
		}
	}
	v.exempted[commit] = counts
	return "", nil
}
