package project

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/bmatcuk/doublestar/v4"
	"gopkg.in/yaml.v3"
)

// skipDirs are never walked: they hold tools, tracker data and other checkouts.
var skipDirs = map[string]bool{".git": true, "node_modules": true, ".machinery": true, ".beads": true, ".worktrees": true, ".bin": true}

// SkipDir reports whether a directory of this name is never walked.
func SkipDir(name string) bool { return skipDirs[name] }

// Match reports whether a project-relative path matches any of the globs.
func Match(globs []string, rel string) bool {
	for _, g := range globs {
		if ok, _ := doublestar.Match(g, rel); ok {
			return true
		}
		// a bare directory glob "dir/**" also matches files directly under dir
	}
	return false
}

// ValidGlob reports whether a pattern is well formed.
func ValidGlob(g string) bool { return doublestar.ValidatePattern(g) }

// Files lists every regular file under the root as sorted project-relative paths.
func (p *Project) Files() ([]string, error) {
	var res []string
	err := filepath.WalkDir(p.Root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != p.Root && skipDirs[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type().IsRegular() {
			res = append(res, p.Rel(path))
		}
		return nil
	})
	sort.Strings(res)
	return res, err
}

// Glob lists the files matching any of the globs, sorted.
func (p *Project) Glob(globs []string) ([]string, error) {
	if len(globs) == 0 {
		return nil, nil
	}
	all, err := p.Files()
	if err != nil {
		return nil, err
	}
	var res []string
	for _, f := range all {
		if Match(globs, f) {
			res = append(res, f)
		}
	}
	return res, nil
}

// InScope reports whether a project-relative path is inside the scope.
func (p *Project) InScope(rel string) bool { return Match(p.Cfg.Scope, rel) }

// Read reads a project-relative file.
func (p *Project) Read(rel string) ([]byte, error) { return os.ReadFile(p.Abs(rel)) }

// Exists reports whether a project-relative path exists.
func (p *Project) Exists(rel string) bool {
	_, err := os.Stat(p.Abs(rel))
	return err == nil
}

// OwedEntry is one entry of owed.yaml (section 11.1).
type OwedEntry struct {
	ID     string `yaml:"id"`
	Reason string `yaml:"reason"`
	Story  string `yaml:"story,omitempty"`
}

// The reasons machinery adopt writes (section 17.2).
const (
	ReasonUnproven = "unproven at adoption"
	ReasonClaimed  = "claimed at adoption"
	ReasonPlanned  = "planned at adoption"
)

// ClaimedAtAdoption reports an entry adopt wrote for an id a test already claimed.
func (e OwedEntry) ClaimedAtAdoption() bool { return strings.HasPrefix(e.Reason, ReasonClaimed) }

// PlannedAtAdoption reports an entry adopt wrote for an id the project had marked planned.
func (e OwedEntry) PlannedAtAdoption() bool { return strings.HasPrefix(e.Reason, ReasonPlanned) }

// Adopted reports whether the list holds an entry adopt wrote.
func Adopted(entries []OwedEntry) bool {
	for _, e := range entries {
		for _, r := range []string{ReasonUnproven, ReasonClaimed, ReasonPlanned} {
			if strings.HasPrefix(e.Reason, r) {
				return true
			}
		}
	}
	return false
}

// DecodeOwed reads the owed file's YAML without checking its entries.
func DecodeOwed(data []byte) (int, []OwedEntry, error) {
	var f owedFile
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&f); err != nil {
		// Keep the YAML diagnostic stable after moving the file types.
		msg := strings.NewReplacer("type project.owedFile", "type design.owedFile",
			"type project.OwedEntry", "type design.OwedEntry",
			"into project.owedFile", "into design.owedFile",
			"into project.OwedEntry", "into design.OwedEntry",
			"into []project.OwedEntry", "into []design.OwedEntry").Replace(cleanYAMLError(err))
		return 0, nil, fmt.Errorf("%s", msg)
	}
	return f.Version, f.Owed, nil
}

type owedFile struct {
	Version int         `yaml:"version"`
	Owed    []OwedEntry `yaml:"owed"`
}

// ParseOwed parses owed file bytes and checks shape rules (not id existence).
func ParseOwed(rel string, data []byte) (entries []OwedEntry, problems []string) {
	version, entries, err := DecodeOwed(data)
	if err != nil {
		return nil, []string{fmt.Sprintf("%s: %v", rel, err)}
	}
	if version != 1 {
		problems = append(problems, fmt.Sprintf("%s: version must be 1", rel))
	}
	seen := map[string]bool{}
	for i, e := range entries {
		switch {
		case e.ID == "":
			problems = append(problems, fmt.Sprintf("%s: entry %d: id is required", rel, i+1))
		case seen[e.ID]:
			problems = append(problems, fmt.Sprintf("%s: duplicate id %s", rel, e.ID))
		}
		seen[e.ID] = true
		if strings.TrimSpace(e.Reason) == "" {
			problems = append(problems, fmt.Sprintf("%s: %s: reason is required", rel, e.ID))
		}
	}
	return entries, problems
}

// WriteAtomic writes a project-relative file through a temporary file and a rename.
func (p *Project) WriteAtomic(rel string, data []byte) error {
	return WriteFileAtomic(p.Abs(rel), data)
}

// WriteFileAtomic writes a file through a temporary file and a rename.
func WriteFileAtomic(abs string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(abs), "."+filepath.Base(abs)+".*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Chmod(name, 0o644); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Rename(name, abs); err != nil {
		os.Remove(name)
		return err
	}
	return nil
}

// GlobPrefix returns the fixed directory prefix of a glob (before any wildcard).
func GlobPrefix(g string) string {
	i := strings.IndexAny(g, "*?[{")
	if i < 0 {
		return g
	}
	g = g[:i]
	if j := strings.LastIndex(g, "/"); j >= 0 {
		return g[:j+1]
	}
	return ""
}
