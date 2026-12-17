package safety

import (
	"context"
	"reflect"
	"time"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/internal/storage"
)

type WritePort interface {
	CreateBackup(context.Context, core.RepositoryIdentity, string, core.CommitID) error
	ReadBackup(context.Context, core.RepositoryIdentity, string) (core.CommitID, error)
	LookupBranch(context.Context, core.RepositoryIdentity, string) (core.CommitID, bool, error)
	RemoveWorktree(context.Context, core.RepositoryIdentity, core.WorktreeRecord) error
	ObserveRemoval(context.Context, core.RepositoryIdentity, core.WorktreeRecord) (core.RemovalFacts, error)
}
type CleanupManager struct {
	Engine *Engine
	Writes WritePort
}
type ExecuteOptions struct{ Confirm, DryRun bool }

func (c *CleanupManager) Execute(ctx context.Context, entry, id string, options ExecuteOptions) (op storage.Operation, err error) {
	if c == nil || c.Engine == nil || c.Writes == nil {
		return op, blocked("INVALID_ARGUMENT")
	}
	if !options.DryRun && !options.Confirm {
		return op, blocked("NOT_AUTHORIZED")
	}
	j, op, s, err := c.Engine.Load(ctx, entry, id)
	if err != nil {
		return op, err
	}
	// Dry Run also acquires a Guardian lock and may persist invalidation.
	if err = CheckWritePlatform(s.Worktree.Path.Absolute, s.Repository.CommonGitDir.Absolute); err != nil {
		return op, err
	}
	lease, err := j.AcquireLease()
	if err != nil {
		return op, err
	}
	defer func() {
		if unlockErr := lease.Release(); unlockErr != nil && err == nil {
			if op.State == "REMOVED" {
				err = blocked("RESULT_UNCERTAIN")
			} else {
				err = unlockErr
			}
		}
	}()
	return c.executeLocked(ctx, j, lease, id, options.DryRun, nil)
}

func (c *CleanupManager) executeLocked(ctx context.Context, j *storage.Journal, lease *storage.Lease, id string, dryRun bool, grant *cleanupGrant) (op storage.Operation, err error) {
	if err = lease.Check(j); err != nil {
		return op, err
	}
	if err = ctx.Err(); err != nil {
		return op, err
	}
	op, err = j.Read(id)
	if err != nil {
		return op, err
	}
	if grant != nil {
		if err = grant.consume(j, lease, op); err != nil {
			return op, err
		}
	}
	if grant == nil && op.State == "PREVIEWED" {
		snapshot, err := Decode(op)
		if err != nil {
			return op, err
		}
		if err := requireNoFinishConflict(ctx, j, lease, snapshot.Repository, c.Engine.Port); err != nil {
			return op, err
		}
	}
	s, err := c.Engine.validatePreview(ctx, j, lease, op)
	if err != nil {
		return op, err
	}
	if dryRun {
		return op, nil
	}
	if err = ctx.Err(); err != nil {
		return op, err
	}
	ref := "refs/wtg/backup/" + id
	preparing, err := j.AppendCleanupLocked(lease, op, "PREPARING", ref, "")
	if err != nil {
		return op, err
	}
	op = preparing
	fail := func(state, code string, cause error) (storage.Operation, error) {
		saved, saveErr := j.AppendCleanupLocked(lease, op, state, ref, code)
		if saveErr != nil {
			return op, blocked("RESULT_UNCERTAIN")
		}
		op = saved
		if cause != nil {
			return op, cause
		}
		return op, blocked(code)
	}
	// CAS creation rejects even an existing same-OID Ref (including journal rollback).
	if err = lease.Check(j); err != nil {
		return op, err
	}
	if err = ctx.Err(); err != nil {
		return fail("INVALIDATED", Code(err), err)
	}
	if err = c.Writes.CreateBackup(ctx, s.Repository, id, s.Source.Commit); err != nil {
		return fail("NEEDS_REVIEW", Code(err), blocked("RESULT_UNCERTAIN"))
	}
	backup, readErr := c.Writes.ReadBackup(ctx, s.Repository, id)
	if readErr != nil || backup != s.Source.Commit {
		return fail("NEEDS_REVIEW", "BACKUP_REF_INVALID", blocked("RESULT_UNCERTAIN"))
	}
	fresh, observeErr := c.Engine.Observe(ctx, s.Worktree.Path.Absolute, s.Worktree.Path.Absolute, s.Target.CanonicalRef)
	if observeErr != nil {
		return fail("INVALIDATED", Code(observeErr), observeErr)
	}
	if !Equal(s, fresh) || len(Reasons(fresh)) > 0 {
		return fail("INVALIDATED", "PREVIEW_CHANGED", nil)
	}
	removing, err := j.AppendCleanupLocked(lease, op, "REMOVING", ref, "")
	if err != nil {
		return op, blocked("RESULT_UNCERTAIN")
	}
	op = removing
	// Keep this scan's metadata fence and scan again after all slow Ref checks.
	files, fileErr := c.Engine.Port.InspectFiles(ctx, s.Repository, s.Worktree)
	if fileErr != nil {
		return fail("INVALIDATED", Code(fileErr), fileErr)
	}
	if !reflect.DeepEqual(files, s.Files) {
		return fail("INVALIDATED", "PREVIEW_CHANGED", nil)
	}
	if err = c.Engine.MetadataFence(ctx, s); err != nil {
		return fail("INVALIDATED", Code(err), err)
	}
	if err = ProtectPaths(s.Worktree.Path.Absolute, s.Repository.CommonGitDir.Absolute); err != nil {
		return fail("INVALIDATED", Code(err), err)
	}
	backup, readErr = c.Writes.ReadBackup(ctx, s.Repository, id)
	if readErr != nil || backup != s.Source.Commit {
		return fail("NEEDS_REVIEW", "BACKUP_REF_INVALID", blocked("RESULT_UNCERTAIN"))
	}
	if grant != nil {
		if err := grant.target.recheckFiles(ctx, s, c.Engine.Port); err != nil {
			return fail("INVALIDATED", Code(err), err)
		}
	}
	files, fileErr = c.Engine.Port.InspectFiles(ctx, s.Repository, s.Worktree)
	if fileErr != nil {
		return fail("INVALIDATED", Code(fileErr), fileErr)
	}
	if !reflect.DeepEqual(files, s.Files) {
		return fail("INVALIDATED", "PREVIEW_CHANGED", nil)
	}
	if grant != nil {
		if err := grant.target.recheckAfterSourceScan(ctx, s.Repository, c.Engine.Port); err != nil {
			return fail("INVALIDATED", Code(err), err)
		}
	}
	if err = ProtectPaths(s.Worktree.Path.Absolute, s.Repository.CommonGitDir.Absolute); err != nil {
		return fail("INVALIDATED", Code(err), err)
	}
	if err = ctx.Err(); err != nil {
		return fail("INVALIDATED", Code(err), err)
	}
	if err = lease.Check(j); err != nil {
		return op, blocked("RESULT_UNCERTAIN")
	}
	removeErr := c.Writes.RemoveWorktree(ctx, s.Repository, s.Worktree)
	// Use the parent's verification window when cleanup is part of Finish.
	var checkCtx context.Context
	if grant != nil {
		checkCtx = grant.verify
	} else {
		var cancel context.CancelFunc
		checkCtx, cancel = context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer cancel()
	}
	facts, checkErr := c.Writes.ObserveRemoval(checkCtx, s.Repository, s.Worktree)
	backup, readErr = c.Writes.ReadBackup(checkCtx, s.Repository, id)
	if removeErr != nil || checkErr != nil || readErr != nil || checkCtx.Err() != nil || !facts.PathAbsent || facts.Registered || !facts.BranchExists || facts.BranchCommit != s.Source.Commit || backup != s.Source.Commit {
		return fail("NEEDS_REVIEW", "REMOVAL_UNCONFIRMED", blocked("RESULT_UNCERTAIN"))
	}
	completed, saveErr := j.AppendCleanupLocked(lease, op, "REMOVED", ref, "")
	if saveErr != nil {
		return op, blocked("RESULT_UNCERTAIN")
	}
	return completed, nil
}
