// Package affected finds the obligation ids a change touches
// (docs/formats.md section 12.1).
package affected

import (
	"bytes"
	"encoding/json"
	"os"
	"slices"
	"sort"
	"strings"

	"github.com/RamXX/machinery/v2/internal/design"
	"github.com/RamXX/machinery/v2/internal/formal"
	"github.com/RamXX/machinery/v2/internal/gitx"
	"github.com/RamXX/machinery/v2/internal/project"
	"github.com/RamXX/machinery/v2/internal/tags"
)

type baseEntry struct {
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Effects []string `json:"effects"`
}

// Selection distinguishes an empty diff from an impact we cannot bound.
// In the latter case the suite must run even if the design has no IDs.
type Selection struct {
	IDs          []string
	Actions      []string        // mapped actions carry risk even when their cases are routine
	Paths        []string        // the same change set used for selection
	Mapped       map[string]bool // paths with an active mapping in the working tree
	RevisedTests []string        // previously tagged tests needing independent review
	Uncertain    string
}

// Compute returns the sorted obligation ids touched by the difference between
// ref and the working tree. The rules of section 12.1 apply in order.
func Compute(p *project.Project, d *design.Design, ref string) (Selection, error) {
	changed, err := gitx.ChangedSince(p.Root, ref)
	if err != nil {
		return Selection{}, err
	}
	sort.Strings(changed)
	changedSet := map[string]bool{}
	var existing []string
	for _, f := range changed {
		changedSet[f] = true
		if p.Exists(f) {
			existing = append(existing, f)
		}
	}
	hit := map[string]bool{}
	actions := map[string]bool{}
	mapped := map[string]bool{}
	add := func(id string) {
		if d.Obligation(id) != nil {
			hit[id] = true
		}
	}

	// 1. new or different entries of obligations.json
	base := map[string]baseEntry{}
	data, ok, err := gitx.Show(p.Root, ref, strings.TrimSuffix(p.Cfg.Design.Gen, "/")+"/obligations.json")
	if err != nil {
		return Selection{}, err
	}
	if ok {
		var doc struct {
			Obligations []baseEntry `json:"obligations"`
		}
		if err := json.Unmarshal(data, &doc); err == nil {
			for _, e := range doc.Obligations {
				base[e.ID] = e
			}
		}
	}
	for _, o := range d.Obligations {
		b, ok := base[o.ID]
		if !ok || b.Title != o.Title || strings.Join(b.Effects, ",") != strings.Join(o.Effects, ",") {
			add(o.ID)
		}
	}

	// A regenerated witness can change without changing its obligation title.
	for _, t := range d.Traces {
		if changedSet[t.Path] {
			add(t.ID)
			mapped[t.Path] = true
		}
	}

	// 2 and 3. tags in changed files
	tg, err := tags.Scan(p, existing)
	if err != nil {
		return Selection{}, err
	}
	ids, scenarios := d.AllIDs(), d.ScenarioIDs()
	applyTags := func(tg []tags.Tag, current bool) {
		for _, t := range tg {
			record := func(id string) {
				if d.Obligation(id) != nil {
					hit[id] = true
					if current {
						mapped[t.File] = true
					}
				}
			}
			for _, tok := range t.IDs {
				for _, id := range tags.Resolve(t, tok, ids, scenarios) {
					switch {
					case t.Kind == tags.Verifies:
						record(id)
					case d.IsAct(id):
						actions[id] = true
						servedBy(d, id, record)
					}
				}
			}
		}
	}
	applyTags(tg, true)
	// A surviving tag must not conceal another one removed in this edit.
	// A base tag alone never makes a file mapped in the current tree.
	prior := p
	if changedSet[project.ConfigName] || changedSet[project.AdoptionName] {
		prior, err = baseProject(p, ref)
		if err != nil {
			return Selection{}, err
		}
	}
	scan := map[string]bool{}
	testsOnly := true
	for _, f := range changed {
		tr := prior.Cfg.Trace
		test := tr != nil && project.Match(tr.Tests, f)
		if !test || (prior.InScope(f) && project.Match(tr.Code, f)) {
			testsOnly = false
		}
		if mapped[f] || test {
			scan[f] = true
		}
	}
	var revised []string
	if len(scan) > 0 {
		old, edits, err := baseTags(prior, ref, scan, testsOnly)
		if err != nil {
			return Selection{}, err
		}
		applyTags(old, false)
		revised = edits
	}

	// 4. every case of a machine whose file changed
	for _, m := range d.Machines {
		if changedSet[m.Path] {
			for _, c := range m.Table.Cases() {
				add(c.ID)
				if hit[c.ID] {
					mapped[m.Path] = true
				}
			}
		}
	}

	// 5. An untagged helper may be an explicit dependency of a model.
	if len(changed) > 0 && p.Exists(formal.Dir(p)) {
		if err := formalImpact(p, d, changed, ids, mapped, actions, add); err != nil {
			return Selection{}, err
		}
	}
	var uncertain string
	for _, f := range changed {
		tr := p.Cfg.Trace
		tracked := p.InScope(f)
		if tr != nil {
			tracked = (tracked && project.Match(tr.Code, f)) || project.Match(tr.Tests, f)
		}
		if f == project.ConfigName || f == project.AdoptionName || f == project.ExcusedName || f == p.Cfg.Design.Facts || p.Cfg.CheckerEvidence(f) || project.BuildManifest(f) || (strings.HasPrefix(f, formal.Dir(p)+"/") && strings.HasSuffix(f, formal.Suffix)) || (tracked && !mapped[f]) {
			uncertain = f
			for _, o := range d.Obligations {
				add(o.ID)
			}
			break
		}
	}
	IncludeChecks(d, hit, actions)
	res := make([]string, 0, len(hit))
	for id := range hit {
		res = append(res, id)
	}
	sort.Strings(res)
	var acts []string
	for id := range actions {
		acts = append(acts, id)
	}
	sort.Strings(acts)
	return Selection{IDs: res, Actions: acts, Paths: changed, Mapped: mapped, RevisedTests: revised, Uncertain: uncertain}, nil
}

// IncludeChecks expands the original IDs once. A checker must not acquire
// new dependencies merely because another checker was visited first.
func IncludeChecks(d *design.Design, ids, actions map[string]bool) {
	if len(d.P.Cfg.Checkers) == 0 || len(ids)+len(actions) == 0 {
		return
	}
	areas := map[string]bool{}
	for _, selected := range []map[string]bool{ids, actions} {
		for id := range selected {
			_, in := d.Tier(id)
			for _, a := range in {
				areas[a.Name] = true
			}
		}
	}
	for _, o := range d.Obligations {
		if o.Kind != "ck" {
			continue
		}
		if ids[o.Subject] || actions[o.Subject] || o.Subject == "system" || strings.HasPrefix(o.Subject, "entity:") {
			ids[o.ID] = true
			continue
		}
		_, in := design.TierOf(d.Areas, o.Subject)
		for _, a := range in {
			if areas[a.Name] {
				ids[o.ID] = true
				break
			}
		}
	}
}

// A changed trace configuration must not hide a test of the accepted base.
func baseProject(p *project.Project, ref string) (*project.Project, error) {
	raw, ok, err := gitx.Show(p.Root, ref, project.ConfigName)
	if err != nil || !ok {
		return &project.Project{Root: p.Root}, err
	}
	data, ok, err := gitx.Show(p.Root, ref, project.AdoptionName)
	if err != nil {
		return nil, err
	}
	cfg, err := project.ParseWith(raw, project.Present(data, ok))
	if err != nil {
		return nil, err
	}
	return &project.Project{Root: p.Root, Cfg: *cfg}, nil
}

// Scan only the corresponding regular files, in one git batch even on
// large changes. Reuse the project's marker and test eligibility rules.
func baseTags(p *project.Project, ref string, paths map[string]bool, testsOnly bool) ([]tags.Tag, []string, error) {
	tmp, err := os.MkdirTemp("", "machinery-base-tags-")
	if err != nil {
		return nil, nil, err
	}
	defer os.RemoveAll(tmp)
	if err := gitx.ArchiveRegularFiles(p.Root, ref, tmp, func(f string) bool { return paths[f] }); err != nil {
		return nil, nil, err
	}
	base := &project.Project{Root: tmp, Cfg: p.Cfg}
	var files []string
	for f := range paths {
		if base.Exists(f) {
			files = append(files, f)
		}
	}
	sort.Strings(files)
	old, err := tags.Scan(base, files)
	if err != nil {
		return nil, nil, err
	}
	// Scan sorts by file. Compare each old test once, even if all tags
	// disappeared. A missing file includes the old path of a rename.
	var revised []string
	var previous string
	for _, t := range old {
		if t.Kind != tags.Verifies || t.File == previous {
			continue
		}
		previous = t.File
		// Inserting a conditional around existing assertions can conceal
		// the very regression introduced by a simultaneous product edit.
		if testsOnly && p.Exists(t.File) {
			before, err := base.Read(t.File)
			if err != nil {
				return nil, nil, err
			}
			after, err := p.Read(t.File)
			if err != nil {
				return nil, nil, err
			}
			if retainsLines(before, after) {
				continue
			}
		}
		revised = append(revised, t.File)
	}
	return old, revised, nil
}

// retainsLines allows insertions anywhere. Equal lines must occur at
// least as many times as before and in the same order.
func retainsLines(before, after []byte) bool {
	for line := range bytes.Lines(after) {
		if bytes.HasPrefix(before, line) {
			before = before[len(line):]
		}
	}
	return len(before) == 0
}

// A manifest links source files to areas. Resolve each matching spec once,
// including actions whose derived cases and invariants live outside its area.
func formalImpact(p *project.Project, d *design.Design, changed, ids []string, mapped, actions map[string]bool, add func(string)) error {
	specs, err := formal.Load(p)
	if err != nil {
		return err
	}
	for _, sp := range specs {
		if len(sp.Problems) > 0 {
			continue
		}
		var files []string
		for _, f := range changed {
			if project.Match(sp.Sources.Paths, f) {
				files = append(files, f)
			}
		}
		if len(files) == 0 {
			continue
		}
		observed := false
		include := func(id string) {
			if d.Obligation(id) != nil {
				add(id)
				if !strings.HasPrefix(id, "fv:") {
					observed = true
				}
			}
		}
		for _, id := range ids {
			_, areas := d.Tier(id)
			for _, a := range areas {
				if slices.Contains(sp.Areas, a.Name) {
					if d.IsAct(id) {
						actions[id] = true
						servedBy(d, id, include)
					} else {
						include(id)
					}
					break
				}
			}
		}
		for _, a := range sp.Assumptions {
			include(a.Evidence)
		}
		if observed {
			for _, f := range files {
				mapped[f] = true
			}
		}
	}
	return nil
}

// servedBy adds what a changed serves tag for an act id can break: the cases
// of the lifecycle machine that fire on the action's event, and the
// invariants the action preserves.
func servedBy(d *design.Design, act string, add func(string)) {
	name := strings.TrimPrefix(act, "act:")
	entity, action, ok := strings.Cut(name, ".")
	if !ok {
		return
	}
	if e, _ := design.FindEntity(d.Models, entity); e != nil {
		for _, a := range e.Actions {
			if a.Name == action {
				for _, inv := range a.Preserves {
					add("inv:" + inv)
				}
			}
		}
	}
	for _, m := range d.Machines {
		if d.LifecycleEntity(m) != entity {
			continue
		}
		fired := map[string]bool{}
		for _, tr := range m.Table.Transitions {
			if tr.Kind == "on" && tr.Event == action {
				fired[tr.ID] = true
				add(tr.ID)
			}
		}
		for _, cl := range m.Table.Clauses {
			if fired[cl.Transition] {
				add(cl.ID)
			}
		}
		for _, ig := range m.Table.Ignores {
			if ig.Event == action {
				add(ig.ID)
			}
		}
	}
}
