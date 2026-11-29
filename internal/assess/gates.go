package assess

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Gate is one line of a gate file of the project that runs the backlog tool,
// or a machinery command that reads the backlog: a check that cannot run in a
// clone without bd and its database (section 18.8).
type Gate struct {
	File    string
	Line    int
	Command string
}

// backlogCommands are the machinery commands that read the backlog whatever
// their flags (section 15.1); plan, decisions import, verify, check and proof
// read it only with the flags of needsBacklog.
var backlogCommands = map[string]bool{
	"accept": true, "answer": true, "ask": true, "brief": true, "decide": true, "intake": true,
	"learnings": true, "observations": true, "predict": true, "questions": true, "review": true,
	"story": true, "waves": true,
}

// commandSep splits a line into the commands it runs.
var commandSep = regexp.MustCompile("&&|\\|\\||[;|(`]|\\$\\(")

var assignment = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)

// IsGateFile reports whether a project-relative path is a gate file: a
// Makefile, a make include, or a workflow of .github/workflows.
func IsGateFile(rel string) bool {
	base := path.Base(rel)
	switch {
	case base == "Makefile" || base == "makefile" || base == "GNUmakefile" || strings.HasSuffix(base, ".mk"):
		return true
	case path.Dir(rel) == ".github/workflows" && (strings.HasSuffix(base, ".yml") || strings.HasSuffix(base, ".yaml")):
		return true
	}
	return false
}

// BacklogGates reads every gate file of the tree at dir, the .git directory
// left out and no symbolic link followed, and returns the lines that need the
// backlog, sorted by file and line, and how many gate files it read.
func BacklogGates(dir string) ([]Gate, int, error) {
	var files []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == ".git" {
			return filepath.SkipDir
		}
		if !d.Type().IsRegular() {
			return nil
		}
		rel, rerr := filepath.Rel(dir, p)
		if rerr != nil {
			return rerr
		}
		if rel = filepath.ToSlash(rel); IsGateFile(rel) {
			files = append(files, rel)
		}
		return nil
	})
	if err != nil {
		return nil, 0, err
	}
	sort.Strings(files)
	gates := []Gate{}
	for _, rel := range files {
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			return nil, 0, err
		}
		for n, line := range strings.Split(string(data), "\n") {
			if cmd := needsBacklog(line); cmd != "" {
				gates = append(gates, Gate{File: rel, Line: n + 1, Command: cmd})
			}
		}
	}
	return gates, len(files), nil
}

// needsBacklog returns the line, trimmed, when it runs bd or a machinery
// command that reads the backlog, and "" otherwise. A command is a part of the
// line between ;, &&, ||, |, (, $( and a backquote, with what a make recipe or
// a workflow step puts before it (@, -, +, "- ", "run:") and leading variable
// assignments and env, exec and command left out; a comment line runs
// nothing.
func needsBacklog(line string) string {
	if strings.HasPrefix(strings.TrimSpace(line), "#") {
		return ""
	}
	for _, part := range commandSep.Split(line, -1) {
		part = strings.TrimSpace(part)
		part = strings.TrimSpace(strings.TrimPrefix(part, "- "))
		part = strings.TrimSpace(strings.TrimPrefix(part, "run:"))
		part = strings.TrimLeft(part, "@+- ")
		words := strings.Fields(part)
		for len(words) > 0 && (assignment.MatchString(words[0]) || words[0] == "env" || words[0] == "exec" || words[0] == "command") {
			words = words[1:]
		}
		if len(words) == 0 {
			continue
		}
		switch path.Base(words[0]) {
		case "bd":
			return strings.TrimSpace(line)
		case "machinery":
			if machineryReadsBacklog(words[1:]) {
				return strings.TrimSpace(line)
			}
		}
	}
	return ""
}

// machineryReadsBacklog reports whether machinery with these arguments reads
// the backlog (section 15.1).
func machineryReadsBacklog(args []string) bool {
	for len(args) >= 2 && args[0] == "-C" {
		args = args[2:]
	}
	if len(args) == 0 {
		return false
	}
	has := func(flags ...string) bool {
		for _, a := range args[1:] {
			for _, f := range flags {
				if a == f || strings.HasPrefix(a, f+"=") {
					return true
				}
			}
		}
		return false
	}
	switch args[0] {
	case "plan":
		return has("--apply", "--link")
	case "decisions":
		return len(args) < 2 || args[1] != "import" || has("--apply")
	case "verify", "check", "proof":
		return has("--story")
	}
	return backlogCommands[args[0]]
}
