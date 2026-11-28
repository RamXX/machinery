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
	"io/fs"
	"os"
	"path/filepath"
	"strings"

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
	Version int    `json:"version"`
	Commit  string `json:"commit"`
	Project string `json:"project"`
	Verdict string `json:"verdict"`
}

// store is where the records of one project are: the project directory
// relative to the top of the work tree ("." for the top) and the directory
// named by its key.
type store struct{ root, dir, project string }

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
	return &store{root: p.Root, dir: filepath.Join(common, "machinery", "checks", key), project: proj}, nil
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
	if json.Unmarshal(data, &r) != nil || r.Commit != sha || r.Project != s.project ||
		(r.Verdict != Passed && r.Verdict != Failed) {
		return nil
	}
	return &r
}

// rel names a path from the project root.
func (s *store) rel(path string) string {
	if r, err := filepath.Rel(s.root, path); err == nil {
		return filepath.ToSlash(r)
	}
	return path
}

// Record records the verdict of a check of the project at HEAD and returns
// the line to print on stderr, "" for none: a tree dirty by the rule of a
// run gets no record, and a record that cannot be written is a warning.
// Outside a git repository and before the first commit nothing is recorded.
func Record(p *project.Project, passed bool) string {
	warn := func(err error) string { return "machinery check: warning: not recorded: " + err.Error() }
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
	line := fmt.Sprintf("{\"version\": 1, \"commit\": %s, \"project\": %s, \"verdict\": %q}\n", commit, proj, verdict)
	if err := project.WriteFileAtomic(s.path(head), []byte(line)); err != nil {
		var pe *fs.PathError
		if errors.As(err, &pe) {
			return fmt.Sprintf("machinery check: warning: not recorded: %s: %v", s.rel(pe.Path), pe.Err)
		}
		return warn(err)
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

// Nearest returns the record of the project at head, else the first found
// walking from head to its parents, in their order, and on, through commits
// at which a check record reaches head (section 14).
func Nearest(p *project.Project, head string) (*Found, error) {
	s, err := open(p)
	if err != nil {
		return nil, err
	}
	none := &Found{}
	seen := map[string]bool{head: true}
	for queue := []string{head}; len(queue) > 0; queue = queue[1:] {
		sha := queue[0]
		if r := s.read(sha); r != nil {
			f := &Found{Commit: sha, Verdict: r.Verdict}
			if sha != head {
				if f.Through, err = gitx.CountCommits(p.Root, sha, head); err != nil {
					return nil, err
				}
			}
			return f, nil
		}
		parents, err := gitx.Parents(p.Root, sha)
		if err != nil {
			return nil, err
		}
		for _, q := range parents {
			if seen[q] {
				continue
			}
			seen[q] = true
			reach, err := evidence.CheckReachOf(p, head, q)
			if err != nil {
				return nil, err
			}
			switch {
			case reach.Valid:
				queue = append(queue, q)
			case none.Void == "" && s.read(q) != nil:
				none.Void, none.Why = q, reach.Why
			}
		}
	}
	return none, nil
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
		line += fmt.Sprintf(", valid at HEAD through %d exempt commit(s)", f.Through)
	}
	if f.Verdict == Failed {
		line += ": fix what machinery check finds before work lands"
	}
	return line
}
