package stages

import (
	"fmt"
	"os"
	"path"

	"github.com/RamXX/machinery/v2/internal/design"
	"github.com/RamXX/machinery/v2/internal/gitx"
	"github.com/RamXX/machinery/v2/internal/project"
	"github.com/RamXX/machinery/v2/internal/report"
	"github.com/RamXX/machinery/v2/internal/tags"
)

// ratchetServed compares code claims only for active actions that became owed.
func ratchetServed(s *report.Stage, d *design.Design, base *project.Project, ref string, baseOwed, nowOwed map[string]design.OwedEntry) error {
	if base.Cfg.Trace == nil {
		return nil
	}
	var owing []string
	for _, a := range d.Served {
		_, wasOwed := baseOwed[a.ID]
		if _, owed := nowOwed[a.ID]; owed && !wasOwed {
			owing = append(owing, a.ID)
		}
	}
	if len(owing) == 0 {
		return nil
	}
	nowServed, err := servedByCode(d)
	if err != nil {
		return fmt.Errorf("cannot read current serves markers: %w", err)
	}
	var unserved []string
	for _, id := range owing {
		if !nowServed[id] {
			unserved = append(unserved, id)
		}
	}
	if len(unserved) == 0 {
		return nil
	}
	baseServed, err := servesAt(base, ref)
	if err != nil {
		return fmt.Errorf("cannot read serves markers at %s: %w", ref, err)
	}
	for _, id := range unserved {
		if baseServed[id] {
			s.Errorf("ratchet: %s was served at %s and is owed now; restore the serving code and its machinery:%s marker (docs/formats.md section 8)", id, ref, tags.Serves)
		}
	}
	return nil
}

func servesAt(base *project.Project, ref string) (map[string]bool, error) {
	root, err := os.MkdirTemp("", "machinery-serves-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(root)

	// Action and invariant declarations resolve serves markers. Status entries
	// withhold proposed or retired actions, as they do in stage trace.
	models, status := base.Cfg.Design.Models, base.Cfg.Design.Status
	snapshot := &project.Project{Root: root, Cfg: project.Config{
		Design: project.Design{Models: models, Status: status},
		Scope:  base.Cfg.Scope,
		Trace:  base.Cfg.Trace,
	}}
	pick := func(rel string) bool {
		for _, model := range models {
			if rel == path.Clean(model) {
				return true
			}
		}
		if rel == path.Clean(status) {
			return true
		}
		if !base.InScope(rel) || !project.Match(base.Cfg.Trace.Code, rel) {
			return false
		}
		for dir := path.Dir(rel); dir != "."; dir = path.Dir(dir) {
			if project.SkipDir(path.Base(dir)) {
				return false
			}
		}
		return true
	}
	if err := gitx.ArchiveRegularFiles(base.Root, ref, root, pick); err != nil {
		return nil, err
	}
	return servedByCode(design.Load(snapshot))
}

func servedByCode(d *design.Design) (map[string]bool, error) {
	code, err := tags.CodeFiles(d.P)
	if err != nil {
		return nil, err
	}
	found, err := tags.Scan(d.P, code)
	if err != nil {
		return nil, err
	}
	return tags.ClaimsOf(d, found).Served, nil
}
