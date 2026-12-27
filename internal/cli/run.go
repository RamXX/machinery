package cli

import (
	"errors"
	"flag"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/RamXX/machinery/v2/internal/design"
	"github.com/RamXX/machinery/v2/internal/evidence"
)

func init() {
	Register(&Command{Name: "run", Summary: "Run a test command and record a receipts file.", Run: runRun})
}

func runRun(e *Env, args []string) int {
	fs := e.Flags("run")
	stack := fs.String("stack", "", "what the tests run against")
	targeted := fs.Bool("affected", false, "export the ids a change touches as MACHINERY_ONLY")
	base := fs.String("base", "", "git ref for --affected")
	adapter := fs.String("adapter", "", "write the receipts of an existing suite: go-test-json (its event stream) or junit-xml (its JUnit XML reports)")
	streams := fs.Bool("streams", false, "with --adapter: read the streams the command leaves in MACHINERY_GO_TEST_JSON")
	allowNone := fs.Bool("allow-no-streams", false, "with --streams or --adapter junit-xml: a command that leaves no stream or report is no failure")
	keep := fs.String("keep-streams", "", "with --streams: copy every stream read into <dir>/<run id>/")
	if !e.Parse(fs, args) {
		return 2
	}
	argv := fs.Args()
	if len(argv) == 0 {
		return e.Usage("machinery run [--stack <description>] -- <command> [args...]\n       machinery run --adapter go-test-json [--stack <description>] -- go test [flags] [packages]\n       machinery run --adapter go-test-json --streams [--stack <description>] -- <command> [args...]\n       machinery run --adapter junit-xml [--allow-no-streams] [--stack <description>] -- <command> [args...]")
	}
	if *adapter != "" && *adapter != evidence.GoTestJSON && *adapter != evidence.JUnitXML {
		return e.Usage("--adapter: unknown adapter %q: write --adapter %s or --adapter %s", *adapter, evidence.GoTestJSON, evidence.JUnitXML)
	}
	junitAdapter := *adapter == evidence.JUnitXML // section 10.6: it always reads its reports from a directory
	if junitAdapter && *streams {
		return e.Usage("--streams is read only with --adapter %s: --adapter %s always reads %s; leave --streams out", evidence.GoTestJSON, evidence.JUnitXML, evidence.JUnitEnv)
	}
	if *targeted != (*base != "") {
		return e.Usage("--affected and --base go together: machinery run --affected --base <ref> -- <command> [args...]")
	}
	if *streams && *adapter == "" {
		return e.Usage("--streams needs --adapter %s: add it before --streams", evidence.GoTestJSON)
	}
	if *allowNone && !*streams && !junitAdapter {
		return e.Usage("--allow-no-streams needs --streams: it is about the streams a wrapper leaves; add --streams or leave it out")
	}
	keepSet := false
	fs.Visit(func(f *flag.Flag) { keepSet = keepSet || f.Name == "keep-streams" })
	if keepSet && junitAdapter {
		return e.Usage("--keep-streams is read only with --adapter %s: --adapter %s does not keep its reports; leave --keep-streams out", evidence.GoTestJSON, evidence.JUnitXML)
	}
	if keepSet && !*streams {
		return e.Usage("--keep-streams needs --streams: it keeps the streams a wrapper leaves; add --streams or leave it out")
	}
	if keepSet && strings.TrimSpace(*keep) == "" {
		return e.Usage("--keep-streams needs a directory: --keep-streams <dir>")
	}
	if _, err := evidence.StatedPlatform(); err != nil { // section 10: refused before anything runs
		return e.Usage("%v", err)
	}
	p, ok := e.Project()
	if !ok {
		return 2
	}
	opts := evidence.RunOptions{Stack: *stack, Stdout: e.Stdout, Stderr: e.Stderr}
	if keepSet {
		abs, err := filepath.Abs(*keep)
		if err != nil {
			return e.Fail(err)
		}
		opts.KeepStreams = abs
	}
	if *targeted {
		if !e.CheckRef(p, *base) {
			return 2
		}
		selection, err := selectAffected(e, p, design.Load(p), *base)
		if err != nil {
			return e.Fail(err)
		}
		if selection.Uncertain == "" && len(selection.IDs) == 0 {
			fmt.Fprintf(e.Stderr, "machinery run: nothing affected since %s; no command run\n", *base)
			return 0
		}
		if selection.Uncertain == "" {
			opts.Only = selection.IDs
		}
	}
	var goTest *evidence.GoTest
	var junit *evidence.JUnit
	if junitAdapter { // section 10.6
		var err error
		if junit, err = evidence.NewJUnit(p, design.Load(p)); err != nil {
			var ue *evidence.UsageError
			if errors.As(err, &ue) {
				return e.Usage("%s", ue.Msg)
			}
			return e.Fail(err)
		}
		opts.Adapter, opts.Streams = junit, true
		junit.AllowNoStreams = *allowNone
	} else if *adapter != "" { // section 10.3
		var err error
		if goTest, err = evidence.NewGoTest(p, design.Load(p), argv, *streams); err != nil {
			var ue *evidence.UsageError
			if errors.As(err, &ue) {
				return e.Usage("%s", ue.Msg)
			}
			return e.Fail(err)
		}
		if p := goTest.Platform(); p != "" { // direct mode: the platform go test builds for
			if err := evidence.AdapterPlatform(p); err != nil {
				return e.Usage("%v", err)
			}
		}
		argv, opts.Adapter, opts.Streams = goTest.Argv, goTest, *streams
		goTest.AllowNoStreams = *allowNone
	}
	exit, file, err := evidence.Run(p, opts, argv)
	if err != nil {
		fmt.Fprintf(e.Stderr, "machinery: run: %v\n", err)
		if exit == 0 {
			exit = 1
		}
		return exit
	}
	if junit != nil {
		for _, l := range junit.Summary() {
			fmt.Fprintf(e.Stderr, "machinery run: %s\n", l)
		}
	}
	if goTest != nil {
		if goTest.Wrote() == 0 { // a run that produced no evidence (section 10.3)
			if n, err := evidence.ReceiptCount(file); err == nil && n == 0 {
				if ev, err := evidence.Evaluate(p, design.Load(p), true); err == nil {
					goTest.Rescope(ev.HasReceipt)
				}
			}
		}
		for _, l := range goTest.Summary() {
			fmt.Fprintf(e.Stderr, "machinery run: %s\n", l)
		}
		if goTest.NoStream() && !*allowNone && exit == 0 {
			exit = 1 // a run that reads no stream is not a success
		}
	}
	fmt.Fprintf(e.Stderr, "machinery run: %s (exit %d)\n", p.Rel(file), exit)
	return exit
}
