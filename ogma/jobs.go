package ogma

import (
	"context"
	"slices"
	"time"

	"github.com/shqingda/acp-go/acp"
	"github.com/shqingda/acp-go/state"
	"github.com/shqingda/versta/proto"
)

// 智能体留在后台运行的命令。它们在 Ogma 进程里，Ogma 退出或关闭会话时会一起停掉。

// job is a background command and the Ogma session it runs in, which may be
// that of a sub-agent.
type job struct {
	proto.Job
	in acp.SessionID
}

// terminalLocked follows a terminal the agent works in; it reports whether
// the session's background commands changed.
func (ls *liveSession) terminalLocked(in acp.SessionID, st *state.Session, id acp.TerminalID, now time.Time) bool {
	t := st.Terminals[id]
	if t == nil {
		return false
	}
	t.Output = "" // the state would keep all a server ever prints
	at := slices.IndexFunc(ls.jobs, func(j job) bool { return j.ID == string(id) })
	// One told of from history cannot be stopped: it is not there any more.
	running := t.ExitStatus == nil && t.Capabilities != nil && t.Capabilities.Cancel != nil
	if at < 0 {
		if !running {
			return false
		}
		j := job{Job: proto.Job{ID: string(id), Started: now}, in: in}
		if t.Command != nil {
			j.Command = *t.Command
		}
		ls.jobs = append(ls.jobs, j)
		return true
	}
	// What it can do is told only once, maybe to the session it was in before.
	j := &ls.jobs[at]
	if t.ExitStatus == nil || !j.Running() {
		return false
	}
	j.Ended = now
	if e := t.ExitStatus; e != nil && e.ExitCode != nil && e.Signal == nil {
		code := int(*e.ExitCode)
		j.ExitCode = &code
	}
	return true
}

// jobsLocked is what clients are told of the session's background commands.
func (ls *liveSession) jobsLocked() []proto.Job {
	out := make([]proto.Job, 0, len(ls.jobs))
	for _, j := range ls.jobs {
		out = append(out, j.Job)
	}
	return out
}

// workingLocked counts the background commands still running.
func (ls *liveSession) workingLocked() int {
	n := 0
	for _, j := range ls.jobs {
		if j.Running() {
			n++
		}
	}
	return n
}

// jobsOf is jobsLocked by session, for the list.
func (s *Server) jobsOf(id string) []proto.Job {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ls := s.byVersta[id]; ls != nil && len(ls.jobs) > 0 {
		return ls.jobsLocked()
	}
	return nil
}

// loseJobsLocked ends the commands that went with the Ogma process.
func (ls *liveSession) loseJobsLocked(now time.Time) bool {
	lost := false
	for i := range ls.jobs {
		if ls.jobs[i].Running() {
			ls.jobs[i].Ended, lost = now, true
		}
	}
	return lost
}

func (s *Server) emitJobs(id string, jobs []proto.Job) {
	s.host.Stream(id, proto.EventJobs, jobs)
}

// stopJob stops a background command; the terminal's own update tells of it.
func (s *Server) stopJob(ctx context.Context, p proto.JobRef) error {
	s.mu.Lock()
	var in acp.SessionID
	if ls := s.byVersta[p.SessionID]; ls != nil {
		for _, j := range ls.jobs {
			if j.ID == p.ID && j.Running() {
				in = j.in
			}
		}
	}
	s.mu.Unlock()
	if in == "" {
		return nil // it ended meanwhile
	}
	s.agentMu.Lock()
	ag := s.agent
	s.agentMu.Unlock()
	if ag == nil {
		return nil
	}
	_, err := ag.CancelTerminal(ctx, &acp.CancelTerminalRequest{SessionID: in, TerminalID: acp.TerminalID(p.ID)})
	return err
}

// terminalUpdateLocked handles what n says of a terminal, releasing s.mu;
// it reports whether n was of one.
func (s *Server) terminalUpdateLocked(ls *liveSession, st *state.Session, n *acp.UpdateSessionNotification) bool {
	var id acp.TerminalID
	switch u := n.Update.Variant.(type) {
	case *acp.TerminalUpdate:
		id = u.TerminalID
	case *acp.TerminalOutputChunk:
		id = u.TerminalID
	default:
		return false
	}
	changed := ls.terminalLocked(n.SessionID, st, id, time.Now())
	jobs := ls.jobsLocked()
	s.mu.Unlock()
	if changed {
		s.emitJobs(ls.verstaID, jobs)
	}
	return true
}
