package view

import (
	"context"
	"errors"
	"os"

	"github.com/shqingda/versta/host"
)

// LegacyInspectResult holds read-only records found in a legacy SQLite file.
type LegacyInspectResult struct {
	Path      string                `json:"path"`
	Sessions  []host.LegacySession  `json:"sessions,omitempty"`
	Notes     []host.LegacyNote     `json:"notes,omitempty"`
	Adoptions []host.LegacyAdoption `json:"adoptions,omitempty"`
}

// PickLegacyDB asks the user for a legacy Stratum/Electron SQLite database and
// inspects it read-only without modifying the file.
func (v *Versta) PickLegacyDB(ctx context.Context) (*LegacyInspectResult, error) {
	if v.s.host == nil {
		return nil, errNoRequest
	}
	paths, err := v.s.host.ChooseFiles(ctx)
	if err != nil || len(paths) == 0 {
		return nil, err
	}
	return v.InspectLegacyDB(ctx, paths[0])
}

// InspectLegacyDB reads Stratum sessions, Electron project notes/drafts, and
// unfinished adoption records from dbPath without modifying the database.
func (v *Versta) InspectLegacyDB(ctx context.Context, dbPath string) (*LegacyInspectResult, error) {
	res := &LegacyInspectResult{Path: dbPath}
	var sessionsErr, notesErr, adoptionsErr error
	res.Sessions, sessionsErr = host.ListStratumSessions(ctx, dbPath)
	res.Notes, notesErr = host.ReadLegacyNotesFromDB(ctx, dbPath)
	res.Adoptions, adoptionsErr = host.ReadLegacyAdoptionsFromDB(ctx, dbPath)
	if sessionsErr != nil && notesErr != nil && adoptionsErr != nil {
		return nil, errors.Join(sessionsErr, notesErr, adoptionsErr)
	}
	return res, nil
}

// ExportLegacyNotes writes rescued notes/drafts to a user-chosen folder,
// splitting large exports into sequential parts when needed.
func (v *Versta) ExportLegacyNotes(ctx context.Context, name, text, ext string) ([]string, error) {
	if v.s.host == nil {
		return nil, errNoRequest
	}
	dir, err := v.s.host.ChooseFolder(ctx)
	if err != nil || dir == "" {
		return nil, err
	}
	parts, err := host.ChunkLegacyNoteExport(name, text, ext, 0)
	if err != nil {
		return nil, err
	}
	written := make([]string, 0, len(parts))
	for _, p := range parts {
		target := freePath(dir, p.Name)
		f, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return written, err
		}
		_, writeErr := f.WriteString(p.Text)
		if err := errors.Join(writeErr, f.Close()); err != nil {
			_ = os.Remove(target)
			return written, err
		}
		written = append(written, target)
	}
	return written, nil
}

// InspectLegacyAdoption checks the live Git merge state of a legacy adoption.
func (v *Versta) InspectLegacyAdoption(ctx context.Context, a host.LegacyAdoption) host.LegacyAdoptionStatus {
	return host.InspectLegacyAdoption(ctx, a)
}

// ResolveLegacyAdoption resolves one conflicted file ("ours", "theirs", or "").
func (v *Versta) ResolveLegacyAdoption(ctx context.Context, a host.LegacyAdoption, relPath, side string) (host.LegacyAdoptionStatus, error) {
	return host.ResolveLegacyAdoptionFile(ctx, a, relPath, side)
}

// CompleteLegacyAdoption finishes a verified legacy adoption merge.
func (v *Versta) CompleteLegacyAdoption(ctx context.Context, a host.LegacyAdoption) error {
	return host.CompleteLegacyAdoption(ctx, a)
}

// AbortLegacyAdoption safely undoes a verified legacy adoption merge.
func (v *Versta) AbortLegacyAdoption(ctx context.Context, a host.LegacyAdoption) error {
	return host.AbortLegacyAdoption(ctx, a)
}
