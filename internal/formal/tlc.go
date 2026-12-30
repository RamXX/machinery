package formal

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// tlcOutcome is what one TLC invocation established.
type tlcOutcome struct {
	Outcome  string // passed | violated | incomplete
	Violated string // property name or "Deadlock"
	Reason   string // why the run did not complete (section 16.9)
	Kind     string // invariant | property | action | deadlock
	States   []tlcState
	Loop     int
}

type tlcState struct {
	Stuttering bool
	Vars       map[string]string
}

func tlaValue(v any) string {
	switch x := v.(type) {
	case bool:
		if x {
			return "TRUE"
		}
		return "FALSE"
	case int:
		return strconv.Itoa(x)
	case int64:
		return strconv.FormatInt(x, 10)
	case float64:
		return strconv.Itoa(int(x))
	case string:
		return strconv.Quote(x)
	case []any:
		parts := make([]string, len(x))
		for i, e := range x {
			parts[i] = tlaValue(e)
		}
		return "{" + strings.Join(parts, ", ") + "}"
	}
	return fmt.Sprint(v)
}

func intOf(v any, def int) int {
	switch x := v.(type) {
	case int:
		return x
	case int64:
		return int(x)
	case float64:
		return int(x)
	}
	return def
}

func nameSet(prefix string, n int) string {
	parts := make([]string, n)
	for i := range parts {
		parts[i] = fmt.Sprintf("%q", prefix+strconv.Itoa(i+1))
	}
	return "{" + strings.Join(parts, ", ") + "}"
}

// tlcConfig renders a TLC configuration file for a run.
func tlcConfig(r *Run, invariants, properties []string) string {
	var b strings.Builder
	spec := r.Spec
	if spec == "" {
		spec = "Spec"
	}
	fmt.Fprintf(&b, "SPECIFICATION %s\nCONSTANTS\n", spec)
	consts := map[string]any{"Instances": 1, "Callers": 2, "Atomic": true}
	for k, v := range r.Constants {
		consts[k] = v
	}
	var keys []string
	for k := range consts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		switch k {
		case "Instances":
			fmt.Fprintf(&b, "  Instances = %s\n", nameSet("i", intOf(consts[k], 1)))
		case "Callers":
			fmt.Fprintf(&b, "  Callers = %s\n", nameSet("c", intOf(consts[k], 2)))
		default:
			fmt.Fprintf(&b, "  %s = %s\n", k, tlaValue(consts[k]))
		}
	}
	if len(invariants) > 0 {
		b.WriteString("INVARIANT\n")
		for _, i := range invariants {
			fmt.Fprintf(&b, "  %s\n", i)
		}
	}
	if len(properties) > 0 {
		b.WriteString("PROPERTY\n")
		for _, p := range properties {
			fmt.Fprintf(&b, "  %s\n", p)
		}
	}
	return b.String()
}

var (
	temporalViolRe = regexp.MustCompile(`(?m)^Error: Temporal property \S+ was violated\.[ \t]*\r?$`)
	invViolRe      = regexp.MustCompile(`Error: Invariant (\S+) is violated`)
	actViolRe      = regexp.MustCompile(`Error: Action property (\S+) is violated`)
	stateHdrRe     = regexp.MustCompile(`^State ([0-9]+): (.*)$`)
	errCountRe     = regexp.MustCompile(`^\*\*\* ?(Errors|Abort messages|Warnings): [0-9]+$`)
	backRe         = regexp.MustCompile(`^Back to state ([0-9]+)`)
	fieldRe        = regexp.MustCompile(`(\w+) \|-> "([^"]*)"`)
)

type tlcRunner struct {
	java    string
	jar     string
	workers int
}

// run executes TLC on a module in dir with the given config text.
func (t *tlcRunner) run(dir, module, cfg string, deadlock bool, timeout time.Duration) tlcOutcome {
	cfgPath := filepath.Join(dir, "run.cfg")
	if err := os.WriteFile(cfgPath, []byte(cfg), 0o644); err != nil {
		return tlcOutcome{Outcome: "incomplete", Reason: relativeTo(dir, err.Error())}
	}
	var extra []string
	if !deadlock {
		extra = append(extra, "-deadlock")
	}
	out, runErr, failure := t.exec(dir, module, "run.cfg", extra, timeout)
	if failure != "" {
		return tlcOutcome{Outcome: "incomplete", Reason: relativeTo(dir, failure)}
	}
	o := parseTLC(out, runErr)
	o.Reason = relativeTo(dir, o.Reason)
	return o
}

// exec runs TLC on a module in dir with a config file already there, and
// returns its output. failure is set when TLC did not run to its own end: it
// timed out, did not start or was killed.
func (t *tlcRunner) exec(dir, module, cfgName string, extra []string, timeout time.Duration) (out string, runErr error, failure string) {
	// Each run gets its own directory for TLC's states (the metadir) and for
	// the Java temporary directory. TLC unpacks its standard modules
	// (Naturals.tla and the others) into java.io.tmpdir and deletes them when
	// it exits; with a shared one, a run deletes or truncates the modules
	// another run is still reading (section 16.9).
	scratch, err := os.MkdirTemp(dir, "tlc-")
	if err != nil {
		return "", nil, err.Error()
	}
	defer os.RemoveAll(scratch)
	meta, jtmp := filepath.Join(scratch, "meta"), filepath.Join(scratch, "tmp")
	for _, d := range []string{meta, jtmp} {
		if err := os.Mkdir(d, 0o755); err != nil {
			return "", nil, err.Error()
		}
	}
	args := []string{"-XX:+UseParallelGC", "-Djava.io.tmpdir=" + jtmp, "-cp", t.jar, "tlc2.TLC", "-workers", strconv.Itoa(t.workers), "-metadir", meta, "-config", cfgName}
	args = append(append(args, extra...), module)
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, t.java, args...)
	cmd.Dir = dir
	var buf bytes.Buffer
	cmd.Stdout, cmd.Stderr = &buf, &buf
	runErr = cmd.Run()
	var exit *exec.ExitError
	switch {
	case ctx.Err() == context.DeadlineExceeded:
		return buf.String(), runErr, fmt.Sprintf("timed out after %ds", int(timeout.Seconds()))
	case runErr != nil && !errors.As(runErr, &exit):
		return buf.String(), runErr, "TLC did not start: " + runErr.Error()
	case exit != nil && !exit.Exited():
		return buf.String(), runErr, "TLC was killed: " + runErr.Error()
	}
	return buf.String(), runErr, ""
}

// exitStatus is the exit status of a process that ended on its own.
func exitStatus(runErr error) int {
	var exit *exec.ExitError
	if errors.As(runErr, &exit) {
		return exit.ExitCode()
	}
	return 0
}

// relativeTo removes the run directory from a line of tool output, so that a
// reason names files as the spec does and output holds no absolute path. The
// tools print the directory with symbolic links resolved (/private/var for
// /var on macOS), so both forms go, the longer first.
func relativeTo(dir, line string) string {
	forms := []string{dir}
	if real, err := filepath.EvalSymlinks(dir); err == nil && real != dir {
		forms = append(forms, real)
	}
	sort.Slice(forms, func(i, j int) bool { return len(forms[i]) > len(forms[j]) })
	for _, f := range forms {
		line = strings.ReplaceAll(line, f+string(filepath.Separator), "")
		line = strings.ReplaceAll(line, f, ".")
	}
	return line
}

// parseTLC reads the verdict of a TLC run that ended on its own. A verdict
// counts only when TLC's exit status agrees with it: 0 for a pass, 10 to 14
// (assumption, deadlock, safety, liveness, assert) for a violation. Anything
// else did not complete and gives no verdict (section 16.9).
func parseTLC(out string, runErr error) tlcOutcome {
	res := tlcOutcome{}
	lines := strings.Split(out, "\n")
	switch {
	case invViolRe.MatchString(out):
		res.Outcome, res.Kind = "violated", "invariant"
		res.Violated = strings.TrimSuffix(invViolRe.FindStringSubmatch(out)[1], ".")
	case actViolRe.MatchString(out):
		res.Outcome, res.Kind = "violated", "action"
		res.Violated = strings.TrimSuffix(actViolRe.FindStringSubmatch(out)[1], ".")
	case temporalViolRe.MatchString(out), strings.Contains(out, "Error: Temporal properties were violated"):
		res.Outcome, res.Kind = "violated", "property"
	case strings.Contains(out, "Error: Deadlock reached"):
		res.Outcome, res.Kind, res.Violated = "violated", "deadlock", "Deadlock"
	case strings.Contains(out, "Model checking completed. No error has been found."):
		res.Outcome = "passed"
	}
	code := exitStatus(runErr)
	switch {
	case res.Outcome == "passed" && code == 0:
		return res
	case res.Outcome == "violated" && code >= 10 && code <= 14:
	case res.Outcome != "":
		return tlcOutcome{Outcome: "incomplete", Reason: fmt.Sprintf("TLC reported %s and exited with status %d", res.Outcome, code)}
	default:
		return tlcOutcome{Outcome: "incomplete", Reason: tlcErrorLine(lines, code)}
	}
	// trace
	var cur *tlcState
	var curVar string
	flush := func() {
		if cur != nil {
			res.States = append(res.States, *cur)
			cur = nil
		}
	}
	for _, l := range lines {
		if m := stateHdrRe.FindStringSubmatch(l); m != nil {
			flush()
			cur = &tlcState{Vars: map[string]string{}, Stuttering: strings.HasPrefix(m[2], "Stuttering")}
			curVar = ""
			continue
		}
		if m := backRe.FindStringSubmatch(l); m != nil {
			res.Loop, _ = strconv.Atoi(m[1])
			continue
		}
		if cur == nil {
			continue
		}
		if strings.HasPrefix(l, "/\\ ") {
			rest := strings.TrimPrefix(l, "/\\ ")
			if i := strings.Index(rest, " = "); i > 0 {
				curVar = rest[:i]
				cur.Vars[curVar] = rest[i+3:]
			}
			continue
		}
		if strings.TrimSpace(l) == "" {
			flush()
			continue
		}
		if curVar != "" {
			cur.Vars[curVar] += " " + strings.TrimSpace(l)
		}
	}
	flush()
	return res
}

// tlcErrorLine is why a TLC run gave no verdict: its first error line that
// says something (not a count of errors), or its exit status.
func tlcErrorLine(lines []string, code int) string {
	for _, l := range lines {
		l = strings.TrimSpace(l)
		if errCountRe.MatchString(l) || l == "***Parse Error***" {
			continue
		}
		if strings.HasPrefix(l, "Error:") || strings.HasPrefix(l, "***") || strings.Contains(l, "Semantic error") ||
			strings.Contains(l, "Parsing or semantic analysis failed") || strings.HasPrefix(l, "Was expecting") ||
			strings.HasPrefix(l, "Encountered") || strings.HasPrefix(l, "Lexical error") ||
			strings.HasPrefix(l, "Cannot find source file") || strings.HasPrefix(l, "Unknown operator") {
			return l
		}
	}
	return fmt.Sprintf("TLC ended without a verdict (exit status %d)", code)
}

// steps turns parsed states into trace steps (section 16.10).
func (o tlcOutcome) steps() []Step {
	var steps []Step
	for i, s := range o.States {
		if i == 0 || s.Stuttering {
			continue
		}
		last := map[string]string{}
		for _, m := range fieldRe.FindAllStringSubmatch(s.Vars["last"], -1) {
			last[m[1]] = m[2]
		}
		state := map[string]string{}
		for _, m := range fieldRe.FindAllStringSubmatch(s.Vars["st"], -1) {
			state[m[1]] = m[2]
		}
		steps = append(steps, Step{N: len(steps) + 1, Case: last["id"], Instance: last["i"], Caller: last["c"], Step: last["step"], State: state})
	}
	return steps
}

// loopStep maps TLC's "Back to state N" to a step number (state 1 is the initial state).
func (o tlcOutcome) loopStep() int {
	if o.Loop <= 1 {
		return 0
	}
	return o.Loop - 1
}
