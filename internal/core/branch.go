package core

import (
	"context"
	"errors"
	"reflect"
	"sort"
	"time"
)

const (
	LocalBranch  = "LOCAL_BRANCH"
	FullCommit   = "FULL_COMMIT"
	WorktreeHead = "WORKTREE_HEAD"
)

type RefInput struct{ Kind, Value string }
type ResolvedCommit struct {
	Input        RefInput
	CanonicalRef string
	Commit       CommitID
}
type CommitCounts struct {
	Known         bool
	Ahead, Behind uint64
	Diagnostics   []Diagnostic
}
type HistoryFacts struct {
	Checked                                    bool
	ObservationKey                             string
	Source, Target                             CommitID
	CommitClosure                              string
	Shallow, ReplaceRefsPresent, GraftsPresent bool
	Limitations                                []Diagnostic
}
type BranchQuery struct{ IncludeHistory, IncludeCounts bool }
type BranchAnalysis struct {
	Repository                       RepositoryIdentity
	SourceWorktree                   WorktreeRecord
	Source, Target                   ResolvedCommit
	SourceCheckouts, TargetCheckouts []string
	Counts                           CommitCounts
	History                          HistoryFacts
	Diagnostics                      []Diagnostic
}

// BranchPort contains no ancestry verdict or write operations.
type BranchPort interface {
	ResolveCommit(context.Context, RepositoryIdentity, WorktreeRecord, RefInput) (ResolvedCommit, error)
	InspectHistory(context.Context, RepositoryIdentity, CommitID, CommitID) (HistoryFacts, error)
	AheadBehind(context.Context, RepositoryIdentity, CommitID, CommitID) (CommitCounts, error)
}

type BranchAnalyzer struct {
	worktrees *WorktreeManager
	branches  BranchPort
}

func NewBranchAnalyzer(worktrees *WorktreeManager, branches BranchPort) *BranchAnalyzer {
	return &BranchAnalyzer{worktrees: worktrees, branches: branches}
}

// Analyze brackets optional queries with complete source checks and lightweight
// registration observations. It cannot prevent writes after the final read.
func (a *BranchAnalyzer) Analyze(parent context.Context, entry, path string, target RefInput, query BranchQuery) (BranchAnalysis, error) {
	return a.analyzeWith(parent, entry, path, target, query, nil)
}

// analyzeWith keeps the same complete observation bracket for read-only users.
// The hook may gather additional facts but cannot replace the final observation.
func (a *BranchAnalyzer) analyzeWith(parent context.Context, entry, path string, target RefInput, query BranchQuery, hook func(context.Context, *BranchAnalysis) error) (BranchAnalysis, error) {
	if a == nil || a.worktrees == nil || a.branches == nil || (target.Kind != LocalBranch && target.Kind != FullCommit) {
		return BranchAnalysis{}, branchError(InvalidArgument, "branch dependencies and a typed target are required")
	}
	ctx, cancel := context.WithTimeout(parent, 30*time.Second)
	defer cancel()
	first, records, err := a.observe(ctx, entry, path, target)
	if err != nil {
		return BranchAnalysis{}, err
	}
	first.Counts.Diagnostics = []Diagnostic{{Kind: "NOT_REQUESTED", Stage: "counts", Message: "counts were not requested"}}
	first.History.CommitClosure = "NOT_CHECKED"
	if query.IncludeHistory || query.IncludeCounts {
		first.History, err = a.history(ctx, first)
		if err != nil {
			return BranchAnalysis{}, err
		}
	}
	if query.IncludeCounts {
		first.Counts, err = a.branches.AheadBehind(ctx, first.Repository, first.Source.Commit, first.Target.Commit)
		if err != nil {
			return BranchAnalysis{}, err
		}
	}
	if hook != nil {
		if err := hook(ctx, &first); err != nil {
			return BranchAnalysis{}, err
		}
	}
	last, finalRecords, err := a.observe(ctx, entry, path, target)
	if err != nil {
		return BranchAnalysis{}, err
	}
	if SameRepository(first.Repository, last.Repository) != IdentityMatchMatch ||
		!reflect.DeepEqual(repositoryEvidence(first.Repository), repositoryEvidence(last.Repository)) ||
		!reflect.DeepEqual(branchRecordEvidence(first.SourceWorktree), branchRecordEvidence(last.SourceWorktree)) ||
		first.Source != last.Source || first.Target != last.Target ||
		!reflect.DeepEqual(first.SourceCheckouts, last.SourceCheckouts) || !reflect.DeepEqual(first.TargetCheckouts, last.TargetCheckouts) ||
		!reflect.DeepEqual(records, finalRecords) {
		return BranchAnalysis{}, branchError(StateChanged, "branch scope, endpoints or registration evidence changed")
	}
	if first.History.Checked {
		finalHistory, err := a.history(ctx, last)
		if err != nil {
			return BranchAnalysis{}, err
		}
		left, right := first.History, finalHistory
		left.Limitations, right.Limitations = nil, nil
		if !reflect.DeepEqual(left, right) {
			return BranchAnalysis{}, branchError(StateChanged, "history evidence changed")
		}
	}
	if err := ctx.Err(); err != nil {
		return BranchAnalysis{}, branchContextError(err)
	}
	return first, nil
}

func (a *BranchAnalyzer) observe(ctx context.Context, entry, path string, target RefInput) (BranchAnalysis, []WorktreeRecord, error) {
	fail := func(err error) (BranchAnalysis, []WorktreeRecord, error) { return BranchAnalysis{}, nil, err }
	selected, discovery, err := a.worktrees.inspectWithDiscovery(ctx, entry, path)
	if err != nil {
		return fail(err)
	}
	if len(selected.Records) != 1 || selected.Records[0].MetadataState != "COMPLETE" {
		return fail(branchError(WorktreeRegistration, "a completely inspected source is required"))
	}
	r := BranchAnalysis{Repository: selected.Repository, SourceWorktree: selected.Records[0], Diagnostics: selected.Diagnostics}
	if r.SourceWorktree.Head.Kind == "UNBORN" {
		return fail(branchError(RefUnresolved, "source has no commit"))
	}
	if r.SourceWorktree.Head.Kind != "COMMIT" || r.SourceWorktree.Head.Commit == "" {
		return fail(branchError(RefUnresolved, "source commit is unavailable"))
	}
	r.Source, err = a.branches.ResolveCommit(ctx, r.Repository, r.SourceWorktree, RefInput{Kind: WorktreeHead, Value: "HEAD"})
	if err != nil {
		return fail(err)
	}
	if r.Source.Commit != r.SourceWorktree.Head.Commit || r.Source.CanonicalRef != r.SourceWorktree.Head.BranchRef {
		return fail(branchError(StateChanged, "source HEAD changed after inspection"))
	}
	r.Target, err = a.branches.ResolveCommit(ctx, r.Repository, r.SourceWorktree, target)
	if err != nil {
		return fail(err)
	}
	if r.Source.CanonicalRef == "" && r.Target.CanonicalRef == "" {
		return r, nil, nil
	}
	list, err := a.worktrees.listAfterInspection(ctx, entry, discovery, r.SourceWorktree)
	if err != nil {
		return fail(err)
	}
	if SameRepository(r.Repository, list.Repository) != IdentityMatchMatch {
		return fail(branchError(StateChanged, "repository identity changed"))
	}
	sourceSeen := false
	evidence := make([]WorktreeRecord, 0, len(list.Records))
	for _, record := range list.Records {
		if err := checkoutEvidence(record); err != nil {
			return fail(err)
		}
		if record.RegisteredPath == r.SourceWorktree.RegisteredPath {
			sourceSeen = true
			if record.Head != r.SourceWorktree.Head || !reflect.DeepEqual(record.Locked, r.SourceWorktree.Locked) ||
				!reflect.DeepEqual(record.Prunable, r.SourceWorktree.Prunable) || record.LockReason != r.SourceWorktree.LockReason || record.PrunableReason != r.SourceWorktree.PrunableReason ||
				record.DirectoryIdentity != r.SourceWorktree.DirectoryIdentity || record.GitDir.Absolute != r.SourceWorktree.GitDir.Absolute {
				return fail(branchError(StateChanged, "source registration changed after inspection"))
			}
		}
		if r.Source.CanonicalRef != "" && record.Head.BranchRef == r.Source.CanonicalRef {
			r.SourceCheckouts = append(r.SourceCheckouts, record.RegisteredPath)
		}
		if r.Target.CanonicalRef != "" && record.Head.BranchRef == r.Target.CanonicalRef {
			r.TargetCheckouts = append(r.TargetCheckouts, record.RegisteredPath)
		}
		evidence = append(evidence, branchRecordEvidence(record))
	}
	if !sourceSeen {
		return fail(branchError(StateChanged, "source registration disappeared"))
	}
	sort.Strings(r.SourceCheckouts)
	sort.Strings(r.TargetCheckouts)
	sort.Slice(evidence, func(i, j int) bool { return evidence[i].RegisteredPath < evidence[j].RegisteredPath })
	return r, evidence, nil
}

func checkoutEvidence(r WorktreeRecord) error {
	for _, d := range r.Diagnostics {
		if d.Kind == "OBSERVATION_FAILED" || d.Kind == WorktreeRegistration {
			return branchError(WorktreeRegistration, "checkout association could not be verified")
		}
	}
	if r.RegisteredPath == "" || r.Registration != RegistrationRegistered || r.DirectoryIdentity.State != "AVAILABLE" ||
		r.GitDir.AbsoluteState != "AVAILABLE" || r.IsMain == nil || r.IsLinked == nil ||
		(r.Head.BranchRef == "" && (!r.Head.Detached || r.Head.Kind != "COMMIT")) ||
		(r.Head.BranchRef != "" && r.Head.Detached) {
		return branchError(WorktreeRegistration, "checkout branch or association evidence is incomplete")
	}
	return nil
}

func (a *BranchAnalyzer) history(ctx context.Context, r BranchAnalysis) (HistoryFacts, error) {
	h, err := a.branches.InspectHistory(ctx, r.Repository, r.Source.Commit, r.Target.Commit)
	if err != nil {
		return HistoryFacts{}, err
	}
	if !h.Checked || h.ObservationKey == "" || h.Source != r.Source.Commit || h.Target != r.Target.Commit || h.CommitClosure != "NOT_CHECKED" {
		return HistoryFacts{}, branchError(OutputParse, "history observation is incomplete or has the wrong endpoints")
	}
	return h, nil
}

func branchRecordEvidence(r WorktreeRecord) WorktreeRecord {
	r.Diagnostics, r.BranchWorktrees = nil, nil
	return r
}
func repositoryEvidence(r RepositoryIdentity) RepositoryIdentity {
	r.EntryPath, r.ObservedAt = PathEvidence{}, time.Time{}
	return r
}
func branchError(kind, message string) error {
	return &GitError{Kind: kind, Stage: "branch", Message: message}
}
func branchContextError(err error) error {
	kind := Canceled
	if errors.Is(err, context.DeadlineExceeded) {
		kind = Timeout
	}
	return &GitError{Kind: kind, Stage: "branch", Message: "branch analysis context ended", Cause: err}
}
