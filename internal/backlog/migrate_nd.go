package backlog

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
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

func readND(p *project.Project) ([]byte, error) {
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
		return nil, project.Errf("nd not runnable: %s: install nd, or export its issues and use --from file", migrationOneLine(reason))
	}
	var issues []*ndIssue
	if err := json.Unmarshal(out, &issues); err != nil {
		return nil, fmt.Errorf("%s: unreadable issue array: %w", list, err)
	}
	if len(issues) == 0 {
		return nil, fmt.Errorf("nd: no issues: create at least one issue or select the source vault")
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
	encode := json.NewEncoder(&rows)
	for _, issue := range issues {
		var row map[string]any
		if issue != nil {
			row = issue.importRow(active)
		}
		if err := encode.Encode(row); err != nil {
			return nil, err
		}
	}
	return rows.Bytes(), nil
}

func (issue ndIssue) importRow(active map[[2]string]bool) map[string]any {
	sections, preamble := splitNDBody(issue.Body)
	row := map[string]any{
		"id": issue.ID, "title": issue.Title, "status": issue.Status,
		"issue_type": issue.Type, "priority": issue.Priority, "labels": issue.Labels,
	}
	for field, value := range map[string]string{
		"description": sections["Description"], "acceptance_criteria": sections["Acceptance Criteria"],
		"design": sections["Design"], "assignee": issue.Assignee, "created_by": issue.CreatedBy,
		"created_at": issue.CreatedAt, "updated_at": issue.UpdatedAt, "close_reason": issue.CloseReason,
	} {
		if value != "" {
			row[field] = value
		}
	}

	notes := sections["Notes"]
	appendNotes := func(field, value string) {
		if value != "" {
			if notes != "" {
				notes += "\n\n"
			}
			notes += "## From nd: " + field + "\n" + value
		}
	}
	appendNotes("Body", preamble)
	appendNotes("History", sections["History"])
	appendNotes("Links", sections["Links"])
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

	comments, unmapped := splitNDComments(sections["Comments"])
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
	return row
}

func splitNDBody(body string) (sections map[string]string, preamble string) {
	headings := [...]string{"Description", "Acceptance Criteria", "Design", "Notes", "History", "Links", "Comments"}
	lines := strings.Split(body, "\n")
	isHeading := func(line int, heading string) bool {
		return strings.TrimSuffix(lines[line], "\r") == "## "+heading
	}
	start := 0
	for start < len(lines) && !isHeading(start, headings[0]) {
		start++
	}
	if start == len(lines) {
		return nil, body
	}
	// Find the end of the generated template before looking back for its
	// individual headings. This keeps headings in comments inside Comments.
	commentsAt := -1
	next := 1
	for i := start + 1; i < len(lines); i++ {
		if isHeading(i, headings[next]) {
			next++
			if next == len(headings) {
				commentsAt = i
				break
			}
		}
	}
	sections = make(map[string]string)
	end := len(lines)
	if commentsAt >= 0 {
		sections["Comments"] = ndSectionText(lines[commentsAt+1:])
		end = commentsAt
	}
	// Read the ordered trailer backwards. The earliest Description is the
	// opening heading. Copies of trailer headings in Description precede the
	// real trailer, so they stay in the description text.
	for i := len(headings) - 1; i > 0; i-- {
		heading := headings[i]
		if heading == "Comments" && commentsAt >= 0 {
			continue
		}
		for line := end - 1; line > start; line-- {
			if isHeading(line, heading) {
				sections[heading] = ndSectionText(lines[line+1 : end])
				end = line
				break
			}
		}
	}
	sections["Description"] = ndSectionText(lines[start+1 : end])
	return sections, ndSectionText(lines[:start])
}

func splitNDComments(body string) ([]ndImportComment, string) {
	lines := strings.Split(body, "\n")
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
		if !isHeading || !hasAuthor || strings.TrimSpace(author) == "" {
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
