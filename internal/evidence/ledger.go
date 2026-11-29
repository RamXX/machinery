package evidence

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/RamXX/machinery/v2/internal/gitx"
	"github.com/RamXX/machinery/v2/internal/project"
)

// A ledger entry binds one receipts file to the machinery run that wrote it
// (section 10.2). It lives outside the working tree, in
// <git common dir>/machinery/runs/<receipts file name>.
type ledgerEntry struct {
	V      int    `json:"v"`
	Commit string `json:"commit"` // the commit the run was made at
	// where the receipts directory is, by names that move with the repository
	// (section 10.2); all empty in an entry written before them, which has
	// an absolute Dir that is never compared
	Worktree string `json:"worktree,omitempty"`
	Project  string `json:"project,omitempty"`
	Receipts string `json:"receipts,omitempty"`
	Dir      string `json:"dir,omitempty"`
	Platform string `json:"platform,omitempty"` // the platform the header records
	File     string `json:"file,omitempty"`     // sha256 of the finished file; absent until the run ends
	// Failed records, once the run ended, the ids each test failed, by the
	// test as its receipt names it (section 10.2); nil in an entry without it
	Failed *map[string][]string `json:"failed,omitempty"`
}

// place is where a receipts directory is: the work tree by its git
// directory relative to the common one, the project relative to the top of
// its work tree, the receipts directory relative to the project.
type place struct{ Worktree, Project, Receipts string }

// placeOf returns the place of the receipts directory of a project.
func placeOf(p *project.Project) (place, error) {
	wt, err := gitx.WorktreeName(p.Root)
	if err != nil {
		return place{}, err
	}
	prefix, err := gitx.Prefix(p.Root)
	if err != nil {
		return place{}, err
	}
	proj := strings.TrimSuffix(prefix, "/")
	if proj == "" {
		proj = "."
	}
	return place{Worktree: wt, Project: proj, Receipts: path.Clean(filepath.ToSlash(Dir(p)))}, nil
}

// placed reports whether the entry records its place.
func (e ledgerEntry) placed() bool { return e.Worktree != "" }

// names reports whether the entry names the receipts directory at pl: by its
// place, and always for an entry written before places, which cannot be
// compared and is never dropped unseen (section 10.2).
func (e ledgerEntry) names(pl place) bool {
	return !e.placed() || (e.Worktree == pl.Worktree && e.Project == pl.Project && e.Receipts == pl.Receipts)
}

// newEntry is the entry of a run that starts at head on platform.
func newEntry(p *project.Project, head, platform string) (ledgerEntry, error) {
	pl, err := placeOf(p)
	if err != nil {
		return ledgerEntry{}, err
	}
	return ledgerEntry{Commit: head, Worktree: pl.Worktree, Project: pl.Project, Receipts: pl.Receipts, Platform: platform}, nil
}

// Binding states of a receipts file.
const (
	bound      = ""
	notRun     = "not produced by machinery run"
	changed    = "changed after the run"
	unfinished = "unfinished" // machinery run started the file and never ended it
	gone       = "recorded by machinery run and no longer present"
	// an entry without a place whose file is not here (section 10.2)
	unknownPlace = "recorded by machinery run in an entry of unknown place, and not in this receipts directory"
)

func digest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// ledgerPath returns the entry of a receipts file, by its base name.
func ledgerPath(p *project.Project, file string) (string, error) {
	dir, err := gitx.CommonDir(p.Root)
	if err != nil {
		return "", fmt.Errorf("cannot find the git directory for the run ledger: %v", err)
	}
	return filepath.Join(dir, "machinery", "runs", filepath.Base(file)), nil
}

func writeEntry(p *project.Project, file string, e ledgerEntry) error {
	path, err := ledgerPath(p, file)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	e.V = 1
	return os.WriteFile(path, jsonLine(e), 0o644)
}

// forget removes the entry of a receipts file that was deleted.
func forget(p *project.Project, file string) {
	if path, err := ledgerPath(p, file); err == nil {
		os.Remove(path)
	}
}

// finishEntry adds to its entry the digest of the finished receipts file
// and the ids each test failed in it (section 10.2).
func finishEntry(p *project.Project, file string, e ledgerEntry) error {
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	e.File = digest(data)
	fd, err := parseFile(file, file)
	if err != nil {
		return err
	}
	failed := map[string][]string{}
	for _, r := range fd.Receipts {
		if r.Outcome != Fail {
			continue
		}
		test := r.Test
		if r.Source == SourceAdapter && r.Granularity == project.GranularityFile {
			test, _, _ = strings.Cut(test, "::")
		}
		if !slices.Contains(failed[test], r.ID) {
			failed[test] = append(failed[test], r.ID)
		}
	}
	for _, ids := range failed {
		sort.Strings(ids)
	}
	e.Failed = &failed
	return writeEntry(p, file, e)
}

// ledgerEntries reads every entry of the ledger, by receipts file name. A
// file that is not an entry machinery run wrote is left out.
func ledgerEntries(p *project.Project) (map[string]ledgerEntry, error) {
	probe, err := ledgerPath(p, "x")
	if err != nil {
		return nil, err
	}
	dir := filepath.Dir(probe)
	list, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	res := map[string]ledgerEntry{}
	for _, de := range list {
		data, err := os.ReadFile(filepath.Join(dir, de.Name()))
		if err != nil {
			continue
		}
		var e ledgerEntry
		if json.Unmarshal(data, &e) == nil && e.V == 1 {
			res[de.Name()] = e
		}
	}
	return res, nil
}

// forgetGone removes the entries that name this receipts directory by their
// place, whose file is no longer there and whose commit is not valid for the
// head (step 2 of section 10). An entry of a commit valid for it stays: a
// missing run (section 10.2); one without a place is never removed.
func forgetGone(p *project.Project, v *validity, entries map[string]ledgerEntry) error {
	mine, err := placeOf(p)
	if err != nil {
		return err
	}
	for name, e := range entries {
		if !e.placed() || !e.names(mine) {
			continue
		}
		if _, err := os.Stat(filepath.Join(p.Abs(Dir(p)), name)); os.IsNotExist(err) && !v.valid(e.Commit) {
			if v.err != nil { // a git failure forgets nothing (section 10.1)
				return v.err
			}
			forget(p, name)
		}
	}
	return v.err
}
