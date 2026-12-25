package store

import (
	"context"
	"time"
)

func laterTime(ms int64) time.Time {
	if ms == 0 {
		return time.Time{}
	}
	return time.UnixMilli(ms)
}

// SetLater sets until when a session is snoozed and when it goes on by
// itself; nil leaves one as it is, the zero time takes it back.
func (s *Store) SetLater(ctx context.Context, id string, snooze, resume *time.Time) error {
	ms := func(t *time.Time) any {
		switch {
		case t == nil:
			return nil
		case t.IsZero():
			return 0
		}
		return t.UnixMilli()
	}
	ok, err := changed(s.db.ExecContext(ctx, `UPDATE sessions SET snoozed_until=COALESCE(?,snoozed_until), resume_at=COALESCE(?,resume_at) WHERE id=?`, ms(snooze), ms(resume), id))
	if err == nil && !ok {
		err = ErrNotFound
	}
	return err
}

// ClearLater takes back both times and reports whether there was one.
func (s *Store) ClearLater(ctx context.Context, id string) (bool, error) {
	return changed(s.db.ExecContext(ctx, `UPDATE sessions SET snoozed_until=0, resume_at=0 WHERE id=? AND (snoozed_until>0 OR resume_at>0)`, id))
}

// ResumesDue are the sessions that go on by itself by now, with their times.
func (s *Store) ResumesDue(ctx context.Context, now time.Time) (map[string]time.Time, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, resume_at FROM sessions WHERE resume_at>0 AND resume_at<=?`, now.UnixMilli())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	due := map[string]time.Time{}
	for rows.Next() {
		var id string
		var at int64
		if err := rows.Scan(&id, &at); err != nil {
			return nil, err
		}
		due[id] = time.UnixMilli(at)
	}
	return due, rows.Err()
}

// ClaimResume takes a session's time back if it is still at, so that it goes
// on once.
func (s *Store) ClaimResume(ctx context.Context, id string, at time.Time) (bool, error) {
	return changed(s.db.ExecContext(ctx, `UPDATE sessions SET resume_at=0 WHERE id=? AND resume_at=?`, id, at.UnixMilli()))
}

// PendingResumes counts the sessions that go on by themselves later.
func (s *Store) PendingResumes(ctx context.Context) (n int, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT count(*) FROM sessions WHERE resume_at>0`).Scan(&n)
	return n, err
}
