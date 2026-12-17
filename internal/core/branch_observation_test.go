package core

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

type countedBranchWorktrees struct {
	*branchWorktrees
	discoveries int
}

func (f *countedBranchWorktrees) Discover(ctx context.Context, entry string) (DiscoveryResult, error) {
	f.discoveries++
	return f.branchWorktrees.Discover(ctx, entry)
}

func TestBranchObservationDiscoveryBoundary(t *testing.T) {
	for _, mode := range []string{"root", "subdirectory", "other worktree", "unavailable identity", "unresolved path", "redirected path"} {
		t.Run(mode, func(t *testing.T) {
			f, branches, _ := newBranchTest(t)
			source := &f.records[0]
			if err := os.MkdirAll(source.Path.Absolute, 0700); err != nil {
				t.Fatal(err)
			}
			resolved, err := filepath.EvalSymlinks(source.Path.Absolute)
			if err != nil {
				t.Fatal(err)
			}
			source.Path.AbsoluteState = "AVAILABLE"
			source.Path.Resolved, source.Path.ResolveState = resolved, "RESOLVED"
			f.discovery.Current = *source
			f.discovery.Repository.EntryPath = source.Path
			switch mode {
			case "subdirectory":
				f.discovery.Repository.EntryPath.Absolute = filepath.Join(source.Path.Absolute, "subdir")
			case "other worktree":
				f.discovery.Current.Path.Absolute = filepath.Join(t.TempDir(), "entry")
				f.discovery.Repository.EntryPath = f.discovery.Current.Path
			case "unavailable identity":
				f.discovery.Current.DirectoryIdentity = DirectoryIdentity{State: "UNSUPPORTED"}
			case "unresolved path":
				f.discovery.Repository.EntryPath.ResolveState = "UNREADABLE"
			case "redirected path":
				f.discovery.Repository.EntryPath.Resolved = filepath.Join(t.TempDir(), "redirected")
			}
			counted := &countedBranchWorktrees{branchWorktrees: f}
			analyzer := NewBranchAnalyzer(NewWorktreeManager(counted), branches)
			result, err := analyzer.Analyze(context.Background(), source.Path.Absolute, source.Path.Absolute, RefInput{Kind: LocalBranch, Value: "target"}, BranchQuery{IncludeCounts: true})
			if mode == "unavailable identity" {
				branchAssertKind(t, err, StateChanged)
				if result.Source.Commit != "" || counted.discoveries != 2 {
					t.Fatal("incomplete identity yielded success or skipped fresh discovery", result, counted.discoveries)
				}
				return
			}
			if err != nil || result.Source.Commit != source.Head.Commit || len(result.SourceCheckouts) != 1 {
				t.Fatal("source/checkouts lost", result, err)
			}
			wantDiscoveries := 4
			if mode == "root" {
				wantDiscoveries = 2
			}
			if counted.discoveries != wantDiscoveries || f.inspections != 2 || f.observations != 2 || f.lists != 6 || branches.resolves != 4 || branches.historyCalls != 2 || branches.countCalls != 1 {
				t.Fatal("observation boundary changed", counted.discoveries, f.inspections, f.observations, f.lists, branches)
			}
		})
	}
}

func TestBranchReusedDiscoveryKeepsFailureClosed(t *testing.T) {
	for _, failure := range []string{"registration change", "neighbor unreadable", "source replaced"} {
		t.Run(failure, func(t *testing.T) {
			f, branches, _ := newBranchTest(t)
			f.records[0].Path.AbsoluteState = "AVAILABLE"
			if err := os.MkdirAll(f.records[0].Path.Absolute, 0700); err != nil {
				t.Fatal(err)
			}
			resolved, err := filepath.EvalSymlinks(f.records[0].Path.Absolute)
			if err != nil {
				t.Fatal(err)
			}
			f.records[0].Path.Resolved, f.records[0].Path.ResolveState = resolved, "RESOLVED"
			f.discovery.Current = f.records[0]
			f.discovery.Repository.EntryPath = f.records[0].Path
			counted := &countedBranchWorktrees{branchWorktrees: f}
			branches.onResolve = func(context.Context) {
				switch failure {
				case "registration change":
					f.change = true
				case "neighbor unreadable":
					f.observeError = &GitError{Kind: PermissionDenied}
				case "source replaced":
					f.records[0].DirectoryIdentity.FileID = "replaced"
				}
			}
			result, err := NewBranchAnalyzer(NewWorktreeManager(counted), branches).Analyze(context.Background(), f.records[0].Path.Absolute, f.records[0].Path.Absolute, RefInput{Kind: LocalBranch, Value: "target"}, BranchQuery{})
			want := StateChanged
			if failure == "neighbor unreadable" {
				want = WorktreeRegistration
			}
			branchAssertKind(t, err, want)
			if result.Source.Commit != "" || counted.discoveries != 1 {
				t.Fatal("failure retried or leaked success", result, counted.discoveries)
			}
		})
	}
}
