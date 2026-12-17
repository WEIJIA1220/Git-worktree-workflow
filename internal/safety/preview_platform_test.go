package safety

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/storage"
)

func TestPreviewPlatformGateBeforeJournal(t *testing.T) {
	for _, scope := range []string{"worktree", "common-dir"} {
		t.Run(scope, func(t *testing.T) {
			base := t.TempDir()
			common := filepath.Join(base, "metadata")
			source := filepath.Join(base, "source")
			for _, path := range []string{common, source} {
				if err := os.Mkdir(path, 0700); err != nil {
					t.Fatal(err)
				}
			}
			snapshot := cleanSnapshot()
			snapshot.Repository.CommonGitDir.Absolute = common
			snapshot.Worktree.Path.Absolute = source
			if scope == "worktree" {
				snapshot.Worktree.Path.Absolute = "//uncertified.invalid/share/source"
			} else {
				snapshot.Repository.CommonGitDir.Absolute = "//uncertified.invalid/share/metadata"
			}
			preview, err := persistPreview(context.Background(), nil, snapshot)
			if Code(err) != "PLATFORM_NOT_CERTIFIED" || preview.Operation.ID != "" {
				t.Fatal("uncertified preview was not refused before persistence", preview, err)
			}
			if _, err := os.Lstat(filepath.Join(common, "wtg")); !os.IsNotExist(err) {
				t.Fatal("platform refusal created Guardian metadata", err)
			}
			if entries, err := os.ReadDir(source); err != nil || len(entries) != 0 {
				t.Fatal("platform refusal changed the worktree", entries, err)
			}
		})
	}
}

func TestJournalWritePlatformGates(t *testing.T) {
	r, engine, _ := previewFixture(t)
	discovery, err := engine.Port.Discover(context.Background(), r.Root)
	if err != nil {
		t.Fatal(err)
	}
	snapshot := cleanSnapshot()
	snapshot.Repository = discovery.Repository
	snapshot.Worktree.Path.Absolute = "//uncertified.invalid/share/source"
	raw, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	journal := storage.New(discovery.Repository.CommonGitDir.Absolute)
	for _, options := range []ExecuteOptions{{DryRun: true}, {Confirm: true}} {
		op, err := journal.Create(raw, "PREVIEWED")
		if err != nil {
			t.Fatal(err)
		}
		writes := &failingWrites{WritePort: engine.Port.(WritePort)}
		manager := CleanupManager{Engine: engine, Writes: writes}
		if _, err := manager.Execute(context.Background(), r.Root, op.ID, options); Code(err) != "PLATFORM_NOT_CERTIFIED" {
			t.Fatal("uncertified execution was not refused", options, err)
		}
		latest, err := journal.Read(op.ID)
		if err != nil || latest.Digest != op.Digest || latest.State != "PREVIEWED" {
			t.Fatal("platform refusal changed the Journal", latest.State, err)
		}
		if writes.createCalls+writes.removeCalls != 0 {
			t.Fatal("platform refusal reached a Git mutation", writes)
		}
	}
	op, err := journal.Create(raw, "PREVIEWED")
	if err != nil {
		t.Fatal(err)
	}
	release, err := journal.Acquire()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := release(); err != nil {
			t.Error(err)
		}
	}()
	recovery := RecoveryManager{Engine: engine, Writes: engine.Port.(RecoveryPort)}
	if _, err := recovery.Restore(context.Background(), r.Root, op.ID, RestoreOptions{Confirm: true}); Code(err) != "PLATFORM_NOT_CERTIFIED" {
		t.Fatal("recovery reached the Guardian lock before its platform gate", err)
	}
	latest, err := journal.Read(op.ID)
	if err != nil || latest.Digest != op.Digest {
		t.Fatal("uncertified recovery changed the Journal", latest.State, err)
	}
}
