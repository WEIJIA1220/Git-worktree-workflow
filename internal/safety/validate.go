package safety

import (
	"context"
	"time"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/internal/storage"
)

func (e *Engine) Load(ctx context.Context, entry, id string) (*storage.Journal, storage.Operation, Snapshot, error) {
	d, err := e.Port.Discover(ctx, entry)
	if err != nil {
		return nil, storage.Operation{}, Snapshot{}, err
	}
	j := storage.New(d.Repository.CommonGitDir.Absolute)
	op, err := j.Read(id)
	if err != nil {
		return nil, op, Snapshot{}, err
	}
	s, err := Decode(op)
	if err != nil {
		return nil, op, s, err
	}
	if core.SameRepository(d.Repository, s.Repository) != core.IdentityMatchMatch || d.Repository.CommonGitDir.Absolute != s.Repository.CommonGitDir.Absolute {
		return nil, op, s, blocked("REPOSITORY_MISMATCH")
	}
	return j, op, s, nil
}

// ValidatePreview requires the caller to hold the repository Guardian lock.
// Failure consumes the preview when evidence can no longer authorize removal.
func (e *Engine) ValidatePreview(ctx context.Context, j *storage.Journal, op storage.Operation) (Snapshot, error) {
	return e.validatePreview(ctx, j, nil, op)
}

func (e *Engine) validatePreview(ctx context.Context, j *storage.Journal, lease *storage.Lease, op storage.Operation) (Snapshot, error) {
	s, err := Decode(op)
	if err != nil {
		return s, err
	}
	if op.State != "PREVIEWED" {
		return s, blocked("PREVIEW_CONSUMED")
	}
	invalidate := func(code string) (Snapshot, error) {
		_, writeErr := appendCleanup(j, lease, op, "INVALIDATED", op.BackupRef, code)
		if writeErr != nil {
			return Snapshot{}, writeErr
		}
		return Snapshot{}, blocked(code)
	}
	now := time.Now().UTC()
	if now.Before(op.CreatedAt) || now.Sub(op.CreatedAt) > PreviewTTL {
		return invalidate("PREVIEW_EXPIRED")
	}
	if len(Reasons(s)) > 0 || len(s.Reasons) > 0 {
		return invalidate("SAFETY_REFUSED")
	}
	if err = ProtectPaths(s.Worktree.Path.Absolute, s.Repository.CommonGitDir.Absolute); err != nil {
		return invalidate("PROTECTED_PATH")
	}
	fresh, err := e.Observe(ctx, s.Worktree.Path.Absolute, s.Worktree.Path.Absolute, s.Target.CanonicalRef)
	if err != nil {
		_, writeErr := appendCleanup(j, lease, op, "INVALIDATED", op.BackupRef, Code(err))
		if writeErr != nil {
			return Snapshot{}, writeErr
		}
		return Snapshot{}, err
	}
	if !Equal(s, fresh) || len(fresh.Reasons) > 0 {
		return invalidate("PREVIEW_CHANGED")
	}
	if lease != nil {
		now = time.Now().UTC()
		if now.Before(op.CreatedAt) || now.Sub(op.CreatedAt) > PreviewTTL {
			return invalidate("PREVIEW_EXPIRED")
		}
	}
	return fresh, nil
}

func appendCleanup(j *storage.Journal, lease *storage.Lease, op storage.Operation, state, backup, reason string) (storage.Operation, error) {
	if lease != nil {
		return j.AppendCleanupLocked(lease, op, state, backup, reason)
	}
	return j.Append(op, state, backup, reason)
}
