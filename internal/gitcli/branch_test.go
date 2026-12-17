package gitcli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/tests/fixtures"
)

func branchScope(t *testing.T, r *fixtures.Repo) (*Adapter, core.RepositoryIdentity, core.WorktreeRecord) {
	t.Helper()
	a := wmAdapter(t, r)
	selected, err := core.NewWorktreeManager(a).Inspect(context.Background(), r.Root, r.Root)
	if err != nil {
		t.Fatal(err)
	}
	return a, selected.Repository, selected.Records[0]
}
func TestBranchLinkedScopeAndCounts(t *testing.T) {
	r := fixtures.NewRepo(t, fixtures.Options{})
	base := r.OID(t, "HEAD")
	r.Run(t, "branch", "target", base)
	r.Run(t, "switch", "target")
	target := r.CommitEmpty(t, "target one")
	r.Run(t, "switch", "main")
	r.CommitEmpty(t, "source one")
	r.CommitEmpty(t, "source two")
	linked := r.AddLinkedWorktree(t, "source", "selected")
	r.Run(t, "-C", linked, "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", "selected only")
	source := strings.TrimSuffix(string(r.Run(t, "-C", linked, "rev-parse", "HEAD")), "\n")
	third := r.AddLinkedWorktree(t, "third", "unrelated entry")
	r.Run(t, "-C", third, "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", "third only")
	a := wmAdapter(t, r)
	analyzer := core.NewBranchAnalyzer(core.NewWorktreeManager(a), a)
	result, err := analyzer.Analyze(context.Background(), third, linked, core.RefInput{Kind: core.LocalBranch, Value: "target"}, core.BranchQuery{IncludeCounts: true})
	if err != nil {
		t.Fatal(err)
	}
	if string(result.Source.Commit) != source || string(result.Target.Commit) != target || result.Source.CanonicalRef != "refs/heads/source" || result.Counts.Ahead != 3 || result.Counts.Behind != 1 || !result.Counts.Known || !result.History.Checked || len(result.SourceCheckouts) != 1 || !fixtures.PathEqual(result.SourceCheckouts[0], linked) {
		t.Fatal(result)
	}
	counts, err := a.AheadBehind(context.Background(), result.Repository, result.Target.Commit, result.Source.Commit)
	if err != nil || counts.Ahead != 1 || counts.Behind != 3 {
		t.Fatal("reversed counts", counts, err)
	}
	// Whole analyzer remains read-only even with pending user files present.
	before := r.Run(t, "show-ref")
	file := filepath.Join(linked, "untracked")
	r.AssertOwned(t, file)
	if err := os.WriteFile(file, []byte("retained"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = analyzer.Analyze(context.Background(), r.Root, linked, core.RefInput{Kind: core.FullCommit, Value: target}, core.BranchQuery{}); err != nil {
		t.Fatal(err)
	}
	if string(before) != string(r.Run(t, "show-ref")) {
		t.Fatal("refs mutated")
	}
	data, err := os.ReadFile(file)
	if err != nil || string(data) != "retained" {
		t.Fatal("work file mutated", err)
	}
}
func TestBranchTypedTargets(t *testing.T) {
	for _, format := range []string{"sha1", "sha256"} {
		t.Run(format, func(t *testing.T) {
			r := fixtures.NewRepo(t, fixtures.Options{ObjectFormat: format})
			r.Run(t, "tag", "-a", "-m", "tag", "main")
			a, repo, scope := branchScope(t, r)
			for _, input := range []core.RefInput{{Kind: core.LocalBranch, Value: "main"}, {Kind: core.LocalBranch, Value: "refs/heads/main"}, {Kind: core.FullCommit, Value: r.OID(t, "HEAD")}, {Kind: core.FullCommit, Value: strings.ToUpper(r.OID(t, "HEAD"))}} {
				got, err := a.ResolveCommit(context.Background(), repo, scope, input)
				if err != nil || string(got.Commit) != r.OID(t, "HEAD") {
					t.Fatal(input, got, err)
				}
			}
			for _, input := range []core.RefInput{{Kind: core.LocalBranch, Value: "@{-1}"}, {Kind: core.LocalBranch, Value: "refs/tags/main"}, {Kind: core.LocalBranch, Value: "-option"}, {Kind: core.LocalBranch, Value: "main\x00"}, {Kind: core.FullCommit, Value: "123abc"}, {Kind: core.FullCommit, Value: strings.Repeat("0", len(scope.Head.Commit))}, {Kind: core.FullCommit, Value: "HEAD"}, {Kind: core.WorktreeHead, Value: "other"}} {
				_, err := a.ResolveCommit(context.Background(), repo, scope, input)
				assertKind(t, err, core.InvalidArgument)
			}
			for _, expr := range []string{"refs/tags/main", "HEAD^{tree}"} {
				_, err := a.ResolveCommit(context.Background(), repo, scope, core.RefInput{Kind: core.FullCommit, Value: r.OID(t, expr)})
				assertKind(t, err, core.RefUnresolved)
			}
			_, err := a.ResolveCommit(context.Background(), repo, scope, core.RefInput{Kind: core.LocalBranch, Value: "missing"})
			assertKind(t, err, core.RefUnresolved)
			_, err = a.ResolveCommit(context.Background(), repo, scope, core.RefInput{Kind: core.FullCommit, Value: strings.Repeat("3", len(scope.Head.Commit))})
			assertKind(t, err, core.ObjectUnavailable)
			r.Run(t, "symbolic-ref", "refs/heads/alias", "refs/heads/main")
			_, err = a.ResolveCommit(context.Background(), repo, scope, core.RefInput{Kind: core.LocalBranch, Value: "alias"})
			assertKind(t, err, core.RefUnresolved)
		})
	}
}
func TestBranchDetachedUnbornAndLayouts(t *testing.T) {
	for _, mode := range []string{"detached", "unborn", "separate", "bare-common", "relative backlink", "neighbor unknown"} {
		t.Run(mode, func(t *testing.T) {
			r := fixtures.NewRepo(t, fixtures.Options{NoInitialCommit: mode == "unborn", SeparateGitDir: mode == "separate", Bare: mode == "bare-common"})
			entry, source := r.Root, r.Root
			if mode == "bare-common" {
				source = filepath.Join(r.Base, "linked")
				r.Run(t, "worktree", "add", source, "main")
				entry = source
			}
			if mode == "detached" {
				r.Run(t, "switch", "--detach", "HEAD")
			}
			a := wmAdapter(t, r)
			if mode == "relative backlink" || mode == "neighbor unknown" {
				linked := r.AddLinkedWorktree(t, "feature", "linked")
				d, err := a.Discover(context.Background(), linked)
				if err != nil {
					t.Fatal(err)
				}
				if mode == "relative backlink" {
					source = linked
					err = os.WriteFile(filepath.Join(d.Current.GitDir.Absolute, "gitdir"), []byte("relative/.git\n"), 0600)
				} else {
					err = os.WriteFile(filepath.Join(d.Current.GitDir.Absolute, "HEAD"), []byte(strings.Repeat("0", 40)+"\n"), 0600)
				}
				if err != nil {
					t.Fatal(err)
				}
			}
			analyzer := core.NewBranchAnalyzer(core.NewWorktreeManager(a), a)
			target := core.RefInput{Kind: core.LocalBranch, Value: "main"}
			if mode == "detached" {
				target = core.RefInput{Kind: core.FullCommit, Value: r.OID(t, "HEAD")}
			}
			got, err := analyzer.Analyze(context.Background(), entry, source, target, core.BranchQuery{})
			switch mode {
			case "unborn":
				assertKind(t, err, core.RefUnresolved)
			case "bare-common":
				assertKind(t, err, core.UnsupportedLayout)
			case "relative backlink":
				if err == nil {
					t.Fatal("relative backlink accepted")
				}
			case "neighbor unknown":
				assertKind(t, err, core.WorktreeRegistration)
			default:
				if err != nil {
					t.Fatal(err)
				}
				if mode == "detached" && got.Source.CanonicalRef != "" {
					t.Fatal(got)
				}
			}
		})
	}
}

func TestBranchSourceAndNeighborAliasesFailClosed(t *testing.T) {
	for _, mode := range []string{"source", "neighbor"} {
		t.Run(mode, func(t *testing.T) {
			r := fixtures.NewRepo(t, fixtures.Options{})
			linked := r.AddLinkedWorktree(t, "feature", "linked")
			t.Logf("Git version=%q; fixture/adapter executable=%q", strings.TrimSpace(string(r.Run(t, "--version"))), r.Git)
			a := wmAdapter(t, r)
			manager := core.NewWorktreeManager(a)
			analyzer := core.NewBranchAnalyzer(manager, a)
			target := core.RefInput{Kind: core.LocalBranch, Value: "main"}
			// Ordinary HEAD -> direct branch succeeds before the alias is added.
			if _, err := analyzer.Analyze(context.Background(), r.Root, r.Root, target, core.BranchQuery{}); err != nil {
				t.Fatal("direct branch rejected", err)
			}
			r.Run(t, "symbolic-ref", "refs/heads/alias", "refs/heads/main")
			aliasPath := r.Root
			if mode == "neighbor" {
				aliasPath = linked
			}
			r.Run(t, "-C", aliasPath, "symbolic-ref", "HEAD", "refs/heads/alias")
			t.Logf("raw HEAD ref=%q; worktree porcelain=%q", r.Run(t, "-C", aliasPath, "symbolic-ref", "--quiet", "--no-recurse", "HEAD"), r.Run(t, "worktree", "list", "--porcelain", "-z"))
			var originalError *core.GitError
			if mode == "source" {
				_, err := manager.Inspect(context.Background(), r.Root, r.Root)
				if !errors.As(err, &originalError) {
					t.Fatal("source alias did not reach the existing WM error boundary", err)
				}
				t.Logf("existing Source WM error=%s/%s", originalError.Kind, originalError.Stage)
			}
			result, err := analyzer.Analyze(context.Background(), r.Root, r.Root, target, core.BranchQuery{})
			if mode == "source" {
				var actual *core.GitError
				if !errors.As(err, &actual) || actual.Kind != originalError.Kind || actual.Stage != originalError.Stage {
					t.Fatalf("source alias error was not preserved: got %v, want %v", err, originalError)
				}
			} else {
				assertKind(t, err, core.WorktreeRegistration)
			}
			if result.Source.Commit != "" || len(result.SourceCheckouts) != 0 || len(result.TargetCheckouts) != 0 {
				t.Fatal("alias published a normal or incomplete analysis", result)
			}
		})
	}
}
