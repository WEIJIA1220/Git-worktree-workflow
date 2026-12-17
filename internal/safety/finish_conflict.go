package safety

import (
	"context"
	"errors"
	"path/filepath"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/internal/storage"
)

type finishConflictPort interface {
	InspectFinishMergeState(context.Context, core.RepositoryIdentity, core.WorktreeRecord) (core.FinishMergeState, error)
}

// No checked Target means there is no preview to persist. Still apply the
// same gate in a repository that already has Protected Finish history.
func checkExistingFinishConflict(ctx context.Context, repo core.RepositoryIdentity, port core.WorktreePort) (err error) {
	if !filepath.IsAbs(repo.CommonGitDir.Absolute) {
		return nil
	}
	j := storage.New(repo.CommonGitDir.Absolute)
	exists, err := j.HasFinishHistory()
	if err != nil || !exists {
		return err
	}
	if err := CheckWritePlatform(repo.CommonGitDir.Absolute); err != nil {
		return err
	}
	lease, err := j.AcquireLease()
	if err != nil {
		return err
	}
	defer func() {
		if releaseErr := lease.Release(); err == nil {
			err = releaseErr
		}
	}()
	return requireNoFinishConflict(ctx, j, lease, repo, port)
}

func requireNoFinishConflict(ctx context.Context, j *storage.Journal, lease *storage.Lease, repo core.RepositoryIdentity, port core.WorktreePort) error {
	// Several historical conflict records may refer to the same still-registered
	// Target. Read that Target once within the current repository lease.
	type targetIdentity struct {
		path, gitDir     string
		directory, admin core.DirectoryIdentity
	}
	checked := make(map[targetIdentity]bool)
	return j.VisitPendingFinishMerges(ctx, lease, func(op storage.Operation) error {
		facts, err := decodeFinishSnapshot(op.Snapshot)
		if err != nil {
			return err
		}
		if facts.Mode != finishMergeCommit {
			return nil
		}
		if !sameFinishRepository(repo, facts.Merge.Analysis.Repository) {
			return blocked("JOURNAL_CORRUPT")
		}
		w := facts.Target
		key := targetIdentity{path: w.RegisteredPath, gitDir: w.GitDir.Absolute, directory: w.DirectoryIdentity, admin: facts.TargetPolicy.GitDirIdentity}
		if checked[key] {
			return nil
		}
		if err := checkFinishConflictTarget(ctx, repo, w, facts.TargetPolicy.GitDirIdentity, port); err != nil {
			return err
		}
		checked[key] = true
		return nil
	})
}

func checkFinishConflictTarget(ctx context.Context, repo core.RepositoryIdentity, target core.WorktreeRecord, gitDir core.DirectoryIdentity, port core.WorktreePort) error {
	observer, ok := port.(finishConflictPort)
	if !ok {
		return blocked("CONFLICT_CHECK_FAILED")
	}
	// Use the current registration. A manual conflict resolution may already
	// have advanced the old Target's HEAD without changing its identity.
	repo.EntryPath.Absolute = target.Path.Absolute
	registrations, err := port.ListWorktrees(ctx, repo)
	if err != nil {
		return finishConflictCheckError(err)
	}
	for _, record := range registrations {
		if record.RegisteredPath != target.RegisteredPath {
			continue
		}
		w, err := port.InspectWorktree(ctx, repo, record)
		if err != nil {
			return finishConflictCheckError(err)
		}
		if w.Registration != core.RegistrationRegistered || w.MetadataState != "COMPLETE" ||
			w.DirectoryIdentity.State != "AVAILABLE" || w.DirectoryIdentity != target.DirectoryIdentity ||
			w.Path.Absolute != target.Path.Absolute || w.GitDir.Absolute != target.GitDir.Absolute ||
			w.CommonGitDir.Absolute != repo.CommonGitDir.Absolute {
			return blocked("CONFLICT_CHECK_FAILED")
		}
		facts, err := observer.InspectFinishMergeState(ctx, repo, w)
		if err != nil {
			return finishConflictCheckError(err)
		}
		if gitDir.State != "AVAILABLE" || facts.GitDirIdentity != gitDir {
			return blocked("CONFLICT_CHECK_FAILED")
		}
		if facts.MergeHead != "" || facts.Unmerged || facts.Active {
			return blocked("MERGE_IN_PROGRESS")
		}
		return ctx.Err()
	}
	return blocked("CONFLICT_CHECK_FAILED")
}

func finishConflictCheckError(err error) error {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return blocked("CONFLICT_CHECK_FAILED")
}
