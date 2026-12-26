package view

import (
	"strconv"
	"time"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

// How often the pull request in sight is read anew, by what it waits for.
const (
	prChecking = 20 * time.Second // checks are running
	prOpen     = time.Minute
	prAbsent   = 2 * time.Minute
	prFailing  = 5 * time.Minute // GitHub could not be asked
)

// prWatch is when the pull request was last read, and for what.
type prWatch struct {
	of string // the session, its branch and commit
	at time.Time
}

// watchPR reads the branch's pull request while the changes are in sight,
// and away from them only until its checks have ended.
func (s *Store) watchPR() {
	c := s.c
	w := &c.Workspace
	if !c.CanAct() || w.Branch == "" || w.Base == "" || w.Branch == w.Base || w.ReadingPR || w.Pushing || w.Committing || w.Merging {
		return
	}
	checking := w.PR != nil && w.PR.State == "open" && w.PR.Checks == "pending"
	shown := s.insp.open && s.page == PageSession && or(s.insp.tab, TabChanges) == TabChanges
	if !shown && !checking {
		return
	}
	wait := prAbsent
	switch {
	case w.PRMissing == proto.PRNoGH || w.PR != nil && w.PR.State != "open":
		wait = 0 // nothing will come of asking again
	case w.PRMissing != "" && w.PRMissing != proto.PRNone:
		wait = prFailing
	case checking:
		wait = prChecking
	case w.PR != nil:
		wait = prOpen
	}
	of := s.currentID() + " " + w.Branch + " " + w.Head
	if s.pr.of == of && (wait == 0 || s.now().Sub(s.pr.at) < wait) {
		return
	}
	if cmds, err := c.ReadPR(false); err == nil {
		s.pr = prWatch{of, s.now()}
		s.send(cmds)
	}
}

// prLabel is the pull request and how its checks stand.
func prLabel(pr *proto.PullRequest) string {
	label := "PR #" + strconv.Itoa(pr.Number)
	switch pr.Checks {
	case "pass":
		label += locales.ClauseSeparator() + locales.ChecksPass()
	case "pending":
		label += locales.ClauseSeparator() + locales.ChecksPending()
	case "fail":
		label += locales.ClauseSeparator() + locales.ChecksFail()
	}
	return label
}

// checksEnded notices the checks of the open session's pull request coming
// to an end, for a notification.
func (s *Store) checksEnded(c *client.Client) string {
	pr := c.Workspace.PR
	if pr == nil {
		return ""
	}
	was := s.desk.checks
	s.desk.checks = pr.URL + " " + pr.Head + " " + pr.Checks
	if was == pr.URL+" "+pr.Head+" pending" && (pr.Checks == "pass" || pr.Checks == "fail") {
		return pr.Checks
	}
	return ""
}
