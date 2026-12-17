package safety

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"strings"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/internal/localfs"
)

const (
	finishFFOnly      = "ff-only"
	finishMergeCommit = "merge-commit"
	alreadyContained  = "ALREADY_CONTAINED"
	fastForward       = "FAST_FORWARD"
	mergeRequired     = "MERGE_COMMIT_REQUIRED"
	undetermined      = "UNDETERMINED"

	targetPrunable               = "TARGET_WORKTREE_PRUNABLE"
	targetPathUnavailable        = "TARGET_PATH_UNAVAILABLE"
	targetRegistrationIncomplete = "TARGET_REGISTRATION_INCOMPLETE"
)

type FinishFactsPort interface {
	Port
	HasCommonAncestor(context.Context, core.RepositoryIdentity, core.CommitID, core.CommitID) (bool, error)
	InspectTargetTransformations(context.Context, core.RepositoryIdentity, core.WorktreeRecord, core.CheckoutObjects) ([]string, error)
	InspectFinishPolicy(context.Context, core.WorktreeRecord) (core.FinishPolicy, error)
}

type finishCommitFactsPort interface {
	FinishMergeBases(context.Context, core.RepositoryIdentity, core.CommitID, core.CommitID) ([]core.CommitID, error)
	InspectFinishCommitPolicy(context.Context, core.RepositoryIdentity, core.WorktreeRecord, core.CommitID, core.CommitID) (core.FinishCommitPolicy, error)
	InspectFinishMergeState(context.Context, core.RepositoryIdentity, core.WorktreeRecord) (core.FinishMergeState, error)
	ReadFinishCommitParents(context.Context, core.RepositoryIdentity, core.CommitID) ([]core.CommitID, error)
}

// FinishFacts is an internal read-only planning result. It cannot authorize a
// Git mutation or certify the platform for a new merge write path.
type FinishFacts struct {
	Mode, Plan               string
	Merge                    core.MergeResult
	Target                   core.WorktreeRecord
	ExpectedTargetAfter      core.CommitID
	SourceFiles, TargetFiles core.FileState
	TargetTransformations    []string
	TargetPolicy             core.FinishPolicy
	CommitPolicy             *core.FinishCommitPolicy `json:",omitempty"`
	Reasons                  []string
}

func ObserveFinish(ctx context.Context, port FinishFactsPort, entry, source, target, mode string) (FinishFacts, error) {
	return observeFinish(ctx, port, entry, source, target, mode, "")
}

func observeFinish(ctx context.Context, port FinishFactsPort, entry, source, target, mode string, writtenBase core.CommitID) (FinishFacts, error) {
	if port == nil || target == "" {
		return FinishFacts{}, blocked("INVALID_ARGUMENT")
	}
	commitPort, supportsCommit := port.(finishCommitFactsPort)
	switch mode {
	case "", finishFFOnly:
		mode = finishFFOnly
	case finishMergeCommit:
		if !supportsCommit {
			return FinishFacts{}, blocked("MERGE_MODE_UNSUPPORTED")
		}
	default:
		return FinishFacts{}, blocked("INVALID_ARGUMENT")
	}

	wm := core.NewWorktreeManager(port)
	mv := core.NewMergeVerifier(core.NewBranchAnalyzer(wm, port), port)
	ref := core.RefInput{Kind: core.LocalBranch, Value: target}
	merge, err := mv.Verify(ctx, entry, source, ref)
	if err != nil {
		return FinishFacts{}, diagnoseFinishTarget(ctx, wm, entry, ref, err)
	}
	facts := FinishFacts{Mode: mode, Plan: undetermined, Merge: mergeEvidence(merge)}
	a := merge.Analysis
	switch {
	case a.Source.CanonicalRef == "" || a.SourceWorktree.Head.Detached:
		facts.Reasons = []string{"SOURCE_BRANCH_REQUIRED"}
		return facts, nil
	case a.SourceWorktree.IsLinked == nil || !*a.SourceWorktree.IsLinked ||
		a.SourceWorktree.IsMain == nil || *a.SourceWorktree.IsMain:
		facts.Reasons = []string{"LINKED_WORKTREE_REQUIRED"}
		return facts, nil
	case a.Source.CanonicalRef == a.Target.CanonicalRef:
		facts.Reasons = []string{"DISTINCT_TARGET_BRANCH_REQUIRED"}
		return facts, nil
	case len(a.SourceCheckouts) != 1:
		facts.Reasons = []string{"SOURCE_SHARED_BRANCH"}
		return facts, nil
	case len(a.TargetCheckouts) == 0:
		facts.Reasons = []string{"TARGET_NOT_CHECKED_OUT"}
		return facts, nil
	case len(a.TargetCheckouts) != 1:
		facts.Reasons = []string{"TARGET_SHARED_BRANCH"}
		return facts, nil
	}
	facts.Target, err = inspectFinishTarget(ctx, wm, entry, a)
	if err != nil {
		return FinishFacts{}, err
	}
	if facts.Target.DirectoryIdentity == a.SourceWorktree.DirectoryIdentity {
		return FinishFacts{}, blocked("DISTINCT_TARGET_WORKTREE_REQUIRED")
	}
	if a.SourceWorktree.Prunable == nil || *a.SourceWorktree.Prunable {
		return FinishFacts{}, blocked("INCOMPLETE_REGISTRATION")
	}
	if err = ProtectPaths(a.SourceWorktree.Path.Absolute, a.Repository.CommonGitDir.Absolute); err != nil {
		return FinishFacts{}, err
	}
	for _, worktree := range []core.WorktreeRecord{a.SourceWorktree, facts.Target} {
		for _, path := range []string{worktree.Path.Absolute, worktree.GitDir.Absolute, filepath.Join(worktree.Path.Absolute, ".git")} {
			if err = localfs.CheckAncestors(path); err != nil {
				return FinishFacts{}, blocked("PROTECTED_PATH")
			}
		}
	}
	if err = CheckWritePlatform(a.Repository.CommonGitDir.Absolute, a.SourceWorktree.Path.Absolute, facts.Target.Path.Absolute, a.SourceWorktree.GitDir.Absolute, facts.Target.GitDir.Absolute); err != nil {
		facts.Reasons = append(facts.Reasons, Code(err))
	}
	base := writtenBase
	switch merge.Evidence {
	case "EQUAL_COMMITS", "SOURCE_ANCESTOR":
		facts.Plan, facts.ExpectedTargetAfter = alreadyContained, a.Target.Commit
	case "TARGET_STRICT_ANCESTOR":
		facts.Plan, facts.ExpectedTargetAfter = fastForward, a.Source.Commit
	case "UNPROVEN_RELATIONSHIP":
		if merge.CommitClosure == "COMPLETE" {
			if mode == finishMergeCommit {
				bases, err := commitPort.FinishMergeBases(ctx, a.Repository, a.Source.Commit, a.Target.Commit)
				if err != nil {
					return FinishFacts{}, err
				}
				if len(bases) == 1 && bases[0] != "" && bases[0] != a.Source.Commit && bases[0] != a.Target.Commit {
					base, facts.Plan = bases[0], mergeRequired
				}
			} else {
				common, err := port.HasCommonAncestor(ctx, a.Repository, a.Source.Commit, a.Target.Commit)
				if err != nil {
					return FinishFacts{}, err
				}
				if common {
					facts.Plan = mergeRequired
				}
			}
		}
	}
	switch facts.Plan {
	case alreadyContained, fastForward:
		if mode == finishMergeCommit && writtenBase == "" {
			facts.ExpectedTargetAfter = ""
			facts.Reasons = append(facts.Reasons, "MERGE_COMMIT_NOT_REQUIRED")
		}
	case mergeRequired:
		if mode == finishFFOnly {
			facts.Reasons = append(facts.Reasons, "FAST_FORWARD_REQUIRED")
		}
	case undetermined:
		facts.Reasons = append(facts.Reasons, "MERGE_RELATIONSHIP_UNPROVEN")
	}

	for _, endpoint := range []struct {
		name string
		wt   core.WorktreeRecord
		dest *core.FileState
	}{
		{"SOURCE_", a.SourceWorktree, &facts.SourceFiles},
		{"TARGET_", facts.Target, &facts.TargetFiles},
	} {
		if endpoint.wt.Locked == nil {
			return FinishFacts{}, blocked("INCOMPLETE_REGISTRATION")
		}
		if *endpoint.wt.Locked {
			facts.Reasons = append(facts.Reasons, endpoint.name+"WORKTREE_LOCKED")
		}
		*endpoint.dest, err = port.InspectFiles(ctx, a.Repository, endpoint.wt)
		if err != nil {
			return FinishFacts{}, err
		}
		state := *endpoint.dest
		if state.Head != endpoint.wt.Head.Commit || state.RootIdentity != endpoint.wt.DirectoryIdentity ||
			!state.Checkout.Checked || state.Checkout.Commit != state.Head || (!state.Complete && len(state.Unsupported) == 0) {
			return FinishFacts{}, blocked("FILE_SCAN_INCOMPLETE")
		}
		facts.Reasons = appendFileReasons(facts.Reasons, state, state.Head, endpoint.name)
	}

	if mode == finishFFOnly && (facts.Plan == fastForward || facts.Plan == alreadyContained) || mode == finishMergeCommit && base != "" {
		if mode == finishMergeCommit {
			policy, inspectErr := commitPort.InspectFinishCommitPolicy(ctx, a.Repository, facts.Target, a.Source.Commit, base)
			if inspectErr != nil {
				return FinishFacts{}, inspectErr
			}
			if policy.Base != base || (policy.Evidence == "" && len(policy.Reasons) == 0) {
				return FinishFacts{}, blocked("FILE_SCAN_INCOMPLETE")
			}
			facts.CommitPolicy, facts.TargetPolicy = &policy, policy.FinishPolicy
		} else {
			facts.TargetPolicy, err = port.InspectFinishPolicy(ctx, facts.Target)
		}
		if err != nil {
			return FinishFacts{}, err
		}
		if facts.TargetPolicy.ConfigDigest != facts.TargetFiles.ConfigDigest {
			return FinishFacts{}, blocked("PREVIEW_CHANGED")
		}
		facts.Reasons = append(facts.Reasons, facts.TargetPolicy.Reasons...)
		trees := []core.CheckoutObjects{facts.TargetFiles.Checkout}
		if facts.Plan == fastForward || facts.Plan == mergeRequired {
			trees = append(trees, facts.SourceFiles.Checkout)
		}
		for _, objects := range trees {
			limits, err := port.InspectTargetTransformations(ctx, a.Repository, facts.Target, objects)
			if err != nil {
				return FinishFacts{}, err
			}
			facts.TargetTransformations = append(facts.TargetTransformations, limits...)
		}
		if len(facts.TargetTransformations) > 0 {
			facts.Reasons = append(facts.Reasons, "TARGET_CHECKOUT_TRANSFORMATION")
		}
	}

	final, err := mv.Verify(ctx, entry, source, ref)
	if err != nil {
		return FinishFacts{}, finishTargetRecheckError(diagnoseFinishTarget(ctx, wm, entry, ref, err))
	}
	if !reflect.DeepEqual(facts.Merge, mergeEvidence(final)) {
		return FinishFacts{}, blocked("PREVIEW_CHANGED")
	}
	finalTarget, err := inspectFinishTarget(ctx, wm, entry, final.Analysis)
	if err != nil {
		return FinishFacts{}, finishTargetRecheckError(err)
	}
	if !reflect.DeepEqual(facts.Target, finalTarget) {
		return FinishFacts{}, blocked("PREVIEW_CHANGED")
	}
	if err = ctx.Err(); err != nil {
		return FinishFacts{}, err
	}
	return facts, nil
}

func inspectFinishTarget(ctx context.Context, wm *core.WorktreeManager, entry string, a core.BranchAnalysis) (core.WorktreeRecord, error) {
	inspected, err := wm.Inspect(ctx, entry, a.TargetCheckouts[0])
	if err != nil {
		switch Code(err) {
		case core.PathUnavailable, core.WorktreeRegistration, core.NotRepository:
			if len(inspected.Records) == 0 {
				// The branch analysis had already located this registration.
				if Code(err) == core.WorktreeRegistration {
					return core.WorktreeRecord{}, blocked("PREVIEW_CHANGED")
				}
				return core.WorktreeRecord{}, err
			}
			if problem := finishTargetRegistrationProblem(inspected.Records[0]); problem != nil {
				return core.WorktreeRecord{}, problem
			}
			if Code(err) == core.PathUnavailable {
				return core.WorktreeRecord{}, blocked(targetPathUnavailable)
			}
			return core.WorktreeRecord{}, blocked(targetRegistrationIncomplete)
		default:
			return core.WorktreeRecord{}, err
		}
	}
	if len(inspected.Records) != 1 {
		return core.WorktreeRecord{}, blocked(targetRegistrationIncomplete)
	}
	switch core.SameRepository(inspected.Repository, a.Repository) {
	case core.IdentityMatchMismatch:
		return core.WorktreeRecord{}, blocked("PREVIEW_CHANGED")
	case core.IdentityMatchPartial:
		return core.WorktreeRecord{}, blocked(targetRegistrationIncomplete)
	}
	target := inspected.Records[0]
	if problem := finishTargetRegistrationProblem(target); problem != nil {
		return core.WorktreeRecord{}, problem
	}
	if target.MetadataState != "COMPLETE" || target.Locked == nil || target.Prunable == nil {
		return core.WorktreeRecord{}, blocked(targetRegistrationIncomplete)
	}
	if target.RegisteredPath != a.TargetCheckouts[0] ||
		target.Head.Kind != "COMMIT" || target.Head.Detached ||
		target.Head.Commit != a.Target.Commit || target.Head.BranchRef != a.Target.CanonicalRef ||
		len(target.BranchWorktrees) != 1 || target.BranchWorktrees[0] != target.RegisteredPath {
		return core.WorktreeRecord{}, blocked("PREVIEW_CHANGED")
	}
	// The caller can use different repository entries without changing the plan.
	target.IsCurrent = nil
	target.Path.Raw = target.Path.Absolute
	target.GitDir.Raw = target.GitDir.Absolute
	target.CommonGitDir.Raw = target.CommonGitDir.Absolute
	return target, nil
}

// Branch analysis rejects incomplete neighbors as a group. Only reclassify a
// failure when the requested branch's sole reported registration is at fault.
func diagnoseFinishTarget(ctx context.Context, wm *core.WorktreeManager, entry string, ref core.RefInput, original error) error {
	var gitErr *core.GitError
	if !errors.As(original, &gitErr) || gitErr.Kind != core.WorktreeRegistration || gitErr.Stage != "branch" {
		return original
	}
	targetRef := "refs/heads/" + strings.TrimPrefix(ref.Value, "refs/heads/")
	list, err := wm.List(ctx, entry)
	if err != nil {
		return err
	}
	var match *core.WorktreeRecord
	for i := range list.Records {
		record := &list.Records[i]
		if record.Head.BranchRef != targetRef {
			continue
		}
		if match != nil {
			return original
		}
		match = record
	}
	if match != nil {
		if problem := finishTargetRegistrationProblem(*match); problem != nil {
			return problem
		}
	}
	return original
}

func finishTargetRegistrationProblem(target core.WorktreeRecord) error {
	switch {
	case target.Registration == core.RegistrationPrunable || target.Prunable != nil && *target.Prunable:
		return blocked(targetPrunable)
	case target.Path.ResolveState == "MISSING":
		return blocked(targetPathUnavailable)
	case target.Registration != core.RegistrationRegistered || target.DirectoryIdentity.State != "AVAILABLE":
		return blocked(targetRegistrationIncomplete)
	}
	for _, diag := range target.Diagnostics {
		if diag.Kind == "OBSERVATION_FAILED" || diag.Kind == core.WorktreeRegistration {
			return blocked(targetRegistrationIncomplete)
		}
	}
	return nil
}

func finishTargetRecheckError(err error) error {
	switch Code(err) {
	case targetPrunable, targetPathUnavailable, targetRegistrationIncomplete:
		return blocked("PREVIEW_CHANGED")
	default:
		return err
	}
}
