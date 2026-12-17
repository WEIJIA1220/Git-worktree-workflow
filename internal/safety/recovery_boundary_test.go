package safety

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/internal/gitcli"
	"github.com/WEIJIA1220/Git-worktree-workflow/internal/storage"
	"github.com/WEIJIA1220/Git-worktree-workflow/tests/fixtures"
)

// This seeds only a REMOVED fixture after ordinary isolated Git removal. Full
// real preview->CleanupManager->Restore coverage remains in the lifecycle tests.
func seededRemovedFixture(t *testing.T) (*fixtures.Repo, *RecoveryManager, storage.Operation, Snapshot) {
	t.Helper()
	r := fixtures.NewRepo(t, fixtures.Options{})
	r.Run(t, "config", "core.autocrlf", "false")
	if err := os.WriteFile(filepath.Join(r.Root, "tracked"), []byte("committed original\x00bytes\n"), 0600); err != nil {
		t.Fatal(err)
	}
	r.Run(t, "add", "tracked")
	r.CommitEmpty(t, "nonempty source")
	path := r.AddLinkedWorktree(t, "source", "linked")
	a, adapterErr := gitcli.New(gitcli.Options{ExecutablePath: r.Git, WorkingDirectory: r.Root, Environment: r.Env})
	if adapterErr != nil {
		t.Fatal(adapterErr)
	}
	e := New(a)
	if !previewPlatformAvailable(t, e, r.Root, path) {
		return r, nil, storage.Operation{}, Snapshot{}
	}
	preview, err := e.Preview(context.Background(), r.Root, path, "main")
	if err != nil {
		t.Fatal(err)
	}
	if CheckWritePlatform(path, r.Root) != nil {
		_, manager, op, s := removedFixture(t)
		return r, manager, op, s
	}
	j, op, s, err := e.Load(context.Background(), r.Root, preview.Operation.ID)
	if err != nil {
		t.Fatal(err)
	}
	writes := e.Port.(RecoveryPort)
	if err = writes.CreateBackup(context.Background(), s.Repository, op.ID, s.Source.Commit); err != nil {
		t.Fatal(err)
	}
	r.Run(t, "worktree", "remove", "--", path)
	op, err = j.Append(op, "REMOVED", "refs/wtg/backup/"+op.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	return r, &RecoveryManager{Engine: e, Writes: writes}, op, s
}

func TestRecoveryMissingObjectsAndTransformsRefused(t *testing.T) {
	r, manager, op, s := seededRemovedFixture(t)
	if manager == nil {
		return
	}
	ctx := context.Background()
	for _, setting := range []struct{ key, value string }{{"core.autocrlf", "true"}, {"filter.custom.smudge", "must-not-run"}, {"extensions.worktreeConfig", "true"}} {
		r.Run(t, "config", setting.key, setting.value)
		if _, err := manager.Restore(ctx, r.Root, op.ID, RestoreOptions{Confirm: true}); Code(err) != "RESTORE_CHECKOUT_UNSUPPORTED" {
			t.Fatal(setting, err)
		}
		r.Run(t, "config", "--unset", setting.key)
	}
	// A nonempty root tree must be present; Git may synthesize the well-known
	// empty tree, so a missing empty-tree loose file is not a valid corruption fixture.
	tree := string(s.Files.Checkout.RootTree)
	object := filepath.Join(s.Repository.CommonGitDir.Absolute, "objects", tree[:2], tree[2:])
	quarantine := filepath.Join(r.Base, "tree-quarantine")
	r.AssertOwned(t, object)
	r.AssertOwned(t, quarantine)
	if err := os.Rename(object, quarantine); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.Restore(ctx, r.Root, op.ID, RestoreOptions{Confirm: true}); Code(err) != core.ObjectUnavailable {
		t.Fatal("missing checkout tree", err)
	}
	if err := os.Rename(quarantine, object); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(s.Worktree.Path.Absolute); !os.IsNotExist(err) {
		t.Fatal("refused checkout created artifacts", err)
	}
}

func TestRecoveryFinalFileSharedCheckoutChange(t *testing.T) {
	r, manager, op, s := seededRemovedFixture(t)
	if manager == nil {
		return
	}
	port := &scanMutationPort{Port: manager.Engine.Port, mutate: func() {
		other := r.AddLinkedWorktree(t, "neighbor", "neighbor")
		raw := r.Run(t, "-C", other, "rev-parse", "--absolute-git-dir")
		dir := strings.TrimSuffix(string(raw), "\n")
		if err := os.WriteFile(filepath.Join(dir, "HEAD"), []byte("ref: refs/heads/source\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}}
	manager.Engine.Port = port
	failed, err := manager.Restore(context.Background(), r.Root, op.ID, RestoreOptions{Confirm: true})
	if Code(err) != "RESULT_UNCERTAIN" || failed.State != "RESTORE_NEEDS_REVIEW" {
		t.Fatal(failed.State, err)
	}
	if _, err = os.Stat(s.Worktree.Path.Absolute); err != nil {
		t.Fatal("partial restoration removed", err)
	}
}

func TestRecoveryParentReplacementAndWrongRepository(t *testing.T) {
	r, manager, op, s := seededRemovedFixture(t)
	if manager == nil {
		return
	}
	ctx := context.Background()
	different := fixtures.NewRepo(t, fixtures.Options{})
	// A copied operation record does not authorize another physical repository.
	d, err := manager.Engine.Port.Discover(ctx, different.Root)
	if err != nil {
		t.Fatal(err)
	}
	j := storage.New(d.Repository.CommonGitDir.Absolute)
	copy, err := j.Create(op.Snapshot, "REMOVED")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = manager.Restore(ctx, different.Root, copy.ID, RestoreOptions{Confirm: true}); Code(err) != "REPOSITORY_MISMATCH" {
		t.Fatal(err)
	}
	s.Files.ParentIdentity.FileID = "different-directory-identity"
	if _, err = manager.Preflight(ctx, r.Root, op.ID, op, s, false); Code(err) != "RESTORE_PARENT_CHANGED" {
		t.Fatal(err)
	}
}

func TestRecoveryCancelledAndGuardianLockedBeforeMutation(t *testing.T) {
	r, manager, op, _ := seededRemovedFixture(t)
	if manager == nil {
		return
	}
	counted := &recoveryFault{RecoveryPort: manager.Writes}
	manager.Writes = counted
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := manager.Restore(ctx, r.Root, op.ID, RestoreOptions{Confirm: true}); err == nil || counted.addCalls != 0 {
		t.Fatal(err, counted.addCalls)
	}
	j, _, _, err := manager.Engine.Load(context.Background(), r.Root, op.ID)
	if err != nil {
		t.Fatal(err)
	}
	release, err := j.Acquire()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = manager.Restore(context.Background(), r.Root, op.ID, RestoreOptions{Confirm: true}); Code(err) != "GUARDIAN_LOCKED" || counted.addCalls != 0 {
		t.Fatal(err, counted.addCalls)
	}
	if err = release(); err != nil {
		t.Fatal(err)
	}
	current, err := j.Read(op.ID)
	if err != nil || current.State != "REMOVED" {
		t.Fatal(current.State, err)
	}
}
