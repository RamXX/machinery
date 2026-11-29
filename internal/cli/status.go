package cli

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/RamXX/machinery/v2/internal/backlog"
	"github.com/RamXX/machinery/v2/internal/checkrecord"
	"github.com/RamXX/machinery/v2/internal/design"
	"github.com/RamXX/machinery/v2/internal/evidence"
	"github.com/RamXX/machinery/v2/internal/gitx"
	"github.com/RamXX/machinery/v2/internal/landing"
	"github.com/RamXX/machinery/v2/internal/tags"
)

func init() {
	Register(&Command{Name: "status", Summary: "Print a summary of obligations and evidence.", Run: runStatus})
}

var statusKinds = []string{"tc", "sc", "inv", "fm", "fv", "cx", "ck"}

func runStatus(e *Env, args []string) int {
	fs := e.Flags("status")
	skip := fs.Bool("no-backlog", false, "do not run the backlog tool; print "+notRead)
	listVoided := fs.Bool("voided", false, "list each closed story whose acceptance is void at HEAD")
	if !e.Parse(fs, args) {
		return 2
	}
	if fs.NArg() > 0 {
		return e.Usage("machinery status takes no arguments")
	}
	off := noBacklog(*skip)
	if *listVoided && off {
		return e.Usage("%s", voidedNeedsBacklog)
	}
	p, ok := e.Project()
	if !ok {
		return 2
	}
	var c *backlog.Client // --voided needs the backlog: a config error without it (section 14)
	if *listVoided {
		var err error
		if c, err = backlog.New(p, ""); err != nil {
			return e.Fail(err)
		}
	}
	d := design.Load(p)
	w := e.Stdout
	if red, err := landing.LoadRed(p); err == nil && red != nil {
		fmt.Fprintf(w, "red: since %s: repair or revert first\n", red.What())
	}
	fmt.Fprintf(w, "project: %s\n", filepath.Base(p.Root))
	kinds := map[string]int{}
	tiers := map[string]int{}
	for _, o := range d.Obligations {
		kinds[o.Kind]++
		t, _ := evidence.TierOf(d, o.ID)
		tiers[t]++
	}
	var parts []string
	for _, k := range statusKinds {
		if kinds[k] > 0 {
			parts = append(parts, fmt.Sprintf("%s %d", k, kinds[k]))
		}
	}
	if len(parts) > 0 {
		fmt.Fprintf(w, "obligations: %d (%s)\n", len(d.Obligations), strings.Join(parts, ", "))
	} else {
		fmt.Fprintf(w, "obligations: 0\n")
	}
	vas := d.VitalAreas()
	if d.HasRisk {
		line := fmt.Sprintf("tiers: routine %d, consequential %d, critical %d",
			tiers[design.Routine], tiers[design.Consequential], tiers[design.Critical])
		if len(vas) > 0 {
			line += fmt.Sprintf(", vital %d", tiers[design.Vital])
		}
		fmt.Fprintln(w, line)
	}
	proposed, owed, proven, retired := d.StatusCounts()
	fmt.Fprintf(w, "ids: %d proposed, %d owed, %d proven, %d retired\n", proposed, owed, proven, retired)
	ev, err := evidence.Evaluate(p, d, true)
	if err != nil {
		return e.Fail(err)
	}
	byAdapter := "" // section 10.3: adapter evidence is a class of its own
	if parts := evidence.AdapterParts(ev.NByFunction, ev.NByFile, ""); len(parts) > 0 {
		byAdapter = " (" + strings.Join(parts, ", ") + ")"
	}
	fmt.Fprintf(w, "proven: %d%s  partial: %d  failed: %d  owed: %d  unproven and not owed: %d\n",
		ev.NProven, byAdapter, ev.NPartial, ev.NFailed, ev.NOwed, ev.NUnowed)
	if ids := ev.AdapterNotCountedIDs(); len(ids) > 0 {
		fmt.Fprintf(w, "adapter, not counted: %s\n", tags.TallyOf(ids))
	}
	if ids := ev.PartlyIDs(); len(ids) > 0 { // section 10.3: every claimant
		passed, of := 0, 0
		for _, id := range ids {
			pr, _ := ev.Partly(id)
			passed, of = passed+pr.Passed, of+pr.Of
		}
		fmt.Fprintf(w, "partly run: %s: %d of %d claimants passed\n", tags.TallyOf(ids), passed, of)
	}
	if proven, excused, none := ev.ExcusedCounts(); proven+none > 0 {
		var parts []string
		if proven > 0 {
			parts = append(parts, fmt.Sprintf("%d id(s) proven with %d claimant(s) excused", proven, excused))
		}
		if none > 0 {
			parts = append(parts, fmt.Sprintf("%d id(s) with no claimant that can run here", none))
		}
		fmt.Fprintf(w, "excused: %s\n", strings.Join(parts, ", "))
	}
	if ids := ev.PlatformGapIDs(); len(ids) > 0 { // section 10.4
		lack := map[string]int{}
		var names []string
		for _, id := range ids {
			g, _ := ev.PlatformGap(id)
			for _, name := range g.NotProven() {
				if lack[name] == 0 {
					names = append(names, name)
				}
				lack[name]++
			}
		}
		sort.Strings(names)
		parts := make([]string, len(names))
		for i, name := range names {
			parts[i] = fmt.Sprintf("%s (%d)", name, lack[name])
		}
		fmt.Fprintf(w, "%s: %s: not proven on %s\n", evidence.NotOnEveryPlatform, tags.TallyOf(ids), strings.Join(parts, ", "))
	}
	if ids := ev.SettlingIDs(); len(ids) > 0 { // section 10.5
		fmt.Fprintf(w, "%s: %s\n", evidence.Settling, tags.TallyOf(ids))
	}
	if ids := ev.InconsistentIDs(); len(ids) > 0 { // section 10.5: a record, whatever the state
		fmt.Fprintf(w, "inconsistent: %s: failed in some runs and passed in others\n", tags.TallyOf(ids))
		for _, f := range ev.InconsistentFindings(nil, false)[1:] { // the first ten, as verify names them
			fmt.Fprintln(w, f.Msg)
		}
	}
	if ids := ev.RunMissingIDs(); len(ids) > 0 { // section 10.2
		fmt.Fprintf(w, "%s: %s\n", evidence.RunMissing, tags.TallyOf(ids))
	}
	if len(vas) > 0 {
		for _, l := range evidence.VitalOf(ev, vas, nil).Lines() { // section 23.2
			fmt.Fprintln(w, l)
		}
	}
	noStory := 0
	for _, o := range d.Owed {
		if o.Story == "" {
			noStory++
		}
	}
	fmt.Fprintf(w, "owed without a story: %d\n", noStory)
	if design.Adopted(d.Owed) { // section 14: an adopted project sees its owed ids by claim
		claims, err := tags.Read(p, d)
		if err != nil {
			return e.Fail(err)
		}
		proven := func(id string) bool { return ev.State(id) == evidence.Proven }
		for _, l := range claims.SplitOwed(d, proven).Lines("owed, ") {
			fmt.Fprintln(w, l)
		}
	}
	for _, r := range ev.Refused {
		fmt.Fprintf(w, "refused: %s\n", r)
	}
	if line, ok := ev.LedgerLine(); ok { // section 10.2
		fmt.Fprintln(w, line)
	}
	if !ev.HasEvidence {
		fmt.Fprintf(w, "evidence: none at %s\n", gitx.Short(ev.Head))
	} else {
		state := "clean"
		for _, r := range ev.Runs {
			if r.Dirty {
				state = "dirty"
			}
		}
		if ev.Dirty {
			state = "dirty"
		}
		fmt.Fprintf(w, "evidence: %s %s, %d run(s), %d receipt(s)\n", gitx.Short(ev.Head), state, len(ev.Runs), ev.NReceipts)
		// section 10.4: where the runs were made; section 10.1: a run of an earlier commit
		fmt.Fprintln(w, ev.PlatformsLine())
		for _, r := range ev.Runs {
			if r.Through > 0 {
				fmt.Fprintln(w, r.ValidLine())
			}
		}
	}
	// section 14: one line says what the nearest check recorded found. Adopted
	// here is the durable signal: adopt sets tests.baseline in every project it
	// adopts, and it stays when the entries adopt owed are proven and pruned.
	if design.Adopted(d.Owed) || (p.Cfg.Tests != nil && p.Cfg.Tests.Baseline != "") {
		head, err := gitx.HeadIfAny(p.Root)
		if err != nil {
			return e.Fail(err)
		}
		if head != "" {
			found, err := checkrecord.Nearest(p, head)
			if err != nil {
				return e.Fail(err)
			}
			fmt.Fprintln(w, checkrecord.Line(found, head))
		}
	}
	return statusIntakes(e, p, off, c, *listVoided)
}
