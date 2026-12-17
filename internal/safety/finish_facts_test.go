package safety

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/tests/fixtures"
)

func finishFixture(t *testing.T) (*fixtures.Repo, FinishFactsPort, string) {
	t.Helper()
	r, e, source := previewFixture(t)
	return r, e.Port.(FinishFactsPort), source
}

func finishFile(t *testing.T, r *fixtures.Repo, root, name, content string) {
	t.Helper()
	path := filepath.Join(root, name)
	r.AssertOwned(t, path)
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}

func finishCommit(t *testing.T, r *fixtures.Repo, root, name string) {
	t.Helper()
	finishFile(t, r, root, name, "fixture content\n")
	r.Run(t, "-C", root, "add", "--", name)
	r.Run(t, "-C", root, "commit", "-m", name)
}

func TestFinishFactsPlans(t *testing.T) {
	for _, tt := range []struct {
		name, plan, status, reason string
	}{
		{"equal", alreadyContained, core.Verified, ""},
		{"fast-forward", fastForward, core.NotMerged, ""},
		{"fork", mergeRequired, core.Inconclusive, "FAST_FORWARD_REQUIRED"},
		{"unrelated", undetermined, core.Inconclusive, "MERGE_RELATIONSHIP_UNPROVEN"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r, port, source := finishFixture(t)
			if tt.name != "equal" {
				finishCommit(t, r, source, "source.txt")
			}
			if tt.name == "fork" {
				finishCommit(t, r, r.Root, "main.txt")
			}
			if tt.name == "unrelated" {
				tree := r.OID(t, "HEAD^{tree}")
				oid := r.OID(t, "HEAD")
				root := string(r.Run(t, "commit-tree", tree, "-m", "unrelated root"))
				r.Run(t, "update-ref", "refs/heads/main", root[:len(root)-1], oid)
			}
			beforeSource := r.OID(t, "source")
			beforeTarget := r.OID(t, "main")
			t.Chdir(r.Root)
			facts, err := ObserveFinish(t.Context(), port, r.Root, source, "main", "")
			if err != nil || facts.Plan != tt.plan || facts.Merge.Status != tt.status || facts.Mode != finishFFOnly ||
				facts.Merge.ContentRetention != core.NotEvaluated || !fixtures.PathEqual(facts.Target.Path.Absolute, r.Root) ||
				!facts.SourceFiles.Complete || !facts.TargetFiles.Complete {
				t.Fatalf("plan=%q status=%q mode=%q reasons=%v err=%v", facts.Plan, facts.Merge.Status, facts.Mode, facts.Reasons, err)
			}
			wantReasons := []string{}
			if tt.reason != "" {
				wantReasons = append(wantReasons, tt.reason)
			}
			if gate := CheckWritePlatform(r.Root, source); gate != nil {
				wantReasons = append(wantReasons, Code(gate))
			}
			if len(facts.Reasons) != len(wantReasons) {
				t.Fatalf("reasons=%v want %v", facts.Reasons, wantReasons)
			}
			for _, reason := range wantReasons {
				if !slices.Contains(facts.Reasons, reason) {
					t.Fatalf("reasons=%v missing %q", facts.Reasons, reason)
				}
			}
			expected := map[string]string{"equal": beforeTarget, "fast-forward": beforeSource}[tt.name]
			if string(facts.ExpectedTargetAfter) != expected {
				t.Fatalf("expected target=%q want %q", facts.ExpectedTargetAfter, expected)
			}
			if tt.name == "fast-forward" || tt.name == "fork" {
				explicit, err := ObserveFinish(t.Context(), port, r.Root, source, "main", finishFFOnly)
				if err != nil || explicit.Plan != facts.Plan || explicit.Mode != facts.Mode ||
					!slices.Equal(explicit.Reasons, facts.Reasons) || explicit.ExpectedTargetAfter != facts.ExpectedTargetAfter {
					t.Fatalf("explicit mode plan=%q reasons=%v err=%v", explicit.Plan, explicit.Reasons, err)
				}
			}
			if r.OID(t, "source") != beforeSource || r.OID(t, "main") != beforeTarget {
				t.Fatal("planning changed a branch")
			}
			if _, err := os.Lstat(filepath.Join(r.Root, ".git", "wtg")); !os.IsNotExist(err) {
				t.Fatalf("planning created or could not inspect journal metadata: %v", err)
			}
		})
	}
}

func TestFinishFactsProtection(t *testing.T) {
	t.Run("files and locks on both sides", func(t *testing.T) {
		r, port, source := finishFixture(t)
		target := r.AddLinkedWorktree(t, "target", "target")
		finishCommit(t, r, target, "tracked")
		finishFile(t, r, target, "tracked", "local modification")
		r.Run(t, "worktree", "lock", source)
		r.Run(t, "worktree", "lock", target)
		info := filepath.Join(r.Root, ".git", "info")
		r.AssertOwned(t, info)
		if err := os.Mkdir(info, 0700); err != nil && !os.IsExist(err) {
			t.Fatal(err)
		}
		finishFile(t, r, r.Root, ".git/info/exclude", "*.ignored\n")
		finishFile(t, r, source, "left.ignored", "source ignored")
		finishFile(t, r, target, "right.ignored", "target ignored")
		finishFile(t, r, target, "untracked", "target untracked")
		finishFile(t, r, source, "staged", "source staged")
		r.Run(t, "-C", source, "add", "staged")
		facts, err := ObserveFinish(t.Context(), port, r.Root, source, "target", finishFFOnly)
		if err != nil || !fixtures.PathEqual(facts.Target.Path.Absolute, target) {
			t.Fatalf("target=%q err=%v", facts.Target.Path.Absolute, err)
		}
		for _, reason := range []string{"SOURCE_IGNORED_FILES", "SOURCE_STAGED_FILES", "SOURCE_WORKTREE_LOCKED",
			"TARGET_IGNORED_FILES", "TARGET_UNTRACKED_FILES", "TARGET_TRACKED_CONTENT_MISMATCH", "TARGET_WORKTREE_LOCKED"} {
			if !slices.Contains(facts.Reasons, reason) {
				t.Errorf("reasons=%v missing %q", facts.Reasons, reason)
			}
		}
		for _, path := range []string{filepath.Join(source, "left.ignored"), filepath.Join(target, "right.ignored")} {
			if _, err := os.ReadFile(path); err != nil {
				t.Fatal(err)
			}
		}
	})
	t.Run("source cwd", func(t *testing.T) {
		r, port, source := finishFixture(t)
		t.Chdir(source)
		if _, err := ObserveFinish(t.Context(), port, r.Root, source, "main", finishFFOnly); Code(err) != "PROTECTED_PATH" {
			t.Fatal(err)
		}
	})
}

type finishScanPort struct {
	FinishFactsPort
	after func(core.WorktreeRecord) error
}

func (p finishScanPort) InspectFiles(ctx context.Context, repo core.RepositoryIdentity, w core.WorktreeRecord) (core.FileState, error) {
	f, err := p.FinishFactsPort.InspectFiles(ctx, repo, w)
	if err == nil {
		err = p.after(w)
	}
	return f, err
}

func TestFinishFactsRechecksEndpoints(t *testing.T) {
	r, base, source := finishFixture(t)
	port := finishScanPort{base, func(w core.WorktreeRecord) error {
		if w.Head.BranchRef == "refs/heads/main" {
			finishCommit(t, r, r.Root, "later.txt")
		}
		return nil
	}}
	if _, err := ObserveFinish(t.Context(), port, r.Root, source, "main", finishFFOnly); Code(err) != "PREVIEW_CHANGED" {
		t.Fatal(err)
	}
}

func TestFinishFactsPreservesScanErrors(t *testing.T) {
	r, base, source := finishFixture(t)
	port := finishScanPort{base, func(w core.WorktreeRecord) error {
		if w.Head.BranchRef == "refs/heads/main" {
			return &core.GitError{Kind: core.OutputLimit, Stage: "ignored"}
		}
		return nil
	}}
	if _, err := ObserveFinish(t.Context(), port, r.Root, source, "main", finishFFOnly); Code(err) != core.OutputLimit {
		t.Fatal(err)
	}
}
