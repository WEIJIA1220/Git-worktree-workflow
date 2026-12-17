package safety

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
)

type fenceFileMutation struct {
	Port
	scans   int
	mutated bool
	mutate  func()
}

func (p *fenceFileMutation) InspectFiles(ctx context.Context, r core.RepositoryIdentity, w core.WorktreeRecord) (core.FileState, error) {
	facts, err := p.Port.InspectFiles(ctx, r, w)
	if err == nil {
		p.scans++
	}
	return facts, err
}

func (p *fenceFileMutation) ListWorktrees(ctx context.Context, r core.RepositoryIdentity) ([]core.WorktreeRecord, error) {
	records, err := p.Port.ListWorktrees(ctx, r)
	if err == nil && p.scans == 3 && !p.mutated {
		p.mutate()
		p.mutated = true
	}
	return records, err
}

func TestCleanupFilesCreatedDuringMetadataFence(t *testing.T) {
	for _, name := range []string{"late-untracked", "late-ignored"} {
		t.Run(name, func(t *testing.T) {
			r, engine, path := previewFixture(t)
			if err := os.MkdirAll(filepath.Join(r.Root, ".git", "info"), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(r.Root, ".git", "info", "exclude"), []byte("late-ignored\n"), 0600); err != nil {
				t.Fatal(err)
			}
			if !previewPlatformAvailable(t, engine, r.Root, path) {
				return
			}
			preview, err := engine.Preview(context.Background(), r.Root, path, "main")
			if err != nil || !preview.Eligible {
				t.Fatal(preview, err)
			}
			writes := &failingWrites{WritePort: engine.Port.(WritePort)}
			manager := &CleanupManager{Engine: engine, Writes: writes}
			if platformErr := CheckWritePlatform(path, r.Root); platformErr != nil {
				if _, err := manager.Execute(context.Background(), r.Root, preview.Operation.ID, ExecuteOptions{Confirm: true}); Code(err) != "PLATFORM_NOT_CERTIFIED" || writes.createCalls+writes.removeCalls != 0 {
					t.Fatal("uncertified platform reached a mutation", err)
				}
				return
			}
			file := filepath.Join(path, name)
			port := &fenceFileMutation{Port: engine.Port, mutate: func() {
				if err := os.WriteFile(file, []byte("preserve late data"), 0600); err != nil {
					t.Fatal(err)
				}
			}}
			engine.Port = port
			operation, err := manager.Execute(context.Background(), r.Root, preview.Operation.ID, ExecuteOptions{Confirm: true})
			if Code(err) != "PREVIEW_CHANGED" || operation.State != "INVALIDATED" || writes.removeCalls != 0 {
				t.Errorf("late file reached removal: state=%s error=%v remove calls=%d", operation.State, err, writes.removeCalls)
			}
			if !port.mutated || port.scans != 4 {
				t.Errorf("final scan did not follow the metadata mutation: mutated=%v scans=%d", port.mutated, port.scans)
			}
			if raw, err := os.ReadFile(file); err != nil || string(raw) != "preserve late data" {
				t.Fatal("late file was lost or modified", err)
			}
			journal, latest, snapshot, err := engine.Load(context.Background(), r.Root, preview.Operation.ID)
			if err != nil || journal == nil || latest.State != "INVALIDATED" {
				t.Fatal("invalidation was not persisted", latest.State, err)
			}
			if backup, err := writes.ReadBackup(context.Background(), snapshot.Repository, preview.Operation.ID); err != nil || backup != snapshot.Source.Commit {
				t.Fatal("recovery evidence was lost", backup, err)
			}
		})
	}
}

type backupFileMutation struct {
	WritePort
	reads  int
	mutate func()
}

func (w *backupFileMutation) ReadBackup(ctx context.Context, r core.RepositoryIdentity, id string) (core.CommitID, error) {
	oid, err := w.WritePort.ReadBackup(ctx, r, id)
	w.reads++
	if err == nil && w.reads == 2 {
		w.mutate()
	}
	return oid, err
}

func TestCleanupFilesCreatedDuringBackupRead(t *testing.T) {
	for _, name := range []string{"late-untracked", "late-ignored"} {
		t.Run(name, func(t *testing.T) {
			r, engine, path := previewFixture(t)
			if err := os.MkdirAll(filepath.Join(r.Root, ".git", "info"), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(r.Root, ".git", "info", "exclude"), []byte("late-ignored\n"), 0600); err != nil {
				t.Fatal(err)
			}
			if !previewPlatformAvailable(t, engine, r.Root, path) {
				return
			}
			preview, err := engine.Preview(context.Background(), r.Root, path, "main")
			if err != nil || !preview.Eligible {
				t.Fatal(preview, err)
			}
			writes := &failingWrites{WritePort: engine.Port.(WritePort)}
			file := filepath.Join(path, name)
			wrapped := &backupFileMutation{WritePort: writes, mutate: func() {
				if err := os.WriteFile(file, []byte("preserve backup-side data"), 0600); err != nil {
					t.Fatal(err)
				}
			}}
			manager := CleanupManager{Engine: engine, Writes: wrapped}
			operation, err := manager.Execute(context.Background(), r.Root, preview.Operation.ID, ExecuteOptions{Confirm: true})
			if Code(err) != "PREVIEW_CHANGED" || operation.State != "INVALIDATED" || writes.removeCalls != 0 || wrapped.reads != 2 {
				t.Fatal("backup-side file change reached removal", operation.State, err, writes.removeCalls, wrapped.reads)
			}
			if raw, err := os.ReadFile(file); err != nil || string(raw) != "preserve backup-side data" {
				t.Fatal("backup-side file was lost or modified", err)
			}
			_, latest, snapshot, err := engine.Load(context.Background(), r.Root, preview.Operation.ID)
			if err != nil || latest.State != "INVALIDATED" {
				t.Fatal("backup-side invalidation was not persisted", latest.State, err)
			}
			if oid, err := writes.ReadBackup(context.Background(), snapshot.Repository, preview.Operation.ID); err != nil || oid != snapshot.Source.Commit {
				t.Fatal("backup-side failure discarded recovery evidence", oid, err)
			}
		})
	}
}
