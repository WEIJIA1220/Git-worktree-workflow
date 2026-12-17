package safety

import (
	"context"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"time"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/internal/storage"
)

type RecoveryPort interface {
	WritePort
	InspectRestorePath(context.Context, string) (core.RestorePathFacts, error)
	AddWorktree(context.Context, core.RepositoryIdentity, string, string, core.CommitID, bool) error
}
type RecoveryManager struct {
	Engine *Engine
	Writes RecoveryPort
}
type RestoreOptions struct{ Confirm, RebuildBranch bool }

func (r *RecoveryManager) Preflight(ctx context.Context, entry, id string, op storage.Operation, s Snapshot, rebuildAuthorized bool) (bool, error) {
	if op.State != "REMOVED" {
		return false, blocked("RESTORE_STATE_REFUSED")
	}
	if len(Reasons(s)) > 0 || len(s.Reasons) > 0 || op.BackupRef != "refs/wtg/backup/"+id {
		return false, blocked("SAFETY_REFUSED")
	}
	if err := CheckWritePlatform(s.Worktree.Path.Absolute, s.Repository.CommonGitDir.Absolute); err != nil {
		return false, err
	}
	backup, err := r.Writes.ReadBackup(ctx, s.Repository, id)
	if err != nil {
		return false, err
	}
	if backup != s.Source.Commit {
		return false, blocked("BACKUP_REF_INVALID")
	}
	objects, err := r.Engine.Port.InspectCheckoutObjects(ctx, s.Repository, s.Source.Commit)
	if err != nil {
		return false, err
	}
	if !objects.Checked || objects.RootTree != s.Files.Checkout.RootTree || objects.StorageKind != "LOCAL" || len(objects.Transformations) > 0 {
		return false, blocked("RESTORE_CHECKOUT_UNSUPPORTED")
	}
	for _, entry := range objects.Entries {
		if entry.Mode == "160000" || entry.Mode == "120000" {
			return false, blocked("RESTORE_CHECKOUT_UNSUPPORTED")
		}
	}
	path, err := r.Writes.InspectRestorePath(ctx, s.Worktree.Path.Absolute)
	if err != nil {
		return false, err
	}
	if path.Exists {
		return false, blocked("PATH_OCCUPIED")
	}
	if path.ParentIdentity.State != "AVAILABLE" || path.ParentIdentity != s.Files.ParentIdentity {
		return false, blocked("RESTORE_PARENT_CHANGED")
	}
	listed, err := core.NewWorktreeManager(r.Engine.Port).List(ctx, entry)
	if err != nil {
		return false, err
	}
	if core.SameRepository(listed.Repository, s.Repository) != core.IdentityMatchMatch {
		return false, blocked("REPOSITORY_MISMATCH")
	}
	for _, w := range listed.Records {
		if w.Registration != core.RegistrationRegistered || len(w.Diagnostics) > 0 || w.DirectoryIdentity.State != "AVAILABLE" || w.GitDir.AbsoluteState != "AVAILABLE" {
			return false, blocked("WORKTREE_REGISTRATION")
		}
		a, b := filepath.Clean(w.RegisteredPath), filepath.Clean(s.Worktree.Path.Absolute)
		if a == b || runtime.GOOS == "windows" && strings.EqualFold(a, b) {
			return false, blocked("PATH_OCCUPIED")
		}
		if w.Head.BranchRef == s.Source.CanonicalRef {
			return false, blocked("BRANCH_CHECKED_OUT")
		}
	}
	oid, exists, err := r.Writes.LookupBranch(ctx, s.Repository, s.Source.CanonicalRef)
	if err != nil {
		return false, err
	}
	if exists && oid != s.Source.Commit {
		return false, blocked("BRANCH_CONFLICT")
	}
	if !exists && !rebuildAuthorized {
		return false, blocked("BRANCH_REBUILD_AUTHORIZATION_REQUIRED")
	}
	return !exists, nil
}

func (r *RecoveryManager) Restore(ctx context.Context, entry, id string, options RestoreOptions) (op storage.Operation, err error) {
	if r == nil || r.Engine == nil || r.Writes == nil {
		return op, blocked("INVALID_ARGUMENT")
	}
	if !options.Confirm {
		return op, blocked("NOT_AUTHORIZED")
	}
	j, op, s, err := r.Engine.Load(ctx, entry, id)
	if err != nil {
		return op, err
	}
	if err = CheckWritePlatform(s.Worktree.Path.Absolute, s.Repository.CommonGitDir.Absolute); err != nil {
		return op, err
	}
	lease, err := j.AcquireLease()
	if err != nil {
		return op, err
	}
	defer func() {
		if unlockErr := lease.Release(); unlockErr != nil && err == nil {
			if op.State == "RESTORED" {
				err = blocked("RESULT_UNCERTAIN")
			} else {
				err = unlockErr
			}
		}
	}()
	op, err = j.Read(id)
	if err != nil {
		return op, err
	}
	if op.State != "REMOVED" {
		return op, blocked("RESTORE_STATE_REFUSED")
	}
	if err = requireNoFinishConflict(ctx, j, lease, s.Repository, r.Engine.Port); err != nil {
		return op, err
	}
	rebuild, err := r.Preflight(ctx, entry, id, op, s, options.RebuildBranch)
	if err != nil {
		return op, err
	}
	// Repeat all preconditions immediately before recording the mutation intent;
	// preview expiry/Target movement are irrelevant to limited reconstruction.
	again, err := r.Preflight(ctx, entry, id, op, s, options.RebuildBranch)
	if err != nil {
		return op, err
	}
	if again != rebuild {
		return op, blocked("BRANCH_CONFLICT")
	}
	if err = ctx.Err(); err != nil {
		return op, err
	}
	op, err = j.AppendCleanupLocked(lease, op, "RESTORING", op.BackupRef, "")
	if err != nil {
		return op, err
	}
	addErr := r.Writes.AddWorktree(ctx, s.Repository, s.Worktree.Path.Absolute, s.Source.CanonicalRef, s.Source.Commit, rebuild)
	checkCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 60*time.Second)
	defer cancel()
	checkErr := r.VerifyRestored(checkCtx, entry, id, s)
	if addErr != nil || checkErr != nil {
		saved, saveErr := j.AppendCleanupLocked(lease, op, "RESTORE_NEEDS_REVIEW", op.BackupRef, "RESTORE_UNCONFIRMED")
		if saveErr == nil {
			op = saved
		}
		return op, blocked("RESULT_UNCERTAIN")
	}
	restored, saveErr := j.AppendCleanupLocked(lease, op, "RESTORED", op.BackupRef, "")
	if saveErr != nil {
		return op, blocked("RESULT_UNCERTAIN")
	}
	return restored, nil
}

func (r *RecoveryManager) VerifyRestored(ctx context.Context, entry, id string, s Snapshot) error {
	result, err := core.NewWorktreeManager(r.Engine.Port).Inspect(ctx, entry, s.Worktree.Path.Absolute)
	if err != nil {
		return err
	}
	if core.SameRepository(result.Repository, s.Repository) != core.IdentityMatchMatch || len(result.Records) != 1 {
		return blocked("RESTORE_UNCONFIRMED")
	}
	w := result.Records[0]
	if w.MetadataState != "COMPLETE" || w.Head.Detached || w.Head.Commit != s.Source.Commit || w.Head.BranchRef != s.Source.CanonicalRef || len(w.BranchWorktrees) != 1 || w.IsLinked == nil || !*w.IsLinked {
		return blocked("RESTORE_UNCONFIRMED")
	}
	files, err := r.Engine.Port.InspectFiles(ctx, result.Repository, w)
	if err != nil {
		return err
	}
	check := s
	check.Worktree = w
	check.Files = files
	if len(Reasons(check)) > 0 {
		return blocked("RESTORE_UNCONFIRMED")
	}
	final, err := core.NewWorktreeManager(r.Engine.Port).Inspect(ctx, entry, s.Worktree.Path.Absolute)
	if err != nil {
		return err
	}
	if len(final.Records) != 1 || !reflect.DeepEqual(final.Records[0], w) || final.Records[0].Locked == nil || *final.Records[0].Locked {
		return blocked("RESTORE_UNCONFIRMED")
	}
	backup, err := r.Writes.ReadBackup(ctx, s.Repository, id)
	if err != nil {
		return err
	}
	if backup != s.Source.Commit {
		return blocked("BACKUP_REF_INVALID")
	}
	return nil
}
