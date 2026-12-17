package safety

import (
	"context"
	"os"
	"testing"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
)

type unreadableBackup struct {
	WritePort
	reads, failAt int
}

func (w *unreadableBackup) ReadBackup(ctx context.Context, r core.RepositoryIdentity, id string) (core.CommitID, error) {
	w.reads++
	if w.reads == w.failAt {
		return "", &core.GitError{Kind: core.ObjectUnavailable, Stage: "backup_commit"}
	}
	return w.WritePort.ReadBackup(ctx, r, id)
}

func TestCleanupBackupObjectFailureBlocksSuccess(t *testing.T) {
	for _, stage := range []string{"before-remove", "after-remove"} {
		t.Run(stage, func(t *testing.T) {
			manager, entry, id := cleanupFixture(t)
			if manager == nil {
				return
			}
			journal, _, snapshot, err := manager.Engine.Load(context.Background(), entry, id)
			if err != nil {
				t.Fatal(err)
			}
			writes := &failingWrites{WritePort: manager.Writes}
			failAt, removals := 2, 0
			if stage == "after-remove" {
				failAt, removals = 3, 1
			}
			manager.Writes = &unreadableBackup{WritePort: writes, failAt: failAt}
			operation, err := manager.Execute(context.Background(), entry, id, ExecuteOptions{Confirm: true})
			if Code(err) != "RESULT_UNCERTAIN" || operation.State != "NEEDS_REVIEW" || writes.removeCalls != removals {
				t.Fatal("backup failure was not contained", operation.State, err, writes.removeCalls)
			}
			latest, err := journal.Read(id)
			if err != nil || latest.State != "NEEDS_REVIEW" {
				t.Fatal("backup failure was reported as successful removal", latest.State, err)
			}
			if backup, err := writes.ReadBackup(context.Background(), snapshot.Repository, id); err != nil || backup != snapshot.Source.Commit {
				t.Fatal("backup evidence was discarded", backup, err)
			}
			_, statErr := os.Lstat(snapshot.Worktree.Path.Absolute)
			if removals == 0 && statErr != nil || removals == 1 && !os.IsNotExist(statErr) {
				t.Fatal("unexpected worktree state after failure", statErr)
			}
		})
	}
}
