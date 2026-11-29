package assess

import (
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

// workflowDir is where a project keeps its CI workflows.
const workflowDir = ".github/workflows"

// backlogCommands are the machinery commands that read the backlog whatever
// their flags (section 15.1); plan, decisions import, verify, check and proof
// read it only with the flags of machineryReadsBacklog.
var backlogCommands = map[string]bool{
	"accept": true, "answer": true, "ask": true, "brief": true, "decide": true, "intake": true,
	"learnings": true, "observations": true, "predict": true, "questions": true, "review": true,
	"story": true, "waves": true,
}

// prefixWords come before the command word and are not it.
var prefixWords = map[string]bool{
	"sudo": true, "env": true, "exec": true, "command": true, "nohup": true, "time": true,
	"if": true, "then": true, "else": true, "elif": true, "do": true, "while": true, "until": true, "!": true,
}

var (
	assignment = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)
	makeAssign = regexp.MustCompile(`^(?:(?:export|override)\s+)*([A-Za-z_][A-Za-z0-9_.-]*)\s*(::=|:=|\?=|\+=|=)\s*(.*)$`)
	makeRef    = regexp.MustCompile(`\$[({]([A-Za-z_][A-Za-z0-9_.-]*)[)}]`)
	runKey     = regexp.MustCompile(`^(\s*)(-\s+)?run:\s*(.*)$`)
	blockMark  = regexp.MustCompile(`^[|>][-+0-9]*$`)
)

// gateFiles lists the gate files of the tree at dir: Makefile, makefile,
// GNUmakefile and every *.mk file at the root, and every *.yml and *.yaml file
// directly under .github/workflows; regular files only, sorted.
func gateFiles(dir string) ([]string, error) {
	var files []string
	for _, d := range []string{".", workflowDir} {
		entries, err := os.ReadDir(filepath.Join(dir, filepath.FromSlash(d)))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			if !e.Type().IsRegular() {
				continue
			}
			n := e.Name()
			switch {
			case d == "." && (n == "Makefile" || n == "makefile" || n == "GNUmakefile" || strings.HasSuffix(n, ".mk")):
				files = append(files, n)
			case d == workflowDir && (strings.HasSuffix(n, ".yml") || strings.HasSuffix(n, ".yaml")):
				files = append(files, path.Join(d, n))
			}
		}
	}
	sort.Strings(files)
	return files, nil
}

// BacklogGates reads the gate files of the tree at dir and returns the lines
// that need the backlog, sorted by file and line, and how many gate files it
// read.
func BacklogGates(dir string) ([]Gate, int, error) {
	files, err := gateFiles(dir)
	if err != nil {
		return nil, 0, err
	}
	gates := []Gate{}
	for _, rel := range files {
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			return nil, 0, err
		}
		lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
		var cmds []commandLine
		if strings.HasPrefix(rel, workflowDir+"/") {
			cmds = workflowCommands(lines)
		} else {
			cmds = makeCommands(lines)
		}
		for _, c := range cmds {
			if needsBacklog(c.cmd) {
				gates = append(gates, Gate{File: rel, Line: c.line, Command: c.text})
			}
		}
	}
	return gates, len(files), nil
}

// commandLine is a line a gate file runs: where it is, how it reads, and the
// shell text it runs.
type commandLine struct {
	line      int
	text, cmd string
}

// makeCommands returns the recipe lines of a makefile, each with the
// variables the file assigns expanded and its comment removed. A recipe line
// begins with a tab; a line that ends in a backslash goes on in the next one.
func makeCommands(lines []string) []commandLine {
	type logical struct {
		line int
		text string
	}
	var all []logical
	for i := 0; i < len(lines); i++ {
		start, text := i, lines[i]
		for strings.HasSuffix(text, "\\") && i+1 < len(lines) {
			i++
			text = strings.TrimSuffix(text, "\\") + " " + strings.TrimLeft(lines[i], " \t")
		}
		all = append(all, logical{start + 1, text})
	}
	vars := map[string]string{}
	for _, l := range all {
		if strings.HasPrefix(l.text, "\t") {
			continue
		}
		m := makeAssign.FindStringSubmatch(l.text)
		if m == nil {
			continue
		}
		v := strings.TrimSpace(cutMakeComment(m[3]))
		switch m[2] {
		case "+=":
			vars[m[1]] = strings.TrimSpace(vars[m[1]] + " " + v)
		case "?=":
			if _, ok := vars[m[1]]; !ok {
				vars[m[1]] = v
			}
		default:
			vars[m[1]] = v
		}
	}
	var res []commandLine
	for _, l := range all {
		if !strings.HasPrefix(l.text, "\t") {
			continue
		}
		cmd := strings.TrimLeft(strings.TrimPrefix(l.text, "\t"), "@+- \t")
		res = append(res, commandLine{l.line, strings.TrimSpace(l.text), cutShellComment(expandMake(cmd, vars))})
	}
	return res
}

// cutMakeComment removes a make comment: from the first # not escaped.
func cutMakeComment(s string) string {
	for i := 0; i < len(s); i++ {
		if s[i] == '#' && (i == 0 || s[i-1] != '\\') {
			return s[:i]
		}
	}
	return s
}

// expandMake expands the references to the variables a makefile assigns,
// leaves the others as written, and reads $$ as $.
func expandMake(s string, vars map[string]string) string {
	const dollar = "\x00"
	s = strings.ReplaceAll(s, "$$", dollar)
	for n := 0; n < 8 && makeRef.MatchString(s); n++ {
		next := makeRef.ReplaceAllStringFunc(s, func(ref string) string {
			if v, ok := vars[makeRef.FindStringSubmatch(ref)[1]]; ok {
				return v
			}
			// a variable the file does not assign stays a word of its own: ${NAME}
			return dollar + "VAR{" + makeRef.FindStringSubmatch(ref)[1] + "}"
		})
		if next == s {
			break
		}
		s = next
	}
	return strings.ReplaceAll(strings.ReplaceAll(s, dollar+"VAR", "$"), dollar, "$")
}

// workflowCommands returns the lines a workflow runs: the value of a run key
// on its line, or the lines of a block scalar after it (| or >), each with
// its comment removed.
func workflowCommands(lines []string) []commandLine {
	var res []commandLine
	for i := 0; i < len(lines); i++ {
		m := runKey.FindStringSubmatch(lines[i])
		if m == nil {
			continue
		}
		indent := len(m[1]) + len(m[2])
		val := strings.TrimSpace(cutShellComment(m[3]))
		if !blockMark.MatchString(val) {
			if len(val) >= 2 && (val[0] == '"' || val[0] == '\'') && val[len(val)-1] == val[0] {
				val = val[1 : len(val)-1]
			}
			if val != "" {
				res = append(res, commandLine{i + 1, strings.TrimSpace(lines[i]), val})
			}
			continue
		}
		for j := i + 1; j < len(lines); j++ {
			l := lines[j]
			if strings.TrimSpace(l) == "" {
				continue
			}
			if len(l)-len(strings.TrimLeft(l, " ")) <= indent {
				break
			}
			res = append(res, commandLine{j + 1, strings.TrimSpace(l), cutShellComment(l)})
			i = j
		}
	}
	return res
}

// cutShellComment removes a shell comment: from a # that begins a word,
// outside quotes.
func cutShellComment(s string) string {
	var quote byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			} else if c == '\\' && quote == '"' {
				i++
			}
		case c == '\\':
			i++
		case c == '\'' || c == '"':
			quote = c
		case c == '#' && (i == 0 || s[i-1] == ' ' || s[i-1] == '\t'):
			return s[:i]
		}
	}
	return s
}

// commands splits shell text into the commands it runs: at ;, &, |, (, ),
// a backquote and $( outside quotes.
func commands(s string) []string {
	var parts []string
	var cur strings.Builder
	var quote byte
	flush := func() {
		parts = append(parts, cur.String())
		cur.Reset()
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			cur.WriteByte(c)
			if c == quote {
				quote = 0
			}
		case c == '\'' || c == '"':
			quote = c
			cur.WriteByte(c)
		case c == ';' || c == '&' || c == '|' || c == '(' || c == ')' || c == '`':
			flush()
		case c == '$' && i+1 < len(s) && s[i+1] == '(':
			flush()
			i++
		default:
			cur.WriteByte(c)
		}
	}
	flush()
	return parts
}

// needsBacklog reports whether shell text runs bd, or a machinery command
// that reads the backlog, as the command word of one of its commands.
func needsBacklog(s string) bool {
	for _, part := range commands(s) {
		words := strings.Fields(part)
		for len(words) > 0 && (assignment.MatchString(words[0]) || prefixWords[words[0]]) {
			w := words[0]
			words = words[1:]
			if w == "sudo" || w == "env" { // their options come before the command
				for len(words) > 0 && strings.HasPrefix(words[0], "-") {
					words = words[1:]
				}
			}
		}
		if len(words) == 0 {
			continue
		}
		if strings.HasPrefix(words[0], "\"") || strings.HasPrefix(words[0], "'") {
			continue // a command word in quotes is not read (section 18.8)
		}
		switch path.Base(words[0]) {
		case "bd":
			return true
		case "machinery":
			if machineryReadsBacklog(words[1:]) {
				return true
			}
		}
	}
	return false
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
