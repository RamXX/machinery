package project

import (
	"bytes"
	"fmt"
	"strings"
)

// testPathGlobs preserves the difference between omitted and empty path roots.
type testPathGlobs []string

// IsZero lets YAML omit only an unset list.
func (g testPathGlobs) IsZero() bool { return g == nil }

// MarkedTestRoot admits a file by both path and literal text (section 9.4).
type MarkedTestRoot struct {
	Paths    []string `yaml:"paths"`
	Contains []string `yaml:"contains"`
}

func (r MarkedTestRoot) validate(n int) error {
	key := fmt.Sprintf("tests.e2e_marked: entry %d", n)
	if len(r.Paths) == 0 {
		return Errf("%s: paths is required", key)
	}
	if len(r.Contains) == 0 {
		return Errf("%s: contains is required: the text that marks a file as end to end", key)
	}
	for _, glob := range r.Paths {
		if err := CheckPath(key+": paths", glob); err != nil {
			return err
		}
		if strings.TrimSpace(glob) == "" || !ValidGlob(glob) {
			return Errf("%s: paths: %q must be a glob", key, glob)
		}
	}
	for i, marker := range r.Contains {
		if marker == "" {
			return Errf("%s: contains: text %d must not be empty", key, i+1)
		}
	}
	return nil
}

// TestRoots are the effective end-to-end path and marker rules.
type TestRoots struct {
	Paths  []string
	Marked []MarkedTestRoot
}

// TestRoots returns the path and marked roots. Omitted path roots use trace.tests.
func (p *Project) TestRoots() TestRoots {
	var roots TestRoots
	if t := p.Cfg.Tests; t != nil {
		roots.Paths, roots.Marked = t.E2E, t.E2EMarked
	}
	if roots.Paths == nil && p.Cfg.Trace != nil {
		roots.Paths = p.Cfg.Trace.Tests
	}
	return roots
}

// ConfigKeys names the root settings in a diagnostic.
func (r TestRoots) ConfigKeys() string {
	if len(r.Marked) > 0 {
		return "tests.e2e or tests.e2e_marked"
	}
	return "tests.e2e"
}

// TestRootMatch records how a regular file qualified. Marked entries are
// recorded even when the file also qualifies by path.
type TestRootMatch struct {
	ByPath        bool
	MarkedEntries []int // zero-based indices into TestRoots.Marked
}

func (m TestRootMatch) Included() bool { return m.ByPath || len(m.MarkedEntries) > 0 }

// Match classifies a regular file from the work tree or a committed snapshot.
// It calls read only when a marked entry matches the file's path.
func (r TestRoots) Match(file string, read func() ([]byte, error)) (TestRootMatch, error) {
	result := TestRootMatch{ByPath: Match(r.Paths, file)}
	var data []byte
	loaded := false
	for i, entry := range r.Marked {
		if !Match(entry.Paths, file) {
			continue
		}
		if !loaded {
			var err error
			data, err = read()
			if err != nil {
				return TestRootMatch{}, err
			}
			loaded = true
		}
		for _, marker := range entry.Contains {
			if bytes.Contains(data, []byte(marker)) {
				result.MarkedEntries = append(result.MarkedEntries, i)
				break
			}
		}
	}
	return result, nil
}
