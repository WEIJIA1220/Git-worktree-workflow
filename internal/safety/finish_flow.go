package safety

import (
	"context"
	"reflect"
	"time"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/internal/storage"
)

const finishExecuteBudget = 600 * time.Second
const finishVerificationBudget = 30 * time.Second

// Post-write observations share the execute deadline and its single grace period.
func finishVerificationContext(ctx context.Context, budget time.Duration) (context.Context, context.CancelFunc) {
	base := context.WithoutCancel(ctx)
	var check context.Context
	var cancel context.CancelFunc
	if deadline, ok := ctx.Deadline(); ok {
		check, cancel = context.WithDeadline(base, deadline.Add(budget))
	} else {
		check, cancel = context.WithCancel(base)
	}
	stop := context.AfterFunc(ctx, func() {
		timer := time.AfterFunc(budget, cancel)
		context.AfterFunc(check, func() { timer.Stop() })
	})
	return check, func() {
		stop()
		cancel()
	}
}

type FinishManager struct {
	Facts  FinishFactsPort
	Merge  FinishMergePort
	Writes WritePort
}

type FinishResult struct {
	Operation  storage.Operation
	Facts      FinishFacts
	ChildID    string
	ChildState string
	LockHeld   time.Duration
}

type finishTargetConstraint struct {
	worktree     core.WorktreeRecord
	files        core.FileState
	policy       core.FinishPolicy
	commitPolicy *core.FinishCommitPolicy
	source       core.CommitID
}

func (c finishTargetConstraint) recheckRegistration(ctx context.Context, repo core.RepositoryIdentity, port Port) (core.WorktreeRecord, error) {
	checked, err := port.InspectWorktree(ctx, repo, c.worktree)
	if err != nil {
		return core.WorktreeRecord{}, err
	}
	// InspectWorktree observes registration and does not enrich checkout lists.
	expected := c.worktree
	expected.BranchWorktrees = checked.BranchWorktrees
	if !sameFinishWorktree(expected, checked) {
		return core.WorktreeRecord{}, blocked("PREVIEW_CHANGED")
	}
	return checked, ctx.Err()
}

func (c finishTargetConstraint) recheckAfterSourceScan(ctx context.Context, repo core.RepositoryIdentity, port Port) error {
	checked, err := c.recheckRegistration(ctx, repo, port)
	if err != nil {
		return err
	}
	gitDir := c.policy.GitDirIdentity
	if c.commitPolicy != nil {
		gitDir = c.commitPolicy.GitDirIdentity
	} else if err := c.recheckPolicy(ctx, repo, checked, port); err != nil {
		return err
	}
	// A merge starting during the Source scan can leave the Target HEAD unchanged.
	observer, ok := port.(finishConflictPort)
	if !ok {
		return blocked("CONFLICT_CHECK_FAILED")
	}
	state, err := observer.InspectFinishMergeState(ctx, repo, checked)
	if err != nil {
		return finishConflictCheckError(err)
	}
	if gitDir.State != "AVAILABLE" || state.GitDirIdentity.State != "AVAILABLE" {
		return blocked("CONFLICT_CHECK_FAILED")
	}
	if state.GitDirIdentity != gitDir {
		return blocked("PREVIEW_CHANGED")
	}
	if state.MergeHead != "" || state.Active || state.Unmerged {
		return blocked("MERGE_IN_PROGRESS")
	}
	return ctx.Err()
}

func (c finishTargetConstraint) recheckPolicy(ctx context.Context, repo core.RepositoryIdentity, checked core.WorktreeRecord, port Port) error {
	if c.commitPolicy != nil {
		commitPort, ok := port.(finishCommitFactsPort)
		if !ok {
			return blocked("UNSUPPORTED_CAPABILITY")
		}
		policy, err := commitPort.InspectFinishCommitPolicy(ctx, repo, checked, c.source, c.commitPolicy.Base)
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(policy, *c.commitPolicy) {
			return blocked("PREVIEW_CHANGED")
		}
	} else {
		factsPort, ok := port.(FinishFactsPort)
		if !ok {
			return blocked("UNSUPPORTED_CAPABILITY")
		}
		policy, err := factsPort.InspectFinishPolicy(ctx, checked)
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(policy, c.policy) {
			return blocked("PREVIEW_CHANGED")
		}
	}
	return ctx.Err()
}

func (c finishTargetConstraint) recheckFiles(ctx context.Context, s Snapshot, port Port) error {
	checked, err := c.recheckRegistration(ctx, s.Repository, port)
	if err != nil {
		return err
	}
	if err := c.recheckPolicy(ctx, s.Repository, checked, port); err != nil {
		return err
	}
	f, err := port.InspectFiles(ctx, s.Repository, checked)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(f, c.files) || len(appendFileReasons(nil, f, s.Target.Commit, "TARGET_")) != 0 {
		return blocked("PREVIEW_CHANGED")
	}
	return nil
}

type cleanupGrant struct {
	parent  *finishLease
	binding storage.Operation
	target  finishTargetConstraint
	verify  context.Context
	used    bool
}

func (g *cleanupGrant) consume(j *storage.Journal, lease *storage.Lease, child storage.Operation) error {
	if g.used || g.parent == nil || g.verify == nil || g.parent.lock != lease || g.parent.journal != j ||
		g.binding.State != "CLEANING" || g.binding.Finish == nil ||
		g.binding.Finish.ChildID != child.ID || g.binding.Finish.ChildDigest != child.Digest ||
		child.State != "PREVIEWED" || child.Sequence != 0 {
		return blocked("NOT_AUTHORIZED")
	}
	actual, err := j.ReadFinish(g.binding.ID)
	if err != nil {
		return err
	}
	if actual.Digest != g.binding.Digest || actual.Sequence != g.binding.Sequence {
		return blocked("JOURNAL_CHANGED")
	}
	before, err := decodeFinishSnapshot(actual.Snapshot)
	if err != nil {
		return err
	}
	s, err := Decode(child)
	if err != nil {
		return err
	}
	if err := g.parent.check(s.Repository); err != nil {
		return err
	}
	a := before.Merge.Analysis
	if !sameFinishRepository(s.Repository, a.Repository) || !sameFinishWorktree(s.Worktree, a.SourceWorktree) ||
		s.Source.CanonicalRef != a.Source.CanonicalRef || s.Source.Commit != a.Source.Commit ||
		s.Target.Commit != core.CommitID(actual.Finish.TargetAfter) || s.Target.Commit != g.target.worktree.Head.Commit ||
		s.Target.CanonicalRef != a.Target.CanonicalRef || s.Target.CanonicalRef != g.target.worktree.Head.BranchRef {
		return blocked("NOT_AUTHORIZED")
	}
	g.used = true
	return nil
}

func (m FinishManager) Preview(ctx context.Context, entry, source, target, mode string) (FinishResult, error) {
	p, err := previewFinish(ctx, m.Facts, entry, source, target, mode)
	return FinishResult{Operation: p.Operation, Facts: p.Facts}, err
}

func (m FinishManager) Execute(ctx context.Context, entry, id, confirm string) (result FinishResult, err error) {
	if m.Facts == nil || m.Merge == nil || m.Writes == nil {
		return result, blocked("UNSUPPORTED_CAPABILITY")
	}
	ctx, cancel := context.WithTimeout(ctx, finishExecuteBudget)
	defer cancel()
	op, lease, err := beginFinish(ctx, m.Facts, entry, id, confirm)
	result.Operation = op
	if err != nil {
		return result, err
	}
	defer func() {
		releaseErr := lease.lock.Release()
		result.LockHeld = time.Since(lease.acquiredAt)
		if releaseErr != nil {
			err = blocked("RESULT_UNCERTAIN")
		}
	}()
	before, err := decodeFinishSnapshot(op.Snapshot)
	if err != nil {
		return result, err
	}
	result.Facts = before
	verify, stopVerification := finishVerificationContext(ctx, finishVerificationBudget)
	defer stopVerification()
	op, after, err := mergeFinish(ctx, verify, m.Facts, m.Merge, lease, op, before)
	result.Operation = op
	if err != nil {
		return result, err
	}
	return m.cleanupAfterFinish(ctx, verify, lease, result, after)
}

func (m FinishManager) cleanupAfterFinish(ctx, verify context.Context, lease *finishLease, result FinishResult, after FinishFacts) (FinishResult, error) {
	parent := result.Operation
	event := *parent.Finish
	stop := func(state string, cause error) (FinishResult, error) {
		saved, err := lease.journal.RecordFinish(lease.lock, parent, state, event, Code(cause))
		if err != nil {
			return result, blocked("RESULT_UNCERTAIN")
		}
		result.Operation = saved
		if state == "PARTIAL" {
			return result, blocked("FINISH_PARTIAL")
		}
		return result, blocked("RESULT_UNCERTAIN")
	}
	if err := ctx.Err(); err != nil {
		return stop("PARTIAL", err)
	}
	a := after.Merge.Analysis
	engine := New(m.Facts)
	snapshot, err := engine.Observe(ctx, after.Target.Path.Absolute, a.SourceWorktree.RegisteredPath, a.Target.CanonicalRef)
	if err != nil {
		return stop("PARTIAL", err)
	}
	if err := lease.check(snapshot.Repository); err != nil {
		return stop("PARTIAL", err)
	}
	if !sameFinishWorktree(a.SourceWorktree, snapshot.Worktree) || snapshot.Source.Commit != a.Source.Commit ||
		snapshot.Source.CanonicalRef != a.Source.CanonicalRef || snapshot.Target.Commit != a.Target.Commit ||
		snapshot.Target.CanonicalRef != a.Target.CanonicalRef || !reflect.DeepEqual(snapshot.Files, after.SourceFiles) ||
		len(snapshot.Reasons) != 0 {
		return stop("PARTIAL", blocked("PREVIEW_CHANGED"))
	}
	constraint := finishTargetConstraint{worktree: after.Target, files: after.TargetFiles, policy: after.TargetPolicy, commitPolicy: after.CommitPolicy, source: a.Source.Commit}
	if err := constraint.recheckFiles(ctx, snapshot, m.Facts); err != nil {
		return stop("PARTIAL", err)
	}
	if err := ctx.Err(); err != nil {
		return stop("PARTIAL", err)
	}
	child, err := persistPreviewLocked(lease.lock, snapshot)
	if err != nil || !child.Eligible {
		if err == nil {
			err = blocked("SAFETY_REFUSED")
		}
		return stop("PARTIAL", err)
	}
	event.ChildID, event.ChildDigest = child.Operation.ID, child.Operation.Digest
	linked, err := lease.journal.RecordFinish(lease.lock, parent, "CLEANUP_LINKED", event, "")
	if err != nil {
		return result, blocked("RESULT_UNCERTAIN")
	}
	result.ChildID = child.Operation.ID
	parent, result.Operation = linked, linked
	if err := ctx.Err(); err != nil {
		return stop("PARTIAL", err)
	}
	cleaning, err := lease.journal.RecordFinish(lease.lock, parent, "CLEANING", event, "")
	if err != nil {
		return result, blocked("RESULT_UNCERTAIN")
	}
	parent, result.Operation = cleaning, cleaning
	grant := &cleanupGrant{parent: lease, binding: cleaning, target: constraint, verify: verify}
	cleanup := &CleanupManager{Engine: engine, Writes: m.Writes}
	childOp, err := cleanup.executeLocked(ctx, lease.journal, lease.lock, child.Operation.ID, false, grant)
	result.ChildState = childOp.State
	if err != nil || childOp.State != "REMOVED" {
		if err == nil {
			err = blocked("RESULT_UNCERTAIN")
		}
		if Code(err) == "RESULT_UNCERTAIN" || childOp.State == "NEEDS_REVIEW" || childOp.State == "REMOVING" {
			return stop("NEEDS_REVIEW", err)
		}
		return stop("PARTIAL", err)
	}
	completed, err := lease.journal.RecordFinish(lease.lock, parent, "FINISHED", event, "")
	if err != nil {
		return result, blocked("RESULT_UNCERTAIN")
	}
	result.Operation = completed
	return result, nil
}
