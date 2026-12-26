package view

import (
	"fmt"
	"slices"
	"time"

	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

// maxEndedJobs is how many background commands that ended stay in view.
const maxEndedJobs = 3

// jobRows are the session's background commands: those running, then the last
// ones that ended.
func (s *Store) jobRows(id string) []JobView {
	var out, ended []JobView
	for _, j := range s.c.Jobs[id] {
		v := JobView{ID: j.ID, Command: j.Command, State: "run"}
		if j.Running() {
			v.Since = j.Started.UnixMilli()
			out = append(out, v)
			continue
		}
		v.Took = clock(j.Ended.Sub(j.Started))
		switch {
		case j.ExitCode == nil:
			v.State, v.Note = "skip", locales.ToolStopped()
		case *j.ExitCode != 0:
			v.State, v.Note = "fail", locales.ExitCode(*j.ExitCode)
		default:
			v.State, v.Note = "done", locales.JobDone()
		}
		ended = append(ended, v)
	}
	slices.Reverse(ended)
	return append(out, ended[:min(len(ended), maxEndedJobs)]...)
}

// clock is a duration as a running clock shows it: "3:13".
func clock(d time.Duration) string {
	s := int(max(0, d).Seconds())
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s%3600/60, s%60)
	}
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// StopJob stops a command that runs in the background of the open session.
func (v *Versta) StopJob(sessionID, id string) error {
	return v.s.act(func() ([]proto.Command, error) {
		if err := v.s.isCurrent(sessionID); err != nil {
			return nil, err
		}
		return v.s.c.StopJob(id)
	})
}
