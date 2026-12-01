package cli

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/RamXX/machinery/v2/internal/backlog"
	"github.com/RamXX/machinery/v2/internal/project"
)

func init() {
	Register(&Command{Name: "backlog migrate", Summary: "Preview or import an nd or JSONL backlog into bd.", Run: runBacklogMigrate})
}

func runBacklogMigrate(e *Env, args []string) int {
	fs := e.Flags("backlog migrate")
	from := fs.String("from", "", "source format: nd or file")
	file := fs.String("file", "", "path to the JSONL export")
	source := fs.String("source", "", "source name for provenance (defaults to --from)")
	var statuses StringList
	fs.Var(&statuses, "status", "map a source status to a bd status (repeatable)")
	apply := fs.Bool("apply", false, "import the creates and updates")
	if !e.Parse(fs, args) {
		return 2
	}
	sourceSet, fileSet := false, false
	fs.Visit(func(f *flag.Flag) {
		sourceSet = sourceSet || f.Name == "source"
		fileSet = fileSet || f.Name == "file"
	})
	if !sourceSet {
		*source = *from
	}
	switch {
	case fs.NArg() > 0:
		return e.Usage("machinery backlog migrate takes no arguments")
	case *from != "nd" && *from != "file":
		return e.Usage("--from must be nd or file")
	case *from == "file" && *file == "":
		return e.Usage("--from file needs --file <path>")
	case *from == "nd" && fileSet:
		return e.Usage("--from nd does not take --file")
	case *source == "" || strings.ContainsRune(*source, ':') || strings.ContainsFunc(*source, unicode.IsSpace):
		return e.Usage("--source must be one word without a colon")
	}
	mappings := make(map[string]string, len(statuses))
	for _, pair := range statuses {
		old, newStatus, ok := strings.Cut(pair, "=")
		if !ok || strings.TrimSpace(old) == "" || strings.TrimSpace(newStatus) == "" {
			return e.Usage("--status %q must be <source status>=<bd status>", pair)
		}
		if _, exists := mappings[old]; exists {
			return e.Usage("--status maps %q more than once", old)
		}
		mappings[old] = newStatus
	}
	p, err := migrationProject(e.ProjectFlag)
	if err != nil {
		return e.Fail(err)
	}
	err = backlog.Migrate(p, backlog.Migration{From: *from, File: *file, Source: *source, Statuses: mappings, Apply: *apply}, e.Stdout)
	if err != nil {
		var configErr *project.ConfigError
		if errors.As(err, &configErr) {
			return e.Fail(err)
		}
		fmt.Fprintf(e.Stderr, "backlog migrate: %v\n", err)
		return 1
	}
	return 0
}

func migrationProject(dir string) (*project.Project, error) {
	if dir == "" {
		dir = "."
	}
	root, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(filepath.Join(root, project.ConfigName)); !errors.Is(err, os.ErrNotExist) {
		return project.Load(dir)
	}
	return &project.Project{Root: root, Cfg: project.Config{Tools: project.Tools{BD: "bd", ND: "nd"}}}, nil
}
