package storage

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func requireStorageCode(t *testing.T, err error, want string) {
	t.Helper()
	var e *Error
	if !errors.As(err, &e) || e.Code != want {
		t.Fatalf("error = %v, want %s", err, want)
	}
}

func TestFinishSharesCleanupLock(t *testing.T) {
	common := t.TempDir()
	j := New(common)
	same := New(filepath.Join(common, "."))
	other := New(t.TempDir())
	lease, err := j.AcquireLease()
	if err != nil {
		t.Fatal(err)
	}
	if err = lease.Check(same); err != nil {
		t.Fatal(err)
	}
	requireStorageCode(t, lease.Check(other), "LOCK_SCOPE_MISMATCH")
	requireStorageCode(t, (&Lease{}).Check(j), "LOCK_OWNER_CHANGED")
	if _, err = other.CreateFinish(lease, json.RawMessage(`{}`), "PREVIEWED"); err == nil {
		t.Fatal("created parent in the other repository")
	}
	if _, err = same.Acquire(); err == nil {
		t.Fatal("cleanup acquired the lock while finish held it")
	}
	if err = lease.Release(); err != nil {
		t.Fatal(err)
	}
	requireStorageCode(t, lease.Check(j), "LOCK_OWNER_CHANGED")
	requireStorageCode(t, lease.Release(), "LOCK_OWNER_CHANGED")

	release, err := j.Acquire()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = same.AcquireLease(); err == nil {
		t.Fatal("finish acquired the lock while cleanup held it")
	}
	if err = release(); err != nil {
		t.Fatal(err)
	}
}

func TestFinishLeaseRejectsSameTokenReplacement(t *testing.T) {
	j := New(t.TempDir())
	lease, err := j.AcquireLease()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(j.root, "guardian.lock")
	token, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Rename(path, path+".old"); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, token, 0600); err != nil {
		t.Fatal(err)
	}
	copyOfLease := *lease
	_, err = j.CreateCleanupLocked(lease, json.RawMessage(`{}`), "PREVIEWED")
	requireStorageCode(t, err, "LOCK_OWNER_CHANGED")
	if _, err = os.Lstat(filepath.Join(j.root, "operations")); !os.IsNotExist(err) {
		t.Fatalf("lost lease created cleanup storage: %v", err)
	}
	requireStorageCode(t, copyOfLease.Check(j), "LOCK_OWNER_CHANGED")
	_, err = j.CreateFinish(lease, json.RawMessage(`{}`), "PREVIEWED")
	requireStorageCode(t, err, "LOCK_OWNER_CHANGED")
	requireStorageCode(t, lease.Release(), "LOCK_OWNER_CHANGED")
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, token) {
		t.Fatalf("replacement lock was modified: %q, %v", got, err)
	}
}

func TestFinishJournalIsolatedAndUnchangedLegacyWire(t *testing.T) {
	j := New(t.TempDir())
	lease, err := j.AcquireLease()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := lease.Release(); err != nil {
			t.Error(err)
		}
	}()
	raw := json.RawMessage(`{"policy":"finish-v1"}`)
	parent, err := j.CreateFinish(lease, raw, "PREVIEWED")
	if err != nil || parent.Kind != FinishKind || parent.Schema != FinishSchema {
		t.Fatalf("parent=%+v error=%v", parent, err)
	}
	if read, err := j.ReadFinish(parent.ID); err != nil || read.Digest != parent.Digest || !bytes.Equal(read.Snapshot, raw) {
		t.Fatalf("parent read=%+v error=%v", read, err)
	}
	_, err = j.Read(parent.ID)
	requireStorageCode(t, err, "OPERATION_KIND_MISMATCH")
	child, err := j.CreateCleanupLocked(lease, json.RawMessage(`{"policy":"cleanup"}`), "PREVIEWED")
	if err != nil {
		t.Fatal(err)
	}
	_, err = j.ReadFinish(child.ID)
	requireStorageCode(t, err, "OPERATION_KIND_MISMATCH")
	_, err = j.Read("00000000000000000000000000000000")
	requireStorageCode(t, err, "OPERATION_UNAVAILABLE")
	child, err = j.Append(child, "INVALIDATED", "", "PREVIEW_CHANGED")
	if err != nil || child.Kind != "" || child.State != "INVALIDATED" {
		t.Fatalf("legacy append=%+v error=%v", child, err)
	}
	wire, err := os.ReadFile(filepath.Join(j.root, "operations", child.ID, "000001.json"))
	if err != nil || bytes.Contains(wire, []byte(`"operation_kind"`)) {
		t.Fatalf("legacy wire=%s error=%v", wire, err)
	}
	withKind := append(bytes.TrimSuffix(wire, []byte("}")), []byte(`,"operation_kind":""}`)...)
	if err = os.WriteFile(filepath.Join(j.root, "operations", child.ID, "000001.json"), withKind, 0600); err != nil {
		t.Fatal(err)
	}
	_, err = j.Read(child.ID)
	requireStorageCode(t, err, "JOURNAL_CORRUPT")

	// A same-ID directory in either namespace blocks resolution, even if it
	// lacks a readable generation. Never select whichever valid record remains.
	if err = os.Mkdir(filepath.Join(j.root, "operations", parent.ID), 0700); err != nil {
		t.Fatal(err)
	}
	_, err = j.Read(parent.ID)
	requireStorageCode(t, err, "OPERATION_ID_AMBIGUOUS")
	_, err = j.ReadFinish(parent.ID)
	requireStorageCode(t, err, "OPERATION_ID_AMBIGUOUS")
	_, err = j.ConsumeFinish(lease, parent)
	requireStorageCode(t, err, "OPERATION_ID_AMBIGUOUS")
}

func TestFinishJournalSingleConsumeAndInvalidation(t *testing.T) {
	j := New(t.TempDir())
	lease, err := j.AcquireLease()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := lease.Release(); err != nil {
			t.Error(err)
		}
	}()
	raw := json.RawMessage(`{"policy":"finish-v1"}`)
	op, err := j.CreateFinish(lease, raw, "PREVIEWED")
	if err != nil {
		t.Fatal(err)
	}
	stale := op
	stale.Digest = "other"
	_, err = j.ConsumeFinish(lease, stale)
	requireStorageCode(t, err, "JOURNAL_CHANGED")

	var wg sync.WaitGroup
	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := j.ConsumeFinish(lease, op)
			results <- err
		}()
	}
	wg.Wait()
	close(results)
	var accepted int
	for err = range results {
		if err == nil {
			accepted++
		} else {
			requireStorageCode(t, err, "PREVIEW_CONSUMED")
		}
	}
	if accepted != 1 {
		t.Fatal("consume successes", accepted)
	}
	consumed, err := j.ReadFinish(op.ID)
	if err != nil || consumed.State != "EXECUTING" || consumed.Sequence != 1 ||
		consumed.Previous != op.Digest || !bytes.Equal(op.Snapshot, consumed.Snapshot) {
		t.Fatalf("consumed=%+v error=%v", consumed, err)
	}

	op, err = j.CreateFinish(lease, raw, "PREVIEWED")
	if err != nil {
		t.Fatal(err)
	}
	invalidated, err := j.InvalidateFinish(lease, op, "PREVIEW_CHANGED")
	if err != nil || invalidated.State != "INVALIDATED" || invalidated.Reason != "PREVIEW_CHANGED" ||
		invalidated.Previous != op.Digest || !bytes.Equal(op.Snapshot, invalidated.Snapshot) {
		t.Fatalf("invalidated=%+v error=%v", invalidated, err)
	}
	_, err = j.ConsumeFinish(lease, op)
	requireStorageCode(t, err, "PREVIEW_CONSUMED")

	op, err = j.CreateFinish(lease, raw, "INELIGIBLE")
	if err != nil {
		t.Fatal(err)
	}
	_, err = j.ConsumeFinish(lease, op)
	requireStorageCode(t, err, "PREVIEW_CONSUMED")
	_, err = j.CreateFinish(lease, raw, "EXECUTING")
	requireStorageCode(t, err, "JOURNAL_INVALID")
}

func TestFinishJournalRejectsCorruptTail(t *testing.T) {
	j := New(t.TempDir())
	lease, err := j.AcquireLease()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := lease.Release(); err != nil {
			t.Error(err)
		}
	}()
	op, err := j.CreateFinish(lease, json.RawMessage(`{}`), "PREVIEWED")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(j.root, "finish-operations", op.ID, "000001.json")
	if err = os.WriteFile(path, []byte(`{"state":`), 0600); err != nil {
		t.Fatal(err)
	}
	_, err = j.ReadFinish(op.ID)
	requireStorageCode(t, err, "JOURNAL_CORRUPT")
	_, err = j.ConsumeFinish(lease, op)
	requireStorageCode(t, err, "JOURNAL_CORRUPT")
}

func TestPendingFinishMergesKeepConflictAndUncertainMerge(t *testing.T) {
	j := New(t.TempDir())
	lock, err := j.AcquireLease()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := lock.Release(); err != nil {
			t.Error(err)
		}
	}()
	create := func() Operation {
		t.Helper()
		p, err := j.CreateFinish(lock, json.RawMessage(`{}`), "PREVIEWED")
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	begin := func() Operation {
		t.Helper()
		p, err := j.ConsumeFinish(lock, create())
		if err != nil {
			t.Fatal(err)
		}
		p, err = j.RecordFinish(lock, p, "MERGING", FinishEvent{}, "")
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	write := func(p Operation, state string, event FinishEvent, reason string) Operation {
		t.Helper()
		p, err := j.RecordFinish(lock, p, state, event, reason)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	create()
	merging := begin()
	conflict := write(begin(), "CONFLICT", FinishEvent{MergeOutcome: "CONFLICT"}, "MERGE_CONFLICT")
	uncertain := write(begin(), "NEEDS_REVIEW", FinishEvent{}, "MERGE_UNCONFIRMED")
	write(begin(), "BLOCKED", FinishEvent{}, "PREVIEW_CHANGED")
	write(begin(), "MERGED", FinishEvent{TargetAfter: "oid", MergeOutcome: "MERGE_COMMIT_CREATED"}, "")
	if _, err := j.ConsumeFinish(lock, conflict); err == nil {
		t.Fatal("conflict record was replayed")
	}
	if _, err := j.RecordFinish(lock, conflict, "MERGED", FinishEvent{TargetAfter: "oid", MergeOutcome: "MERGE_COMMIT_CREATED"}, ""); err == nil {
		t.Fatal("conflict history was overwritten")
	}
	found := map[string]string{}
	if err := j.VisitPendingFinishMerges(t.Context(), lock, func(p Operation) error {
		found[p.ID] = p.State
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if len(found) != 3 || found[merging.ID] != "MERGING" || found[conflict.ID] != "CONFLICT" || found[uncertain.ID] != "NEEDS_REVIEW" {
		t.Fatalf("incorrect candidates: %v", found)
	}
	dir := filepath.Join(j.root, string(finishOperations), uncertain.ID)
	if err := os.WriteFile(filepath.Join(dir, "000004.json"), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	err = j.VisitPendingFinishMerges(t.Context(), lock, func(Operation) error { return nil })
	requireStorageCode(t, err, "JOURNAL_CORRUPT")
}
