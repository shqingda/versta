package ogma

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/shqingda/acp-go/acp"
	"github.com/shqingda/versta/host"
	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/proto"
)

// Ogma keeps a log of every edit its file tools make; here those edits are
// told apart by the turns of Versta's log and taken back, or put back, a
// turn or a file of one at a time.

// ogmaChange is one edit in Ogma's log. Before and After are hashes of the
// file's text, Before nil for a file that was not there.
type ogmaChange struct {
	ChangeID  string  `json:"changeId"`
	Path      string  `json:"path"`
	State     string  `json:"state"` // prepared, committed, reverting, reverted
	RunID     string  `json:"runId"`
	Before    *string `json:"before"`
	After     string  `json:"after"`
	Timestamp float64 `json:"timestamp"` // Unix milliseconds

	session acp.SessionID // the Ogma session whose log has it
}

// changeSet is a session's edits by the turns that made them, oldest first
// within each.
type changeSet struct {
	ag     *acp.AgentProcess
	ogmaID acp.SessionID // the present Ogma session
	turns  []int64       // the turns that have edits, oldest first
	byTurn map[int64][]ogmaChange
}

// changes reads the edits of a session.
func (s *Server) changes(ctx context.Context, x store.Session) (*changeSet, error) {
	ag, ls, err := s.ensureLive(ctx, x)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	set := &changeSet{ag: ag, ogmaID: ls.ogmaID, byTurn: map[int64][]ogmaChange{}}
	s.mu.Unlock()
	var all []ogmaChange
	for _, p := range s.past(ctx, x.ID) {
		if _, err := s.resume(ctx, ag, p.ID, x.Cwd); err != nil {
			continue // gone, and its edits with it
		}
		old, err := (&changeSet{ag: ag, ogmaID: p.ID}).list(ctx)
		if err != nil {
			return nil, err
		}
		for _, c := range old {
			if p.Until == 0 || c.Timestamp < float64(p.Until) {
				all = append(all, c)
			}
		}
	}
	now, err := set.list(ctx)
	if all = append(all, now...); err != nil || len(all) == 0 {
		return set, err
	}
	starts, err := s.opts.Store.Events(ctx, x.ID, 0, 0, proto.EventTurnStart)
	if err != nil {
		return nil, err
	}
	// A run belongs to the turn that was the latest one at its first edit:
	// what redo and hunks add to it later comes after other turns.
	first := map[string]float64{}
	for _, c := range all { // oldest first
		if _, ok := first[c.RunID]; !ok && c.RunID != "" {
			first[c.RunID] = c.Timestamp
		}
	}
	for _, c := range all {
		at := c.Timestamp
		if c.RunID != "" {
			at = first[c.RunID]
		}
		if turn := turnAt(starts, at); turn != 0 {
			set.byTurn[turn] = append(set.byTurn[turn], c)
		}
	}
	for turn := range set.byTurn {
		set.turns = append(set.turns, turn)
	}
	slices.Sort(set.turns)
	return set, nil
}

// turnAt is the seq of the turn under way at the time at, in Unix
// milliseconds: the last that started by then, 0 for none.
func turnAt(starts []store.Event, at float64) int64 {
	var turn int64
	for _, e := range starts {
		if float64(e.At.UnixMilli()) > at {
			break
		}
		turn = e.Seq
	}
	return turn
}

// list reads Ogma's log of the session, oldest first.
func (c *changeSet) list(ctx context.Context) ([]ogmaChange, error) {
	var all []ogmaChange
	for cursor := ""; ; {
		params := map[string]any{"sessionId": string(c.ogmaID)}
		if cursor != "" {
			params["cursor"] = cursor
		}
		var page struct {
			Changes    []ogmaChange `json:"changes"`
			NextCursor string       `json:"nextCursor"`
		}
		if err := c.ag.CallExtension(ctx, "_ogma/changes/list", params, &page); err != nil {
			return nil, err
		}
		all = append(all, page.Changes...)
		if cursor = page.NextCursor; cursor == "" {
			break
		}
	}
	slices.Reverse(all)
	for i := range all {
		all[i].session = c.ogmaID
	}
	return all, nil
}

// files groups a turn's edits by path, in the order the paths were first
// edited.
func (c *changeSet) files(turn int64) (paths []string, byPath map[string][]ogmaChange) {
	byPath = map[string][]ogmaChange{}
	for _, e := range c.byTurn[turn] {
		if _, ok := byPath[e.Path]; !ok {
			paths = append(paths, e.Path)
		}
		byPath[e.Path] = append(byPath[e.Path], e)
	}
	return paths, byPath
}

// standing is what a turn's edits of one file come to now: the edits in
// place or, when they were taken back, those that a redo puts back. Redoing
// adds edits to the log, so of those taken back only the latest that lead
// to one another count.
func standing(edits []ogmaChange) (chain []ogmaChange, reverted bool) {
	var back []ogmaChange
	for _, e := range edits {
		switch e.State {
		case "committed":
			chain = append(chain, e)
		case "reverted":
			back = append(back, e)
		}
	}
	if len(chain) > 0 || len(back) == 0 {
		return chain, false
	}
	i := len(back) - 1
	for i > 0 && leads(back[i-1], back[i]) {
		i--
	}
	return back[i:], true
}

// leads tells whether b starts from the text a left.
func leads(a, b ogmaChange) bool { return b.Before != nil && *b.Before == a.After }

// connected tells whether each edit starts from what the one before left:
// not so when something else changed the file in between.
func connected(chain []ogmaChange) bool {
	for i := 1; i < len(chain); i++ {
		if !leads(chain[i-1], chain[i]) {
			return false
		}
	}
	return true
}

// texts reads a file's text before the first edit of chain, nil when the
// file was not there, and after the last.
func (c *changeSet) texts(ctx context.Context, chain []ogmaChange) (before, after *string, err error) {
	read := func(e ogmaChange) (d struct{ Before, After *string }, err error) {
		err = c.ag.CallExtension(ctx, "_ogma/changes/diff", map[string]any{
			"sessionId": string(e.session), "changeId": e.ChangeID, "full": true,
		}, &d)
		if err == nil && d.After == nil {
			err = proto.Errorf("internal", "this version of Ogma does not give the text of a change")
		}
		return d, err
	}
	d, err := read(chain[0])
	if err != nil {
		return nil, nil, err
	}
	before, after = d.Before, d.After
	if len(chain) > 1 {
		if d, err = read(chain[len(chain)-1]); err != nil {
			return nil, nil, err
		}
		after = d.After
	}
	return before, after, nil
}

func (s *Server) changesList(ctx context.Context, sessionID string) ([]proto.ChangeTurn, error) {
	x, err := s.host.Session(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	if x.Engine != "" {
		return []proto.ChangeTurn{}, nil
	}
	set, err := s.changes(ctx, x)
	if err != nil {
		return nil, err
	}
	out := []proto.ChangeTurn{}
	for _, turn := range set.turns {
		paths, byPath := set.files(turn)
		t := proto.ChangeTurn{TurnSeq: turn}
		for _, path := range paths {
			chain, _ := standing(byPath[path])
			if len(chain) == 0 {
				continue
			}
			first, last := chain[0], chain[len(chain)-1]
			if first.Before != nil && *first.Before == last.After {
				continue // it came to nothing
			}
			f := proto.ChangeFile{Path: path}
			f.Added, f.Removed = s.countLines(ctx, set, chain)
			t.Files = append(t.Files, f)
		}
		if len(t.Files) > 0 {
			out = append(out, t)
		}
	}
	return out, nil
}

// countLines counts the lines chain adds and removes. Edits never change,
// so the counts are kept.
func (s *Server) countLines(ctx context.Context, set *changeSet, chain []ogmaChange) (added, removed int) {
	key := chain[0].ChangeID + chain[len(chain)-1].ChangeID
	s.mu.Lock()
	n, ok := s.lineCounts[key]
	s.mu.Unlock()
	if ok {
		return n[0], n[1]
	}
	before, after, err := set.texts(ctx, chain)
	if err != nil {
		return 0, 0 // the text is gone; the file is still listed
	}
	if before == nil {
		before = new(string)
	}
	n[0], n[1] = lineCounts(*before, *after)
	s.mu.Lock()
	s.lineCounts[key] = n
	s.mu.Unlock()
	return n[0], n[1]
}

// maxCompared bounds the work of lineCounts; a bigger change counts as all
// its lines replaced.
const maxCompared = 25_000_000

// lineCounts counts the lines added and removed between two texts.
func lineCounts(before, after string) (added, removed int) {
	a, b := splitLines(before), splitLines(after)
	for len(a) > 0 && len(b) > 0 && a[0] == b[0] {
		a, b = a[1:], b[1:]
	}
	for len(a) > 0 && len(b) > 0 && a[len(a)-1] == b[len(b)-1] {
		a, b = a[:len(a)-1], b[:len(b)-1]
	}
	if len(a)*len(b) > maxCompared {
		return len(b), len(a)
	}
	// The longest common subsequence, a row at a time.
	row := make([]int, len(b)+1)
	for _, left := range a {
		diag := 0
		for j, right := range b {
			old := row[j+1]
			if left == right {
				row[j+1] = diag + 1
			} else {
				row[j+1] = max(row[j], row[j+1])
			}
			diag = old
		}
	}
	return len(b) - row[len(b)], len(a) - row[len(b)]
}

// splitLines cuts text into lines that keep their line endings.
func splitLines(text string) []string {
	if text == "" {
		return nil
	}
	lines := strings.SplitAfter(text, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

func (s *Server) changesDiff(ctx context.Context, q proto.ChangeQuery) (proto.ChangeDiff, error) {
	if q.TurnSeq <= 0 || q.Path == "" {
		return proto.ChangeDiff{}, proto.Errorf("bad_request", "turnSeq and path are required")
	}
	x, err := s.host.Session(ctx, q.SessionID)
	if err != nil {
		return proto.ChangeDiff{}, err
	}
	set, err := s.changes(ctx, x)
	if err != nil {
		return proto.ChangeDiff{}, err
	}
	_, byPath := set.files(q.TurnSeq)
	chain, _ := standing(byPath[q.Path])
	if len(chain) == 0 {
		return proto.ChangeDiff{}, proto.Errorf("not_found", "turn %d did not change %s", q.TurnSeq, q.Path)
	}
	before, after, err := set.texts(ctx, chain)
	return host.TextDiff(q.Path, before, after), err
}

// changesApply takes back what a turn did to its files, or puts it back:
// all of them, or only q.Path. A file that changed since is left as it is
// and named in Conflicts.
func (s *Server) changesApply(ctx context.Context, q proto.ChangeQuery, redo bool) (proto.ChangeResult, error) {
	res := proto.ChangeResult{TurnSeq: q.TurnSeq, Path: q.Path}
	if q.TurnSeq <= 0 {
		return res, proto.Errorf("bad_request", "turnSeq must be positive")
	}
	x, err := s.host.Session(ctx, q.SessionID)
	if err != nil {
		return res, err
	}
	if s.isRunning(x.ID) {
		return res, errTurnRunning
	}
	set, err := s.changes(ctx, x)
	if err != nil {
		return res, err
	}
	paths, byPath := set.files(q.TurnSeq)
	if q.Path != "" {
		paths = slices.DeleteFunc(paths, func(p string) bool { return p != q.Path })
	}
	if len(paths) == 0 {
		return res, proto.Errorf("not_found", "turn %d has no such changes", q.TurnSeq)
	}
	method, event := "rollback", proto.EventChangesReverted
	if redo {
		method, event = "redo", proto.EventChangesRedone
	}
	var failed error
	for _, path := range paths {
		chain, reverted := standing(byPath[path])
		if len(chain) == 0 || reverted != redo {
			continue // already as asked
		}
		if !connected(chain) {
			res.Conflicts = append(res.Conflicts, path)
			continue
		}
		if !redo {
			slices.Reverse(chain) // the latest edit first
		}
		for _, e := range chain {
			if failed = set.restore(ctx, method, e, nil); failed != nil {
				break
			}
		}
		if errors.Is(failed, errChangedSince) {
			res.Conflicts, failed = append(res.Conflicts, path), nil
			continue
		}
		if failed != nil {
			break
		}
		res.Paths = append(res.Paths, path)
	}
	switch {
	case q.Path == "" && (failed != nil || len(res.Conflicts) > 0):
		// Not the whole turn: the log tells of each file restored.
		for _, path := range res.Paths {
			_ = s.host.Record(ctx, x.ID, event, proto.ChangeResult{TurnSeq: q.TurnSeq, Path: path, Paths: []string{path}})
		}
	case failed == nil && len(res.Conflicts) == 0:
		_ = s.host.Record(ctx, x.ID, event, res)
	}
	return res, failed
}

// changesRevertHunk puts back the old lines of one hunk of what a turn did
// to a file, as a further edit of the turn, which still reverts whole.
func (s *Server) changesRevertHunk(ctx context.Context, q proto.HunkQuery) (proto.ChangeResult, error) {
	return s.changesAmend(ctx, q.ChangeQuery, func(set *changeSet, chain []ogmaChange, reverted bool) (*string, error) {
		if reverted || !connected(chain) {
			return nil, errChangedSince
		}
		before, after, err := set.texts(ctx, chain)
		if err != nil {
			return nil, err
		}
		old := ""
		if before != nil {
			old = *before
		}
		next, ok := withoutHunk(old, *after, q)
		if !ok {
			return nil, proto.Errorf("bad_request", "the hunk is not within the turn's change")
		}
		if next == "" && before == nil {
			return nil, nil // All of a new file: the file goes.
		}
		return &next, nil
	})
}

// changesRedoHunk undoes the last changesRevertHunk of a file: that was the
// turn's last edit of it, so the text it started from is the one wanted.
func (s *Server) changesRedoHunk(ctx context.Context, q proto.ChangeQuery) (proto.ChangeResult, error) {
	return s.changesAmend(ctx, q, func(set *changeSet, chain []ogmaChange, reverted bool) (*string, error) {
		if reverted {
			return nil, nil
		}
		last := chain[len(chain)-1:]
		if len(chain) < 2 || !connected(chain) {
			return nil, errChangedSince
		}
		before, _, err := set.texts(ctx, last)
		if err == nil && before == nil {
			err = errChangedSince
		}
		return before, err
	})
}

// changesAmend has a file hold what text makes of a turn's edits of it, or
// without any takes them all back, or puts them back when they were.
func (s *Server) changesAmend(ctx context.Context, q proto.ChangeQuery, text func(set *changeSet, chain []ogmaChange, reverted bool) (*string, error)) (proto.ChangeResult, error) {
	res := proto.ChangeResult{TurnSeq: q.TurnSeq, Path: q.Path}
	if q.TurnSeq <= 0 || q.Path == "" {
		return res, proto.Errorf("bad_request", "turnSeq and path are required")
	}
	x, err := s.host.Session(ctx, q.SessionID)
	if err != nil {
		return res, err
	}
	if s.isRunning(x.ID) {
		return res, errTurnRunning
	}
	set, err := s.changes(ctx, x)
	if err != nil {
		return res, err
	}
	_, byPath := set.files(q.TurnSeq)
	chain, reverted := standing(byPath[q.Path])
	if len(chain) == 0 {
		return res, proto.Errorf("not_found", "turn %d did not change %s", q.TurnSeq, q.Path)
	}
	next, err := text(set, chain, reverted)
	if err == nil && next == nil {
		return s.changesApply(ctx, q, reverted)
	}
	if err == nil {
		err = set.restore(ctx, "amend", chain[len(chain)-1], next)
	}
	if errors.Is(err, errChangedSince) {
		res.Conflicts = []string{q.Path}
		return res, nil
	}
	if err != nil {
		return res, err
	}
	res.Paths = []string{q.Path}
	return res, s.host.Record(ctx, x.ID, proto.EventChangesPatched, res)
}

// withoutHunk is after with the lines of one hunk as they were in before;
// ok is false when the hunk does not lie within both.
func withoutHunk(before, after string, q proto.HunkQuery) (text string, ok bool) {
	old, cur := splitLines(before), splitLines(after)
	from, at := max(q.OldStart-1, 0), max(q.NewStart-1, 0)
	if q.OldLen < 0 || q.NewLen < 0 || from+q.OldLen > len(old) || at+q.NewLen > len(cur) {
		return "", false
	}
	return strings.Join(slices.Concat(cur[:at], old[from:from+q.OldLen], cur[at+q.NewLen:]), ""), true
}

var (
	// errChangedSince is a file not being as the edit left it.
	errChangedSince = errors.New("the file changed since")
	errTurnRunning  = proto.Errorf("busy", "wait for the running turn to end")
)

// restore has Ogma roll back, redo or amend one edit; text is what amend
// leaves in the file. Ogma lets go of a run just after it says the turn
// ended, so a refusal for that is tried again for a moment.
func (c *changeSet) restore(ctx context.Context, action string, e ogmaChange, text *string) error {
	params := map[string]any{"sessionId": string(e.session), "changeId": e.ChangeID}
	if text != nil {
		params["text"] = *text
	}
	var err error
	for try := 0; try < 20; try++ {
		err = c.ag.CallExtension(ctx, "_ogma/changes/"+action, params, nil)
		if err == nil || !strings.Contains(err.Error(), "Finish or cancel running tasks") {
			break
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
	if err != nil && strings.Contains(err.Error(), "File changed after") {
		return errChangedSince
	}
	return err
}

// changePaths names the files of the edits ids, each once.
func changePaths(all []ogmaChange, ids []string) []string {
	var out []string
	for _, c := range all {
		if slices.Contains(ids, c.ChangeID) && !slices.Contains(out, c.Path) {
			out = append(out, c.Path)
		}
	}
	return out
}
