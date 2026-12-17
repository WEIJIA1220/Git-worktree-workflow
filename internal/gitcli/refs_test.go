package gitcli

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/tests/fixtures"
)

func commandFailure(kind string, code int) (core.GitCommandResult, error) {
	r := core.GitCommandResult{Started: true, ExitCode: &code}
	return r, &core.GitError{Kind: kind, Stage: "injected", Result: &r}
}

func TestBranchSourceDirectoryReplacement(t *testing.T) {
	r := fixtures.NewRepo(t, fixtures.Options{})
	linked := r.AddLinkedWorktree(t, "source", "source")
	a := wmAdapter(t, r)
	selected, err := core.NewWorktreeManager(a).Inspect(context.Background(), r.Root, linked)
	if err != nil {
		t.Fatal(err)
	}
	old := filepath.Join(r.Base, "retained-source-directory")
	r.AssertOwned(t, linked)
	r.AssertOwned(t, old)
	if err := os.Rename(linked, old); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(linked, 0700); err != nil {
		t.Fatal(err)
	}
	_, err = a.ResolveCommit(context.Background(), selected.Repository, selected.Records[0], core.RefInput{Kind: core.WorktreeHead, Value: "HEAD"})
	assertKind(t, err, core.StateChanged)
}

func TestBranchCombinedScopeFailure(t *testing.T) {
	r := fixtures.NewRepo(t, fixtures.Options{})
	_, repo, scope := branchScope(t, r)
	for _, kind := range []string{core.GitExecution, core.Timeout, core.Canceled, core.OutputLimit, core.PermissionDenied} {
		a := wmAdapter(t, r)
		original := a.run
		a.run = func(ctx context.Context, in invocation) (core.GitCommandResult, error) {
			if in.kind == "branch_scope" {
				return commandFailure(kind, 129)
			}
			return original(ctx, in)
		}
		_, err := a.ResolveCommit(context.Background(), repo, scope, core.RefInput{Kind: core.FullCommit, Value: string(scope.Head.Commit)})
		want := kind
		if kind == core.GitExecution {
			want = core.UnsupportedCapability
		}
		assertKind(t, err, want)
	}
}
func TestBranchRefCommandMatrix(t *testing.T) {
	r := fixtures.NewRepo(t, fixtures.Options{})
	_, repo, scope := branchScope(t, r)
	for _, stage := range []string{"check_ref_format", "ref_exists", "symbolic_ref_read", "ref_end_of_options", "cat_file_type"} {
		for _, code := range []int{1, 2, 129, 128} {
			t.Run(fmt.Sprintf("%s_%d", stage, code), func(t *testing.T) {
				a := wmAdapter(t, r)
				original := a.run
				a.run = func(ctx context.Context, in invocation) (core.GitCommandResult, error) {
					if in.kind == stage {
						return commandFailure(core.GitExecution, code)
					}
					return original(ctx, in)
				}
				got, err := a.ResolveCommit(context.Background(), repo, scope, core.RefInput{Kind: core.LocalBranch, Value: "main"})
				if stage == "symbolic_ref_read" && code == 1 {
					if err != nil || got.Commit != scope.Head.Commit {
						t.Fatal(got, err)
					}
					return
				}
				want := core.GitExecution
				if code == 129 {
					want = core.UnsupportedCapability
				} else if stage == "check_ref_format" && code == 1 {
					want = core.InvalidArgument
				} else if stage == "ref_exists" && (code == 1 || code == 2) || stage == "ref_end_of_options" {
					want = core.RefUnresolved
				} else if stage == "cat_file_type" {
					want = core.ObjectUnavailable
				}
				assertKind(t, err, want)
				if got.Commit != "" {
					t.Fatal("failure returned commit")
				}
				caps, e := a.Capabilities(context.Background())
				if e != nil {
					t.Fatal(e)
				}
				if code == 129 && caps.Features[stage] != core.Unsupported {
					t.Fatal("unsupported capability not recorded", caps)
				}
				if stage == "ref_exists" && code == 2 && caps.Features[stage] != core.Supported {
					t.Fatal("missing ref was not a valid existence query")
				}
			})
		}
	}
}
func TestBranchRunnerFailuresAndBadOutput(t *testing.T) {
	r := fixtures.NewRepo(t, fixtures.Options{})
	_, repo, scope := branchScope(t, r)
	for _, stage := range []string{"check_ref_format", "ref_exists", "symbolic_ref_read", "ref_end_of_options", "cat_file_type"} {
		for _, kind := range []string{core.Timeout, core.Canceled, core.OutputLimit, core.GitUnavailable, core.PermissionDenied} {
			a := wmAdapter(t, r)
			original := a.run
			a.run = func(ctx context.Context, in invocation) (core.GitCommandResult, error) {
				if in.kind == stage {
					return commandFailure(kind, 129)
				}
				return original(ctx, in)
			}
			_, err := a.ResolveCommit(context.Background(), repo, scope, core.RefInput{Kind: core.LocalBranch, Value: "main"})
			assertKind(t, err, kind)
		}
		a := wmAdapter(t, r)
		original := a.run
		a.run = func(ctx context.Context, in invocation) (core.GitCommandResult, error) {
			if in.kind == stage {
				code := 0
				return core.GitCommandResult{Started: true, ExitCode: &code, Stdout: []byte("invalid\n")}, nil
			}
			return original(ctx, in)
		}
		_, err := a.ResolveCommit(context.Background(), repo, scope, core.RefInput{Kind: core.LocalBranch, Value: "main"})
		assertKind(t, err, core.OutputParse)
	}
}
func TestBranchCapabilityPathsAndOriginalObjects(t *testing.T) {
	r := fixtures.NewRepo(t, fixtures.Options{})
	base := r.OID(t, "HEAD")
	newCommit := r.CommitEmpty(t, "second")
	a, repo, scope := branchScope(t, r)
	caps, err := a.Capabilities(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range branchFeatures {
		if caps.Features[key] != core.Unverified {
			t.Fatal("unrequested BA capability already verified", key)
		}
	}
	original := a.run
	a.run = func(ctx context.Context, in invocation) (core.GitCommandResult, error) {
		if in.kind == "check_ref_format" || in.kind == "ref_exists" || in.kind == "symbolic_ref_read" || in.kind == "ref_end_of_options" {
			t.Fatal("FULL_COMMIT requested ref parsing", in.kind)
		}
		return original(ctx, in)
	}
	if _, err = a.ResolveCommit(context.Background(), repo, scope, core.RefInput{Kind: core.FullCommit, Value: newCommit}); err != nil {
		t.Fatal(err)
	}
	a.run = original
	r.Run(t, "update-ref", "refs/replace/"+newCommit, r.OID(t, "HEAD^{tree}"))
	// Reading the replacement's type (tree) would incorrectly reject the commit.
	if _, err = a.ResolveCommit(context.Background(), repo, scope, core.RefInput{Kind: core.FullCommit, Value: newCommit}); err != nil {
		t.Fatal("replacement affected original object type", err)
	}
	equal, err := a.AheadBehind(context.Background(), repo, core.CommitID(base), core.CommitID(base))
	if err != nil || !equal.Known || equal.Ahead != 0 || equal.Behind != 0 {
		t.Fatal(equal, err)
	}
	caps, err = a.Capabilities(context.Background())
	if err != nil || caps.Features["rev_list_left_right_count"] != core.Unverified {
		t.Fatal("equality upgraded count capability", caps, err)
	}
	caps.Features["no_replace_objects"] = core.Unsupported
	again, _ := a.Capabilities(context.Background())
	if again.Features["no_replace_objects"] != core.Supported {
		t.Fatal("capability map escaped")
	}
	// A data error retains supported type capability, never becomes unsupported.
	_, err = a.ResolveCommit(context.Background(), repo, scope, core.RefInput{Kind: core.FullCommit, Value: strings.Repeat("3", 40)})
	assertKind(t, err, core.ObjectUnavailable)
	again, _ = a.Capabilities(context.Background())
	if again.Features["cat_file_type"] != core.Supported {
		t.Fatal("missing object corrupted capability")
	}
}
