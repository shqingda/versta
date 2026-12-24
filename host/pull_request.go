package host

import (
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/shqingda/versta/proto"
)

// lookupPR reads the pull request of the branch checked out in a folder.
func lookupPR(ctx context.Context, q proto.PRQuery) (proto.PRReading, error) {
	if !filepath.IsAbs(q.Cwd) {
		return proto.PRReading{}, proto.Errorf("bad_request", "cwd must be absolute")
	}
	r := proto.PRReading{}
	branch, err := gitExec(ctx, q.Cwd, "symbolic-ref", "--short", "-q", "HEAD")
	if err != nil {
		r.Missing = proto.PRNone
		return r, nil
	}
	_, base := branchBase(ctx, q.Cwd)
	r.Branch = branch
	r.PR, r.Missing = readPR(ctx, q.Cwd, branch, base)
	if r.PR != nil && q.Logs {
		readCheckLogs(ctx, q.Cwd, r.PR)
	}
	return r, nil
}

// readPR is the branch's pull request, or why there is none to show:
// proto.PRNone, proto.PRNoGH or what gh said.
func readPR(ctx context.Context, cwd, branch, base string) (*proto.PullRequest, string) {
	if ghRun == nil || branch == "" || branch == base {
		return nil, proto.PRNone
	}
	remote, err := gitExec(ctx, cwd, "remote", "get-url", "origin")
	if err != nil || remote == "" {
		return nil, proto.PRNone
	}
	ghCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	out, err := ghRun(ghCtx, cwd, "pr", "view", "--json", "number,title,url,state,headRefOid,mergeable,statusCheckRollup")
	if err != nil {
		said, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
		switch {
		case errors.Is(err, exec.ErrNotFound):
			return nil, proto.PRNoGH
		case strings.Contains(said, "no pull requests found"):
			return nil, proto.PRNone
		case ghCtx.Err() != nil:
			return nil, "timed out"
		case said == "":
			return nil, err.Error()
		}
		return nil, said
	}
	var raw struct {
		Number     int    `json:"number"`
		Title      string `json:"title"`
		URL        string `json:"url"`
		State      string `json:"state"`
		HeadRefOid string `json:"headRefOid"`
		Mergeable  string `json:"mergeable"`
		Checks     []struct {
			Name         string `json:"name"`
			WorkflowName string `json:"workflowName"`
			Context      string `json:"context"`
			DetailsURL   string `json:"detailsUrl"`
			TargetURL    string `json:"targetUrl"`
			State        string `json:"state"`
			Status       string `json:"status"`
			Conclusion   string `json:"conclusion"`
		} `json:"statusCheckRollup"`
	}
	if json.Unmarshal(out, &raw) != nil || raw.Number == 0 || raw.URL == "" {
		return nil, proto.PRNone
	}
	pr := &proto.PullRequest{
		Number: raw.Number, Title: raw.Title, URL: raw.URL, State: strings.ToLower(raw.State),
		Head: raw.HeadRefOid, Conflict: raw.Mergeable == "CONFLICTING",
	}
	var hasPending, hasPass bool
	for _, ch := range raw.Checks {
		c := strings.ToUpper(ch.Conclusion)
		st := strings.ToUpper(ch.Status)
		s := strings.ToUpper(ch.State)
		switch {
		case c == "FAILURE" || c == "ERROR" || c == "TIMED_OUT" || c == "CANCELLED" || c == "STARTUP_FAILURE" || c == "ACTION_REQUIRED" ||
			s == "FAILURE" || s == "ERROR":
			name := firstOf(ch.Name, ch.Context)
			if ch.WorkflowName != "" && ch.WorkflowName != name {
				name = ch.WorkflowName + " / " + name
			}
			pr.Failed = append(pr.Failed, proto.PRCheck{Name: name, URL: webURL(firstOf(ch.DetailsURL, ch.TargetURL))})
		case st == "PENDING" || st == "IN_PROGRESS" || st == "QUEUED" || st == "WAITING" || st == "REQUESTED" ||
			s == "PENDING" || s == "EXPECTED":
			hasPending = true
		case c == "SUCCESS" || c == "NEUTRAL" || c == "SKIPPED" || s == "SUCCESS":
			hasPass = true
		}
	}
	switch {
	case len(pr.Failed) > 0:
		pr.Checks = "fail"
	case hasPending:
		pr.Checks = "pending"
	case hasPass:
		pr.Checks = "pass"
	}
	if pr.State == "open" {
		readNotes(ghCtx, cwd, pr)
	}
	return pr, ""
}

func firstOf(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// webURL is u when it may be opened in a browser: a check's link is given
// by whoever reports it.
func webURL(u string) string {
	if strings.HasPrefix(u, "https://") {
		return u
	}
	return ""
}

const notesQuery = `query($owner:String!,$name:String!,$number:Int!){repository(owner:$owner,name:$name){pullRequest(number:$number){
reviewThreads(last:50){nodes{isResolved path line originalLine comments(first:20){nodes{author{login __typename} authorAssociation body url}}}}
reviews(last:50){nodes{state body url authorAssociation author{login __typename}}}}}}`

type noteAuthor struct {
	Author *struct {
		Login    string `json:"login"`
		Typename string `json:"__typename"`
	} `json:"author"`
	AuthorAssociation string `json:"authorAssociation"`
}

func (a noteAuthor) name() string {
	if a.Author == nil {
		return "ghost"
	}
	return a.Author.Login
}

// outside is an author who can neither write to the repository nor is an
// app installed on it.
func (a noteAuthor) outside() bool {
	switch a.AuthorAssociation {
	case "OWNER", "MEMBER", "COLLABORATOR":
		return false
	}
	return a.Author == nil || a.Author.Typename != "Bot"
}

// readNotes fills in what reviewers still want: threads not resolved, and
// each reviewer's last word when it asks for changes.
func readNotes(ctx context.Context, cwd string, pr *proto.PullRequest) {
	m := githubPR.FindStringSubmatch(pr.URL)
	if m == nil {
		return
	}
	owner, name, _ := strings.Cut(m[1], "/")
	out, err := ghRun(ctx, cwd, "api", "graphql", "--hostname", "github.com", "-f", "query="+notesQuery, "-f", "owner="+owner, "-f", "name="+name, "-F", "number="+m[2])
	var raw struct {
		Data struct {
			Repository struct {
				PullRequest struct {
					ReviewThreads struct {
						Nodes []struct {
							IsResolved   bool   `json:"isResolved"`
							Path         string `json:"path"`
							Line         int    `json:"line"`
							OriginalLine int    `json:"originalLine"`
							Comments     struct {
								Nodes []struct {
									noteAuthor
									Body string `json:"body"`
									URL  string `json:"url"`
								} `json:"nodes"`
							} `json:"comments"`
						} `json:"nodes"`
					} `json:"reviewThreads"`
					Reviews struct {
						Nodes []struct {
							noteAuthor
							State string `json:"state"`
							Body  string `json:"body"`
							URL   string `json:"url"`
						} `json:"nodes"`
					} `json:"reviews"`
				} `json:"pullRequest"`
			} `json:"repository"`
		} `json:"data"`
	}
	if err != nil || json.Unmarshal(out, &raw) != nil {
		said, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
		if err != nil && said == "" {
			said = err.Error()
		}
		pr.Unread = clipChanges(said, 200)
		if pr.Unread == "" {
			pr.Unread = "no answer"
		}
		return
	}
	last := map[string]int{}
	reviews := raw.Data.Repository.PullRequest.Reviews.Nodes
	for i, r := range reviews {
		if r.State == "APPROVED" || r.State == "CHANGES_REQUESTED" || r.State == "DISMISSED" {
			last[r.name()] = i
		}
	}
	for i, r := range reviews {
		if r.State == "CHANGES_REQUESTED" && last[r.name()] == i && strings.TrimSpace(r.Body) != "" {
			pr.Notes = append(pr.Notes, proto.PRNote{Author: r.name(), Text: noteText(r.Body), URL: webURL(r.URL), Outside: r.outside()})
		}
	}
	for _, t := range raw.Data.Repository.PullRequest.ReviewThreads.Nodes {
		if t.IsResolved || len(t.Comments.Nodes) == 0 {
			continue
		}
		first := t.Comments.Nodes[0]
		n := proto.PRNote{Author: first.name(), Path: t.Path, Line: t.Line, URL: webURL(first.URL), Outside: first.outside()}
		if n.Line == 0 {
			n.Line = t.OriginalLine
		}
		var said []string
		for i, c := range t.Comments.Nodes {
			// Others' answers must not come in under the first one's name.
			if c.outside() && !n.Outside {
				continue
			}
			text := noteText(c.Body)
			if i > 0 {
				text = c.name() + ": " + text
			}
			said = append(said, text)
		}
		n.Text = clipChanges(strings.Join(said, "\n"), 4000)
		pr.Notes = append(pr.Notes, n)
	}
}

var htmlComment = regexp.MustCompile(`(?s)<!--.*?-->`)

// noteText is a comment as GitHub shows it: without what it hides.
func noteText(body string) string {
	return clipChanges(strings.TrimSpace(htmlComment.ReplaceAllString(body, "")), 2000)
}

var actionsJob = regexp.MustCompile(`^https://github\.com/([a-zA-Z0-9_-]+/[a-zA-Z0-9_.-]+)/actions/runs/[0-9]+/job/([0-9]+)`)

// readCheckLogs reads the end of what the first failed checks printed. One
// that is not of GitHub Actions, or whose log is gone, has only its link.
func readCheckLogs(ctx context.Context, cwd string, pr *proto.PullRequest) {
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	for i := range pr.Failed[:min(3, len(pr.Failed))] {
		m := actionsJob.FindStringSubmatch(pr.Failed[i].URL)
		if m == nil {
			continue
		}
		if out, err := ghRun(ctx, cwd, "run", "view", "--repo", m[1], "--job", m[2], "--log-failed"); err == nil {
			pr.Failed[i].Log = logEnd(string(out))
		}
	}
}

// logStamp is what gh and Actions put before each line: the job, the step
// and the time.
var logStamp = regexp.MustCompile(`(?m)^[^\t\n]*\t[^\t\n]*\t\x{feff}?(?:\d{4}-\d\d-\d\dT[\d:.]+Z ?)?`)
var logColor = regexp.MustCompile(`\x1b\[[0-9;]*[A-Za-z]`)

// logEnd is the last of a log that is worth reading.
func logEnd(log string) string {
	log = logColor.ReplaceAllString(logStamp.ReplaceAllString(log, ""), "")
	lines := strings.Split(strings.TrimSpace(log), "\n")
	// What follows the failure is the runner cleaning up.
	for i := len(lines) - 1; i >= 0; i-- {
		if strings.HasPrefix(lines[i], "##[error]") {
			lines = lines[:i+1]
			break
		}
	}
	lines = lines[max(0, len(lines)-80):]
	size := 0
	for i := len(lines) - 1; i >= 0; i-- {
		if size += len(lines[i]) + 1; size > 6000 {
			lines = lines[i+1:]
			break
		}
	}
	return strings.Join(lines, "\n")
}

// commitsBody is a pull request's body when none was written: what the
// branch's commits say.
func commitsBody(ctx context.Context, cwd string) string {
	base, _ := branchBase(ctx, cwd)
	if base == "" {
		return ""
	}
	var commits []string
	for _, c := range strings.Split(gitOut(ctx, cwd, "log", "--reverse", "--no-merges", "-n", "50", "--format=%s%x01%b%x00", base+"..HEAD"), "\x00") {
		if c = strings.TrimSpace(c); c != "" {
			commits = append(commits, c)
		}
	}
	if len(commits) == 1 {
		_, body, _ := strings.Cut(commits[0], "\x01")
		return strings.TrimSpace(body)
	}
	for i, c := range commits {
		subject, _, _ := strings.Cut(c, "\x01")
		commits[i] = "- " + subject
	}
	return strings.Join(commits, "\n")
}

// BranchChanges is what a pull request of the branch would hold, for a
// model to describe: its commits, files and part of the patch.
func BranchChanges(ctx context.Context, cwd string, limit int) string {
	base, _ := branchBase(ctx, cwd)
	if base == "" || limit <= 0 {
		return ""
	}
	diff := gitOut(ctx, cwd, "diff", base)
	stat := gitOut(ctx, cwd, "diff", base, "--stat")
	if files := gitOut(ctx, cwd, "ls-files", "--others", "--exclude-standard"); files != "" {
		stat += "\nNew files:\n" + files
	}
	if strings.TrimSpace(stat) == "" {
		return ""
	}
	head := "Commits:\n" + gitOut(ctx, cwd, "log", "--reverse", "--no-merges", "-n", "50", "--format=- %s", base+"..HEAD") + "\n" + stat
	patch := clipChanges(diff, min(8000, limit-1))
	return clipChanges(head, limit-len(patch)-1) + "\n" + patch
}

// PRTemplate is the repository's template for pull requests, if any.
func PRTemplate(ctx context.Context, cwd string) string {
	top, err := repoTop(ctx, cwd)
	if err != nil {
		return ""
	}
	for _, name := range []string{".github/pull_request_template.md", ".github/PULL_REQUEST_TEMPLATE.md", "pull_request_template.md", "docs/pull_request_template.md"} {
		if text := gitOut(ctx, top, "show", "HEAD:"+name); text != "" {
			return clipChanges(strings.TrimSpace(noteText(text)), 2000)
		}
	}
	return ""
}
