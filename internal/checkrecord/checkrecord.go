// Package checkrecord keeps the record of the checks of the tool
// (docs/formats.md section 14): per project and per commit, the verdict of
// the latest check, in the git common directory every worktree shares.
package checkrecord

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/RamXX/machinery/v2/internal/evidence"
	"github.com/RamXX/machinery/v2/internal/gitx"
	"github.com/RamXX/machinery/v2/internal/project"
)

// The verdicts a record holds.
const (
	Passed = "passed"
	Failed = "failed"
)

// record is <git common dir>/machinery/checks/<key>/<full sha>.json.
type record struct {
	Tools   map[string]string `json:"tools"`
	Version int               `json:"version"`
	Commit  string            `json:"commit"`
	Project string            `json:"project"`
	Verdict string            `json:"verdict"`
}

// store is where the records of one project are: the project directory
// relative to the top of the work tree ("." for the top) and the directory
// named by its key.
type store struct {
	root, dir, project string
	tools              map[string]string
}

func open(p *project.Project) (*store, error) {
	common, err := gitx.CommonDir(p.Root)
	if err != nil {
		return nil, err
	}
	prefix, err := gitx.Prefix(p.Root)
	if err != nil {
		return nil, err
	}
	proj := strings.TrimSuffix(prefix, "/")
	if proj == "" {
		proj = "."
	}
	sum := sha256.Sum256([]byte(proj))
	key := hex.EncodeToString(sum[:])[:16]
	return &store{tools: toolInputs(p), root: p.Root, dir: filepath.Join(common, "machinery", "checks", key), project: proj}, nil
}

func (s *store) path(sha string) string { return filepath.Join(s.dir, sha+".json") }

// read returns the record of a commit, nil for none: a record that cannot
// be read, does not parse, or names another commit, another project or no
// verdict counts as none.
func (s *store) read(sha string) *record {
	data, err := os.ReadFile(s.path(sha))
	if err != nil {
		return nil
	}
	var r record
	if json.Unmarshal(data, &r) != nil || r.Version != 2 || r.Commit != sha || r.Project != s.project ||
		(r.Verdict != Passed && r.Verdict != Failed) {
		return nil
	}
	return &r
}

// rel names a path from the project root, so that no absolute path is
// printed: as it is when it lies below the root, else with the symbolic links
// of both resolved (a worktree's git directory lies elsewhere).
func (s *store) rel(path string) string {
	if r, err := filepath.Rel(s.root, path); err == nil && !strings.HasPrefix(r, "..") {
		return filepath.ToSlash(r)
	}
	if r, err := filepath.Rel(resolved(s.root), resolved(path)); err == nil {
		return filepath.ToSlash(r)
	}
	return "<git common dir>/machinery/checks/" + filepath.Base(s.dir) + "/" + filepath.Base(path)
}

// resolved is a path with the symbolic links of its longest existing prefix
// resolved.
func resolved(path string) string {
	rest := ""
	for p := path; ; p = filepath.Dir(p) {
		if r, err := filepath.EvalSymlinks(p); err == nil {
			return filepath.Join(r, rest)
		}
		if filepath.Dir(p) == p {
			return path
		}
		rest = filepath.Join(filepath.Base(p), rest)
	}
}

// warning is the line of a record that could not be written: the record's
// own path and the system's reason, never a temporary file; for a git
// command that failed, the command and its exit code, never the directory or
// what git said, which may hold an absolute path.
func (s *store) warning(path string, err error) string {
	return "machinery check: warning: not recorded: " + s.rel(path) + ": " + reason(err)
}

func reason(err error) string {
	var errno syscall.Errno
	if errors.As(err, &errno) {
		return errno.Error()
	}
	var ge *gitx.Error
	if errors.As(err, &ge) {
		return ge.Brief()
	}
	return "it cannot be written"
}

// Record records the verdict of a check of the project at HEAD and returns
// the line to print on stderr, "" for none: a tree with uncommitted changes
// gets no record, and a record that cannot be written is a warning.
// Outside a git repository and before the first commit nothing is recorded.
func Record(p *project.Project, passed bool) string {
	warn := func(err error) string {
		var ge *gitx.Error
		if errors.As(err, &ge) {
			return "machinery check: warning: not recorded: " + ge.Brief()
		}
		return "machinery check: warning: not recorded: " + reason(err)
	}
	head, err := gitx.HeadIfAny(p.Root)
	if err != nil {
		return warn(err)
	}
	if head == "" {
		return ""
	}
	dirty, err := evidence.CheckDirtyPaths(p)
	if err != nil {
		return warn(err)
	}
	if len(dirty) > 0 {
		return "machinery check: not recorded: uncommitted changes in " + evidence.NameList(dirty) +
			"; commit them and run machinery check again"
	}
	s, err := open(p)
	if err != nil {
		return warn(err)
	}
	verdict := Failed
	if passed {
		verdict = Passed
	}
	commit, _ := json.Marshal(head)
	proj, _ := json.Marshal(s.project)
	tools, _ := json.Marshal(s.tools)
	line := fmt.Sprintf("{\"version\": 2, \"commit\": %s, \"project\": %s, \"verdict\": %q, \"tools\": %s}\n", commit, proj, verdict, tools)
	if err := project.WriteFileAtomic(s.path(head), []byte(line)); err != nil {
		return s.warning(s.path(head), err)
	}
	return ""
}

// Found is what the walk from HEAD found: the nearest record of the project
// that reaches HEAD, with its commit, its verdict and how many commits lead
// from it to HEAD (0 at HEAD); or, with no such record, the first record the
// walk stopped at (Void, "" for none) and why it is void.
type Found struct {
	Commit, Verdict string
	Through         int
	Void, Why       string
}

// records lists the records of the project, by commit: there are few, one
// per commit it was checked at. A record that cannot be read or does not
// parse counts as none, and so does a directory that cannot be read.
func (s *store) records() map[string]*record {
	res := map[string]*record{}
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return res
	}
	for _, e := range entries {
		sha, ok := strings.CutSuffix(e.Name(), ".json")
		if !ok || e.IsDir() {
			continue
		}
		if r := s.read(sha); r != nil {
			res[sha] = r
		}
	}
	return res
}

// Nearest returns the record of the project at head, else the first found
// walking from head to its parents, in their order, and on, through commits
// at which a check record reaches head (section 14). The records are listed
// first; with none the walk is not made. The walk reads the history once, as
// one stream, and stops at the first record it finds or where no parent is
// left to follow. It compares each commit with its parent, not with head:
// from a commit a check record reaches head across, a parent reaches it
// exactly when nothing between the two voids it, and for the first that
// does not, the paths that void it are the same.
func Nearest(p *project.Project, head string) (*Found, error) {
	s, err := open(p)
	if err != nil {
		return nil, err
	}
	recs := s.records()
	found := func(sha string) (*Found, error) {
		// Keep the record for the changed-path explanation on a void edge.
		// Only a record reached through exempt changes can supply a verdict.
		if !maps.Equal(s.tools, recs[sha].Tools) {
			return &Found{}, nil
		}
		f := &Found{Commit: sha, Verdict: recs[sha].Verdict}
		if sha != head {
			if f.Through, err = gitx.CountCommits(p.Root, sha, head); err != nil {
				return nil, err
			}
		}
		return f, nil
	}
	none := &Found{}
	switch {
	case len(recs) == 0:
		return none, nil
	case recs[head] != nil:
		return found(head)
	}
	entries := map[string]gitx.Entry{}
	seen := map[string]bool{head: true}
	queue := []string{head}
	var result *Found
	// step follows the queue as far as the entries read so far allow; done
	// once a record is found or the queue is empty
	step := func() (bool, error) {
		for len(queue) > 0 {
			sha := queue[0]
			if recs[sha] != nil {
				f, err := found(sha)
				result = f
				return true, err
			}
			e, ok := entries[sha]
			if !ok {
				return false, nil
			}
			queue = queue[1:]
			delete(entries, sha)
			for _, q := range e.Parents {
				if seen[q] {
					continue
				}
				seen[q] = true
				changes := e.Changes
				if e.Merged {
					if changes, err = gitx.DiffChanges(p.Root, q, sha); err != nil {
						return true, err
					}
				}
				switch why := evidence.CheckVoids(p, changes); {
				case why == "":
					queue = append(queue, q)
				case none.Void == "" && recs[q] != nil:
					none.Void, none.Why = q, why
				}
			}
		}
		result = none
		return true, nil
	}
	err = gitx.Walk(p.Root, head, func(e gitx.Entry) (bool, error) {
		entries[e.Commit] = e
		return step()
	})
	if err != nil {
		return nil, err
	}
	if result == nil { // the history ended with a commit still to follow
		return nil, fmt.Errorf("git rev-list %s: the history ended before the walk did", gitx.Short(head))
	}
	return result, nil
}

// Line is the check line of status for an adopted project (section 14).
func Line(f *Found, head string) string {
	if f.Commit == "" {
		if f.Void != "" {
			return fmt.Sprintf("check: none recorded in this clone at %s; the check at %s is void: %s; run machinery check",
				gitx.Short(head), gitx.Short(f.Void), f.Why)
		}
		return fmt.Sprintf("check: none recorded in this clone at %s; run machinery check", gitx.Short(head))
	}
	line := fmt.Sprintf("check: %s at %s", f.Verdict, gitx.Short(f.Commit))
	if f.Through > 0 {
		line += fmt.Sprintf(", valid at HEAD through %d commit(s)", f.Through)
	}
	if f.Verdict == Failed {
		line += ": fix what machinery check finds before work lands"
	}
	return line
}
