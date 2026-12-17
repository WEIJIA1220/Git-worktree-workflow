package gitcli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/tests/fixtures"
)

func TestBranchRootDiscoveryReuse(t *testing.T) {
	r := fixtures.NewRepo(t, fixtures.Options{})
	r.Run(t, "branch", "target", "HEAD")
	a := wmAdapter(t, r)
	original := a.run
	versions, lists, objects := 0, 0, 0
	a.run = func(ctx context.Context, in invocation) (core.GitCommandResult, error) {
		switch in.kind {
		case "version":
			versions++
		case "worktree_porcelain_z":
			lists++
		case "head_object":
			objects++
		}
		return original(ctx, in)
	}
	result, err := core.NewBranchAnalyzer(core.NewWorktreeManager(a), a).Analyze(context.Background(), r.Root, r.Root, core.RefInput{Kind: core.LocalBranch, Value: "target"}, core.BranchQuery{})
	if err != nil || result.Source.Commit != result.Target.Commit || len(result.SourceCheckouts) != 1 || versions != 6 || lists != 10 || objects != 12 {
		t.Fatal("full source inspections or registration brackets changed", result, versions, lists, objects, err)
	}
}

func TestBranchLinkedRootDiscoveryReuse(t *testing.T) {
	r := fixtures.NewRepo(t, fixtures.Options{})
	linked := r.AddLinkedWorktree(t, "feature", "linked root 空间")
	target := r.CommitEmpty(t, "main-only commit")
	r.Run(t, "-C", linked, "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", "feature-only commit")
	source := r.OID(t, "refs/heads/feature")
	if source == target {
		t.Fatal("fixture must have distinct source and target commits")
	}
	beforeRefs := r.Run(t, "show-ref")
	beforeRegistrations := r.Run(t, "worktree", "list", "--porcelain", "-z")
	// Keep the adapter cwd at main: the selected source and reused discovery
	// must come from the Linked root, never from the adapter's current HEAD.
	a, err := New(Options{ExecutablePath: r.Git, WorkingDirectory: r.Root, Environment: r.Env})
	if err != nil {
		t.Fatal(err)
	}
	original := a.run
	versions, lists, objects := 0, 0, 0
	a.run = func(ctx context.Context, in invocation) (core.GitCommandResult, error) {
		if in.kind == "head_object" && !sameEntity(in.directory, linked) {
			t.Fatal("Linked HEAD object check used the wrong directory", in.directory)
		}
		if in.kind == "version" && !sameEntity(in.directory, r.Root) {
			t.Fatal("repository-independent version query used the wrong adapter directory", in.directory)
		}
		switch in.kind {
		case "version":
			versions++
		case "worktree_porcelain_z":
			lists++
		case "head_object":
			objects++
		}
		return original(ctx, in)
	}
	result, err := core.NewBranchAnalyzer(core.NewWorktreeManager(a), a).Analyze(context.Background(), linked, linked, core.RefInput{Kind: core.LocalBranch, Value: "main"}, core.BranchQuery{IncludeCounts: true})
	if err != nil {
		t.Fatal(err)
	}
	if versions != 6 || lists != 10 || objects != 12 {
		t.Fatal("Linked root missed reuse or reduced full inspection/registration checks", versions, lists, objects)
	}
	if result.Source.Commit != core.CommitID(source) || result.Target.Commit != core.CommitID(target) || result.Source.CanonicalRef != "refs/heads/feature" || result.Target.CanonicalRef != "refs/heads/main" ||
		!result.Counts.Known || result.Counts.Ahead != 1 || result.Counts.Behind != 1 || !result.History.Checked || result.History.ObservationKey == "" || result.History.CommitClosure != "NOT_CHECKED" ||
		result.History.Source != core.CommitID(source) || result.History.Target != core.CommitID(target) {
		t.Fatal("wrong Linked source, target, counts or history", result)
	}
	record := result.SourceWorktree
	if record.MetadataState != "COMPLETE" || record.Registration != core.RegistrationRegistered || record.Head.Commit != core.CommitID(source) || record.Head.BranchRef != "refs/heads/feature" ||
		record.IsLinked == nil || !*record.IsLinked || record.IsMain == nil || *record.IsMain || record.IsCurrent == nil || !*record.IsCurrent {
		t.Fatal("Linked source was not completely inspected", record)
	}
	if !sameEntity(result.Repository.EntryPath.Absolute, linked) || !sameEntity(record.Path.Absolute, linked) || !sameEntity(record.CommonGitDir.Absolute, result.Repository.CommonGitDir.Absolute) ||
		sameEntity(record.GitDir.Absolute, result.Repository.CommonGitDir.Absolute) || record.GitEntry.Kind != "REGULAR_FILE" || record.GitEntry.ReadState != "READABLE" ||
		!sameEntity(record.GitEntry.Target.Absolute, record.GitDir.Absolute) || record.AdminBacklink.ReadState != "READABLE" || !sameEntity(record.AdminBacklink.Target.Absolute, filepath.Join(linked, ".git")) {
		t.Fatal("Linked Git entry, common scope or backlink association was lost", result.Repository, record)
	}
	if len(result.SourceCheckouts) != 1 || !sameEntity(result.SourceCheckouts[0], linked) || len(result.TargetCheckouts) != 1 || !sameEntity(result.TargetCheckouts[0], r.Root) {
		t.Fatal("shared checkout sets used the wrong worktree", result.SourceCheckouts, result.TargetCheckouts)
	}
	if !bytes.Equal(beforeRefs, r.Run(t, "show-ref")) || !bytes.Equal(beforeRegistrations, r.Run(t, "worktree", "list", "--porcelain", "-z")) {
		t.Fatal("Linked root analysis changed refs or registrations")
	}
	t.Logf("Linked-root reuse verified: Discover/version=%d, registration lists=%d, HEAD object reads=%d; full Source inspections and checkout associations preserved", versions, lists, objects)
}

func TestBranchIndependentEntryIsRediscovered(t *testing.T) {
	r := fixtures.NewRepo(t, fixtures.Options{})
	r.Run(t, "branch", "target", "HEAD")
	entry := filepath.Join(r.Root, "entry")
	if err := os.Mkdir(entry, 0700); err != nil {
		t.Fatal(err)
	}
	a := wmAdapter(t, r)
	original := a.run
	moved := false
	a.run = func(ctx context.Context, in invocation) (core.GitCommandResult, error) {
		result, err := original(ctx, in)
		// The independent entry disappears after full source inspection, while
		// the worktree itself and its administrative directory remain valid.
		if in.kind == "cat_file_type" && !moved {
			if e := os.Rename(entry, entry+"-moved"); e != nil {
				t.Fatal(e)
			}
			moved = true
		}
		return result, err
	}
	result, err := core.NewBranchAnalyzer(core.NewWorktreeManager(a), a).Analyze(context.Background(), entry, r.Root, core.RefInput{Kind: core.LocalBranch, Value: "target"}, core.BranchQuery{})
	assertKind(t, err, core.PathUnavailable)
	if !moved || result.Source.Commit != "" {
		t.Fatal("independent entry failure was hidden", moved, result)
	}
}

func TestBranchRootReplacementFailsClosed(t *testing.T) {
	r := fixtures.NewRepo(t, fixtures.Options{})
	replacement := fixtures.NewRepo(t, fixtures.Options{})
	r.Run(t, "branch", "target", "HEAD")
	before := r.Run(t, "show-ref")
	saved := r.Root + "-saved"
	r.AssertOwned(t, saved)
	r.AssertOwned(t, r.Root)
	replacement.AssertOwned(t, replacement.Root)
	a := wmAdapter(t, r)
	original := a.run
	scopes, moved := 0, false
	a.run = func(ctx context.Context, in invocation) (core.GitCommandResult, error) {
		result, err := original(ctx, in)
		if in.kind == "branch_scope" {
			scopes++
			// Source and target each bracket their resolution with scope checks.
			// Replace only after the final successful target scope read, just
			// before the proposed discovery reuse; keep both repositories intact.
			if scopes == 4 && err == nil {
				if e := os.Rename(r.Root, saved); e != nil {
					t.Fatal(e)
				}
				if e := os.Rename(replacement.Root, r.Root); e != nil {
					t.Fatal(e)
				}
				moved = true
			}
		}
		return result, err
	}
	result, err := core.NewBranchAnalyzer(core.NewWorktreeManager(a), a).Analyze(context.Background(), r.Root, r.Root, core.RefInput{Kind: core.LocalBranch, Value: "target"}, core.BranchQuery{})
	assertKind(t, err, core.StateChanged)
	if !moved || result.Source.Commit != "" {
		t.Fatal("same-path replacement returned normal analysis", moved, result)
	}
	preserved := *r
	preserved.Root = saved
	if !bytes.Equal(before, preserved.Run(t, "show-ref")) {
		t.Fatal("original repository was changed")
	}
}
