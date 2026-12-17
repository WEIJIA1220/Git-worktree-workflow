package safety

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/internal/storage"
)

func TestFinishGrantBindsPreviewAndCanOnlyBeConsumedOnce(t *testing.T) {
	common, source, target := t.TempDir(), t.TempDir(), t.TempDir()
	snapshot := cleanSnapshot()
	snapshot.Repository = core.RepositoryIdentity{
		CommonGitDir:         core.PathEvidence{Absolute: common},
		CommonDirIdentity:    core.DirectoryIdentity{State: "AVAILABLE", Scheme: "fixture", Volume: "1", FileID: "1"},
		CommonRepositoryKind: "NORMAL", ObjectFormat: "sha1",
	}
	snapshot.Worktree.Path.Absolute = source
	snapshot.Worktree.RegisteredPath = source
	a := core.BranchAnalysis{
		Repository: snapshot.Repository, SourceWorktree: snapshot.Worktree,
		Source: snapshot.Source, Target: snapshot.Target,
	}
	facts := FinishFacts{
		Mode: finishFFOnly, Plan: alreadyContained, Merge: core.MergeResult{Analysis: a},
		Target: core.WorktreeRecord{RegisteredPath: target, Head: core.HeadState{Commit: a.Target.Commit, BranchRef: a.Target.CanonicalRef}},
	}
	raw, err := encodeFinishSnapshot(facts)
	if err != nil {
		t.Fatal(err)
	}
	j := storage.New(common)
	lock, err := j.AcquireLease()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := lock.Release(); err != nil {
			t.Error(err)
		}
	}()
	parent, err := j.CreateFinish(lock, raw, "PREVIEWED")
	if err != nil {
		t.Fatal(err)
	}
	parent, err = j.ConsumeFinish(lock, parent)
	if err != nil {
		t.Fatal(err)
	}
	event := storage.FinishEvent{TargetAfter: string(a.Target.Commit), MergeOutcome: "ALREADY_CONTAINED"}
	parent, err = j.RecordFinish(lock, parent, "MERGED", event, "")
	if err != nil {
		t.Fatal(err)
	}
	childRaw, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	child, err := j.CreateCleanupLocked(lock, childRaw, "PREVIEWED")
	if err != nil {
		t.Fatal(err)
	}
	event.ChildID, event.ChildDigest = child.ID, child.Digest
	parent, err = j.RecordFinish(lock, parent, "CLEANUP_LINKED", event, "")
	if err != nil {
		t.Fatal(err)
	}
	parent, err = j.RecordFinish(lock, parent, "CLEANING", event, "")
	if err != nil {
		t.Fatal(err)
	}
	g := cleanupGrant{
		parent:  &finishLease{journal: j, lock: lock, repository: a.Repository},
		binding: parent, target: finishTargetConstraint{worktree: facts.Target}, verify: t.Context(),
	}
	for _, field := range []string{"ID", "digest", "source"} {
		changed := child
		switch field {
		case "ID":
			changed.ID = parent.ID
		case "digest":
			changed.Digest = parent.Digest
		case "source":
			snapshot.Source.CanonicalRef = "refs/heads/unrelated"
			changed.Snapshot, err = json.Marshal(snapshot)
			if err != nil {
				t.Fatal(err)
			}
		}
		if err := g.consume(j, lock, changed); Code(err) != "NOT_AUTHORIZED" || g.used {
			t.Fatalf("changed %s: used=%v error=%v", field, g.used, err)
		}
	}
	if err := g.consume(j, lock, child); err != nil {
		t.Fatal(err)
	}
	if err := g.consume(j, lock, child); Code(err) != "NOT_AUTHORIZED" {
		t.Fatalf("reused grant: %v", err)
	}
}

type finishCountWrites struct {
	WritePort
	removes     int
	beforeFinal func()
	reads       int
}

func TestFinishVerificationBudget(t *testing.T) {
	for _, name := range []string{"cancel", "deadline"} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
				defer cancel()
				check, stop := finishVerificationContext(ctx, finishVerificationBudget)
				defer stop()
				deadline, _ := ctx.Deadline()
				if got, ok := check.Deadline(); !ok || !got.Equal(deadline.Add(finishVerificationBudget)) {
					t.Fatalf("verification deadline %v, work deadline %v", got, deadline)
				}
				if name == "cancel" {
					cancel()
				} else {
					<-ctx.Done()
				}
				synctest.Wait()
				time.Sleep(finishVerificationBudget - time.Millisecond)
				if check.Err() != nil {
					t.Fatal("verification lost its grace period", check.Err())
				}
				<-check.Done()
				if ctx.Err() == nil {
					t.Fatal("write context was revived")
				}
			})
		})
	}
}

type lateTargetDrift struct {
	FinishFactsPort
	finishConflictPort
	armed, targetScanned, sourceScanned bool
	source, target                      string
	afterSourceScan                     func()
}

func (p *lateTargetDrift) InspectFiles(ctx context.Context, repo core.RepositoryIdentity, worktree core.WorktreeRecord) (core.FileState, error) {
	state, err := p.FinishFactsPort.InspectFiles(ctx, repo, worktree)
	if p.armed && err == nil {
		if worktree.Path.Absolute == p.target {
			p.targetScanned = true
		}
		if worktree.Path.Absolute == p.source && p.targetScanned && !p.sourceScanned {
			p.sourceScanned = true
			if p.afterSourceScan != nil {
				p.afterSourceScan()
			}
		}
	}
	return state, err
}

func (p *lateTargetDrift) InspectWorktree(ctx context.Context, repo core.RepositoryIdentity, worktree core.WorktreeRecord) (core.WorktreeRecord, error) {
	w, err := p.FinishFactsPort.InspectWorktree(ctx, repo, worktree)
	if p.sourceScanned && p.afterSourceScan == nil && worktree.Path.Absolute == p.target && err == nil {
		w.Head.Commit = ""
	}
	return w, err
}

func (p *finishCountWrites) RemoveWorktree(ctx context.Context, repo core.RepositoryIdentity, w core.WorktreeRecord) error {
	p.removes++
	return p.WritePort.RemoveWorktree(ctx, repo, w)
}

func (p *finishCountWrites) ReadBackup(ctx context.Context, repo core.RepositoryIdentity, id string) (core.CommitID, error) {
	oid, err := p.WritePort.ReadBackup(ctx, repo, id)
	p.reads++
	if err == nil && p.reads == 2 && p.beforeFinal != nil {
		p.beforeFinal()
	}
	return oid, err
}

func TestF3CleanupPreservesSourceWhenTargetStartsMerge(t *testing.T) {
	for _, tc := range []struct {
		name, marker, outcome string
	}{
		{name: "fast-forward", marker: "MERGE_HEAD", outcome: "FAST_FORWARDED"},
		{name: "already-contained", marker: "MERGE_MODE", outcome: "ALREADY_CONTAINED"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, port, source := finishFixture(t)
			finishCommit(t, r, source, "finish.txt")
			sourceOID := r.OID(t, "source")
			if tc.outcome == "ALREADY_CONTAINED" {
				r.Run(t, "merge", "--ff-only", "source")
				finishCommit(t, r, r.Root, "target-only.txt")
			}
			writer := &finishCountWrites{WritePort: port.(WritePort)}
			m := FinishManager{Facts: port, Merge: port.(FinishMergePort), Writes: writer}
			preview, err := m.Preview(t.Context(), r.Root, source, "main", "")
			if gate := CheckWritePlatform(r.Root, source); gate != nil {
				if Code(err) != Code(gate) {
					t.Fatalf("platform result: %v", err)
				}
				return
			}
			if err != nil || preview.Operation.State != "PREVIEWED" {
				t.Fatalf("preview %q: %v", preview.Operation.State, err)
			}
			facts := preview.Facts
			marker := filepath.Join(facts.Target.GitDir.Absolute, tc.marker)
			r.AssertOwned(t, marker)
			content := "no-ff"
			if tc.marker == "MERGE_HEAD" {
				content = sourceOID + "\n"
			}
			drift := &lateTargetDrift{
				FinishFactsPort: port, finishConflictPort: port.(finishConflictPort),
				source: facts.Merge.Analysis.SourceWorktree.Path.Absolute, target: facts.Target.Path.Absolute,
				afterSourceScan: func() {
					if err := os.WriteFile(marker, []byte(content), 0600); err != nil {
						t.Fatal(err)
					}
				},
			}
			writer.beforeFinal = func() { drift.armed = true }
			m.Facts = drift

			id := preview.Operation.ID
			result, err := m.Execute(t.Context(), r.Root, id, id)
			if !drift.targetScanned || !drift.sourceScanned {
				t.Fatal("fixture did not reach the final Source scan after the Target scan")
			}
			if Code(err) != "FINISH_PARTIAL" || result.Operation.State != "PARTIAL" ||
				result.Operation.Reason != "MERGE_IN_PROGRESS" || result.Operation.Finish == nil ||
				result.Operation.Finish.MergeOutcome != tc.outcome || result.ChildState != "INVALIDATED" || writer.removes != 0 {
				t.Fatalf("parent=%+v child=%q removes=%d error=%v", result.Operation, result.ChildState, writer.removes, err)
			}
			journal := storage.New(facts.Merge.Analysis.Repository.CommonGitDir.Absolute)
			child, err := journal.Read(result.ChildID)
			if err != nil || child.State != "INVALIDATED" || child.Reason != "MERGE_IN_PROGRESS" {
				t.Fatalf("child state=%q reason=%q error=%v", child.State, child.Reason, err)
			}
			if r.OID(t, "source") != sourceOID {
				t.Fatal("Source branch changed")
			}
			if _, err := os.Stat(source); err != nil {
				t.Fatalf("Source worktree was not preserved: %v", err)
			}
			if got, err := os.ReadFile(marker); err != nil || string(got) != content {
				t.Fatalf("Target merge marker was not preserved: %q %v", got, err)
			}
		})
	}
}

func TestFinishFlowCleanupAndLateTargetChange(t *testing.T) {
	for _, name := range []string{"remove-and-restore", "preserve-source", "late-target-drift"} {
		t.Run(name, func(t *testing.T) {
			r, port, source := finishFixture(t)
			finishCommit(t, r, source, "finish.txt")
			writer := &finishCountWrites{WritePort: port.(WritePort)}
			m := FinishManager{Facts: port, Merge: port.(FinishMergePort), Writes: writer}
			preview, err := m.Preview(t.Context(), r.Root, source, "main", "")
			if gate := CheckWritePlatform(r.Root, source); gate != nil {
				if Code(err) != Code(gate) {
					t.Fatalf("platform result %v", err)
				}
				return
			}
			if err != nil || preview.Operation.State != "PREVIEWED" {
				t.Fatalf("preview %q %v", preview.Operation.State, err)
			}
			if name == "preserve-source" {
				writer.beforeFinal = func() { finishFile(t, r, r.Root, "local-only", "preserve this file") }
			}
			if name == "late-target-drift" {
				a := preview.Facts.Merge.Analysis
				drift := &lateTargetDrift{FinishFactsPort: port, finishConflictPort: port.(finishConflictPort), source: a.SourceWorktree.Path.Absolute, target: preview.Facts.Target.Path.Absolute}
				writer.beforeFinal = func() { drift.armed = true }
				m.Facts = drift
			}
			id := preview.Operation.ID
			result, err := m.Execute(t.Context(), r.Root, id, id)
			if result.Operation.Finish == nil || result.Operation.Finish.MergeOutcome != "FAST_FORWARDED" ||
				result.ChildID == "" || result.Operation.Finish.ChildID != result.ChildID ||
				r.OID(t, "main") != r.OID(t, "source") {
				t.Fatalf("state=%q child=%q after=%+v err=%v", result.Operation.State, result.ChildID, result.Operation.Finish, err)
			}
			t.Logf("Guardian lock held %s", result.LockHeld)
			if _, err := os.Lstat(filepath.Join(r.Root, ".git", "wtg", "guardian.lock")); !os.IsNotExist(err) {
				t.Fatal("lock not released", err)
			}
			if name != "remove-and-restore" {
				if Code(err) != "FINISH_PARTIAL" || result.Operation.State != "PARTIAL" || writer.removes != 0 {
					t.Fatalf("state=%q removes=%d err=%v", result.Operation.State, writer.removes, err)
				}
				if _, err := os.Stat(source); err != nil {
					t.Fatal(err)
				}
				if name == "preserve-source" {
					if got, err := os.ReadFile(filepath.Join(r.Root, "local-only")); err != nil || string(got) != "preserve this file" {
						t.Fatalf("local file: %q %v", got, err)
					}
				} else if result.Operation.Reason != "PREVIEW_CHANGED" {
					t.Fatalf("late Target drift reason %q", result.Operation.Reason)
				}
				return
			}
			if err != nil || result.Operation.State != "FINISHED" || writer.removes != 1 {
				t.Fatalf("state=%q removes=%d err=%v", result.Operation.State, writer.removes, err)
			}
			if _, err := os.Lstat(source); !os.IsNotExist(err) {
				t.Fatalf("source still present: %v", err)
			}
			if _, err := m.Execute(t.Context(), r.Root, id, id); Code(err) != "PREVIEW_CONSUMED" || writer.removes != 1 {
				t.Fatalf("replayed changed state: %v", err)
			}
			restore := RecoveryManager{Engine: New(port), Writes: port.(RecoveryPort)}
			restored, err := restore.Restore(t.Context(), r.Root, result.ChildID, RestoreOptions{Confirm: true})
			if err != nil || restored.State != "RESTORED" {
				t.Fatalf("restore state=%q %v", restored.State, err)
			}
			if r.OID(t, "main") != r.OID(t, "source") {
				t.Fatal("restore changed the branches")
			}
		})
	}
}
