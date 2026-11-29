package pm

import (
	"fmt"
	"sort"
	"strings"

	"github.com/RamXX/machinery/v2/internal/backlog"
	"github.com/RamXX/machinery/v2/internal/design"
	"github.com/RamXX/machinery/v2/internal/evidence"
	"github.com/RamXX/machinery/v2/internal/gitx"
)

// The lines of status and the findings of stage intake about closed stories
// (sections 14 and 15.7).
const (
	VoidedPrefix     = "closed, acceptance void at HEAD: "
	UnacceptedPrefix = "closed without acceptance: "
)

// Voided is a closed story whose accept verdicts do not count at HEAD
// (section 14): its latest accept verdict, named as the gate names it, and
// the gate's reason.
type Voided struct {
	ID, Commit, Actor, Why string
}

// Line is the line status --voided prints for the story (section 14).
func (v Voided) Line() string {
	return fmt.Sprintf("%s%s: accepted at %s by %s: %s", VoidedPrefix, v.ID, v.Commit, v.Actor, v.Why)
}

// Unaccepted is a closed story whose tier asks for a verifier and that has no
// accept verdict (section 14).
type Unaccepted struct {
	ID, Tier string
}

// Line is the line status --voided prints for the story (section 14).
func (u Unaccepted) Line() string {
	return fmt.Sprintf("%s%s: %s, no accept verdict", UnacceptedPrefix, u.ID, u.Tier)
}

// Closed is what status and stage intake find of the closed stories at HEAD
// (section 14), each list sorted by id, and how many stories were judged.
type Closed struct {
	Voided     []Voided
	Unaccepted []Unaccepted
	Judged     int
}

// Summary is the count of the stories with the first three ids, sorted, then
// how many more: "<n> (<id>, <id>, <id> and <k> more)".
func Summary(ids []string) string {
	ids = append([]string(nil), ids...)
	sort.Strings(ids)
	shown := ids
	more := ""
	if len(ids) > 3 {
		shown, more = ids[:3], fmt.Sprintf(" and %d more", len(ids)-3)
	}
	return fmt.Sprintf("%d (%s%s)", len(ids), strings.Join(shown, ", "), more)
}

// VoidedIDs and UnacceptedIDs are the ids of each list.
func (c Closed) VoidedIDs() []string {
	var ids []string
	for _, v := range c.Voided {
		ids = append(ids, v.ID)
	}
	return ids
}

func (c Closed) UnacceptedIDs() []string {
	var ids []string
	for _, u := range c.Unaccepted {
		ids = append(ids, u.ID)
	}
	return ids
}

// JudgeClosed judges the closed stories of the backlog at HEAD by the rule
// the story gate applies to their proof, prediction and verdict lines
// (sections 14 and 15.6): only those whose acceptance the gate judges, a
// story that is no intake item and no design story, whose tier asks for a
// verifier, with ids of its own or a capstone. A story none of whose verdicts
// counts and whose latest accept verdict resolves to a commit HEAD does not
// descend from is not judged. The commits of every line are resolved and
// compared at once (evidence.ReachAll), so git runs at most three times
// besides reading HEAD, whatever the number of stories. Before the first
// commit it judges none.
func JudgeClosed(d *design.Design, issues []backlog.Issue) (Closed, error) {
	var res Closed
	head, err := gitx.HeadIfAny(d.P.Root)
	if err != nil || head == "" {
		return res, err
	}
	type story struct {
		id, tier string
		tags     backlog.Tags
	}
	var stories []story
	var commits []string
	for i := range issues {
		is := &issues[i]
		if is.Status != "closed" {
			continue
		}
		t := backlog.ParseTags(is)
		if t.Intake || t.IntakeDesign {
			continue
		}
		ids := t.IDs
		if t.Capstone {
			ids = CapstoneIDs(is, issues)
		} else if len(ids) == 0 {
			continue // the gate judges no acceptance of a story without ids
		}
		tier, _ := StoryTier(d, is, ids)
		if tier == design.Routine {
			continue
		}
		stories = append(stories, story{is.ID, tier, t})
		commits = append(commits, LineCommits(t)...)
	}
	if len(stories) == 0 {
		return res, nil
	}
	reach, err := evidence.ReachAll(d.P, head, commits)
	if err != nil {
		return res, err
	}
	short := gitx.Short(head)
	for _, st := range stories {
		l := judgeLines(st.tags, reach)
		switch {
		case l.accepted != nil:
			res.Judged++
		case l.latest == nil:
			res.Judged++
			res.Unaccepted = append(res.Unaccepted, Unaccepted{ID: st.id, Tier: st.tier})
		case len(l.counted) == 0 && reach[l.latest.Commit].Outside:
			// no verdict counts and no commit of the history of HEAD voided it: not judged
		default:
			res.Judged++
			r := reach[l.latest.Commit]
			v := Voided{ID: st.id, Commit: r.Name(l.latest.Commit), Actor: l.latest.Actor}
			switch {
			case len(l.counted) > 0: // another verdict counts: named as the gate names it
				v.Why = fmt.Sprintf("verdict %s by %s at %s", l.counted[0].Verdict, l.counted[0].Actor, short)
			case !r.Valid:
				v.Why = r.Why
			default:
				v.Why = notCounted(*l.latest, l)
			}
			res.Voided = append(res.Voided, v)
		}
	}
	sort.Slice(res.Voided, func(i, j int) bool { return res.Voided[i].ID < res.Voided[j].ID })
	sort.Slice(res.Unaccepted, func(i, j int) bool { return res.Unaccepted[i].ID < res.Unaccepted[j].ID })
	return res, nil
}
