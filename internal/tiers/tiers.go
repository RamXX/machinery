// Package tiers lists the design ids that look as if they belong in a tiered
// area and are in none, from fixed rules over the structured design alone
// (docs/formats.md section 23.5). It reads no code and no prose.
package tiers

import (
	"fmt"
	"sort"
	"strings"
	"unicode"

	"github.com/RamXX/machinery/v2/internal/design"
	"github.com/RamXX/machinery/v2/internal/vital"
)

// Vocabulary is the fixed word list of section 23.5, in its order: a name
// matches a word when one of its words starts with it. It is the only place
// the words live.
var Vocabulary = []string{
	"access", "audit", "authentic", "authoriz", "balance", "encrypt", "erasure", "key", "ledger",
	"payment", "permission", "retention", "role", "secret", "signature", "tenant", "visib",
}

// Candidate is an id with the evidence of the first rule that matched it.
type Candidate struct {
	ID       string
	Evidence string
}

// Line renders a candidate as machinery assess lists it.
func (c Candidate) Line() string { return c.ID + "  " + c.Evidence }

// Candidates applies the rules of section 23.5 in their order and returns
// the candidates, sorted by id: ids that yield an obligation and that no
// area holds.
func Candidates(d *design.Design) []Candidate {
	evidence := map[string]string{}
	add := func(id, ev string) {
		if _, done := evidence[id]; done || !d.Known(id) {
			return
		}
		if tier, _ := d.Tier(id); tier != design.Routine {
			return
		}
		evidence[id] = ev
	}
	for _, fm := range d.FailureModes { // abuse
		if fm.Kind == "abuse" {
			add("fm:"+fm.ID, "failure mode of kind abuse")
		}
	}
	var entities []design.Entity
	var invariants []design.Invariant
	for _, m := range d.Models {
		entities = append(entities, m.Entities...)
		invariants = append(invariants, m.Invariants...)
		for _, e := range m.Entities {
			invariants = append(invariants, e.Invariants...)
		}
	}
	for _, e := range entities { // entity
		ev := ""
		if w := match(e.Name); w != "" {
			ev = fmt.Sprintf("entity %s matches %q", e.Name, w)
		} else if w := match(e.SubtypeOf); e.SubtypeOf != "" && w != "" {
			ev = fmt.Sprintf("entity %s matches %q through its supertype %s", e.Name, w, e.SubtypeOf)
		}
		if ev == "" {
			continue
		}
		for _, a := range e.Actions {
			add(design.ActID(e.Name, a.Name), ev)
		}
		for _, inv := range e.Invariants {
			add("inv:"+inv.ID, ev)
		}
	}
	for _, e := range entities { // action
		for _, a := range e.Actions {
			if w := match(a.Name); w != "" {
				add(design.ActID(e.Name, a.Name), fmt.Sprintf("action %s matches %q", a.Name, w))
			}
		}
	}
	for _, inv := range invariants { // invariant
		if w := match(inv.ID); w != "" {
			add("inv:"+inv.ID, fmt.Sprintf("invariant %s matches %q", inv.ID, w))
		}
	}
	for _, m := range d.Machines { // refusal
		refusals := m.RefusalEvents()
		for _, tr := range m.Table.Transitions {
			if r, ok := refusals[tr.Event]; ok && tr.Kind == "on" {
				add(tr.ID, fmt.Sprintf("refusal event %s refuses %s", tr.Event, r.Action))
			}
		}
		for _, ig := range m.Table.Ignores {
			if r, ok := refusals[ig.Event]; ok {
				add(ig.ID, fmt.Sprintf("refusal event %s refuses %s", ig.Event, r.Action))
			}
		}
	}
	for _, m := range d.Machines { // caller
		for _, tr := range m.Table.Transitions {
			for _, c := range tr.Requires { // sorted
				if !strings.HasPrefix(c, "system/") {
					add(tr.ID, "transition requires "+c)
					break
				}
			}
		}
	}
	cands := make([]Candidate, 0, len(evidence))
	for id, ev := range evidence {
		cands = append(cands, Candidate{ID: id, Evidence: ev})
	}
	sort.Slice(cands, func(i, j int) bool { return cands[i].ID < cands[j].ID })
	return cands
}

// match returns the first word of the vocabulary that a word of the name
// starts with, or "".
func match(name string) string {
	// Tier names treat digits as separators, even before lower-case letters.
	words := vital.Words(strings.Map(func(r rune) rune {
		if unicode.IsDigit(r) {
			return ' '
		}
		return r
	}, name))
	for _, w := range Vocabulary {
		for _, x := range words {
			if strings.HasPrefix(x, w) {
				return w
			}
		}
	}
	return ""
}

// shown is how many candidates a finding names.
const shown = 3

// remedy is the two ways to declare tiers, each spelled out to the smallest
// file that satisfies it (sections 16.9 and 17.2).
const remedy = `add design.risk: design/risk.yaml to machinery.yaml and write that file with version: 1 and the areas (docs/formats.md section 23), or with version: 1 and none: "<why no area is tiered>"`

// outcomeRemedy ends the not demonstrated line: it names both ways without
// pointing at machinery assess, which reads the last commit where check reads
// the work tree (section 16.9).
const outcomeRemedy = `set design.risk in machinery.yaml, and in that file declare the areas or none: "<why no area is tiered>" (docs/formats.md section 23)`

// list names the first candidates with their evidence, and how many more
// there are.
func list(cands []Candidate) string {
	var parts []string
	for i, c := range cands {
		if i == shown {
			break
		}
		parts = append(parts, c.ID+" ("+c.Evidence+")")
	}
	l := strings.Join(parts, ", ")
	if len(cands) > shown {
		l += fmt.Sprintf(" and %d more", len(cands)-shown)
	}
	return l
}

// Finding is the warn line of stage formal without a tier declaration
// (section 16.9): the count, the first candidates with their evidence and
// the two remedies.
func Finding(cands []Candidate) string {
	return fmt.Sprintf("no tier declared: %d tier candidate(s): %s; %s", len(cands), list(cands), remedy)
}

// Untiered is the warn line of stage risk for the candidates in no area of
// a risk file that lists an area (section 23, rule untiered).
func Untiered(riskFile string, cands []Candidate) string {
	return fmt.Sprintf("%s: %d tier candidate(s) in no area: %s; place each in an area, or leave it routine (machinery assess lists them)", riskFile, len(cands), list(cands))
}

// VocabularyLine is the line of the section tiers of assess that shows the
// vocabulary (section 18.3).
func VocabularyLine() string {
	return fmt.Sprintf("tier vocabulary: %s (%d words)", strings.Join(Vocabulary, ", "), len(Vocabulary))
}

// Reason is why stage formal is not demonstrated without a tier
// declaration (section 16.9).
func Reason(n int) string {
	return fmt.Sprintf("no tier declared and the design has %d tier candidate(s); %s", n, outcomeRemedy)
}

// NoCandidate is why the section tiers of assess is not applicable
// (section 18.3).
const NoCandidate = "no tier declared and no tier candidate"

// AdoptLine is the last line of machinery adopt --write in a project
// without design.risk (section 17.2).
func AdoptLine(n int) string {
	return fmt.Sprintf("tiers: no tier declared and machinery assess finds %d tier candidate(s); %s", n, remedy)
}
