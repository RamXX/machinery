package cli

import (
	"fmt"

	"github.com/RamXX/machinery/v2/internal/gitx"
	"github.com/RamXX/machinery/v2/internal/pm"
	"github.com/RamXX/machinery/v2/internal/project"
)

func init() {
	Register(&Command{Name: "overlap", Summary: "Compare the changed paths and promises of two checkouts.", Run: runOverlap})
}

func runOverlap(e *Env, args []string) int {
	fs := e.Flags("overlap")
	base := fs.String("base", "", "shared ancestor")
	dir := fs.String("peer", "", "other project root")
	asJSON := fs.Bool("json", false, "print versioned JSON")
	if !e.Parse(fs, args) {
		return 2
	}
	if fs.NArg() != 0 || *base == "" || *dir == "" {
		return e.Usage("machinery overlap --base <ref> --peer <project-root> [--json]")
	}
	p, ok := e.Project()
	if !ok {
		return 2
	}
	sha, known, err := gitx.Commit(p.Root, *base)
	if err != nil {
		return e.Fail(err)
	}
	if !known {
		return e.Usage("unknown base %s", *base)
	}
	peer, err := project.Load(*dir)
	if err != nil {
		return e.Fail(err)
	}
	o, err := pm.CompareWorktrees(p, peer, sha)
	if err != nil {
		return e.Fail(err)
	}
	if *asJSON {
		if code := encodeOutcome(e, o); code != 0 {
			return code
		}
	} else {
		fmt.Fprintf(e.Stdout, "overlap: %s and %s since %s\n", gitx.Short(o.Current), gitx.Short(o.Peer), gitx.Short(o.Base))
		for _, row := range []struct {
			label  string
			values []string
		}{{"shared path", o.Paths}, {"shared id", o.IDs}, {"shared area", o.Areas}, {"unknown", o.Unknown}} {
			for _, s := range row.values {
				fmt.Fprintf(e.Stdout, "%s: %s\n", row.label, s)
			}
		}
		fmt.Fprintln(e.Stdout, "decision:", o.Decision)
	}
	if o.Decision == "coordinate" {
		return 1
	}
	return 0
}
