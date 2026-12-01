// Package gitx runs every git command machinery runs, through one function
// (git): plumbing where git has it, git status only as --porcelain=v2 -z,
// and the settings docs/formats.md section 10.1 lists ("How machinery reads
// git") fixed on the command line; core.fileMode is honoured.
package gitx

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// neutral comes before the arguments of every git command. Optional locks
// are off, so a read never rewrites the index, and these settings are fixed.
// The configuration is otherwise kept: safe.directory (a repository another
// user owns), user.name, worktrees, the ignore rules, line-ending conversion
// and filters work as they do for git, and so does core.fileMode, which hides
// a change of only a file's mode in the work tree where it is false. Fixing
// it to true would make every file dirty on a filesystem without executable
// bits.
var neutral = []string{
	"--no-optional-locks",
	"-c", "core.quotepath=off",
	"-c", "core.fsmonitor=false",
	"-c", "diff.ignoreSubmodules=none",
	"-c", "diff.renames=false",
	"-c", "status.renames=false",
	"-c", "color.ui=never",
	"-c", "submodule.recurse=false",
}

// compared are the flags of every comparison of trees, the index and the
// work tree: a submodule is compared by its pointer whatever
// submodule.<name>.ignore or diff.ignoreSubmodules say, and no rename or copy
// is detected, so a renamed file is its old path deleted and its new path
// added, both read, whatever threshold or setting there is.
var compared = []string{"--ignore-submodules=none", "--no-renames"}

// diffFlags are the flags of every diff-tree and diff-index: raw,
// NUL-separated, recursive, paths relative to the directory it runs in, and
// no external diff, text conversion or color.
var diffFlags = append([]string{"-r", "-z", "--raw", "--relative", "--no-ext-diff", "--no-textconv", "--no-color"}, compared...)

// Error is a git command that failed: its arguments, the directory it ran
// in, its exit code (-1 when it did not start) and what it said.
type Error struct {
	Args []string
	Dir  string
	Code int
	Msg  string
}

// repair is what to do when a git command fails in the repository.
const repair = "the repository may be shallow or damaged: run git fsck there, and git fetch --unshallow if it is a shallow clone"

// Error is one line: the command with its arguments, the directory, what git
// said and what to do (section 10.1).
func (e *Error) Error() string {
	if e.Code == -1 {
		return fmt.Sprintf("%s could not start in %s: %s", e.command(), e.dir(), e.said())
	}
	return fmt.Sprintf("%s failed in %s: %s; %s", e.command(), e.dir(), e.said(), repair)
}

// command is the git command as it can be typed again: its arguments, each
// quoted when it is empty or holds a space, a quote or a control character.
func (e *Error) command() string {
	words := []string{"git"}
	for _, a := range e.Args {
		if a == "" || strings.ContainsFunc(a, func(r rune) bool { return r <= ' ' || r == '"' || r == '\'' || r == '\\' || r == 0x7f }) {
			a = strconv.Quote(a)
		}
		words = append(words, a)
	}
	return strings.Join(words, " ")
}

// Brief names the command and how it ended, without the directory or what
// git said, either of which may hold an absolute path.
func (e *Error) Brief() string {
	if e.Code == -1 {
		return e.command() + " could not start"
	}
	return fmt.Sprintf("%s exited %d", e.command(), e.Code)
}

func (e *Error) dir() string {
	if e.Dir == "" {
		return "."
	}
	return e.Dir
}

// said is what git said, its lines joined.
func (e *Error) said() string {
	if l := lines(e.Msg); len(l) > 0 {
		return strings.Join(l, "; ")
	}
	return fmt.Sprintf("exit %d", e.Code)
}

// isNo reports whether err is the exit code 1 by which a yes-or-no query
// (merge-base --is-ancestor, check-ignore, symbolic-ref --quiet,
// rev-parse --verify --quiet, config --get) says no.
func isNo(err error) bool {
	var e *Error
	return errors.As(err, &e) && e.Code == 1
}

// options of one git command: the environment (nil keeps machinery's),
// what it reads on stdin, and where its output goes (nil: returned).
type options struct {
	env    []string
	stdin  io.Reader
	stdout io.Writer
}

// command is one git command in dir with the neutral settings and git's
// messages in the C locale; env nil keeps machinery's environment.
func command(dir string, env []string, args []string) *exec.Cmd {
	cmd := exec.Command("git", append(append([]string{}, neutral...), args...)...)
	cmd.Dir = dir
	if env == nil {
		env = os.Environ()
	}
	cmd.Env = append(append([]string{}, env...), "LC_ALL=C")
	return cmd
}

// failure is the *Error of a git command that ran and failed, or could not
// start.
func failure(dir string, args []string, err error, stderr string) *Error {
	e := &Error{Args: args, Dir: dir, Code: -1, Msg: strings.TrimSpace(stderr)}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		e.Code = exit.ExitCode()
	}
	if e.Msg == "" {
		e.Msg = err.Error()
	}
	return e
}

// git runs one git command in dir with the neutral settings and git's
// messages in the C locale, and returns its output. A command that fails
// returns an *Error with what git said. Every git command machinery runs goes
// through it.
func git(dir string, o options, args ...string) ([]byte, error) {
	cmd := command(dir, o.env, args)
	cmd.Stdin = o.stdin
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	if o.stdout != nil {
		cmd.Stdout = o.stdout
	}
	cmd.Stderr = &errb
	if err := cmd.Run(); err != nil {
		return out.Bytes(), failure(dir, args, err, errb.String())
	}
	return out.Bytes(), nil
}

// run runs a git query in root and returns its output.
func run(root string, args ...string) (string, error) {
	out, err := git(root, options{}, args...)
	return string(out), err
}

// revs refuses a revision that git would read as an option.
func revs(names ...string) error {
	for _, n := range names {
		if n == "" || strings.HasPrefix(n, "-") {
			return fmt.Errorf("%q is not a git revision", n)
		}
	}
	return nil
}

// fields splits NUL-separated output into its entries; the empty entry after
// the last NUL is dropped.
func fields(out string) []string {
	entries := strings.Split(out, "\x00")
	if n := len(entries); n > 0 && entries[n-1] == "" {
		entries = entries[:n-1]
	}
	return entries
}

// Head returns the full sha of HEAD.
func Head(root string) (string, error) {
	out, err := run(root, "rev-parse", "HEAD")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

// Short returns the first 7 characters of a sha.
func Short(sha string) string {
	if len(sha) > 7 {
		return sha[:7]
	}
	return sha
}

// Commit returns the full sha of the commit a ref names. ok is false when it
// names none: no such ref or object, or one that is no commit.
func Commit(root, ref string) (sha string, ok bool, err error) {
	if revs(ref) != nil {
		return "", false, nil
	}
	out, err := run(root, "rev-parse", "--verify", "--quiet", ref+"^{commit}")
	if isNo(err) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return strings.TrimSpace(out), true, nil
}

// Resolve returns the full sha of the commit a ref names, an error when it
// names none.
func Resolve(root, ref string) (string, error) {
	sha, ok, err := Commit(root, ref)
	if err == nil && !ok {
		err = fmt.Errorf("%s names no commit", ref)
	}
	return sha, err
}

// Exists reports whether a commit exists.
func Exists(root, sha string) (bool, error) {
	_, ok, err := Commit(root, sha)
	return ok, err
}

// HeadIfAny returns the full sha of HEAD, or "" when root is outside a git
// work tree or its branch has no commit yet. Any other failure is an error.
func HeadIfAny(root string) (string, error) {
	repo, err := IsRepo(root)
	if err != nil || !repo {
		return "", err
	}
	sha, _, err := Commit(root, "HEAD")
	return sha, err
}

// Branch returns the current branch name, or "" when HEAD is detached.
func Branch(root string) (string, error) {
	out, err := run(root, "symbolic-ref", "--quiet", "--short", "HEAD")
	if isNo(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

// statusEntry is one entry of git status --porcelain=v2: its kind ('1'
// ordinary, '2' rename or copy, 'u' unmerged, '?' untracked) and its paths,
// relative to the top of the work tree.
type statusEntry struct {
	kind  byte
	paths []string
}

// statusFields is how many fields come before the path in an entry of git
// status --porcelain=v2, by its first character: 8 of an ordinary entry, 9 of
// a rename or a copy (whose original path is the next entry), 10 of an
// unmerged one, 1 of an untracked file. With --no-renames git writes no
// rename or copy entry; one is read all the same.
var statusFields = map[byte]int{'1': 8, '2': 9, 'u': 10, '?': 1}

// status runs git status below root: every change of the index and the work
// tree, untracked files one by one, ignored files left out, submodules
// compared, no rename detected. An entry machinery cannot read is an error.
func status(root string) ([]statusEntry, error) {
	out, err := run(root, append(append([]string{"status", "--porcelain=v2", "-z", "--untracked-files=all", "--ignored=no"}, compared...), "--", ".")...)
	if err != nil {
		return nil, err
	}
	var res []statusEntry
	entries := fields(out)
	for i := 0; i < len(entries); i++ {
		e := entries[i]
		if strings.HasPrefix(e, "# ") {
			continue // a header
		}
		n, known := statusFields[firstByte(e)]
		parts := strings.SplitN(e, " ", n+1)
		if !known || len(parts) != n+1 || parts[n] == "" {
			return nil, fmt.Errorf("git status: an entry machinery cannot read: %q", e)
		}
		se := statusEntry{kind: e[0], paths: []string{parts[n]}}
		if se.kind == '2' {
			if i++; i >= len(entries) {
				return nil, fmt.Errorf("git status: %q has no original path", e)
			}
			se.paths = append(se.paths, entries[i])
		}
		res = append(res, se)
	}
	return res, nil
}

func firstByte(s string) byte {
	if s == "" {
		return 0
	}
	return s[0]
}

// StatusPaths returns, sorted and each once, the paths git status reports,
// relative to root: both paths of a rename, a submodule whose checkout or
// files changed, untracked files one by one. Paths outside root are left out.
func StatusPaths(root string) ([]string, error) {
	entries, err := status(root)
	if err != nil {
		return nil, err
	}
	prefix, err := showPrefix(root)
	if err != nil {
		return nil, err
	}
	set := map[string]bool{}
	for _, e := range entries {
		for _, p := range e.paths { // porcelain paths are relative to the top of the work tree
			if rel, ok := strings.CutPrefix(p, prefix); ok && rel != "" {
				set[rel] = true
			}
		}
	}
	return sorted(set), nil
}

// StatusCounts counts, below root, the entries of git status for tracked
// files (changed, added, deleted, unmerged: a rename is its two paths) and
// the untracked files that are not ignored. Optional locks are off, so git
// does not refresh the index: nothing in the repository is written.
func StatusCounts(root string) (changed, untracked int, err error) {
	entries, err := status(root)
	if err != nil {
		return 0, 0, err
	}
	for _, e := range entries {
		if e.kind == '?' {
			untracked++
		} else {
			changed += len(e.paths)
		}
	}
	return changed, untracked, nil
}

// Prefix returns the path of root below the top of its work tree, with a
// trailing slash, or "" at the top.
func Prefix(root string) (string, error) { return showPrefix(root) }

func showPrefix(root string) (string, error) {
	out, err := run(root, "rev-parse", "--show-prefix")
	return strings.TrimSpace(out), err
}

// Change is a project-relative path that differs between two trees, and
// whether it is a submodule pointer (a gitlink) on either side.
type Change struct {
	Path    string
	Gitlink bool
}

// GitlinkMode is the mode git records for a submodule pointer.
const GitlinkMode = "160000"

// diffRaw runs diff-tree or diff-index below root and returns every path it
// names, with whether it is a submodule pointer on either side.
func diffRaw(root, command string, args ...string) ([]Change, error) {
	full := append(append(append([]string{command}, diffFlags...), args...), "--", ".")
	out, err := run(root, full...)
	if err != nil {
		return nil, err
	}
	return parseRaw(command, fields(out))
}

// parseRaw reads the raw entries of a comparison, each its metadata and its
// path or paths, into the paths it names.
func parseRaw(command string, entries []string) ([]Change, error) {
	var res []Change
	for i := 0; i < len(entries); i++ {
		meta := entries[i]
		// :<src mode> <dst mode> <src sha> <dst sha> <status>
		f := strings.Fields(strings.TrimPrefix(meta, ":"))
		if !strings.HasPrefix(meta, ":") || len(f) < 5 {
			return nil, fmt.Errorf("git %s: an entry machinery cannot read: %q", command, meta)
		}
		link := f[0] == GitlinkMode || f[1] == GitlinkMode
		n := 1
		if s := f[4][0]; s == 'R' || s == 'C' {
			n = 2
		}
		for ; n > 0; n-- {
			if i++; i >= len(entries) || entries[i] == "" {
				return nil, fmt.Errorf("git %s: %q has no path", command, meta)
			}
			res = append(res, Change{Path: entries[i], Gitlink: link})
		}
	}
	return res, nil
}

// Entry is one commit of a walk: its parents and, for a commit with at most
// one parent, the project-relative paths it changed against that parent (or
// against the empty tree for a root). Merged is true for a commit with
// several parents, whose comparisons the walk does not make: DiffChanges
// makes each.
type Entry struct {
	Commit  string
	Parents []string
	Changes []Change
	Merged  bool
}

// Walk streams the commits head reaches, in the order of rev-list, each with
// its parents and, unless it is a merge, what it changed below root: one
// rev-list piped into one diff-tree --stdin, with the flags of every
// comparison. visit returns true to stop; the walk then ends without error
// and both commands are stopped. A command that fails before visit stops is
// an error, also after entries were visited.
func Walk(root, head string, visit func(Entry) (bool, error)) error {
	if err := revs(head); err != nil {
		return err
	}
	listArgs := []string{"rev-list", head}
	diffArgs := append(append([]string{"diff-tree", "--stdin", "--root", "--always", "--format=%x01%H%x02%P"}, diffFlags...), "--", ".")
	list, diff := command(root, nil, listArgs), command(root, nil, diffArgs)
	var listErr, diffErr bytes.Buffer
	list.Stderr, diff.Stderr = &listErr, &diffErr
	pipe, err := list.StdoutPipe()
	if err != nil {
		return err
	}
	diff.Stdin = pipe
	out, err := diff.StdoutPipe()
	if err != nil {
		return err
	}
	if err := list.Start(); err != nil {
		return failure(root, listArgs, err, "")
	}
	if err := diff.Start(); err != nil {
		list.Process.Kill()
		list.Wait()
		return failure(root, diffArgs, err, "")
	}
	stop := func() {
		diff.Process.Kill()
		list.Process.Kill()
		diff.Wait()
		list.Wait()
	}
	r := bufio.NewReader(out)
	var cur *Entry
	var raw []string
	first := false // the first entry after a header starts with a newline
	finish := func() (bool, error) {
		if cur == nil {
			return false, nil
		}
		e := *cur
		if !e.Merged {
			changes, err := parseRaw("diff-tree", raw)
			if err != nil {
				return true, err
			}
			e.Changes = changes
		}
		cur, raw = nil, nil
		return visit(e)
	}
	for {
		tok, rerr := r.ReadString(0)
		if rerr != nil && rerr != io.EOF {
			stop()
			return rerr
		}
		if rerr == io.EOF {
			if tok != "" {
				stop()
				return fmt.Errorf("git diff-tree: output machinery cannot read: %q", tok)
			}
			break
		}
		tok = strings.TrimSuffix(tok, "\x00")
		if first {
			tok, first = strings.TrimPrefix(tok, "\n"), false
		}
		if strings.HasPrefix(tok, "\x01") {
			done, err := finish()
			if err != nil || done {
				stop()
				return err
			}
			h, p, ok := strings.Cut(strings.TrimPrefix(tok, "\x01"), "\x02")
			if !ok {
				stop()
				return fmt.Errorf("git diff-tree: a header machinery cannot read: %q", tok)
			}
			parents := strings.Fields(p)
			cur = &Entry{Commit: h, Parents: parents, Merged: len(parents) > 1}
			first = true
			continue
		}
		if cur == nil {
			stop()
			return fmt.Errorf("git diff-tree: an entry before any commit: %q", tok)
		}
		raw = append(raw, tok)
	}
	// the whole stream was read: a command that failed is an error before
	// the last entry counts
	if err := diff.Wait(); err != nil {
		list.Wait()
		return failure(root, diffArgs, err, diffErr.String())
	}
	if err := list.Wait(); err != nil {
		return failure(root, listArgs, err, listErr.String())
	}
	_, err = finish()
	return err
}

// DiffChanges lists the project-relative paths that differ between two
// commits: both paths of a rename, the new path of a copy, each with whether
// it is a submodule pointer in either commit.
func DiffChanges(root, a, b string) ([]Change, error) {
	if err := revs(a, b); err != nil {
		return nil, err
	}
	return diffRaw(root, "diff-tree", a, b)
}

// Reachable returns which of the given commits head reaches, itself
// included: one rev-list from head, read as a stream and stopped once every
// one of them was met, so that it reads no further back than the oldest. A
// sha it never meets (not an ancestor, not in this clone, or not written as
// rev-list writes a full sha) is not in the result.
func Reachable(root, head string, shas []string) (map[string]bool, error) {
	res := map[string]bool{}
	want := map[string]bool{}
	for _, s := range shas {
		want[s] = true
	}
	if len(want) == 0 {
		return res, nil
	}
	if err := revs(head); err != nil {
		return nil, err
	}
	args := []string{"rev-list", head}
	cmd := command(root, nil, args)
	var errb bytes.Buffer
	cmd.Stderr = &errb
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, failure(root, args, err, "")
	}
	sc := bufio.NewScanner(out)
	for sc.Scan() {
		if sha := sc.Text(); want[sha] {
			res[sha] = true
			if len(res) == len(want) {
				cmd.Process.Kill()
				cmd.Wait()
				return res, nil
			}
		}
	}
	if err := sc.Err(); err != nil {
		cmd.Process.Kill()
		cmd.Wait()
		return nil, err
	}
	if err := cmd.Wait(); err != nil {
		return nil, failure(root, args, err, errb.String())
	}
	return res, nil
}

// DiffEach lists, for each of the commits, the project-relative paths that
// differ between it and head, as DiffChanges does for one: one diff-tree
// --stdin that reads a line "<head> <commit>" per commit, whatever their
// number.
func DiffEach(root, head string, commits []string) (map[string][]Change, error) {
	res := map[string][]Change{}
	if len(commits) == 0 {
		return res, nil
	}
	if err := revs(append([]string{head}, commits...)...); err != nil {
		return nil, err
	}
	var in strings.Builder
	for _, c := range commits {
		in.WriteString(head + " " + c + "\n")
	}
	args := append(append([]string{"diff-tree", "--stdin", "--always", "--format=%x01%H%x02%P"}, diffFlags...), "--", ".")
	out, err := git(root, options{stdin: strings.NewReader(in.String())}, args...)
	if err != nil {
		return nil, err
	}
	// each comparison is a header, the head and the commit, then its entries;
	// the first entry after a header starts with a newline
	cur, have, first := "", false, false
	var raw []string
	flush := func() error {
		if !have {
			return nil
		}
		changes, err := parseRaw("diff-tree", raw)
		if err != nil {
			return err
		}
		res[cur], raw = changes, nil
		return nil
	}
	for _, tok := range fields(string(out)) {
		if first {
			tok, first = strings.TrimPrefix(tok, "\n"), false
		}
		if strings.HasPrefix(tok, "\x01") {
			if err := flush(); err != nil {
				return nil, err
			}
			_, commit, ok := strings.Cut(strings.TrimPrefix(tok, "\x01"), "\x02")
			if !ok {
				return nil, fmt.Errorf("git diff-tree: a header machinery cannot read: %q", tok)
			}
			cur, have, first = strings.TrimSpace(commit), true, true
			continue
		}
		if !have {
			return nil, fmt.Errorf("git diff-tree: an entry before any commit: %q", tok)
		}
		raw = append(raw, tok)
	}
	if err := flush(); err != nil {
		return nil, err
	}
	return res, nil
}

// Resolved is what git resolves a revision to: the full sha of the commit it
// names, or why it names none, an object that is no commit, several objects
// (a short sha they all begin with), or nothing.
type Resolved struct {
	Commit    string
	NoCommit  bool
	Ambiguous bool
}

// ResolveCommits resolves revisions as git does, a full or short sha in
// either case or an expression such as HEAD~1, with one cat-file
// --batch-check that reads two lines per revision: the revision as written,
// and the revision peeled to a commit. Every revision is in the result.
func ResolveCommits(root string, revisions []string) (map[string]Resolved, error) {
	res := map[string]Resolved{}
	var want []string
	for _, r := range revisions {
		if _, seen := res[r]; !seen && r != "" && !strings.ContainsAny(r, "\n\r") {
			res[r] = Resolved{}
			want = append(want, r)
		}
	}
	if len(want) == 0 {
		return res, nil
	}
	var in strings.Builder
	for _, r := range want {
		in.WriteString(r + "\n" + r + "^{commit}\n")
	}
	out, err := git(root, options{stdin: strings.NewReader(in.String())}, "cat-file", "--batch-check=%(objectname) %(objecttype)")
	if err != nil {
		return nil, err
	}
	got := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
	if len(got) != 2*len(want) {
		return nil, fmt.Errorf("git cat-file --batch-check: %d lines for %d revisions", len(got), 2*len(want))
	}
	for i, r := range want {
		as, peeled := got[2*i], got[2*i+1]
		var x Resolved
		if sha, typ, ok := strings.Cut(peeled, " "); ok && typ == "commit" && len(sha) == 40 {
			x.Commit = sha
		} else {
			switch as {
			case r + " missing":
			case r + " ambiguous":
				x.Ambiguous = true
			default:
				x.NoCommit = true
			}
		}
		res[r] = x
	}
	return res, nil
}

// StagedSince lists, sorted and each once, the project-relative paths that
// differ between a commit and the index: what is committed since it and
// what is staged, both paths of a rename, the new path of a copy.
func StagedSince(root, commit string) ([]string, error) {
	if err := revs(commit); err != nil {
		return nil, err
	}
	changes, err := diffRaw(root, "diff-index", "--cached", commit)
	if err != nil {
		return nil, err
	}
	set := map[string]bool{}
	for _, c := range changes {
		set[c.Path] = true
	}
	return sorted(set), nil
}

// ChangedSince lists, sorted and each once, the project-relative paths that
// differ between a ref and the working tree: what is committed or staged
// since the ref, and what git status reports (untracked files and both paths
// of a rename included, a copy by its new path).
func ChangedSince(root, ref string) ([]string, error) {
	staged, err := StagedSince(root, ref)
	if err != nil {
		return nil, err
	}
	st, err := StatusPaths(root)
	if err != nil {
		return nil, err
	}
	set := map[string]bool{}
	for _, p := range append(staged, st...) {
		set[p] = true
	}
	return sorted(set), nil
}

func sorted(set map[string]bool) []string {
	res := make([]string, 0, len(set))
	for p := range set {
		res = append(res, p)
	}
	sort.Strings(res)
	return res
}

// Gitlinks lists the project-relative paths the index records as submodule
// pointers.
func Gitlinks(root string) ([]string, error) {
	out, err := run(root, "ls-files", "--stage", "-z", "--", ".")
	if err != nil {
		return nil, err
	}
	var res []string
	for _, e := range fields(out) {
		// <mode> <sha> <stage>\t<path>
		meta, p, ok := strings.Cut(e, "\t")
		if !ok {
			return nil, fmt.Errorf("git ls-files: an entry machinery cannot read: %q", e)
		}
		if strings.HasPrefix(meta, GitlinkMode+" ") {
			res = append(res, p)
		}
	}
	return res, nil
}

// Submodules lists the paths of the submodules .gitmodules records at the
// top of the work tree, project-relative; those outside root are left out.
func Submodules(root string) ([]string, error) {
	top, err := TopLevel(root)
	if err != nil {
		return nil, err
	}
	file := filepath.Join(top, ".gitmodules")
	if _, err := os.Lstat(file); errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	out, err := run(root, "config", "--file", file, "--null", "--list")
	if err != nil {
		return nil, err
	}
	prefix, err := showPrefix(root)
	if err != nil {
		return nil, err
	}
	var res []string
	for _, e := range fields(out) {
		// <key>\n<value>
		key, p, ok := strings.Cut(e, "\n")
		if !ok || !strings.HasPrefix(key, "submodule.") || !strings.HasSuffix(key, ".path") {
			continue
		}
		if rel, in := strings.CutPrefix(path.Clean(p), prefix); in && rel != "" {
			res = append(res, rel)
		}
	}
	sort.Strings(res)
	return res, nil
}

// Dirty reports whether the tree has changes outside the ignored paths. An
// ignored entry ending in "/" is a directory prefix.
func Dirty(root string, ignore ...string) (bool, error) {
	paths, err := StatusPaths(root)
	if err != nil {
		return false, err
	}
	for _, p := range paths {
		if !ignored(p, ignore) {
			return true, nil
		}
	}
	return false, nil
}

func ignored(p string, ignore []string) bool {
	for _, ig := range ignore {
		if ig == "" {
			continue
		}
		if strings.HasSuffix(ig, "/") {
			if strings.HasPrefix(p, ig) {
				return true
			}
		} else if p == ig {
			return true
		}
	}
	return false
}

// Show returns the content of a project-relative file at a ref, as it is
// committed. ok is false when the ref has no file at that path (a directory
// or a submodule there is none). A ref git cannot read is an error.
func Show(root, ref, rel string) (data []byte, ok bool, err error) {
	if err := revs(ref); err != nil {
		return nil, false, err
	}
	out, err := run(root, "ls-tree", "-z", ref, "--", rel)
	if err != nil {
		return nil, false, err
	}
	for _, e := range fields(out) {
		// <mode> <type> <sha>\t<path>
		meta, p, _ := strings.Cut(e, "\t")
		f := strings.Fields(meta)
		if p != rel || len(f) != 3 || f[1] != "blob" {
			continue
		}
		data, err := git(root, options{}, "cat-file", "blob", f[2])
		if err != nil {
			return nil, false, err
		}
		return data, true, nil
	}
	return nil, false, nil
}

// MergeBase returns the merge base of two refs, "" when they have no common
// commit.
func MergeBase(root, a, b string) (string, error) {
	if err := revs(a, b); err != nil {
		return "", err
	}
	out, err := run(root, "merge-base", a, b)
	if isNo(err) && strings.TrimSpace(out) == "" {
		return "", nil
	}
	return strings.TrimSpace(out), err
}

// CommonDir returns the absolute git common directory (shared by worktrees).
func CommonDir(root string) (string, error) {
	out, err := run(root, "rev-parse", "--git-common-dir")
	if err != nil {
		return "", err
	}
	d := strings.TrimSpace(out)
	if !filepath.IsAbs(d) {
		d = filepath.Join(root, d)
	}
	return filepath.Clean(d), nil
}

// WorktreeName returns the git directory of root's work tree relative to the
// git common directory, as git names it: "." for the main work tree and
// "worktrees/<name>" for a linked one (section 10.2). It names the work tree
// by what moves with the repository, never by an absolute path: the two
// directories are compared as files, so another letter case or a symlink on
// the way to them changes nothing.
func WorktreeName(root string) (string, error) {
	out, err := run(root, "rev-parse", "--absolute-git-dir")
	if err != nil {
		return "", err
	}
	gitDir := filepath.Clean(strings.TrimSpace(out))
	common, err := CommonDir(root)
	if err != nil {
		return "", err
	}
	gi, err := os.Stat(gitDir)
	if err != nil {
		return "", err
	}
	ci, err := os.Stat(common)
	if err != nil {
		return "", err
	}
	if os.SameFile(gi, ci) {
		return ".", nil
	}
	return "worktrees/" + filepath.Base(gitDir), nil
}

// CountCommits returns how many commits are in a..b.
func CountCommits(root, a, b string) (int, error) {
	if err := revs(a, b); err != nil {
		return 0, err
	}
	out, err := run(root, "rev-list", "--count", a+".."+b)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(strings.TrimSpace(out))
}

// IsAncestor reports whether commit a is an ancestor of b (or equal). A
// commit git does not have is an error.
func IsAncestor(root, a, b string) (bool, error) {
	if err := revs(a, b); err != nil {
		return false, err
	}
	_, err := run(root, "merge-base", "--is-ancestor", a, b)
	if isNo(err) {
		return false, nil
	}
	return err == nil, err
}

// Newest returns the newest of the commits by commit date, as git rev-list
// --no-walk orders them, or "" for none.
func Newest(root string, shas []string) (string, error) {
	if len(shas) == 0 {
		return "", nil
	}
	if err := revs(shas...); err != nil {
		return "", err
	}
	out, err := run(root, append([]string{"rev-list", "--no-walk"}, shas...)...)
	if err != nil {
		return "", err
	}
	if ls := lines(out); len(ls) > 0 {
		return ls[0], nil
	}
	return "", nil
}

// Parents lists the parents of a commit, none for a root commit.
func Parents(root, sha string) ([]string, error) {
	if err := revs(sha); err != nil {
		return nil, err
	}
	out, err := run(root, "rev-parse", sha+"^@")
	if err != nil {
		return nil, err
	}
	return lines(out), nil
}

// CommitsTouching lists commits in (from, HEAD] that touch any of the
// pathspecs, newest first.
func CommitsTouching(root, from string, paths []string) ([]string, error) {
	if err := revs(from); err != nil {
		return nil, err
	}
	out, err := run(root, append([]string{"rev-list", from + "..HEAD", "--"}, paths...)...)
	if err != nil {
		return nil, err
	}
	return lines(out), nil
}

// FilesOfCommit lists the project-relative paths a commit changed, both
// paths of a rename; of a merge, the paths that differ from every parent.
func FilesOfCommit(root, sha string) ([]string, error) {
	if err := revs(sha); err != nil {
		return nil, err
	}
	args := append(append([]string{"diff-tree", "-r", "-z", "--root", "--cc", "--no-commit-id", "--name-only", "--relative",
		"--no-ext-diff", "--no-textconv", "--no-color"}, compared...), sha, "--", ".")
	out, err := run(root, args...)
	if err != nil {
		return nil, err
	}
	return fields(out), nil
}

// UserName returns git config user.name, "" when it is not set.
func UserName(root string) (string, error) {
	out, err := run(root, "config", "--get", "user.name")
	if isNo(err) {
		return "", nil
	}
	return strings.TrimSpace(out), err
}

// Ignored reports whether git ignores a project-relative path.
func Ignored(root, rel string) (bool, error) {
	_, err := run(root, "check-ignore", "-q", "--", rel)
	if isNo(err) {
		return false, nil
	}
	return err == nil, err
}

// Tracked returns the files git tracks below root that match the
// pathspecs, root-relative.
func Tracked(root string, pathspecs ...string) ([]string, error) {
	out, err := run(root, append([]string{"ls-files", "-z", "--"}, pathspecs...)...)
	if err != nil {
		return nil, err
	}
	return fields(out), nil
}

// Listed returns the files below root that git tracks and the untracked
// files it does not ignore, root-relative.
func Listed(root string) ([]string, error) {
	out, err := run(root, "ls-files", "-z", "--cached", "--others", "--exclude-standard", "--", ".")
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var res []string
	for _, f := range fields(out) {
		if !seen[f] {
			seen[f] = true
			res = append(res, f)
		}
	}
	return res, nil
}

// IsRepo reports whether root is inside a git work tree. Outside a
// repository it is false; any other failure (git missing, a repository git
// refuses to read) is an error.
func IsRepo(root string) (bool, error) {
	out, err := run(root, "rev-parse", "--is-inside-work-tree")
	var e *Error
	if errors.As(err, &e) && e.Code == 128 && strings.Contains(e.Msg, "not a git repository") {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(out) == "true", nil
}

func lines(s string) []string {
	var res []string
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			res = append(res, l)
		}
	}
	return res
}

// TopLevel returns the top of the git work tree that holds dir.
func TopLevel(dir string) (string, error) {
	out, err := run(dir, "rev-parse", "--show-toplevel")
	return strings.TrimSpace(out), err
}

// FirstAdd returns the first commit that adds a project-relative path, or ""
// when no commit does: the oldest commit of rev-list HEAD -- <path> whose
// diff-tree --diff-filter=A names it.
func FirstAdd(root, rel string) (string, error) {
	out, err := run(root, "rev-list", "--reverse", "HEAD", "--", rel)
	if err != nil {
		return "", err
	}
	for _, sha := range lines(out) {
		args := append(append([]string{"diff-tree", "-r", "-z", "--root", "--no-commit-id", "--name-only", "--diff-filter=A"}, compared...), sha, "--", rel)
		names, err := run(root, args...)
		if err != nil {
			return "", err
		}
		if names != "" {
			return sha, nil
		}
	}
	return "", nil
}

// Branches lists the local branches, sorted.
func Branches(root string) ([]string, error) {
	out, err := run(root, "for-each-ref", "--format=%(refname:short)", "refs/heads/")
	if err != nil {
		return nil, err
	}
	res := lines(out)
	sort.Strings(res)
	return res, nil
}

// treeEntry is one entry of git ls-tree -r: its mode, its type (blob or
// commit, a submodule pointer), its object and its path.
type treeEntry struct {
	mode, typ, oid, name string
}

// RegularFilesAt lists the project-relative paths of regular files at ref.
func RegularFilesAt(root, ref string) ([]string, error) {
	entries, err := treeAt(root, ref)
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, e := range entries {
		if e.regular() {
			paths = append(paths, e.name)
		}
	}
	return paths, nil
}

func (e treeEntry) regular() bool { return e.mode == "100644" || e.mode == "100755" }

// Archive writes the tree of HEAD below root into dest: git ls-tree -r for
// the entries and git cat-file --batch for their contents, with no worktree,
// no checkout and no attributes, so every file is written as it is
// committed and a submodule is an empty directory. Every write goes through
// an os.Root bound to dest, so nothing lands outside it. A symbolic link
// whose target is absolute, or resolves outside dest, is not created:
// outside lists those links, sorted, by path. An entry whose name is
// absolute or holds a ".." segment stops the extraction. files counts the
// files and links written.
func Archive(root, dest string) (files int, outside []string, err error) {
	return archive(root, "HEAD", dest, nil)
}

// ArchiveRegularFiles writes selected regular files of ref below root into
// dest, with the same git plumbing as Archive.
func ArchiveRegularFiles(root, ref, dest string, match func(string) bool) error {
	_, _, err := archive(root, ref, dest, func(e treeEntry) bool {
		return e.regular() && match(e.name)
	})
	return err
}

func treeAt(root, ref string) ([]treeEntry, error) {
	if err := revs(ref); err != nil {
		return nil, err
	}
	out, err := run(root, "ls-tree", "-r", "-z", ref)
	if err != nil {
		return nil, err
	}
	var entries []treeEntry
	for _, e := range fields(out) {
		meta, name, ok := strings.Cut(e, "\t")
		f := strings.Fields(meta)
		if !ok || len(f) != 3 {
			return nil, fmt.Errorf("git ls-tree: an entry machinery cannot read: %q", e)
		}
		entries = append(entries, treeEntry{mode: f[0], typ: f[1], oid: f[2], name: name})
	}
	return entries, nil
}

func archive(root, ref, dest string, include func(treeEntry) bool) (files int, outside []string, err error) {
	tree, err := treeAt(root, ref)
	if err != nil {
		return 0, nil, err
	}
	entries := tree[:0]
	var want strings.Builder
	for _, entry := range tree {
		if include != nil && !include(entry) {
			continue
		}
		entries = append(entries, entry)
		if entry.typ == "blob" {
			want.WriteString(entry.oid + "\n")
		}
	}
	pr, pw := io.Pipe()
	done := make(chan error, 1)
	go func() {
		_, err := git(root, options{stdin: strings.NewReader(want.String()), stdout: pw}, "cat-file", "--batch")
		pw.CloseWithError(err)
		done <- err
	}()
	br := bufio.NewReader(pr)
	files, outside, xerr := extract(entries, br, dest)
	io.Copy(io.Discard, br)
	if werr := <-done; werr != nil {
		return files, outside, werr
	}
	return files, outside, xerr
}

// leaves reports whether a link at name with this target points outside the
// tree by its text alone: an absolute target, or one that climbs above the
// root with "..".
func leaves(name, target string) bool {
	if target == "" || path.IsAbs(target) || filepath.IsAbs(target) {
		return true
	}
	j := path.Clean(path.Join(path.Dir(name), target))
	return j == ".." || strings.HasPrefix(j, "../")
}

// blob reads the next object of git cat-file --batch, which must be oid, and
// copies its content to w.
func blob(r *bufio.Reader, oid string, w io.Writer) error {
	head, err := r.ReadString('\n')
	if err != nil {
		return fmt.Errorf("git cat-file: %v", err)
	}
	f := strings.Fields(head)
	if len(f) != 3 || f[0] != oid || f[1] != "blob" {
		return fmt.Errorf("git cat-file: %q where blob %s was expected", strings.TrimSpace(head), oid)
	}
	size, err := strconv.ParseInt(f[2], 10, 64)
	if err != nil {
		return fmt.Errorf("git cat-file: %q: %v", strings.TrimSpace(head), err)
	}
	if _, err := io.CopyN(w, r, size); err != nil {
		return fmt.Errorf("git cat-file: %v", err)
	}
	if b, err := r.ReadByte(); err != nil || b != '\n' {
		return fmt.Errorf("git cat-file: blob %s does not end where its size says", oid)
	}
	return nil
}

func extract(entries []treeEntry, r *bufio.Reader, dest string) (int, []string, error) {
	rt, err := os.OpenRoot(dest)
	if err != nil {
		return 0, nil, err
	}
	defer rt.Close()
	n := 0
	var outside, links []string
	for _, e := range entries {
		raw := strings.TrimSuffix(e.name, "/")
		if path.IsAbs(raw) || filepath.IsAbs(raw) || containsDotDot(raw) {
			return n, outside, fmt.Errorf("tree entry %q is absolute or holds ..; nothing outside the snapshot is written", e.name)
		}
		name := path.Clean(raw)
		if name == "." || name == "" {
			return n, outside, fmt.Errorf("tree entry %q has no name", e.name)
		}
		parent := path.Dir(name)
		switch {
		case e.typ == "commit": // a submodule pointer: an empty directory
			if err := rt.MkdirAll(name, 0o755); err != nil {
				return n, outside, err
			}
		case e.typ == "blob" && e.mode == "120000":
			var target bytes.Buffer
			if err := blob(r, e.oid, &target); err != nil {
				return n, outside, err
			}
			if leaves(name, target.String()) {
				outside = append(outside, name)
				continue
			}
			if err := rt.MkdirAll(parent, 0o755); err != nil {
				return n, outside, err
			}
			if err := rt.Symlink(target.String(), name); err != nil {
				return n, outside, err
			}
			links = append(links, name)
			n++
		case e.typ == "blob":
			if err := rt.MkdirAll(parent, 0o755); err != nil {
				return n, outside, err
			}
			mode := os.FileMode(0o644)
			if e.mode == "100755" {
				mode = 0o755
			}
			f, err := rt.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
			if err != nil {
				return n, outside, err
			}
			cerr := blob(r, e.oid, f)
			if err := f.Close(); cerr == nil {
				cerr = err
			}
			if cerr != nil {
				return n, outside, cerr
			}
			n++
		default:
			return n, outside, fmt.Errorf("tree entry %q: git ls-tree type %s machinery cannot write", e.name, e.typ)
		}
	}
	// a link that stays inside by its text may still leave through another
	// link: resolve each for real, and remove the ones that leave
	realDest := RealPath(dest)
	for changed := true; changed; {
		changed = false
		for i, l := range links {
			if l == "" || stays(dest, realDest, l) {
				continue
			}
			if err := rt.Remove(l); err != nil {
				return n, outside, err
			}
			outside = append(outside, l)
			links[i] = ""
			n--
			changed = true
		}
	}
	sort.Strings(outside)
	return n, outside, nil
}

func containsDotDot(name string) bool {
	for _, seg := range strings.Split(name, "/") {
		if seg == ".." {
			return true
		}
	}
	return false
}

// stays reports whether the link at rel below dest resolves inside dest.
func stays(dest, realDest, rel string) bool {
	p := filepath.Join(dest, filepath.FromSlash(rel))
	target, err := os.Readlink(p)
	if err != nil || filepath.IsAbs(target) {
		return false
	}
	dir := RealPath(filepath.Dir(p))
	return Within(dir, realDest) && Within(RealPath(filepath.Join(dir, target)), realDest)
}

// RealPath returns an absolute path with the symbolic links of its longest
// existing prefix resolved.
func RealPath(p string) string {
	cur, rest := filepath.Clean(p), ""
	for {
		if r, err := filepath.EvalSymlinks(cur); err == nil {
			return filepath.Join(r, rest)
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return filepath.Clean(p)
		}
		rest = filepath.Join(filepath.Base(cur), rest)
		cur = parent
	}
}

// Within reports whether path is dir or below it.
func Within(path, dir string) bool {
	rel, err := filepath.Rel(dir, path)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

// InitCommit makes dir a repository of its own and commits everything in it,
// ignored files included, with hooks and signing off. The environment of a
// surrounding repository (GIT_DIR and the like) is not inherited.
func InitCommit(dir, message string) error {
	return snapshotGit(dir, [][]string{
		{"init", "-q"},
		{"add", "-A", "-f"},
		{"commit", "-q", "--no-verify", "--allow-empty", "-m", message},
	})
}

// CommitAll commits everything in a snapshot made by InitCommit, hooks and
// signing off.
func CommitAll(dir, message string) error {
	return snapshotGit(dir, [][]string{
		{"add", "-A", "-f"},
		{"commit", "-q", "--no-verify", "--allow-empty", "-m", message},
	})
}

func snapshotGit(dir string, steps [][]string) error {
	var env []string
	for _, kv := range os.Environ() {
		switch k, _, _ := strings.Cut(kv, "="); k {
		case "GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_OBJECT_DIRECTORY", "GIT_COMMON_DIR", "GIT_CEILING_DIRECTORIES":
			continue
		}
		env = append(env, kv)
	}
	base := []string{"-c", "core.hooksPath=/dev/null", "-c", "commit.gpgsign=false",
		"-c", "user.name=machinery assess", "-c", "user.email=assess@machinery.invalid"}
	for _, args := range steps {
		if _, err := git(dir, options{env: env}, append(append([]string{}, base...), args...)...); err != nil {
			var e *Error
			if errors.As(err, &e) && e.Code != -1 {
				// the snapshot is a repository of machinery's own: nothing to repair
				return fmt.Errorf("git %s failed in the snapshot %s: %s", args[0], dir, e.said())
			}
			return err
		}
	}
	return nil
}
