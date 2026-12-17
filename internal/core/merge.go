package core

import "context"

const (
	Verified     = "VERIFIED"
	NotMerged    = "NOT_MERGED"
	Inconclusive = "INCONCLUSIVE"
	NotEvaluated = "NOT_EVALUATED"
)

// MergePort provides facts, not a cleanup decision. Closure success means all
// reachable commit objects and their raw parents were read and checked.
type MergePort interface {
	IsAncestor(context.Context, RepositoryIdentity, CommitID, CommitID) (bool, error)
	CheckCommitClosure(context.Context, RepositoryIdentity, CommitID, CommitID) error
}

type MergeResult struct {
	Analysis                           BranchAnalysis
	Status, ContentRetention, Evidence string
	CommitClosure                      string
}

type MergeVerifier struct {
	branches *BranchAnalyzer
	graph    MergePort
}

func NewMergeVerifier(branches *BranchAnalyzer, graph MergePort) *MergeVerifier {
	return &MergeVerifier{branches: branches, graph: graph}
}

// Verify proves history inclusion only. It never grants cleanup permission.
func (v *MergeVerifier) Verify(ctx context.Context, entry, path string, target RefInput) (MergeResult, error) {
	if v == nil || v.branches == nil || v.graph == nil {
		return MergeResult{}, branchError(InvalidArgument, "merge dependencies are required")
	}
	result := MergeResult{Status: Inconclusive, ContentRetention: NotEvaluated, CommitClosure: "NOT_CHECKED"}
	analysis, err := v.branches.analyzeWith(ctx, entry, path, target, BranchQuery{}, func(ctx context.Context, r *BranchAnalysis) error {
		s, t := r.Source.Commit, r.Target.Commit
		if s == t {
			result.Status, result.Evidence = Verified, "EQUAL_COMMITS"
			return nil
		}
		h, err := v.branches.history(ctx, *r)
		if err != nil {
			return err
		}
		r.History = h
		if h.ReplaceRefsPresent || h.GraftsPresent {
			result.Evidence = "SPECIAL_HISTORY"
			return nil
		}
		yes, err := v.graph.IsAncestor(ctx, r.Repository, s, t)
		if err != nil {
			return err
		}
		if yes {
			result.Status, result.Evidence = Verified, "SOURCE_ANCESTOR"
			return nil
		}
		if h.Shallow {
			result.Evidence = "SHALLOW_NEGATIVE"
			return nil
		}
		if err = v.graph.CheckCommitClosure(ctx, r.Repository, s, t); err != nil {
			return err
		}
		result.CommitClosure = "COMPLETE"
		yes, err = v.graph.IsAncestor(ctx, r.Repository, t, s)
		if err != nil {
			return err
		}
		if yes {
			result.Status, result.Evidence = NotMerged, "TARGET_STRICT_ANCESTOR"
		} else {
			result.Evidence = "UNPROVEN_RELATIONSHIP"
		}
		return nil
	})
	if err != nil {
		return MergeResult{}, err
	}
	result.Analysis = analysis
	return result, nil
}
