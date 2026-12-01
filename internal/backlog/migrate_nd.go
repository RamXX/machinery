package backlog

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/RamXX/machinery/v2/internal/project"
)

type ndIssue struct {
	ID, Title, Status, Type, Assignee, Body                string
	CreatedBy, CreatedAt, UpdatedAt, ClosedAt, CloseReason string
	DeferUntil, Parent                                     string
	Priority                                               int
	Labels, Blocks, BlockedBy, Related                     []string
	Follows, LedTo, WasBlockedBy                           []string
}

type ndImportEdge struct {
	IssueID     string `json:"issue_id"`
	DependsOnID string `json:"depends_on_id"`
	Type        string `json:"type"`
}

type ndImportComment struct {
	Author    string `json:"author"`
	Text      string `json:"text"`
	CreatedAt string `json:"created_at"`
}

func readND(p *project.Project) ([]byte, []string, error) {
	const list = "nd list --all --json"
	exe := p.Cfg.Tools.ND
	cmd := exec.Command(exe, "list", "--all", "--json")
	cmd.Dir = p.Root
	out, err := cmd.Output()
	if err != nil {
		reason := strings.ReplaceAll(err.Error(), p.Root, ".")
		if filepath.IsAbs(exe) {
			reason = strings.ReplaceAll(reason, exe, filepath.Base(exe))
		}
		if _, exited := err.(*exec.ExitError); exited {
			reason = list + ": " + reason
		}
		return nil, nil, project.Errf("nd not runnable: %s: install nd, or export its issues and use --from file", migrationOneLine(reason))
	}
	var issues []*ndIssue
	if err := json.Unmarshal(out, &issues); err != nil {
		return nil, nil, fmt.Errorf("%s: unreadable issue array: %w", list, err)
	}
	if len(issues) == 0 {
		return nil, nil, fmt.Errorf("nd: no issues: create at least one issue or select the source vault")
	}

	// nd lists both ends of each blocking relationship. Only BlockedBy creates
	// a bd edge. Preserve a Blocks entry if its other end is missing.
	active := make(map[[2]string]bool)
	for _, issue := range issues {
		if issue != nil {
			for _, blocker := range issue.BlockedBy {
				active[[2]string{blocker, issue.ID}] = true
			}
		}
	}
	var rows bytes.Buffer
	var whole []string
	encode := json.NewEncoder(&rows)
	for _, issue := range issues {
		var row map[string]any
		if issue != nil {
			var kept bool
			row, kept = issue.importRow(active)
			if kept {
				whole = append(whole, issue.ID)
			}
		}
		if err := encode.Encode(row); err != nil {
			return nil, nil, err
		}
	}
	slices.Sort(whole)
	return rows.Bytes(), whole, nil
}

// ndUnsplitLabel marks an issue whose body was kept whole (section 15.12).
const ndUnsplitLabel = "migrated:unsplit"

// ndSections are the headings nd's writer emits as section delimiters, in its order.
var ndSections = [...]string{"Description", "Acceptance Criteria", "Design", "Notes", "History", "Links", "Comments"}

// importRow returns the bd import row of one nd issue and whether its body
// was kept whole in the description because it could not be split with certainty.
func (issue ndIssue) importRow(active map[[2]string]bool) (map[string]any, bool) {
	sections, split := splitNDBody(issue.Body)
	kept := !split && strings.TrimSpace(issue.Body) != ""
	labels := issue.Labels
	if kept && !slices.Contains(labels, ndUnsplitLabel) {
		labels = append(slices.Clone(labels), ndUnsplitLabel)
	}
	row := map[string]any{
		"id": issue.ID, "title": issue.Title, "status": issue.Status,
		"issue_type": issue.Type, "priority": issue.Priority, "labels": labels,
	}
	description := sections[0]
	if kept {
		description = issue.Body
	}
	for field, value := range map[string]string{
		"description": description, "acceptance_criteria": sections[1],
		"design": sections[2], "assignee": issue.Assignee, "created_by": issue.CreatedBy,
		"created_at": issue.CreatedAt, "updated_at": issue.UpdatedAt, "close_reason": issue.CloseReason,
	} {
		if value != "" {
			row[field] = value
		}
	}

	notes := sections[3]
	appendNotes := func(field, value string) {
		if value != "" {
			if notes != "" {
				notes += "\n\n"
			}
			notes += "## From nd: " + field + "\n" + value
		}
	}
	appendNotes("History", sections[4])
	appendNotes("Links", sections[5])
	appendNotes("Follows", strings.Join(issue.Follows, "\n"))
	appendNotes("LedTo", strings.Join(issue.LedTo, "\n"))
	appendNotes("WasBlockedBy", strings.Join(issue.WasBlockedBy, "\n"))
	var unmatched []string
	for _, id := range issue.Blocks {
		if !active[[2]string{issue.ID, id}] {
			unmatched = append(unmatched, id)
		}
	}
	appendNotes("Blocks", strings.Join(unmatched, "\n"))

	for _, field := range []struct{ nd, bd, value string }{
		{"ClosedAt", "closed_at", issue.ClosedAt},
		{"DeferUntil", "defer_until", issue.DeferUntil},
	} {
		if _, err := time.Parse(time.RFC3339, field.value); err == nil {
			row[field.bd] = field.value
		} else {
			appendNotes(field.nd, field.value)
		}
	}

	comments, unmapped := splitNDComments(sections[6])
	appendNotes("Comments", unmapped)
	if len(comments) != 0 {
		row["comments"] = comments
	}
	if notes != "" {
		row["notes"] = notes
	}

	var edges []ndImportEdge
	for _, id := range issue.BlockedBy {
		edges = append(edges, ndImportEdge{issue.ID, id, "blocks"})
	}
	if issue.Parent != "" {
		edges = append(edges, ndImportEdge{issue.ID, issue.Parent, "parent-child"})
	}
	for _, id := range issue.Related {
		edges = append(edges, ndImportEdge{issue.ID, id, "related"})
	}
	if len(edges) != 0 {
		row["dependencies"] = edges
	}
	return row, kept
}

// splitNDBody splits a body written to nd's template into the text of its seven
// sections, in the order of ndSections. nd stores the whole issue as one Markdown
// body and escapes nothing, so the split is certain only when the body has exactly
// one delimiter per section: lines that read "## <section>" outside any fenced code
// block, in nd's order, with nothing but blank lines before the first. Any other
// body, such as one with a user heading equal to a section heading outside a fence,
// has more than one reading: ok is false and the caller keeps the body whole.
func splitNDBody(body string) (sections [7]string, ok bool) {
	lines := strings.Split(body, "\n")
	fenced, open := ndFenced(lines)
	if open {
		return sections, false
	}
	var at []int
	for i, line := range lines {
		if fenced[i] {
			continue
		}
		heading, isHeading := strings.CutPrefix(strings.TrimSuffix(line, "\r"), "## ")
		if !isHeading {
			continue
		}
		if slices.Contains(ndSections[:], heading) {
			if len(at) == len(ndSections) || heading != ndSections[len(at)] {
				return sections, false
			}
			at = append(at, i)
		}
	}
	if len(at) != len(ndSections) || strings.TrimSpace(strings.Join(lines[:at[0]], "")) != "" {
		return sections, false
	}
	for i := range at {
		end := len(lines)
		if i+1 < len(at) {
			end = at[i+1]
		}
		sections[i] = ndSectionText(lines[at[i]+1 : end])
	}
	return sections, true
}

// ndFenced marks the lines inside fenced code blocks, fences included, and
// reports whether a fence is still open at the end. A fence opens with three or
// more backticks or tildes (a backtick fence has no backtick in its info string)
// and closes with a run of the same character at least as long, followed by
// nothing. Leading whitespace is ignored so that fences inside lists count.
// A heading-like line in a fence is text, never a delimiter.
func ndFenced(lines []string) (fenced []bool, open bool) {
	fenced = make([]bool, len(lines))
	var mark byte
	var size int
	for i, line := range lines {
		text := strings.TrimLeft(strings.TrimSuffix(line, "\r"), " \t")
		char, run := byte(0), 0
		if text != "" && (text[0] == '`' || text[0] == '~') {
			char = text[0]
			for run < len(text) && text[run] == char {
				run++
			}
		}
		switch {
		case size != 0:
			fenced[i] = true
			if char == mark && run >= size && strings.TrimSpace(text[run:]) == "" {
				size = 0
			}
		case run >= 3 && !(char == '`' && strings.ContainsRune(text[run:], '`')):
			fenced[i] = true
			mark, size = char, run
		}
	}
	return fenced, size != 0
}

func splitNDComments(body string) ([]ndImportComment, string) {
	lines := strings.Split(body, "\n")
	fenced, _ := ndFenced(lines)
	var comments []ndImportComment
	var unmapped []string
	seen := make(map[ndImportComment]bool)
	start := 0
	var current ndImportComment
	finish := func(end int) {
		if current.Author == "" {
			if text := ndSectionText(lines[:end]); text != "" {
				unmapped = append(unmapped, text)
			}
			return
		}
		current.Text = ndSectionText(lines[start+1 : end])
		if seen[current] {
			// bd merges comments with the same author, timestamp and text.
			unmapped = append(unmapped, ndSectionText(lines[start:end]))
			return
		}
		seen[current] = true
		comments = append(comments, current)
	}
	for i, line := range lines {
		heading, isHeading := strings.CutPrefix(line, "### ")
		stamp, author, hasAuthor := strings.Cut(heading, " ")
		if fenced[i] || !isHeading || !hasAuthor || strings.TrimSpace(author) == "" {
			continue
		}
		if _, err := time.Parse(time.RFC3339, stamp); err != nil {
			continue
		}
		finish(i)
		current = ndImportComment{Author: strings.TrimSuffix(author, "\r"), CreatedAt: stamp}
		start = i
	}
	finish(len(lines))
	return comments, strings.Join(unmapped, "\n\n")
}

func ndSectionText(lines []string) string {
	return strings.Trim(strings.Join(lines, "\n"), "\r\n")
}
