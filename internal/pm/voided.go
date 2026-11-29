package pm

import (
	"fmt"
	"sort"
	"strings"

	"github.com/RamXX/machinery/v2/internal/backlog"
	"github.com/RamXX/machinery/v2/internal/evidence"
	"github.com/RamXX/machinery/v2/internal/gitx"
	"github.com/RamXX/machinery/v2/internal/project"
)

// Voided is a closed story whose latest accept verdict is void at HEAD
// (section 14): the commit the verdict is for, its actor, and what section
// 10.1 finds first.
type Voided struct {
	ID, Commit, Actor, Why string
}

// Line is the line status --voided prints for the story (section 14).
func (v Voided) Line() string {
	return fmt.Sprintf("%s%s: accepted at %s by %s: %s", VoidedPrefix, v.ID, gitx.Short(v.Commit), v.Actor, v.Why)
}

// VoidedPrefix starts the backlog line of status and the finding of stage
// intake about closed stories whose acceptance is void (sections 14 and 15.7).
const VoidedPrefix = "closed, acceptance void at HEAD: "

// VoidedSummary is the count of the voided stories with the first three ids,
// sorted, then how many more: "<n> (<id>, <id>, <id> and <k> more)".
func VoidedSummary(vs []Voided) string {
	ids := make([]string, len(vs))
	for i, v := range vs {
		ids[i] = v.ID
	}
	sort.Strings(ids)
	shown := ids
	more := ""
	if len(ids) > 3 {
		shown, more = ids[:3], fmt.Sprintf(" and %d more", len(ids)-3)
	}
	return fmt.Sprintf("%d (%s%s)", len(ids), strings.Join(shown, ", "), more)
}

// VoidedStories judges the closed stories of the backlog at HEAD by the rule
// the story gate applies to an accept verdict (sections 10.1, 14 and 15.6):
// the latest machinery:verdict accept line of each, by its place in the
// story, is void when its commit is an ancestor of HEAD and a path changed
// since is not exempt. A story whose verdict is for a commit HEAD does not
// descend from is not judged. It returns the voided stories, sorted by id,
// and how many stories it judged. git runs twice whatever their number: one
// rev-list from HEAD, stopped once every commit was met, and one diff-tree
// --stdin of each commit against HEAD. Before the first commit it judges none.
func VoidedStories(p *project.Project, issues []backlog.Issue) ([]Voided, int, error) {
	head, err := gitx.HeadIfAny(p.Root)
	if err != nil || head == "" {
		return nil, 0, err
	}
	latest := map[string]backlog.Stamp{} // story id -> its latest accept verdict
	var commits []string
	for i := range issues {
		is := &issues[i]
		if is.Status != "closed" {
			continue
		}
		t := backlog.ParseTags(is)
		if t.Intake {
			continue
		}
		var last *backlog.Stamp
		for j, v := range t.Verdicts {
			if v.Verdict == "accept" && v.Commit != "" && (last == nil || v.Seq > last.Seq) {
				last = &t.Verdicts[j]
			}
		}
		if last != nil {
			latest[is.ID] = *last
			commits = append(commits, last.Commit)
		}
	}
	reached, err := gitx.Reachable(p.Root, head, commits)
	if err != nil {
		return nil, 0, err
	}
	var earlier []string // the distinct commits to compare with HEAD
	seen := map[string]bool{head: true}
	for _, c := range commits {
		if reached[c] && !seen[c] {
			seen[c] = true
			earlier = append(earlier, c)
		}
	}
	sort.Strings(earlier)
	diffs, err := gitx.DiffEach(p.Root, head, earlier)
	if err != nil {
		return nil, 0, err
	}
	why := map[string]string{}
	for _, c := range earlier {
		changes, ok := diffs[c]
		if !ok {
			return nil, 0, fmt.Errorf("git diff-tree: no comparison of %s with HEAD", gitx.Short(c))
		}
		why[c] = evidence.Voids(p, changes)
	}
	var res []Voided
	judged := 0
	for id, v := range latest {
		if !reached[v.Commit] {
			continue
		}
		judged++
		if w := why[v.Commit]; w != "" {
			res = append(res, Voided{ID: id, Commit: v.Commit, Actor: v.Actor, Why: w})
		}
	}
	sort.Slice(res, func(i, j int) bool { return res[i].ID < res[j].ID })
	return res, judged, nil
}
