package core

import (
	"context"
	"errors"
	"testing"
)

type mergeGraphFake struct {
	forward, reverse bool
	calls, closures  int
	err, closureErr  error
}

func (f *mergeGraphFake) IsAncestor(context.Context, RepositoryIdentity, CommitID, CommitID) (bool, error) {
	f.calls++
	if f.calls == 1 {
		return f.forward, f.err
	}
	return f.reverse, f.err
}
func (f *mergeGraphFake) CheckCommitClosure(context.Context, RepositoryIdentity, CommitID, CommitID) error {
	f.closures++
	return f.closureErr
}

type mergeBranchFake struct {
	*branchFake
	shallow, replace, grafts bool
}

func (f *mergeBranchFake) InspectHistory(ctx context.Context, r RepositoryIdentity, s, t CommitID) (HistoryFacts, error) {
	h, e := f.branchFake.InspectHistory(ctx, r, s, t)
	h.Shallow, h.ReplaceRefsPresent, h.GraftsPresent = f.shallow, f.replace, f.grafts
	return h, e
}

func TestMergeDecisionMatrix(t *testing.T) {
	for _, tc := range []struct {
		name, status                                      string
		equal, forward, reverse, shallow, replace, grafts bool
		calls, closures                                   int
	}{
		{"equal", Verified, true, false, false, false, false, false, 0, 0},
		{"ancestor", Verified, false, true, false, false, false, false, 1, 0},
		{"strict reverse", NotMerged, false, false, true, false, false, false, 2, 1},
		{"diverged", Inconclusive, false, false, false, false, false, false, 2, 1},
		{"shallow positive", Verified, false, true, false, true, false, false, 1, 0},
		{"shallow negative", Inconclusive, false, false, true, true, false, false, 1, 0},
		{"shallow equal", Verified, true, false, false, true, false, false, 0, 0},
		{"replace", Inconclusive, false, true, false, false, true, false, 0, 0},
		{"grafts", Inconclusive, false, false, true, false, false, true, 0, 0},
		{"special equal", Verified, true, false, false, true, true, true, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, b, ba := newBranchTest(t)
			if tc.equal {
				b.target.Commit = b.source.Commit
				b.historyErr = errors.New("equality must not query history")
			}
			ba.branches = &mergeBranchFake{branchFake: b, shallow: tc.shallow, replace: tc.replace, grafts: tc.grafts}
			g := &mergeGraphFake{forward: tc.forward, reverse: tc.reverse}
			r, err := NewMergeVerifier(ba, g).Verify(context.Background(), ".", f.records[0].RegisteredPath, RefInput{Kind: LocalBranch, Value: "target"})
			if err != nil || r.Status != tc.status || r.ContentRetention != NotEvaluated || g.calls != tc.calls || g.closures != tc.closures {
				t.Fatal(r, err, g)
			}
			if tc.closures == 1 && r.CommitClosure != "COMPLETE" {
				t.Fatal(r)
			}
		})
	}
}

func TestMergeFailuresAndFinalRechecks(t *testing.T) {
	for _, mode := range []string{"query", "closure", "history", "endpoint", "history changed", "canceled"} {
		t.Run(mode, func(t *testing.T) {
			f, b, ba := newBranchTest(t)
			g := &mergeGraphFake{reverse: true}
			sentinel := &GitError{Kind: ObjectUnavailable, Stage: "fixture", Message: "failure"}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			switch mode {
			case "query":
				g.err = sentinel
			case "closure":
				g.closureErr = sentinel
			case "history":
				b.historyErr = sentinel
			case "endpoint":
				b.change = "target"
			case "history changed":
				b.change = "history"
			case "canceled":
				b.onResolve = func(context.Context) { cancel() }
			}
			r, err := NewMergeVerifier(ba, g).Verify(ctx, ".", f.records[0].RegisteredPath, RefInput{Kind: LocalBranch, Value: "target"})
			if err == nil || r.Status != "" {
				t.Fatal("failure became normal verdict", r, err)
			}
			if mode == "query" || mode == "closure" || mode == "history" {
				if !errors.Is(err, sentinel) {
					t.Fatal(err)
				}
			}
			if mode == "endpoint" || mode == "history changed" {
				branchAssertKind(t, err, StateChanged)
			}
		})
	}
}
