// Package checkrecord keeps the record of the checks of the tool
// (docs/formats.md section 14): the commits machinery check ran at, per
// project, in the git common directory every worktree shares.
package checkrecord

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/RamXX/machinery/v2/internal/evidence"
	"github.com/RamXX/machinery/v2/internal/gitx"
	"github.com/RamXX/machinery/v2/internal/project"
)

// record is <git common dir>/machinery/checks/<full sha>.json.
type record struct {
	Version  int      `json:"version"`
	Commit   string   `json:"commit"`
	Projects []string `json:"projects"`
}

func (r *record) has(proj string) bool {
	for _, p := range r.Projects {
		if p == proj {
			return true
		}
	}
	return false
}

// store is where the records are and the project they are about: its
// directory relative to the top of the work tree, "." for the top.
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
	return &store{root: p.Root, dir: filepath.Join(common, "machinery", "checks"), project: proj}, nil
}

func (s *store) path(sha string) string { return filepath.Join(s.dir, sha+".json") }

// read returns the record of a commit, nil for none: a record that cannot
// be read, does not parse or names another commit counts as none.
func (s *store) read(sha string) *record {
	data, err := os.ReadFile(s.path(sha))
	if err != nil {
		return nil
	}
	var r record
	if json.Unmarshal(data, &r) != nil || r.Commit != sha {
		return nil
	}
	return &r
}

// notRecorded says which file could not be written and why, by its path
// from the project root.
func (s *store) notRecorded(err error) error {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		rel := pe.Path
		if r, rerr := filepath.Rel(s.root, pe.Path); rerr == nil {
			rel = filepath.ToSlash(r)
		}
		return fmt.Errorf("the check is not recorded: %s: %v", rel, pe.Err)
	}
	return fmt.Errorf("the check is not recorded: %v", err)
}

// Record records that a check of the project ran at HEAD. Outside a git
// repository and before the first commit it records nothing.
func Record(p *project.Project) error {
	head, err := gitx.HeadIfAny(p.Root)
	if err != nil || head == "" {
		return err
	}
	s, err := open(p)
	if err != nil {
		return err
	}
	r := s.read(head)
	projects := []string{s.project}
	if r != nil {
		if r.has(s.project) {
			return nil
		}
		projects = append(projects, r.Projects...)
	}
	sort.Strings(projects)
	quoted := make([]string, len(projects))
	for i, name := range projects {
		b, _ := json.Marshal(name)
		quoted[i] = string(b)
	}
	commit, _ := json.Marshal(head)
	line := fmt.Sprintf("{\"version\": 1, \"commit\": %s, \"projects\": [%s]}\n", commit, strings.Join(quoted, ", "))
	if err := project.WriteFileAtomic(s.path(head), []byte(line)); err != nil {
		return s.notRecorded(err)
	}
	return nil
}

// Reaches reports whether a check of the project is recorded at head or at
// an ancestor that head reaches through commits that cannot change a
// verdict: from head to its parents and on, through commits at which
// evidence of theirs would be valid at head (section 10.1).
func Reaches(p *project.Project, head string) (bool, error) {
	s, err := open(p)
	if err != nil {
		return false, err
	}
	seen := map[string]bool{head: true}
	for queue := []string{head}; len(queue) > 0; queue = queue[1:] {
		sha := queue[0]
		if r := s.read(sha); r != nil && r.has(s.project) {
			return true, nil
		}
		parents, err := gitx.Parents(p.Root, sha)
		if err != nil {
			return false, err
		}
		for _, q := range parents {
			if seen[q] {
				continue
			}
			seen[q] = true
			ok, err := evidence.ValidFor(p, head, q)
			if err != nil {
				return false, err
			}
			if ok {
				queue = append(queue, q)
			}
		}
	}
	return false, nil
}
