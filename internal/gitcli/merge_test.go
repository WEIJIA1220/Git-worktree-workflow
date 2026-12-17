package gitcli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/tests/fixtures"
)

func TestMergeGoldenHistories(t *testing.T) {
	for _, tc := range []struct{ kind, want string }{
		{"equal", core.Verified}, {"ancestor", core.Verified}, {"reverse", core.NotMerged}, {"diverged", core.Inconclusive},
		{"merge", core.Verified}, {"ff", core.Verified}, {"squash", core.Inconclusive}, {"rebase old", core.Inconclusive},
		{"rebase new", core.Verified}, {"revert", core.Verified}, {"unrelated", core.Inconclusive}, {"cherry-pick", core.Inconclusive},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			f := fixtures.NewMergeHistory(t, tc.kind)
			r := f.Repo
			a := wmAdapter(t, r)
			before := string(r.Run(t, "show-ref"))
			start := time.Now()
			v := core.NewMergeVerifier(core.NewBranchAnalyzer(core.NewWorktreeManager(a), a), a)
			result, err := v.Verify(context.Background(), r.Root, r.Root, core.RefInput{Kind: core.LocalBranch, Value: "target"})
			t.Logf("complete Verify: %s", time.Since(start))
			if err != nil || result.Status != tc.want || result.ContentRetention != core.NotEvaluated || string(result.Analysis.Source.Commit) != f.Source || string(result.Analysis.Target.Commit) != f.Target {
				t.Fatal(result, err)
			}
			if string(r.Run(t, "show-ref")) != before {
				t.Fatal("read-only verify changed refs")
			}
		})
	}
}

func TestMergeShallowAndSpecialHistories(t *testing.T) {
	for _, mode := range []string{"shallow positive", "shallow negative", "shallow equal", "replace", "grafts", "replace equal", "grafts equal"} {
		t.Run(mode, func(t *testing.T) {
			r := fixtures.NewRepo(t, fixtures.Options{})
			base := r.OID(t, "HEAD")
			one := r.CommitEmpty(t, "one")
			tip := r.CommitEmpty(t, "tip")
			a := wmAdapter(t, r)
			d, err := a.Discover(context.Background(), r.Root)
			if err != nil {
				t.Fatal(err)
			}
			s, target := one, tip
			want := core.Verified
			switch mode {
			case "shallow positive":
				err = os.WriteFile(filepath.Join(d.Repository.CommonGitDir.Absolute, "shallow"), []byte(one+"\n"), 0600)
			case "shallow negative":
				s, target = tip, one
				want = core.Inconclusive
				err = os.WriteFile(filepath.Join(d.Repository.CommonGitDir.Absolute, "shallow"), []byte(tip+"\n"), 0600)
			case "shallow equal":
				s, target = tip, tip
				err = os.WriteFile(filepath.Join(d.Repository.CommonGitDir.Absolute, "shallow"), []byte(tip+"\n"), 0600)
			case "replace", "replace equal":
				r.Run(t, "update-ref", "refs/replace/"+tip, base)
				want = core.Inconclusive
			case "grafts", "grafts equal":
				err = os.MkdirAll(filepath.Join(d.Repository.CommonGitDir.Absolute, "info"), 0700)
				if err == nil {
					err = os.WriteFile(filepath.Join(d.Repository.CommonGitDir.Absolute, "info", "grafts"), []byte(tip+"\n"), 0600)
				}
				want = core.Inconclusive
			}
			if err != nil {
				t.Fatal(err)
			}
			if strings.HasSuffix(mode, "equal") {
				s, target = tip, tip
				want = core.Verified
			}
			r.Run(t, "branch", "target", target)
			r.Run(t, "switch", "--detach", s)
			v := core.NewMergeVerifier(core.NewBranchAnalyzer(core.NewWorktreeManager(a), a), a)
			result, err := v.Verify(context.Background(), r.Root, r.Root, core.RefInput{Kind: core.FullCommit, Value: target})
			if err != nil || result.Status != want {
				t.Fatal(result, err)
			}
		})
	}
}

func TestMergeMissingParentsWithCommitGraph(t *testing.T) {
	for _, graph := range []bool{false, true} {
		t.Run(map[bool]string{false: "without graph", true: "with graph"}[graph], func(t *testing.T) {
			r := fixtures.NewRepo(t, fixtures.Options{})
			base := r.OID(t, "HEAD")
			middle := r.CommitEmpty(t, "middle")
			tip := r.CommitEmpty(t, "tip")
			a := wmAdapter(t, r)
			d, err := a.Discover(context.Background(), r.Root)
			if err != nil {
				t.Fatal(err)
			}
			if graph {
				r.Run(t, "commit-graph", "write", "--reachable")
			}
			// Only an object in this owned fixture is removed, never a Worktree.
			path := filepath.Join(d.Repository.CommonGitDir.Absolute, "objects", middle[:2], middle[2:])
			r.AssertOwned(t, path)
			if err = os.Rename(path, filepath.Join(r.Base, "quarantined-parent")); err != nil {
				t.Fatal(err)
			}
			err = a.CheckCommitClosure(context.Background(), d.Repository, core.CommitID(tip), core.CommitID(base))
			assertKind(t, err, core.ObjectUnavailable)
			_, err = a.IsAncestor(context.Background(), d.Repository, core.CommitID(base), core.CommitID(tip))
			assertKind(t, err, core.ObjectUnavailable)
			// Equality never asks for the missing old parent closure.
			v := core.NewMergeVerifier(core.NewBranchAnalyzer(core.NewWorktreeManager(a), a), a)
			result, err := v.Verify(context.Background(), r.Root, r.Root, core.RefInput{Kind: core.FullCommit, Value: tip})
			if err != nil || result.Status != core.Verified {
				t.Fatal(result, err)
			}
		})
	}
}

func TestMergeAncestryExitMatrix(t *testing.T) {
	r := fixtures.NewRepo(t, fixtures.Options{})
	base := r.OID(t, "HEAD")
	tip := r.CommitEmpty(t, "tip")
	a := wmAdapter(t, r)
	d, err := a.Discover(context.Background(), r.Root)
	if err != nil {
		t.Fatal(err)
	}
	original := a.run
	for _, tc := range []struct {
		name       string
		code       int
		kind, want string
		output     string
	}{
		{"true", 0, "", "", ""}, {"false", 1, core.GitExecution, "", ""}, {"capability", 129, core.GitExecution, core.UnsupportedCapability, ""},
		{"failure", 128, core.GitExecution, core.ObjectUnavailable, ""}, {"timeout", 1, core.Timeout, core.Timeout, ""},
		{"timeout with partial output", 1, core.Timeout, core.Timeout, "partial"},
		{"canceled", 1, core.Canceled, core.Canceled, ""}, {"overflow", 1, core.OutputLimit, core.OutputLimit, ""}, {"bad output", 0, "", core.OutputParse, "junk\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a.run = func(ctx context.Context, in invocation) (core.GitCommandResult, error) {
				if in.kind != "ancestry_query" {
					return original(ctx, in)
				}
				if !strings.Contains(strings.Join(in.args, " "), "-c core.commitGraph=false merge-base --is-ancestor") {
					t.Fatal(in.args)
				}
				code := tc.code
				result := core.GitCommandResult{Started: true, ExitCode: &code, Stdout: []byte(tc.output)}
				if tc.kind != "" {
					return result, &core.GitError{Kind: tc.kind, Stage: in.kind, Result: &result}
				}
				return result, nil
			}
			value, err := a.ancestorQuery(context.Background(), d.Repository.CommonGitDir.Absolute, core.CommitID(base), core.CommitID(tip))
			if tc.want != "" {
				assertKind(t, err, tc.want)
			} else if err != nil || value != (tc.code == 0) {
				t.Fatal(value, err)
			}
		})
	}
	a.run = original
}
