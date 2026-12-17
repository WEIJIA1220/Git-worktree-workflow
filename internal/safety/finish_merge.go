package safety

import (
	"bytes"
	"context"
	"reflect"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/internal/storage"
)

type FinishMergePort interface {
	FastForwardFinish(context.Context, core.RepositoryIdentity, core.WorktreeRecord, core.CommitID, core.FinishPolicy) (core.GitCommandResult, error)
}

type finishCommitWriter interface {
	MergeCommitFinish(context.Context, core.RepositoryIdentity, core.WorktreeRecord, core.CommitID, core.FinishCommitPolicy) (core.GitCommandResult, error)
}

// mergeFinish advances the consumed parent only after checking the fixed result.
func mergeFinish(ctx, verify context.Context, port FinishFactsPort, writer FinishMergePort, lease *finishLease, op storage.Operation, before FinishFacts) (storage.Operation, FinishFacts, error) {
	a := before.Merge.Analysis
	if op.State != "EXECUTING" || !finishPlanEligible(before) || lease == nil {
		return op, FinishFacts{}, blocked("NOT_AUTHORIZED")
	}
	if err := lease.check(a.Repository); err != nil {
		return op, FinishFacts{}, err
	}
	raw, err := encodeFinishSnapshot(before)
	if err != nil || !bytes.Equal(raw, op.Snapshot) {
		return op, FinishFacts{}, blocked("JOURNAL_CHANGED")
	}
	current, err := lease.journal.ReadFinish(op.ID)
	if err != nil || current.Digest != op.Digest || current.State != "EXECUTING" {
		return op, FinishFacts{}, blocked("JOURNAL_CHANGED")
	}
	outcome := "ALREADY_CONTAINED"
	check := ctx
	if before.Plan == fastForward || before.Plan == mergeRequired {
		commitWriter, supportsCommit := writer.(finishCommitWriter)
		if writer == nil || before.Plan == mergeRequired && !supportsCommit {
			return op, FinishFacts{}, blocked("UNSUPPORTED_CAPABILITY")
		}
		if err := ctx.Err(); err != nil {
			return op, FinishFacts{}, err
		}
		writing, err := lease.journal.RecordFinish(lease.lock, op, "MERGING", storage.FinishEvent{}, "")
		if err != nil {
			return op, FinishFacts{}, err
		}
		op = writing
		if err := lease.check(a.Repository); err != nil {
			return op, FinishFacts{}, err
		}
		if err := ctx.Err(); err != nil {
			return finishMergeFailure(lease, op, "BLOCKED", Code(err), err)
		}
		var result core.GitCommandResult
		if before.Plan == mergeRequired {
			outcome = "MERGE_COMMIT_CREATED"
			result, err = commitWriter.MergeCommitFinish(ctx, a.Repository, before.Target, a.Source.Commit, *before.CommitPolicy)
			if ordinaryMergeExited(result, 1) && finishConflictConfirmed(verify, port, before) {
				return recordFinishConflict(lease, op)
			}
			if err == nil && !ordinaryMergeExited(result, 0) {
				err = blocked("RESULT_UNCERTAIN")
			}
		} else {
			outcome = "FAST_FORWARDED"
			result, err = writer.FastForwardFinish(ctx, a.Repository, before.Target, a.Source.Commit, before.TargetPolicy)
		}
		if err != nil || !result.Started {
			if !result.Started && err != nil {
				return finishMergeFailure(lease, op, "BLOCKED", Code(err), err)
			}
			return finishMergeFailure(lease, op, "NEEDS_REVIEW", "MERGE_UNCONFIRMED", blocked("RESULT_UNCERTAIN"))
		}
		check = verify
	}
	var base core.CommitID
	if before.CommitPolicy != nil {
		base = before.CommitPolicy.Base
	}
	after, err := observeFinish(check, port, before.Target.Path.Absolute, a.SourceWorktree.RegisteredPath, a.Target.CanonicalRef, before.Mode, base)
	if err == nil {
		err = check.Err()
	}
	if err == nil && !finishMergeMatches(before, after) {
		err = blocked("PREVIEW_CHANGED")
	}
	if err == nil && outcome == "MERGE_COMMIT_CREATED" {
		err = verifyFinishCommit(check, port, before, after)
	}
	if err != nil {
		if outcome == "ALREADY_CONTAINED" {
			return finishMergeFailure(lease, op, "BLOCKED", Code(err), err)
		}
		return finishMergeFailure(lease, op, "NEEDS_REVIEW", "MERGE_UNCONFIRMED", blocked("RESULT_UNCERTAIN"))
	}
	event := storage.FinishEvent{TargetAfter: string(after.Merge.Analysis.Target.Commit), MergeOutcome: outcome}
	saved, err := lease.journal.RecordFinish(lease.lock, op, "MERGED", event, "")
	if err != nil && outcome != "ALREADY_CONTAINED" {
		return op, FinishFacts{}, blocked("RESULT_UNCERTAIN")
	}
	if err != nil {
		return op, FinishFacts{}, err
	}
	if outcome == "MERGE_COMMIT_CREATED" {
		checked, err := lease.journal.ReadFinish(saved.ID)
		if err != nil || checked.Digest != saved.Digest || checked.State != "MERGED" {
			return op, FinishFacts{}, blocked("RESULT_UNCERTAIN")
		}
	}
	return saved, after, nil
}

func ordinaryMergeExited(result core.GitCommandResult, code int) bool {
	return result.Started && result.ExitCode != nil && *result.ExitCode == code &&
		!result.TimedOut && !result.Canceled && !result.OutputLimit
}

func finishConflictConfirmed(ctx context.Context, port FinishFactsPort, before FinishFacts) bool {
	a := before.Merge.Analysis
	current, err := inspectFinishTarget(ctx, core.NewWorktreeManager(port), before.Target.Path.Absolute, a)
	if err != nil || !sameFinishWorktree(current, before.Target) {
		return false
	}
	commitPort, ok := port.(finishCommitFactsPort)
	if !ok {
		return false
	}
	state, err := commitPort.InspectFinishMergeState(ctx, a.Repository, current)
	return err == nil && ctx.Err() == nil && state.GitDirIdentity == before.TargetPolicy.GitDirIdentity &&
		state.MergeHead == a.Source.Commit && state.Unmerged
}

func recordFinishConflict(lease *finishLease, op storage.Operation) (storage.Operation, FinishFacts, error) {
	event := storage.FinishEvent{MergeOutcome: "CONFLICT"}
	saved, err := lease.journal.RecordFinish(lease.lock, op, "CONFLICT", event, "MERGE_CONFLICT")
	if err != nil {
		return op, FinishFacts{}, blocked("RESULT_UNCERTAIN")
	}
	checked, err := lease.journal.ReadFinish(saved.ID)
	if err != nil || checked.Digest != saved.Digest || checked.State != "CONFLICT" {
		return op, FinishFacts{}, blocked("RESULT_UNCERTAIN")
	}
	return saved, FinishFacts{}, blocked("MERGE_CONFLICT")
}

func verifyFinishCommit(ctx context.Context, port FinishFactsPort, before, after FinishFacts) error {
	a, b := before.Merge.Analysis, after.Merge.Analysis
	commitPort, ok := port.(finishCommitFactsPort)
	if !ok || after.CommitPolicy == nil || b.Target.Commit == a.Target.Commit || b.Target.Commit == a.Source.Commit {
		return blocked("MERGE_UNCONFIRMED")
	}
	parents, err := commitPort.ReadFinishCommitParents(ctx, a.Repository, b.Target.Commit)
	if err != nil {
		return err
	}
	if len(parents) != 2 || parents[0] != a.Target.Commit || parents[1] != a.Source.Commit {
		return blocked("MERGE_UNCONFIRMED")
	}
	state, err := commitPort.InspectFinishMergeState(ctx, a.Repository, after.Target)
	if err != nil {
		return err
	}
	if state.GitDirIdentity != before.TargetPolicy.GitDirIdentity || state.MergeHead != "" || state.Unmerged || state.Active {
		return blocked("MERGE_UNCONFIRMED")
	}
	return ctx.Err()
}

func finishMergeMatches(before, after FinishFacts) bool {
	a, b := before.Merge.Analysis, after.Merge.Analysis
	wantTarget := before.Target
	wantTarget.Head.Commit = before.ExpectedTargetAfter
	if before.Plan == mergeRequired {
		wantTarget.Head.Commit = b.Target.Commit
	}
	return sameFinishRepository(a.Repository, b.Repository) &&
		a.Source.Commit == b.Source.Commit && a.Source.CanonicalRef == b.Source.CanonicalRef &&
		a.Target.CanonicalRef == b.Target.CanonicalRef && b.Target.Commit == wantTarget.Head.Commit &&
		after.Merge.Status == core.Verified && len(after.Reasons) == 0 &&
		sameFinishWorktree(a.SourceWorktree, b.SourceWorktree) && sameFinishWorktree(wantTarget, after.Target) &&
		reflect.DeepEqual(before.SourceFiles, after.SourceFiles) && reflect.DeepEqual(before.TargetPolicy, after.TargetPolicy) &&
		(before.Plan != alreadyContained || reflect.DeepEqual(before.TargetFiles, after.TargetFiles))
}

func sameFinishWorktree(a, b core.WorktreeRecord) bool {
	a.IsCurrent, b.IsCurrent = nil, nil
	a.Path.Raw, b.Path.Raw = a.Path.Absolute, b.Path.Absolute
	a.GitDir.Raw, b.GitDir.Raw = a.GitDir.Absolute, b.GitDir.Absolute
	a.CommonGitDir.Raw, b.CommonGitDir.Raw = a.CommonGitDir.Absolute, b.CommonGitDir.Absolute
	return reflect.DeepEqual(a, b)
}

func finishMergeFailure(lease *finishLease, op storage.Operation, state, reason string, cause error) (storage.Operation, FinishFacts, error) {
	saved, err := lease.journal.RecordFinish(lease.lock, op, state, storage.FinishEvent{}, reason)
	if err != nil {
		return op, FinishFacts{}, blocked("RESULT_UNCERTAIN")
	}
	return saved, FinishFacts{}, cause
}
