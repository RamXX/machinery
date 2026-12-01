package backlog

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/RamXX/machinery/v2/internal/project"
)

// Migration describes a source backlog and how to import it.
type Migration struct {
	From, File, Source string
	Statuses           map[string]string
	Apply              bool
}

type migrationIssue struct {
	ID           string    `json:"id"`
	Title        string    `json:"title"`
	Status       string    `json:"status"`
	Type         string    `json:"_type"`
	UpdatedAt    time.Time `json:"updated_at"`
	Labels       []string  `json:"labels"`
	Dependencies []struct {
		IssueID     string `json:"issue_id"`
		DependsOnID string `json:"depends_on_id"`
	} `json:"dependencies"`
	fields map[string]json.RawMessage
	action string
}

type importedIssue struct {
	ID          string    `json:"id"`
	ExternalRef string    `json:"external_ref"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// Migrate validates the whole export and compares it with the destination before
// printing a preview or sending the changed rows to bd import.
func Migrate(p *project.Project, m Migration, w io.Writer) error {
	issues, whole, err := m.read(p)
	if err != nil {
		return err
	}
	c := &Client{p: p, exe: p.Cfg.Tools.BD}
	local, err := c.migrationDestination()
	if err != nil {
		prefix := "bd"
		if dash := strings.LastIndexByte(issues[0].ID, '-'); dash > 0 {
			prefix = issues[0].ID[:dash]
		}
		return project.Errf("bd not runnable: %s: run bd init --prefix %s first", c.migrationReason(err, "list"), migrationOneLine(prefix))
	}
	valid, err := c.migrationStatuses()
	if err != nil {
		return project.Errf("bd not runnable: %s", c.migrationReason(err, "statuses"))
	}
	if err := m.mapStatuses(issues, valid); err != nil {
		return err
	}
	var rows bytes.Buffer
	var creates, updates, edges int
	for i := range issues {
		issue := &issues[i]
		ref := m.Source + ":" + issue.ID
		edges += len(issue.Dependencies)
		saved, exists := local[issue.ID]
		switch {
		case !exists:
			issue.action = "create"
			creates++
		case saved.ExternalRef != ref:
			return fmt.Errorf("%s is already an issue of bd that did not come from %s", migrationOneLine(issue.ID), m.Source)
		case issue.UpdatedAt.Truncate(time.Second).After(saved.UpdatedAt.Truncate(time.Second)):
			issue.action = "update"
			updates++
		default:
			issue.action = "unchanged"
		}
		if m.Apply && issue.action != "unchanged" {
			if err := issue.encode(&rows, m.Source, ref); err != nil {
				return err
			}
		}
	}
	if rows.Len() != 0 {
		if _, err := c.runInput(&rows, "import", "-"); err != nil {
			return fmt.Errorf("bd import: %s", c.migrationReason(err, "import"))
		}
	}
	fmt.Fprintf(w, "backlog migrate: %d issue(s) from %s: %d to create, %d to update, %d unchanged; %d dependency edge(s)\n",
		len(issues), m.Source, creates, updates, len(issues)-creates-updates, edges)
	for _, issue := range issues {
		fmt.Fprintf(w, "  %s %s  %s  %s\n", issue.action, migrationOneLine(issue.ID), issue.Status, migrationOneLine(issue.Title))
	}
	if len(whole) != 0 {
		for i, id := range whole {
			whole[i] = migrationOneLine(id)
		}
		fmt.Fprintf(w, "%d issue(s) kept whole: %s: their text could not be split into fields with certainty\n", len(whole), strings.Join(whole, ", "))
	}
	if m.Apply {
		fmt.Fprintf(w, "the %s backlog is unchanged: both trackers now hold these issues; retire one\n", m.Source)
	} else {
		fmt.Fprintln(w, "dry run: nothing written; add --apply")
	}
	return nil
}

func (m Migration) read(p *project.Project) ([]migrationIssue, []string, error) {
	if m.From == "nd" {
		data, whole, err := readND(p)
		if err != nil {
			return nil, nil, err
		}
		issues, err := m.readRows("nd", data)
		return issues, whole, err
	}
	root := p.Root
	path := m.File
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	name, err := filepath.Rel(root, path)
	if err != nil {
		name = filepath.Base(path)
	}
	name = migrationOneLine(filepath.ToSlash(name))
	data, err := os.ReadFile(path)
	if err != nil {
		var pathErr *os.PathError
		if errors.As(err, &pathErr) {
			err = pathErr.Err
		}
		return nil, nil, fmt.Errorf("%s: cannot read the export: %v", name, err)
	}
	issues, err := m.readRows(name, data)
	return issues, nil, err
}

func (m Migration) readRows(name string, data []byte) ([]migrationIssue, error) {
	var issues []migrationIssue
	seen := map[string]int{}
	for i, line := range bytes.Split(data, []byte{'\n'}) {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		issue, err := parseMigrationIssue(line, m.Source)
		if err != nil {
			return nil, fmt.Errorf("%s:%d: %w", name, i+1, err)
		}
		if first, ok := seen[issue.ID]; ok {
			return nil, fmt.Errorf("%s:%d: duplicate id %s; first seen at %s:%d", name, i+1, migrationOneLine(issue.ID), name, first)
		}
		seen[issue.ID] = i + 1
		issues = append(issues, issue)
	}
	if len(issues) == 0 {
		return nil, fmt.Errorf("%s: no issues: export at least one issue", name)
	}
	slices.SortFunc(issues, func(a, b migrationIssue) int { return strings.Compare(a.ID, b.ID) })
	for _, issue := range issues {
		for _, dep := range issue.Dependencies {
			if _, ok := seen[dep.DependsOnID]; !ok {
				return nil, fmt.Errorf("%s depends on %s: export every issue, closed ones too, or remove the edge", migrationOneLine(issue.ID), migrationOneLine(dep.DependsOnID))
			}
		}
	}
	return issues, nil
}

func parseMigrationIssue(line []byte, source string) (migrationIssue, error) {
	var issue migrationIssue
	if err := json.Unmarshal(line, &issue.fields); err != nil {
		return issue, fmt.Errorf("not a bd issue object: %w", err)
	}
	if issue.fields == nil {
		return issue, fmt.Errorf("not a bd issue object: expected an object")
	}
	if err := json.Unmarshal(line, &issue); err != nil {
		return issue, fmt.Errorf("not a bd issue object: %w", err)
	}
	if issue.Type != "" && issue.Type != "issue" {
		return issue, fmt.Errorf("not a bd issue object: _type is %q", issue.Type)
	}
	switch {
	case strings.TrimSpace(issue.ID) == "":
		return issue, fmt.Errorf("no id: every issue keeps the id it had in %s", source)
	case strings.TrimSpace(issue.Title) == "":
		return issue, fmt.Errorf("no title: include it in the export")
	case strings.TrimSpace(issue.Status) == "":
		return issue, fmt.Errorf("no status: include it in the export")
	}
	for _, dep := range issue.Dependencies {
		if dep.IssueID != issue.ID {
			id := migrationOneLine(dep.IssueID)
			return issue, fmt.Errorf("dependency on %s has issue_id %s; put the edge in the row for %s", migrationOneLine(dep.DependsOnID), id, id)
		}
	}
	return issue, nil
}

func (m Migration) mapStatuses(issues []migrationIssue, valid map[string]bool) error {
	var badTarget string
	for _, target := range m.Statuses {
		if !valid[target] && (badTarget == "" || target < badTarget) {
			badTarget = target
		}
	}
	if badTarget != "" {
		return fmt.Errorf("--status target %q is not a bd status", badTarget)
	}
	var unknown string
	for i := range issues {
		issue := &issues[i]
		if mapped, ok := m.Statuses[issue.Status]; ok {
			issue.Status = mapped
		}
		if !valid[issue.Status] && (unknown == "" || issue.Status < unknown) {
			unknown = issue.Status
		}
	}
	if unknown == "" {
		return nil
	}
	var first string
	var count int
	for _, issue := range issues {
		if issue.Status == unknown {
			if count == 0 {
				first = issue.ID
			}
			count++
		}
	}
	return fmt.Errorf("status %q of %d issue(s) (%s) has no bd status: add --status %s=<bd status>", unknown, count, migrationOneLine(first), migrationOneLine(unknown))
}

func (issue *migrationIssue) encode(w io.Writer, source, ref string) error {
	label := "migrated:" + source
	if !slices.Contains(issue.Labels, label) {
		issue.Labels = append(issue.Labels, label)
	}
	for key, value := range map[string]any{
		"status": issue.Status, "external_ref": ref, "source_system": source, "labels": issue.Labels,
	} {
		issue.fields[key], _ = json.Marshal(value) // strings and string slices always marshal
	}
	return json.NewEncoder(w).Encode(issue.fields)
}

func (c *Client) migrationDestination() (map[string]importedIssue, error) {
	out, err := c.run("list", "--readonly", "--all", "--limit", "0", "--include-ephemeral", "--include-gates", "--json")
	if err != nil {
		return nil, err
	}
	var issues []importedIssue
	if err := json.Unmarshal(out, &issues); err != nil {
		return nil, fmt.Errorf("unreadable bd list JSON: %w", err)
	}
	local := make(map[string]importedIssue, len(issues))
	for _, issue := range issues {
		local[issue.ID] = issue
	}
	return local, nil
}

func (c *Client) migrationStatuses() (map[string]bool, error) {
	out, err := c.run("statuses", "--readonly", "--json")
	if err != nil {
		return nil, err
	}
	type status struct {
		Name string `json:"name"`
	}
	var result struct {
		BuiltIn []status `json:"built_in_statuses"`
		Custom  []status `json:"custom_statuses"`
	}
	if err := json.Unmarshal(out, &result); err != nil {
		return nil, fmt.Errorf("unreadable bd statuses JSON: %w", err)
	}
	valid := map[string]bool{}
	for _, s := range append(result.BuiltIn, result.Custom...) {
		valid[s.Name] = true
	}
	return valid, nil
}

func (c *Client) migrationReason(err error, command string) string {
	reason := strings.TrimPrefix(err.Error(), "bd "+command+": ")
	reason = strings.TrimPrefix(reason, "Error: ")
	reason = strings.ReplaceAll(reason, c.p.Root+string(filepath.Separator), "")
	if filepath.IsAbs(c.exe) {
		reason = strings.ReplaceAll(reason, c.exe, filepath.Base(c.exe))
	}
	return reason
}

var migrationLineBreaks = strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ")

func migrationOneLine(s string) string { return migrationLineBreaks.Replace(s) }
