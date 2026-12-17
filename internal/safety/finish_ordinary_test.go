package safety

import (
	"context"
	"os"
	"slices"
	"testing"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/internal/storage"
)

type f3WriteFault struct {
	FinishMergePort
	commitWriter finishCommitWriter
	afterWrite   func()
}

func (w f3WriteFault) MergeCommitFinish(ctx context.Context, repo core.RepositoryIdentity, target core.WorktreeRecord, source core.CommitID, policy core.FinishCommitPolicy) (core.GitCommandResult, error) {
	result, err := w.commitWriter.MergeCommitFinish(ctx, repo, target, source, policy)
	if err == nil && ordinaryMergeExited(result, 0) {
		w.afterWrite()
	}
	return result, err
}

func TestF3StopsBeforeCleanupOnWriteDrift(t *testing.T) {
	for _, kind := range []string{"source-tip", "target-tip", "untracked", "ignored"} {
		t.Run(kind, func(t *testing.T) {
			r, port, source := finishFixture(t)
			r.Run(t, "config", "user.name", "WTG F3 Fixture")
			r.Run(t, "config", "user.email", "finish@example.invalid")
			finishCommit(t, r, source, "source.txt")
			finishFile(t, r, r.Root, ".gitignore", "fixture.ignored\n")
			r.Run(t, "add", ".gitignore")
			r.Run(t, "commit", "-m", "target")
			t.Chdir(r.Root)
			targetBefore := r.OID(t, "main")
			writer := f3WriteFault{
				FinishMergePort: port.(FinishMergePort),
				commitWriter:    port.(finishCommitWriter),
				afterWrite: func() {
					switch kind {
					case "source-tip":
						finishCommit(t, r, source, "late-source.txt")
					case "target-tip":
						finishCommit(t, r, r.Root, "late-target.txt")
					case "untracked":
						finishFile(t, r, r.Root, "late-untracked.txt", "keep me\n")
					case "ignored":
						finishFile(t, r, r.Root, "fixture.ignored", "keep me\n")
					}
				},
			}
			manager := FinishManager{Facts: port, Merge: writer, Writes: port.(WritePort)}
			preview, err := manager.Preview(t.Context(), r.Root, source, "main", finishMergeCommit)
			if gate := CheckWritePlatform(r.Root, source); gate != nil {
				if Code(err) != "PLATFORM_NOT_CERTIFIED" {
					t.Fatalf("platform restriction: %v", err)
				}
				return
			}
			if err != nil || preview.Operation.State != "PREVIEWED" || preview.Facts.ExpectedTargetAfter != "" {
				t.Fatalf("preview state=%s reasons=%v err=%v", preview.Operation.State, preview.Facts.Reasons, err)
			}
			id := preview.Operation.ID
			result, err := manager.Execute(t.Context(), r.Root, id, id)
			if Code(err) != "RESULT_UNCERTAIN" || result.Operation.State != "NEEDS_REVIEW" || result.ChildID != "" ||
				r.OID(t, "main") == targetBefore || len(r.Run(t, "for-each-ref", "refs/wtg/backup")) != 0 {
				t.Fatalf("state=%s child=%q err=%v", result.Operation.State, result.ChildID, err)
			}
			if _, err := os.Stat(source); err != nil {
				t.Fatalf("source worktree removed: %v", err)
			}
		})
	}
}

type f3CommitEvidence struct {
	FinishFactsPort
	finishCommitFactsPort
	target        core.WorktreeRecord
	parents       []core.CommitID
	policy        core.FinishPolicy
	mergeState    core.FinishMergeState
	mergeStateErr error
}

func (s f3CommitEvidence) InspectWorktree(context.Context, core.RepositoryIdentity, core.WorktreeRecord) (core.WorktreeRecord, error) {
	return s.target, nil
}

func (s f3CommitEvidence) ReadFinishCommitParents(context.Context, core.RepositoryIdentity, core.CommitID) ([]core.CommitID, error) {
	return s.parents, nil
}

func (s f3CommitEvidence) InspectFinishMergeState(context.Context, core.RepositoryIdentity, core.WorktreeRecord) (core.FinishMergeState, error) {
	return s.mergeState, s.mergeStateErr
}

func (s f3CommitEvidence) InspectFinishPolicy(context.Context, core.WorktreeRecord) (core.FinishPolicy, error) {
	return s.policy, nil
}

func TestF3VerifiesRawOrderedParentsAndSettledIndex(t *testing.T) {
	var before, after FinishFacts
	before.Merge.Analysis.Target.Commit = "target"
	before.Merge.Analysis.Source.Commit = "source"
	after.Merge.Analysis.Target.Commit = "merged"
	after.CommitPolicy = &core.FinishCommitPolicy{Base: "base"}
	for _, test := range []struct {
		name    string
		parents []core.CommitID
		state   core.FinishMergeState
		valid   bool
	}{
		{"ordered", []core.CommitID{"target", "source"}, core.FinishMergeState{}, true},
		{"reversed", []core.CommitID{"source", "target"}, core.FinishMergeState{}, false},
		{"extra", []core.CommitID{"target", "source", "third"}, core.FinishMergeState{}, false},
		{"merge-head", []core.CommitID{"target", "source"}, core.FinishMergeState{MergeHead: "source"}, false},
		{"unmerged-index", []core.CommitID{"target", "source"}, core.FinishMergeState{Unmerged: true}, false},
		{"active-merge", []core.CommitID{"target", "source"}, core.FinishMergeState{Active: true}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			fake := f3CommitEvidence{parents: slices.Clone(test.parents), mergeState: test.state}
			if err := verifyFinishCommit(t.Context(), fake, before, after); (err == nil) != test.valid {
				t.Fatalf("error=%v, want valid %t", err, test.valid)
			}
		})
	}
}

func TestF3FinalTargetFenceRejectsChangedGitDirOrActiveMerge(t *testing.T) {
	gitDir := core.DirectoryIdentity{State: "AVAILABLE", Volume: "volume", FileID: "target"}
	w := core.WorktreeRecord{RegisteredPath: "target", Head: core.HeadState{Commit: "merged"}}
	fence := finishTargetConstraint{worktree: w, commitPolicy: &core.FinishCommitPolicy{
		FinishPolicy: core.FinishPolicy{GitDirIdentity: gitDir},
	}}
	port := f3CommitEvidence{target: w, mergeState: core.FinishMergeState{GitDirIdentity: gitDir}}
	if err := fence.recheckAfterSourceScan(t.Context(), core.RepositoryIdentity{}, port); err != nil {
		t.Fatal(err)
	}
	port.mergeState.Active = true
	if err := fence.recheckAfterSourceScan(t.Context(), core.RepositoryIdentity{}, port); Code(err) != "MERGE_IN_PROGRESS" {
		t.Fatalf("new merge at the final fence: %v", err)
	}
	port.mergeState.Active = false
	port.mergeState.GitDirIdentity.FileID = "replacement"
	if err := fence.recheckAfterSourceScan(t.Context(), core.RepositoryIdentity{}, port); Code(err) != "PREVIEW_CHANGED" {
		t.Fatalf("replaced GitDir at the final fence: %v", err)
	}
}

func TestF3FinalFFTargetFenceRejectsUnsettledMergeState(t *testing.T) {
	gitDir := core.DirectoryIdentity{State: "AVAILABLE", Volume: "volume", FileID: "target"}
	target := core.WorktreeRecord{RegisteredPath: "target", Head: core.HeadState{Commit: "merged"}}
	policy := core.FinishPolicy{GitDirIdentity: gitDir}
	fence := finishTargetConstraint{worktree: target, policy: policy}
	for _, test := range []struct {
		name  string
		state core.FinishMergeState
		err   error
		want  string
	}{
		{name: "settled"},
		{name: "head", state: core.FinishMergeState{MergeHead: "source"}, want: "MERGE_IN_PROGRESS"},
		{name: "marker", state: core.FinishMergeState{Active: true}, want: "MERGE_IN_PROGRESS"},
		{name: "index", state: core.FinishMergeState{Unmerged: true}, want: "MERGE_IN_PROGRESS"},
		{name: "unreadable", err: os.ErrPermission, want: "CONFLICT_CHECK_FAILED"},
	} {
		t.Run(test.name, func(t *testing.T) {
			test.state.GitDirIdentity = gitDir
			port := f3CommitEvidence{target: target, policy: policy, mergeState: test.state, mergeStateErr: test.err}
			err := fence.recheckAfterSourceScan(t.Context(), core.RepositoryIdentity{}, port)
			if test.want == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if Code(err) != test.want {
				t.Fatalf("final Target check: %v, want %q", err, test.want)
			}
		})
	}
}

func TestF3ConflictNeedsDurableTerminalRecord(t *testing.T) {
	journal := storage.New(t.TempDir())
	lock, err := journal.AcquireLease()
	if err != nil {
		t.Fatal(err)
	}
	op, err := journal.CreateFinish(lock, []byte("{}"), "PREVIEWED")
	if err != nil {
		t.Fatal(err)
	}
	op, err = journal.ConsumeFinish(lock, op)
	if err != nil {
		t.Fatal(err)
	}
	op, err = journal.RecordFinish(lock, op, "MERGING", storage.FinishEvent{}, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := lock.Release(); err != nil {
		t.Fatal(err)
	}

	result, _, err := recordFinishConflict(&finishLease{journal: journal, lock: lock}, op)
	if Code(err) != "RESULT_UNCERTAIN" || result.State != "MERGING" {
		t.Fatalf("state=%s err=%v", result.State, err)
	}
	onDisk, err := journal.ReadFinish(op.ID)
	if err != nil || onDisk.Digest != op.Digest {
		t.Fatalf("prior record was not preserved: %+v err=%v", onDisk, err)
	}
}

func TestF3ConflictRequiresNormalGitExitOne(t *testing.T) {
	code := 1
	base := core.GitCommandResult{Started: true, ExitCode: &code}
	if !ordinaryMergeExited(base, 1) {
		t.Fatal("normal Git exit 1 was rejected")
	}
	for _, outcome := range []core.GitCommandResult{
		{Started: false, ExitCode: &code}, {Started: true},
		{Started: true, ExitCode: &code, TimedOut: true},
		{Started: true, ExitCode: &code, Canceled: true},
		{Started: true, ExitCode: &code, OutputLimit: true},
	} {
		if ordinaryMergeExited(outcome, 1) {
			t.Fatalf("uncertain outcome counted as normal Git exit 1: %+v", outcome)
		}
	}
}
