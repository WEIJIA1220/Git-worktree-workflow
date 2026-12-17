package safety

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/internal/storage"
	"github.com/WEIJIA1220/Git-worktree-workflow/tests/fixtures"
)

func removedFixture(t *testing.T) (*fixtures.Repo, *RecoveryManager, storage.Operation, Snapshot) {
	t.Helper()
	r, e, path := previewFixture(t)
	if !previewPlatformAvailable(t, e, r.Root, path) {
		return r, nil, storage.Operation{}, Snapshot{}
	}
	p, err := e.Preview(context.Background(), r.Root, path, "main")
	if err != nil || !p.Eligible {
		t.Fatal(p, err)
	}
	writes := e.Port.(RecoveryPort)
	manager := &RecoveryManager{Engine: e, Writes: writes}
	if platformErr := CheckWritePlatform(path, r.Root); platformErr != nil {
		j, op, s, err := e.Load(context.Background(), r.Root, p.Operation.ID)
		if err != nil {
			t.Fatal(err)
		}
		op, err = j.Append(op, "REMOVED", "refs/wtg/backup/"+op.ID, "")
		if err != nil {
			t.Fatal(err)
		}
		counted := &recoveryFault{RecoveryPort: writes}
		manager.Writes = counted
		if _, err = manager.Restore(context.Background(), r.Root, op.ID, RestoreOptions{Confirm: true, RebuildBranch: true}); Code(err) != "PLATFORM_NOT_CERTIFIED" || counted.addCalls != 0 {
			t.Fatal("uncertified restore reached mutation", err)
		}
		if _, err = os.Stat(path); err != nil {
			t.Fatal("refusal changed source", err)
		}
		return r, nil, op, s
	}
	removed, err := (&CleanupManager{Engine: e, Writes: writes}).Execute(context.Background(), r.Root, p.Operation.ID, ExecuteOptions{Confirm: true})
	if err != nil || removed.State != "REMOVED" {
		t.Fatal(removed.State, err)
	}
	s, err := Decode(removed)
	if err != nil {
		t.Fatal(err)
	}
	return r, manager, removed, s
}

func TestRecoveryConflictsAndOriginalBranchReuse(t *testing.T) {
	r, manager, op, s := removedFixture(t)
	if manager == nil {
		return
	}
	ctx := context.Background()
	if _, err := manager.Restore(ctx, r.Root, op.ID, RestoreOptions{}); Code(err) != "NOT_AUTHORIZED" {
		t.Fatal(err)
	}
	check := func(code string) {
		t.Helper()
		if _, err := manager.Restore(ctx, r.Root, op.ID, RestoreOptions{Confirm: true}); Code(err) != code {
			t.Fatal("expected", code, "got", err)
		}
	}
	// Empty directories and files are occupied paths; neither may be overwritten.
	if err := os.Mkdir(s.Worktree.Path.Absolute, 0700); err != nil {
		t.Fatal(err)
	}
	check("PATH_OCCUPIED")
	if err := os.Remove(s.Worktree.Path.Absolute); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.Worktree.Path.Absolute, []byte("preserve"), 0600); err != nil {
		t.Fatal(err)
	}
	check("PATH_OCCUPIED")
	if raw, err := os.ReadFile(s.Worktree.Path.Absolute); err != nil || string(raw) != "preserve" {
		t.Fatal("occupied file changed", err)
	}
	if err := os.Remove(s.Worktree.Path.Absolute); err != nil {
		t.Fatal(err)
	}
	old := s.Source.Commit
	// Target can move after cleanup; it is not a recovery precondition.
	moved := r.CommitEmpty(t, "target moved after cleanup")
	r.Run(t, "update-ref", s.Source.CanonicalRef, moved, string(old))
	check("BRANCH_CONFLICT")
	r.Run(t, "update-ref", s.Source.CanonicalRef, string(old), moved)
	extra := filepath.Join(r.Base, "other-checkout")
	r.Run(t, "worktree", "add", extra, "source")
	check("BRANCH_CHECKED_OUT")
	r.Run(t, "worktree", "remove", "--", extra)
	ref := "refs/wtg/backup/" + op.ID
	r.Run(t, "update-ref", ref, moved, string(old))
	check("BACKUP_REF_INVALID")
	r.Run(t, "update-ref", ref, string(old), moved)
	r.Run(t, "update-ref", "-d", ref, string(old))
	if _, err := manager.Restore(ctx, r.Root, op.ID, RestoreOptions{Confirm: true}); err == nil {
		t.Fatal("missing backup accepted")
	}
	if err := manager.Writes.CreateBackup(ctx, s.Repository, op.ID, old); err != nil {
		t.Fatal(err)
	}
	r.Run(t, "update-ref", "-d", ref, string(old))
	r.Run(t, "symbolic-ref", ref, "refs/heads/source")
	if _, err := manager.Restore(ctx, r.Root, op.ID, RestoreOptions{Confirm: true}); err == nil {
		t.Fatal("symbolic backup accepted")
	}
	r.Run(t, "symbolic-ref", "--delete", ref)
	if err := manager.Writes.CreateBackup(ctx, s.Repository, op.ID, old); err != nil {
		t.Fatal(err)
	}
	restored, err := manager.Restore(ctx, r.Root, op.ID, RestoreOptions{Confirm: true})
	if err != nil || restored.State != "RESTORED" {
		if verifyErr := manager.VerifyRestored(ctx, r.Root, op.ID, s); verifyErr != nil {
			t.Log("post-failure verification", verifyErr)
		}
		t.Fatal(restored.State, err)
	}
	if r.OID(t, "source") != string(old) {
		t.Fatal("original branch moved")
	}
	if r.OID(t, "main") != moved {
		t.Fatal("recovery rewrote target")
	}
	if _, err = manager.Restore(ctx, r.Root, op.ID, RestoreOptions{Confirm: true}); Code(err) != "RESTORE_STATE_REFUSED" {
		t.Fatal("restore replay accepted", err)
	}
}

func TestRecoveryDeletedBranchRequiresSeparateAuthorization(t *testing.T) {
	r, manager, op, s := removedFixture(t)
	if manager == nil {
		return
	}
	ctx := context.Background()
	r.Run(t, "update-ref", "-d", s.Source.CanonicalRef, string(s.Source.Commit))
	if _, err := manager.Restore(ctx, r.Root, op.ID, RestoreOptions{Confirm: true}); Code(err) != "BRANCH_REBUILD_AUTHORIZATION_REQUIRED" {
		t.Fatal(err)
	}
	if _, exists, err := manager.Writes.LookupBranch(ctx, s.Repository, s.Source.CanonicalRef); err != nil || exists {
		t.Fatal("refusal recreated branch", exists, err)
	}
	restored, err := manager.Restore(ctx, r.Root, op.ID, RestoreOptions{Confirm: true, RebuildBranch: true})
	if err != nil || restored.State != "RESTORED" {
		t.Fatal(restored.State, err)
	}
	if r.OID(t, "source") != string(s.Source.Commit) {
		t.Fatal("rebuilt branch has wrong commit")
	}
}

type recoveryFault struct {
	RecoveryPort
	addCalls int
	fail     bool
	after    func()
}

func (w *recoveryFault) AddWorktree(ctx context.Context, r core.RepositoryIdentity, path, ref string, oid core.CommitID, rebuild bool) error {
	w.addCalls++
	if w.fail {
		return &core.GitError{Kind: core.GitExecution, Stage: "injected_add"}
	}
	err := w.RecoveryPort.AddWorktree(ctx, r, path, ref, oid, rebuild)
	if w.after != nil {
		w.after()
	}
	return err
}
func TestRecoveryFailurePreservesEvidence(t *testing.T) {
	r, manager, op, s := removedFixture(t)
	if manager == nil {
		return
	}
	ctx := context.Background()
	original := manager.Writes
	fault := &recoveryFault{RecoveryPort: original, fail: true}
	manager.Writes = fault
	failed, err := manager.Restore(ctx, r.Root, op.ID, RestoreOptions{Confirm: true})
	if Code(err) != "RESULT_UNCERTAIN" || failed.State != "RESTORE_NEEDS_REVIEW" || fault.addCalls != 1 {
		t.Fatal(failed.State, err, fault.addCalls)
	}
	if _, err = manager.Restore(ctx, r.Root, op.ID, RestoreOptions{Confirm: true}); Code(err) != "RESTORE_STATE_REFUSED" || fault.addCalls != 1 {
		t.Fatal("failed add retried", err)
	}
	if backup, err := original.ReadBackup(ctx, s.Repository, op.ID); err != nil || backup != s.Source.Commit {
		t.Fatal("backup lost", backup, err)
	}
	// Seed another operation on the same actually removed path to inject final
	// journal corruption after a real successful add, without repeating cleanup.
	j := storage.New(s.Repository.CommonGitDir.Absolute)
	next, err := j.Create(op.Snapshot, "REMOVED")
	if err != nil {
		t.Fatal(err)
	}
	next, err = j.Append(next, "REMOVED", "refs/wtg/backup/"+next.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if err = original.CreateBackup(ctx, s.Repository, next.ID, s.Source.Commit); err != nil {
		t.Fatal(err)
	}
	fault = &recoveryFault{RecoveryPort: original, after: func() {
		if err := os.WriteFile(filepath.Join(s.Repository.CommonGitDir.Absolute, "wtg", "operations", next.ID, "000003.json"), []byte(`{"partial":`), 0600); err != nil {
			t.Fatal(err)
		}
	}}
	manager.Writes = fault
	if _, err = manager.Restore(ctx, r.Root, next.ID, RestoreOptions{Confirm: true}); Code(err) != "RESULT_UNCERTAIN" {
		t.Fatal(err)
	}
	if _, err = os.Stat(s.Worktree.Path.Absolute); err != nil {
		t.Fatal("partial artifacts rolled back", err)
	}
	if _, err = j.Read(next.ID); err == nil {
		t.Fatal("corrupt final journal accepted")
	}
	if r.OID(t, "source") != string(s.Source.Commit) || r.OID(t, "refs/wtg/backup/"+next.ID) != string(s.Source.Commit) {
		t.Fatal("failure lost commit evidence")
	}
}
