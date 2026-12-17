package safety

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/internal/storage"
)

func TestFinishLeasePreviewAndConsume(t *testing.T) {
	r, port, source := finishFixture(t)
	common := filepath.Join(r.Root, ".git")
	journal := storage.New(common)
	preview, err := previewFinish(t.Context(), port, r.Root, source, "main", "")
	if gate := CheckWritePlatform(common, source, r.Root); gate != nil {
		if Code(err) != "PLATFORM_NOT_CERTIFIED" || preview.Operation.ID != "" {
			t.Fatalf("platform gate: op=%q err=%v", preview.Operation.ID, err)
		}
		if _, err := os.Lstat(filepath.Join(common, "wtg")); !os.IsNotExist(err) {
			t.Fatalf("uncertified preview touched Guardian metadata: %v", err)
		}
		return
	}
	if err != nil || preview.Operation.State != "PREVIEWED" {
		t.Fatalf("preview state=%q reasons=%v err=%v", preview.Operation.State, preview.Facts.Reasons, err)
	}

	id := preview.Operation.ID
	if _, err := journal.Read(id); Code(err) != "OPERATION_KIND_MISMATCH" {
		t.Fatalf("cleanup lookup of parent: %v", err)
	}
	if _, lease, err := beginFinish(t.Context(), port, r.Root, id, "different"); Code(err) != "NOT_AUTHORIZED" || lease != nil {
		t.Fatalf("mismatched confirmation: %v", err)
	}

	// Use the Source entry for execute to verify that invocation spelling and
	// which worktree was the entry do not invalidate the saved evidence.
	consumed, lease, err := beginFinish(t.Context(), port, source, id, id)
	if err != nil || lease == nil || consumed.State != "EXECUTING" || consumed.Sequence != 1 {
		t.Fatalf("consume state=%q sequence=%d err=%v", consumed.State, consumed.Sequence, err)
	}
	if _, err := journal.Acquire(); Code(err) != "GUARDIAN_LOCKED" {
		t.Errorf("ordinary cleanup must contend for the held lock: %v", err)
	}
	if err := lease.lock.Release(); err != nil {
		t.Fatal(err)
	}
	if _, lease, err := beginFinish(t.Context(), port, r.Root, id, id); Code(err) != "PREVIEW_CONSUMED" || lease != nil {
		t.Fatalf("consumed operation was reusable: %v", err)
	}

	// Reuse the same verified snapshot in a separate fixture operation, then
	// introduce drift before the next attempt to consume it.
	ready, err := journal.AcquireLease()
	if err != nil {
		t.Fatal(err)
	}
	other, writeErr := journal.CreateFinish(ready, preview.Operation.Snapshot, "PREVIEWED")
	releaseErr := ready.Release()
	if writeErr != nil || releaseErr != nil {
		t.Fatalf("prepare second operation: %v %v", writeErr, releaseErr)
	}
	finishFile(t, r, source, "new-untracked", "must survive")
	invalidated, lease, err := beginFinish(t.Context(), port, r.Root, other.ID, other.ID)
	if Code(err) != "PREVIEW_CHANGED" || lease != nil || invalidated.State != "INVALIDATED" {
		t.Fatalf("changed preview state=%q err=%v", invalidated.State, err)
	}
	saved, err := journal.ReadFinish(other.ID)
	if err != nil || saved.State != "INVALIDATED" || saved.Reason != "PREVIEW_CHANGED" || saved.Sequence != 1 {
		t.Fatalf("changed preview was not durably invalidated: %q %q %v", saved.State, saved.Reason, err)
	}
}

func TestFinishLeaseExpiresDuringLockedRecheck(t *testing.T) {
	r, base, source := finishFixture(t)
	common := filepath.Join(r.Root, ".git")
	preview, err := previewFinish(t.Context(), base, r.Root, source, "main", "")
	if gate := CheckWritePlatform(common, source, r.Root); gate != nil {
		if Code(err) != "PLATFORM_NOT_CERTIFIED" || preview.Operation.ID != "" {
			t.Fatalf("platform gate: op=%q err=%v", preview.Operation.ID, err)
		}
		return
	}
	if err != nil || preview.Operation.State != "PREVIEWED" {
		t.Fatalf("preview state=%q err=%v", preview.Operation.State, err)
	}
	deadline := preview.Operation.CreatedAt.Add(PreviewTTL)
	now := deadline.Add(-time.Second)
	observed := false
	port := finishScanPort{base, func(_ core.WorktreeRecord) error {
		if _, err := os.Stat(filepath.Join(common, "wtg", "guardian.lock")); err != nil {
			return err
		}
		observed = true
		now = deadline.Add(time.Second)
		return nil
	}}
	id := preview.Operation.ID
	op, lease, err := beginFinishWithClock(t.Context(), port, r.Root, id, id, func() time.Time { return now })
	if !observed || lease != nil || op.State != "INVALIDATED" || Code(err) != "PREVIEW_EXPIRED" {
		t.Fatalf("observed=%v lease=%v state=%q err=%v", observed, lease != nil, op.State, err)
	}
	saved, err := storage.New(common).ReadFinish(id)
	if err != nil || saved.Digest != op.Digest || saved.Reason != "PREVIEW_EXPIRED" || saved.Sequence != 1 {
		t.Fatalf("expiry was not persisted: %q %q %v", saved.State, saved.Reason, err)
	}
	if _, err := os.Lstat(filepath.Join(common, "wtg", "guardian.lock")); !os.IsNotExist(err) {
		t.Fatalf("lock was not released: %v", err)
	}
}

func TestFinishLeaseReobservesFileEvidenceBeforePersisting(t *testing.T) {
	for _, ref := range []string{"refs/heads/source", "refs/heads/main"} {
		t.Run(ref, func(t *testing.T) {
			r, base, source := finishFixture(t)
			common := filepath.Join(r.Root, ".git")
			if err := CheckWritePlatform(common, source, r.Root); err != nil {
				// The platform refusal is exercised by PreviewAndConsume.
				return
			}
			lock := filepath.Join(common, "wtg", "guardian.lock")
			root := r.Root
			if ref == "refs/heads/source" {
				root = source
			}
			info := filepath.Join(common, "info")
			r.AssertOwned(t, info)
			if err := os.MkdirAll(info, 0700); err != nil {
				t.Fatal(err)
			}
			finishFile(t, r, r.Root, ".git/info/exclude", "*.ignored\n")
			changed := false
			lockedScan := false
			port := finishScanPort{base, func(w core.WorktreeRecord) error {
				if _, err := os.Lstat(lock); err == nil {
					if w.Head.BranchRef == ref {
						lockedScan = true
					}
					return nil
				} else if !os.IsNotExist(err) {
					return err
				}
				if !changed && w.Head.BranchRef == "refs/heads/main" {
					finishFile(t, r, root, "late.ignored", "must survive")
					changed = true
				}
				return nil
			}}
			preview, err := previewFinish(t.Context(), port, r.Root, source, "main", finishFFOnly)
			if Code(err) != "PREVIEW_CHANGED" || preview.Operation.ID != "" || !changed || !lockedScan {
				t.Fatalf("preview op=%q mutation=%v locked rescan=%v err=%v", preview.Operation.ID, changed, lockedScan, err)
			}
			parents, err := os.ReadDir(filepath.Join(common, "wtg", "finish-operations"))
			if !os.IsNotExist(err) && (err != nil || len(parents) != 0) {
				t.Fatalf("drift persisted a parent record: %v %v", parents, err)
			}
			if _, err := os.Lstat(lock); !os.IsNotExist(err) {
				t.Fatalf("lock was not released: %v", err)
			}
			if raw, err := os.ReadFile(filepath.Join(root, "late.ignored")); err != nil || string(raw) != "must survive" {
				t.Fatalf("fixture local file changed: %q %v", raw, err)
			}
		})
	}
}

func TestFinishLeaseRejectsRepositoryMismatch(t *testing.T) {
	repo := core.RepositoryIdentity{
		CommonGitDir:         core.PathEvidence{Absolute: t.TempDir()},
		CommonDirIdentity:    core.DirectoryIdentity{State: "AVAILABLE", Scheme: "test", Volume: "vol", FileID: "known"},
		CommonRepositoryKind: "NORMAL",
		ObjectFormat:         "sha1",
	}
	journal := storage.New(repo.CommonGitDir.Absolute)
	lock, err := journal.AcquireLease()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := lock.Release(); err != nil {
			t.Error(err)
		}
	}()
	l := finishLease{journal: journal, lock: lock, repository: repo}
	if err := l.check(repo); err != nil {
		t.Fatal(err)
	}
	other := repo
	other.CommonDirIdentity.FileID = "different"
	if err := l.check(other); Code(err) != "REPOSITORY_MISMATCH" {
		t.Fatalf("lease accepted another identity: %v", err)
	}
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := acquireFinishLease(canceled, FinishFacts{}); err != context.Canceled {
		t.Fatalf("canceled acquire: %v", err)
	}
}
