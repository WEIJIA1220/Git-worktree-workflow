package storage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestJournalChainAndExclusiveLock(t *testing.T) {
	j := New(t.TempDir())
	release, err := j.Acquire()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = j.Acquire(); err == nil {
		t.Fatal("second owner acquired lock")
	}
	op, err := j.Create(json.RawMessage(`{"head":"abc"}`), "PREVIEWED")
	if err != nil {
		t.Fatal(err)
	}
	next, err := j.Append(op, "INVALIDATED", "", "PREVIEW_CHANGED")
	if err != nil {
		t.Fatal(err)
	}
	if next.Sequence != 1 || next.Previous != op.Digest || next.State != "INVALIDATED" {
		t.Fatal(next)
	}
	if _, err = j.Append(op, "REMOVING", "", ""); err == nil {
		t.Fatal("stale generation accepted")
	}
	if err = release(); err != nil {
		t.Fatal(err)
	}
	release, err = j.Acquire()
	if err != nil {
		t.Fatal(err)
	}
	if err = release(); err != nil {
		t.Fatal(err)
	}
}
func TestJournalCorruptionNeverFallsBack(t *testing.T) {
	for _, kind := range []string{"truncated", "gap", "changed", "unknown"} {
		t.Run(kind, func(t *testing.T) {
			j := New(t.TempDir())
			op, err := j.Create(json.RawMessage(`{"head":"original"}`), "PREVIEWED")
			if err != nil {
				t.Fatal(err)
			}
			dir := filepath.Join(j.root, "operations", op.ID)
			switch kind {
			case "truncated":
				err = os.WriteFile(filepath.Join(dir, "000001.json"), []byte(`{"partial":`), 0600)
			case "gap":
				err = os.WriteFile(filepath.Join(dir, "000002.json"), []byte(`{}`), 0600)
			case "changed":
				err = os.WriteFile(filepath.Join(dir, "000000.json"), []byte(`{}`), 0600)
			case "unknown":
				err = os.WriteFile(filepath.Join(dir, "temporary"), []byte(`{}`), 0600)
			}
			if err != nil {
				t.Fatal(err)
			}
			if _, err = j.Read(op.ID); err == nil {
				t.Fatal("corrupt journal accepted")
			}
		})
	}
}
func TestJournalIDsAndLockOwnership(t *testing.T) {
	j := New(t.TempDir())
	for _, id := range []string{"../outside", "", "A123", "0123456789012345678901234567890/"} {
		if _, err := j.Read(id); err == nil {
			t.Fatal(id)
		}
	}
	release, err := j.Acquire()
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(j.root, "guardian.lock"), []byte("replacement"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = release(); err == nil {
		t.Fatal("removed another owner's lock")
	}
	if _, err = os.Stat(filepath.Join(j.root, "guardian.lock")); err != nil {
		t.Fatal(err)
	}
}
func TestJournalConcurrentGeneration(t *testing.T) {
	j := New(t.TempDir())
	op, err := j.Create(json.RawMessage(`{}`), "PREVIEWED")
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); _, err := j.Append(op, "INVALIDATED", "", ""); results <- err }()
	}
	wg.Wait()
	close(results)
	successes := 0
	for err := range results {
		if err == nil {
			successes++
		}
	}
	if successes != 1 {
		t.Fatal("generation writers", successes)
	}
}
