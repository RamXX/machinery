package stages

import (
	"fmt"
	"slices"

	"github.com/RamXX/machinery/v2/internal/gitx"
	"github.com/RamXX/machinery/v2/internal/project"
	"github.com/RamXX/machinery/v2/internal/report"
)

// markedRootChanges compares glob and text pairs independently of grouping.
func markedRootChanges(base, now []project.MarkedTestRoot) (added, retained project.TestRoots) {
	type pair struct{ glob, text string }
	had, seen := map[pair]bool{}, map[pair]bool{}
	for _, root := range base {
		for _, glob := range root.Paths {
			for _, text := range root.Contains {
				had[pair{glob, text}] = true
			}
		}
	}
	for _, root := range now {
		for _, glob := range root.Paths {
			for _, text := range root.Contains {
				key := pair{glob, text}
				if seen[key] {
					continue
				}
				seen[key] = true
				entry := project.MarkedTestRoot{Paths: []string{glob}, Contains: []string{text}}
				if had[key] {
					retained.Marked = append(retained.Marked, entry)
				} else {
					added.Marked = append(added.Marked, entry)
				}
			}
		}
	}
	return added, retained
}

func ratchetAddedMarked(s *report.Stage, p *project.Project, ref string, roots project.TestRoots, files []string) error {
	matches := make([][]string, len(roots.Marked))
	if len(files) > 0 {
		baseFiles, err := gitx.RegularFilesAt(p.Root, ref)
		if err != nil {
			return err
		}
		currentFiles, err := p.Files()
		if err != nil {
			return err
		}
		atBase, current := set(baseFiles), set(currentFiles)
		for _, file := range files {
			var before, after project.TestRootMatch
			if atBase[file] && !skippedTestPath(file) {
				before, err = roots.Match(file, func() ([]byte, error) { return readTestAt(p.Root, ref, file) })
				if err != nil {
					return err
				}
			}
			if current[file] {
				after, err = roots.Match(file, func() ([]byte, error) { return p.Read(file) })
				if err != nil {
					return fmt.Errorf("%s: %w", file, err)
				}
			}
			for _, i := range before.MarkedEntries {
				matches[i] = append(matches[i], file)
			}
			for _, i := range after.MarkedEntries {
				if !slices.Contains(before.MarkedEntries, i) {
					matches[i] = append(matches[i], file)
				}
			}
		}
	}
	for i, entry := range roots.Marked {
		root := fmt.Sprintf("%q containing %q", entry.Paths[0], entry.Contains[0])
		widenedE2ERoot(s, ref, root, matches[i])
	}
	return nil
}

func ratchetMarkedFiles(s *report.Stage, p, base *project.Project, ref string, retained project.TestRoots) error {
	var paths []string
	for _, entry := range retained.Marked {
		paths = append(paths, entry.Paths...)
	}
	units, err := unitTestsAt(base, ref, paths)
	if err != nil || len(units) == 0 {
		return err
	}
	files, err := p.Files()
	if err != nil {
		return err
	}
	current := set(files)
	var matches []string
	for _, file := range units {
		if !current[file] {
			continue
		}
		match, err := retained.Match(file, func() ([]byte, error) { return p.Read(file) })
		if err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}
		if match.Included() && !match.ByPath {
			matches = append(matches, file)
		}
	}
	if len(matches) > 0 {
		slices.Sort(matches)
		s.Warnf("ratchet: %d unit test file(s) of %s are end to end by marker now: %s", len(matches), ref, firstTestPath(matches))
	}
	return nil
}
