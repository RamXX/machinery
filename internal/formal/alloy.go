package formal

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

type alloyRunner struct {
	java string
	jar  string
}

type alloyCommand struct {
	Name     string
	Type     string
	Source   string
	Solution json.RawMessage
}

type alloySolution struct {
	Instances []json.RawMessage
}

type alloyReceipt struct {
	Commands map[string]alloyCommand `json:"commands"`
}

var alloyLabel = regexp.MustCompile(`^[A-Za-z_][A-Za-z_0-9]*$`)
var alloyCommandRe = regexp.MustCompile(`(?m)^\s*(check|run)\s+\w`)

// exec runs the Alloy file (props text plus commands) in dir and returns the
// commands that found an instance and the commands Alloy executed. reason is
// non-empty when the run did not complete (section 16.9): it timed out, did
// not start, was killed, exited non-zero or left no readable receipt.
func (a *alloyRunner) exec(dir, fileName, module string, commands []string, timeout time.Duration) (found map[string]*Witness, known map[string]bool, reason string) {
	out := filepath.Join(dir, "out")
	if err := os.RemoveAll(out); err != nil {
		return nil, nil, "cannot clear previous Alloy output"
	}
	skeleton, err := os.ReadFile(filepath.Join(dir, module))
	if err != nil {
		return nil, nil, "cannot read Alloy skeleton"
	}
	expected := map[string]bool{}
	for _, cmd := range commands {
		parts := strings.Fields(cmd)
		if len(parts) != 4 || !alloyLabel.MatchString(parts[1]) || expected[parts[1]] {
			return nil, nil, "invalid or repeated Alloy command: " + cmd
		}
		expected[parts[1]] = true
	}
	// A private Java temporary directory: Alloy writes its solver files
	// there, and no run shares a file with another (section 16.9).
	jtmp, err := os.MkdirTemp(dir, "alloy-tmp-")
	if err != nil {
		return nil, nil, err.Error()
	}
	defer os.RemoveAll(jtmp)
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, a.java, "-Djava.io.tmpdir="+jtmp, "-jar", a.jar, "exec", "-f", "-q", "-o", out, "-t", "xml", fileName)
	cmd.Dir = dir
	var buf bytes.Buffer
	cmd.Stdout, cmd.Stderr = &buf, &buf
	runErr := cmd.Run()
	var exit *exec.ExitError
	switch {
	case ctx.Err() == context.DeadlineExceeded:
		return nil, nil, fmt.Sprintf("timed out after %ds", int(timeout.Seconds()))
	case runErr != nil && !errors.As(runErr, &exit):
		return nil, nil, "Alloy did not start: " + runErr.Error()
	case exit != nil && !exit.Exited():
		return nil, nil, "Alloy was killed: " + runErr.Error()
	case runErr != nil:
		return nil, nil, relativeTo(dir, firstLine(buf.String(), fmt.Sprintf("Alloy ended without a verdict (exit status %d)", exit.ExitCode())))
	}
	data, err := os.ReadFile(filepath.Join(out, "receipt.json"))
	if err != nil {
		return nil, nil, relativeTo(dir, firstLine(buf.String(), "Alloy wrote no receipt"))
	}
	var rc alloyReceipt
	if err := json.Unmarshal(data, &rc); err != nil {
		return nil, nil, "Alloy wrote an unreadable receipt"
	}
	found = map[string]*Witness{}
	known = map[string]bool{}
	if len(rc.Commands) != len(commands) {
		return nil, nil, "Alloy receipt does not match the requested commands"
	}
	files, err := os.ReadDir(out)
	if err != nil {
		return nil, nil, "cannot read solution directory"
	}
	for _, entry := range files {
		if entry.Name() == "receipt.json" {
			continue
		}
		name, ok := strings.CutSuffix(entry.Name(), "-solution-0.xml")
		if !ok || !expected[name] || rc.Commands[name].Solution == nil {
			return nil, nil, "unexpected Alloy solution: " + entry.Name()
		}
	}
	for _, cmd := range commands {
		parts := strings.Fields(cmd)
		name := parts[1]
		c := rc.Commands[name]
		if c.Name != name || c.Type != parts[0] || c.Source != cmd {
			return nil, nil, "Alloy receipt does not confirm " + cmd
		}
		known[name] = true
		if c.Solution == nil {
			continue
		}
		var solutions []alloySolution
		if json.Unmarshal(c.Solution, &solutions) != nil || len(solutions) != 1 || len(solutions[0].Instances) != 1 || string(solutions[0].Instances[0]) == "null" {
			return nil, nil, cmd + ": expected one static solution and instance"
		}
		w, err := readWitness(filepath.Join(out, name+"-solution-0.xml"), strings.ToUpper(cmd[:1])+cmd[1:], skeleton)
		if err != nil {
			return nil, nil, cmd + ": " + err.Error()
		}
		found[name] = w
	}
	return found, known, ""
}

// firstLine returns the first non-empty line of tool output, or def.
func firstLine(out, def string) string {
	for _, l := range strings.Split(out, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			return l
		}
	}
	return def
}

func alloyScope(r *Run) int {
	if v, ok := r.Constants["scope"]; ok {
		return intOf(v, 4)
	}
	return 4
}
