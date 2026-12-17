package core

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type branchFake struct {
	source, target                     ResolvedCommit
	historyCalls, countCalls, resolves int
	err                                error
	historyErr, countErr               error
	change                             string
	onResolve                          func(context.Context)
}

func (f *branchFake) ResolveCommit(ctx context.Context, _ RepositoryIdentity, _ WorktreeRecord, in RefInput) (ResolvedCommit, error) {
	f.resolves++
	if f.onResolve != nil {
		f.onResolve(ctx)
	}
	if f.err != nil {
		return ResolvedCommit{}, f.err
	}
	r := f.target
	if in.Kind == WorktreeHead {
		r = f.source
	}
	r.Input = in
	if f.change == "target" && f.resolves > 2 && in.Kind != WorktreeHead {
		r.Commit = CommitID(strings.Repeat("3", 40))
	}
	return r, nil
}
func (f *branchFake) InspectHistory(_ context.Context, _ RepositoryIdentity, s, t CommitID) (HistoryFacts, error) {
	f.historyCalls++
	if f.historyErr != nil {
		return HistoryFacts{}, f.historyErr
	}
	key := "initial"
	if f.change == "history" && f.historyCalls > 1 {
		key = "changed"
	}
	return HistoryFacts{Checked: true, ObservationKey: key, Source: s, Target: t, CommitClosure: "NOT_CHECKED"}, nil
}
func (f *branchFake) AheadBehind(context.Context, RepositoryIdentity, CommitID, CommitID) (CommitCounts, error) {
	f.countCalls++
	return CommitCounts{Known: true, Ahead: 2, Behind: 1}, f.countErr
}

type branchWorktrees struct {
	*worktreeFake
	mutation func(*branchWorktrees)
}

func (f *branchWorktrees) Discover(ctx context.Context, entry string) (DiscoveryResult, error) {
	if f.mutation != nil {
		f.mutation(f)
	}
	r, err := f.worktreeFake.Discover(ctx, entry)
	r.Repository.ObservedAt = time.Now()
	return r, err
}
func (f *branchWorktrees) ObserveWorktrees(_ context.Context, _ RepositoryIdentity, _ WorktreeRecord, records []WorktreeRecord) ([]WorktreeRecord, error) {
	f.observations++
	result := append([]WorktreeRecord(nil), records...)
	for i := range result {
		result[i].MetadataState = "PARTIAL"
		if f.observeError != nil {
			result[i].Diagnostics = append(result[i].Diagnostics, Diagnostic{Kind: "OBSERVATION_FAILED", Message: "arbitrary diagnostic; never parse it"})
		}
	}
	return result, nil
}
func newBranchTest(t *testing.T) (*branchWorktrees, *branchFake, *BranchAnalyzer) {
	t.Helper()
	f := &branchWorktrees{worktreeFake: wmFake(t)}
	id := DirectoryIdentity{State: "AVAILABLE", Scheme: "test", Volume: "1", FileID: "2"}
	common := filepath.Join(t.TempDir(), "metadata")
	f.discovery.Repository = RepositoryIdentity{CommonGitDir: PathEvidence{Absolute: common, AbsoluteState: "AVAILABLE"}, CommonDirIdentity: id, CommonRepositoryKind: "NORMAL", ObjectFormat: "sha1"}
	r := &f.records[0]
	r.Registration = RegistrationRegistered
	r.Head.Commit = CommitID(strings.Repeat("1", 40))
	r.DirectoryIdentity = id
	r.GitDir = PathEvidence{Absolute: common, AbsoluteState: "AVAILABLE"}
	r.CommonGitDir = f.discovery.Repository.CommonGitDir
	yes, no := true, false
	r.IsMain, r.IsLinked = &yes, &no
	f.discovery.Current = *r
	b := &branchFake{source: ResolvedCommit{CanonicalRef: r.Head.BranchRef, Commit: r.Head.Commit}, target: ResolvedCommit{CanonicalRef: "refs/heads/target", Commit: CommitID(strings.Repeat("2", 40))}}
	return f, b, NewBranchAnalyzer(NewWorktreeManager(f), b)
}
func branchAssertKind(t *testing.T, err error, kind string) {
	t.Helper()
	var ge *GitError
	if !errors.As(err, &ge) || ge.Kind != kind {
		t.Fatalf("wanted %s; got %v", kind, err)
	}
}
func TestBranchQuerySelectionAndScope(t *testing.T) {
	for _, q := range []BranchQuery{{}, {IncludeHistory: true}, {IncludeCounts: true}} {
		f, b, a := newBranchTest(t)
		r, err := a.Analyze(context.Background(), ".", f.records[0].RegisteredPath, RefInput{Kind: LocalBranch, Value: "target"}, q)
		if err != nil {
			t.Fatal(err)
		}
		if r.Source.Commit != f.records[0].Head.Commit || len(r.SourceCheckouts) != 1 || len(r.TargetCheckouts) != 0 {
			t.Fatal("wrong selected source or checkouts", r)
		}
		if (b.historyCalls > 0) != (q.IncludeHistory || q.IncludeCounts) || (b.countCalls > 0) != q.IncludeCounts {
			t.Fatal("queries were not demand driven", b)
		}
		if r.History.CommitClosure != "NOT_CHECKED" || r.Counts.Known != q.IncludeCounts {
			t.Fatal(r)
		}
	}
}
func TestBranchDetachedSkipsCheckoutList(t *testing.T) {
	f, b, a := newBranchTest(t)
	f.records[0].Head.BranchRef = ""
	f.records[0].Head.Detached = true
	b.source.CanonicalRef, b.target.CanonicalRef = "", ""
	r, err := a.Analyze(context.Background(), ".", f.records[0].RegisteredPath, RefInput{Kind: FullCommit, Value: string(b.target.Commit)}, BranchQuery{})
	if err != nil || f.observations != 0 || r.SourceCheckouts != nil || r.TargetCheckouts != nil {
		t.Fatal("detached performed checkout list", r, err)
	}
}
func TestBranchCheckoutEvidence(t *testing.T) {
	for _, mode := range []string{"shared", "unverified branch", "failed observation", "unknown head", "inconsistent", "prunable"} {
		t.Run(mode, func(t *testing.T) {
			f, _, a := newBranchTest(t)
			neighbor := f.records[0]
			neighbor.RegisteredPath = filepath.Join(t.TempDir(), "neighbor")
			neighbor.Path.Absolute = neighbor.RegisteredPath
			switch mode {
			case "unverified branch":
				neighbor.Head.Kind = "UNREADABLE"
				neighbor.Head.Commit = ""
				neighbor.Diagnostics = []Diagnostic{{Kind: "HEAD_UNVERIFIED"}}
			case "failed observation":
				neighbor.Diagnostics = []Diagnostic{{Kind: "OBSERVATION_FAILED", Message: "not machine data"}}
			case "unknown head":
				neighbor.Head = HeadState{Kind: "UNREADABLE"}
			case "inconsistent":
				neighbor.Registration = RegistrationInconsistent
			case "prunable":
				neighbor.Registration = RegistrationPrunable
				prunable := true
				neighbor.Prunable = &prunable
			}
			f.records = append(f.records, neighbor)
			r, err := a.Analyze(context.Background(), ".", f.records[0].RegisteredPath, RefInput{Kind: LocalBranch, Value: "target"}, BranchQuery{})
			if mode == "shared" || mode == "unverified branch" {
				if err != nil || len(r.SourceCheckouts) != 2 {
					t.Fatal("normal partial neighbor rejected", r, err)
				}
			} else {
				branchAssertKind(t, err, WorktreeRegistration)
				if r.Source.Commit != "" {
					t.Fatal("error leaked success")
				}
			}
		})
	}
}
func TestBranchRevalidation(t *testing.T) {
	for _, change := range []string{"target", "history", "source", "neighbor", "diagnostics"} {
		t.Run(change, func(t *testing.T) {
			f, b, a := newBranchTest(t)
			b.change = change
			if change == "source" || change == "neighbor" || change == "diagnostics" {
				neighbor := f.records[0]
				neighbor.RegisteredPath = filepath.Join(t.TempDir(), "other")
				neighbor.Path.Absolute = neighbor.RegisteredPath
				neighbor.Head.BranchRef = "refs/heads/other"
				f.records = append(f.records, neighbor)
				f.mutation = func(f *branchWorktrees) {
					if f.observations == 0 {
						return
					}
					switch change {
					case "source":
						f.records[0].Head.BranchRef = "refs/heads/switched"
					case "neighbor":
						f.records[1].Head.BranchRef = "refs/heads/main"
					case "diagnostics":
						f.records[1].Diagnostics = []Diagnostic{{Kind: "UNKNOWN_ATTRIBUTE", Message: time.Now().String()}}
					}
				}
			}
			_, err := a.Analyze(context.Background(), ".", f.records[0].RegisteredPath, RefInput{Kind: LocalBranch, Value: "target"}, BranchQuery{IncludeHistory: true})
			if change == "diagnostics" {
				if err != nil {
					t.Fatal("time/diagnostic noise treated as a change", err)
				}
			} else {
				branchAssertKind(t, err, StateChanged)
			}
		})
	}
}
func TestBranchErrorsAndBudget(t *testing.T) {
	for _, kind := range []string{UnsupportedLayout, WorktreeRegistration, OutputParse, PermissionDenied, ObjectUnavailable, RefUnresolved, Timeout, Canceled, UnsupportedCapability} {
		f, b, a := newBranchTest(t)
		expected := &GitError{Kind: kind}
		if kind == UnsupportedLayout || kind == WorktreeRegistration || kind == OutputParse {
			f.inspectError = expected
		} else {
			b.err = expected
		}
		r, err := a.Analyze(context.Background(), ".", f.records[0].RegisteredPath, RefInput{Kind: LocalBranch, Value: "target"}, BranchQuery{})
		if !errors.Is(err, expected) || r.Source.Commit != "" {
			t.Fatal("specific failure lost", r, err)
		}
	}
	f, b, a := newBranchTest(t)
	ctx, cancel := context.WithCancel(context.Background())
	b.onResolve = func(ctx context.Context) {
		if _, ok := ctx.Deadline(); !ok {
			t.Fatal("overall deadline missing")
		}
		cancel()
	}
	_, err := a.Analyze(ctx, ".", f.records[0].RegisteredPath, RefInput{Kind: LocalBranch, Value: "target"}, BranchQuery{})
	branchAssertKind(t, err, Canceled)
	f, b, a = newBranchTest(t)
	ctx, cancel = context.WithDeadline(context.Background(), time.Now().Add(time.Second))
	defer cancel()
	deadline, _ := ctx.Deadline()
	b.onResolve = func(c context.Context) {
		d, ok := c.Deadline()
		if !ok || !d.Equal(deadline) {
			t.Fatal("parent budget reset", d, deadline)
		}
	}
	if _, err = a.Analyze(ctx, ".", f.records[0].RegisteredPath, RefInput{Kind: LocalBranch, Value: "target"}, BranchQuery{}); err != nil {
		t.Fatal(err)
	}
}

func TestBranchRequestedQueryErrors(t *testing.T) {
	for _, kind := range []string{ObjectUnavailable, GitExecution, UnsupportedCapability, Timeout, Canceled, OutputLimit, PermissionDenied} {
		for _, query := range []BranchQuery{{IncludeHistory: true}, {IncludeCounts: true}} {
			f, b, a := newBranchTest(t)
			expected := &GitError{Kind: kind}
			if query.IncludeCounts {
				b.countErr = expected
			} else {
				b.historyErr = expected
			}
			if _, err := a.Analyze(context.Background(), ".", f.records[0].RegisteredPath, RefInput{Kind: LocalBranch, Value: "target"}, BranchQuery{}); err != nil {
				t.Fatal("unrequested query was called", err)
			}
			result, err := a.Analyze(context.Background(), ".", f.records[0].RegisteredPath, RefInput{Kind: LocalBranch, Value: "target"}, query)
			if !errors.Is(err, expected) || result.Source.Commit != "" {
				t.Fatal("query error was swallowed", result, err)
			}
		}
	}
}
