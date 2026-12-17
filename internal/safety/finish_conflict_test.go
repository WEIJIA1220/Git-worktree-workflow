package safety

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/internal/gitcli"
	"github.com/WEIJIA1220/Git-worktree-workflow/internal/storage"
	"github.com/WEIJIA1220/Git-worktree-workflow/tests/fixtures"
)

func TestF3ConflictBlocksRestoreAndPreservesRecovery(t *testing.T) {
	for _, userAction := range []string{"abort", "commit"} {
		t.Run(userAction, func(t *testing.T) {
			r, recovery, op, snapshot := seededRemovedFixture(t)
			if recovery == nil {
				return
			}
			ctx := t.Context()
			rebuild := userAction == "commit"
			if rebuild {
				r.Run(t, "branch", "-d", "source")
			}
			other := r.AddLinkedWorktree(t, "finish-conflict", "finish-conflict")
			finishFile(t, r, other, "tracked", "source side\n")
			r.Run(t, "-C", other, "add", "tracked")
			r.Run(t, "-C", other, "commit", "-m", "conflicting source")
			finishFile(t, r, r.Root, "tracked", "target side\n")
			r.Run(t, "add", "tracked")
			r.Run(t, "commit", "-m", "conflicting target")
			targetOID := r.OID(t, "HEAD")
			sourceOID := r.OID(t, "refs/heads/finish-conflict")
			discovery, err := recovery.Engine.Port.Discover(ctx, r.Root)
			if err != nil {
				t.Fatal(err)
			}
			root, err := core.NewWorktreeManager(recovery.Engine.Port).Inspect(ctx, r.Root, r.Root)
			if err != nil || len(root.Records) != 1 {
				t.Fatal(root, err)
			}
			j := storage.New(discovery.Repository.CommonGitDir.Absolute)
			lease, err := j.AcquireLease()
			if err != nil {
				t.Fatal(err)
			}
			policy, err := recovery.Engine.Port.(FinishFactsPort).InspectFinishPolicy(ctx, root.Records[0])
			if err != nil {
				t.Fatal(err)
			}
			raw, err := encodeFinishSnapshot(FinishFacts{
				Mode:         finishMergeCommit,
				Target:       root.Records[0],
				TargetPolicy: policy,
				Merge: core.MergeResult{Analysis: core.BranchAnalysis{
					Repository:     discovery.Repository,
					SourceWorktree: core.WorktreeRecord{RegisteredPath: other},
					Source:         core.ResolvedCommit{CanonicalRef: "refs/heads/finish-conflict", Commit: core.CommitID(sourceOID)},
					Target:         core.ResolvedCommit{CanonicalRef: "refs/heads/main", Commit: core.CommitID(targetOID)},
				}},
			})
			if err != nil {
				t.Fatal(err)
			}
			parent, err := j.CreateFinish(lease, raw, "PREVIEWED")
			if err != nil {
				t.Fatal(err)
			}
			parent, err = j.ConsumeFinish(lease, parent)
			if err != nil {
				t.Fatal(err)
			}
			parent, err = j.RecordFinish(lease, parent, "MERGING", storage.FinishEvent{}, "")
			if err != nil {
				t.Fatal(err)
			}
			// Real isolated Git conflict. Test pending MERGING in one case and
			// journal-confirmed CONFLICT in the other.
			r.AssertOwned(t, r.Root)
			mergeCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
			cmd := exec.CommandContext(mergeCtx, r.Git, "-c", "rerere.enabled=false", "merge", "--no-edit", "--no-autostash", "--", sourceOID)
			cmd.Dir, cmd.Env = r.Root, r.Env
			out, err := cmd.CombinedOutput()
			cancel()
			var exitErr *exec.ExitError
			if !errors.As(err, &exitErr) || exitErr.ExitCode() != 1 {
				t.Fatalf("fixture did not produce a merge conflict: %v\n%s", err, out)
			}
			if rebuild {
				parent, err = j.RecordFinish(lease, parent, "CONFLICT", storage.FinishEvent{MergeOutcome: "CONFLICT"}, "MERGE_CONFLICT")
				if err != nil {
					t.Fatal(err)
				}
			}
			if err := lease.Release(); err != nil {
				t.Fatal(err)
			}
			options := RestoreOptions{Confirm: true, RebuildBranch: rebuild}
			assertBlocked := func(code string) {
				t.Helper()
				if _, err := recovery.Restore(ctx, other, op.ID, options); Code(err) != code {
					t.Fatalf("restore error %v, want %s", err, code)
				}
				current, err := j.Read(op.ID)
				if err != nil || current.Digest != op.Digest || current.State != "REMOVED" {
					t.Fatalf("restore changed removal record: %s %v", current.State, err)
				}
				if _, err := os.Lstat(snapshot.Worktree.Path.Absolute); !os.IsNotExist(err) {
					t.Fatalf("restore created a path: %v", err)
				}
				commit, err := recovery.Writes.ReadBackup(ctx, snapshot.Repository, op.ID)
				if err != nil || commit != snapshot.Source.Commit {
					t.Fatalf("restore changed backup commit: %q %v", commit, err)
				}
				_, exists, err := recovery.Writes.LookupBranch(ctx, snapshot.Repository, snapshot.Source.CanonicalRef)
				if err != nil || exists == rebuild {
					t.Fatalf("restore changed branch existence: %t %v", exists, err)
				}
			}
			assertBlocked("MERGE_IN_PROGRESS")
			marker := filepath.Join(discovery.Repository.CommonGitDir.Absolute, "MERGE_HEAD")
			r.AssertOwned(t, marker)
			before, err := os.ReadFile(marker)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(marker, []byte("malformed\n"), 0600); err != nil {
				t.Fatal(err)
			}
			assertBlocked("CONFLICT_CHECK_FAILED")
			if err := os.WriteFile(marker, before, 0600); err != nil {
				t.Fatal(err)
			}
			if userAction == "abort" {
				r.Run(t, "merge", "--abort")
			} else {
				finishFile(t, r, r.Root, "tracked", "manual resolution\n")
				r.Run(t, "add", "tracked")
				r.Run(t, "commit", "-m", "resolve fixture conflict")
			}
			restored, err := recovery.Restore(ctx, other, op.ID, options)
			if err != nil || restored.State != "RESTORED" {
				t.Fatalf("restore after manual %s: %s %v", userAction, restored.State, err)
			}
			current, err := j.ReadFinish(parent.ID)
			if err != nil || parent.Digest != current.Digest {
				t.Fatal("restore changed finish history", err)
			}
		})
	}
}

func TestF3ConflictMissingOriginalTargetFailsClosed(t *testing.T) {
	r := fixtures.NewRepo(t, fixtures.Options{})
	targetPath := r.AddLinkedWorktree(t, "finish-target", "finish-target")
	port, err := gitcli.New(gitcli.Options{ExecutablePath: r.Git, WorkingDirectory: r.Root, Environment: r.Env})
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	result, err := core.NewWorktreeManager(port).Inspect(ctx, r.Root, targetPath)
	if err != nil || len(result.Records) != 1 {
		t.Fatalf("original target: %+v %v", result, err)
	}
	repo, target := result.Repository, result.Records[0]
	policy, err := port.InspectFinishPolicy(ctx, target)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := encodeFinishSnapshot(FinishFacts{
		Mode:         finishMergeCommit,
		Target:       target,
		TargetPolicy: policy,
		Merge: core.MergeResult{Analysis: core.BranchAnalysis{
			Repository:     repo,
			SourceWorktree: core.WorktreeRecord{RegisteredPath: r.Root},
			Source:         core.ResolvedCommit{CanonicalRef: "refs/heads/main", Commit: core.CommitID(r.OID(t, "main"))},
			Target:         core.ResolvedCommit{CanonicalRef: target.Head.BranchRef, Commit: target.Head.Commit},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	j := storage.New(repo.CommonGitDir.Absolute)
	lease, err := j.AcquireLease()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := lease.Release(); err != nil {
			t.Error(err)
		}
	}()
	parent, err := j.CreateFinish(lease, raw, "PREVIEWED")
	if err != nil {
		t.Fatal(err)
	}
	parent, err = j.ConsumeFinish(lease, parent)
	if err != nil {
		t.Fatal(err)
	}
	parent, err = j.RecordFinish(lease, parent, "MERGING", storage.FinishEvent{}, "")
	if err != nil {
		t.Fatal(err)
	}
	parent, err = j.RecordFinish(lease, parent, "CONFLICT", storage.FinishEvent{MergeOutcome: "CONFLICT"}, "MERGE_CONFLICT")
	if err != nil {
		t.Fatal(err)
	}
	// A historical record whose Git conflict was already cleared still
	// needs live evidence from its original Target.
	if err := requireNoFinishConflict(ctx, j, lease, repo, port); err != nil {
		t.Fatalf("intact original Target could not be checked: %v", err)
	}
	r.AssertOwned(t, targetPath)
	r.Run(t, "worktree", "remove", "--", targetPath)
	if err := requireNoFinishConflict(ctx, j, lease, repo, port); Code(err) != "CONFLICT_CHECK_FAILED" {
		t.Fatalf("missing original Target allowed writes: %v", err)
	}
	current, err := j.ReadFinish(parent.ID)
	if err != nil || current.Digest != parent.Digest || current.State != "CONFLICT" {
		t.Fatalf("original conflict history changed: %+v %v", current, err)
	}
}
