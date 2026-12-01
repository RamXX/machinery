package backlog

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// NDMigrationHint tells projects how to prepare for commands that need bd.
const NDMigrationHint = "move its issues to bd (docs/brownfield.md, step 1)"

// ForeignTracker describes the first file sign of a backlog other than bd.
type ForeignTracker struct {
	Name, Sign string
	Shared     bool
}

var foreignSigns = []struct {
	tracker, dir, entry, issueSuffix string
	shared                           bool
}{
	{tracker: "nd", dir: ".vault", entry: "issues", issueSuffix: ".md"},
	{tracker: "nd", dir: ".vault", entry: ".nd-shared.yaml", shared: true},
	{tracker: "nd", dir: ".vault", entry: ".nd.yaml"},
}

// DetectForeign looks for the signs of section 18.8 in order. It only reads
// directory entries and file metadata, and does not follow symbolic links.
func DetectForeign(root string) (ForeignTracker, bool) {
	for _, sign := range foreignSigns {
		dir := filepath.Join(root, sign.dir)
		if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
			continue
		}
		path := filepath.Join(dir, sign.entry)
		info, err := os.Lstat(path)
		if err != nil {
			continue
		}
		detail := sign.dir + "/" + sign.entry
		switch {
		case sign.issueSuffix == "" && info.Mode().IsRegular():
			return ForeignTracker{Name: sign.tracker, Sign: detail, Shared: sign.shared}, true
		case sign.issueSuffix != "" && info.IsDir():
			if n := countIssueFiles(path, sign.issueSuffix); n > 0 {
				return ForeignTracker{Name: sign.tracker, Sign: fmt.Sprintf("%s: %d issue file(s)", detail, n)}, true
			}
		}
	}
	return ForeignTracker{}, false
}

func countIssueFiles(dir, suffix string) int {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	n := 0
	for _, entry := range entries {
		if entry.Type().IsRegular() && strings.HasSuffix(entry.Name(), suffix) {
			n++
		}
	}
	return n
}
