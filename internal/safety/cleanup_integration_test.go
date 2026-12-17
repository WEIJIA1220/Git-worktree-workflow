package safety

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/internal/storage"
)

func cleanupFixture(t *testing.T) (*CleanupManager, string, string) {
	t.Helper()
	r, e, path := previewFixture(t)
	if !previewPlatformAvailable(t, e, r.Root, path) {
		return nil, r.Root, ""
	}
	p, err := e.Preview(context.Background(), r.Root, path, "main")
	if err != nil || !p.Eligible {
		t.Fatal(p, err)
	}
	manager := &CleanupManager{Engine: e, Writes: e.Port.(WritePort)}
	if platformErr := CheckWritePlatform(path, r.Root); platformErr != nil {
		writes := &failingWrites{WritePort: manager.Writes}
		manager.Writes = writes
		if _, err := manager.Execute(context.Background(), r.Root, p.Operation.ID, ExecuteOptions{Confirm: true}); Code(err) != "PLATFORM_NOT_CERTIFIED" || writes.createCalls != 0 || writes.removeCalls != 0 {
			t.Fatal("platform refusal changed state", err, writes)
		}
		if _, err := os.Stat(path); err != nil {
			t.Fatal("uncertified source lost", err)
		}
		return nil, r.Root, p.Operation.ID
	}
	return manager, r.Root, p.Operation.ID
}

func TestCleanupProtectedLifecycle(t *testing.T) {
	c, entry, id := cleanupFixture(t)
	if c == nil {
		return
	}
	ctx := context.Background()
	j, initial, s, err := c.Engine.Load(ctx, entry, id)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = c.Execute(ctx, entry, id, ExecuteOptions{}); Code(err) != "NOT_AUTHORIZED" {
		t.Fatal(err)
	}
	dry, err := c.Execute(ctx, entry, id, ExecuteOptions{DryRun: true})
	if err != nil || dry.State != "PREVIEWED" {
		t.Fatal(dry, err)
	}
	if _, err = c.Writes.ReadBackup(ctx, s.Repository, id); err == nil {
		t.Fatal("dry-run created backup")
	}
	release, err := j.Acquire()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = c.Execute(ctx, entry, id, ExecuteOptions{Confirm: true}); Code(err) != "GUARDIAN_LOCKED" {
		t.Fatal(err)
	}
	if err = release(); err != nil {
		t.Fatal(err)
	}
	saved, err := j.Read(id)
	if err != nil || saved.Digest != initial.Digest {
		t.Fatal("dry run/lock changed valid preview", saved, err)
	}
	removed, err := c.Execute(ctx, entry, id, ExecuteOptions{Confirm: true})
	if err != nil || removed.State != "REMOVED" {
		t.Fatal(removed, err)
	}
	if _, err = os.Lstat(s.Worktree.Path.Absolute); !os.IsNotExist(err) {
		t.Fatal("path remains", err)
	}
	oid, exists, err := c.Writes.LookupBranch(ctx, s.Repository, s.Source.CanonicalRef)
	if err != nil || !exists || oid != s.Source.Commit {
		t.Fatal("branch changed", oid, exists, err)
	}
	backup, err := c.Writes.ReadBackup(ctx, s.Repository, id)
	if err != nil || backup != s.Source.Commit {
		t.Fatal(backup, err)
	}
	if _, err = c.Execute(ctx, entry, id, ExecuteOptions{Confirm: true}); Code(err) != "PREVIEW_CONSUMED" {
		t.Fatal("replay", err)
	}
	if _, err = j.Read(id); err != nil {
		t.Fatal("journal lost with worktree", err)
	}
}

func TestCleanupInvalidationPreservesNewFiles(t *testing.T) {
	c, entry, id := cleanupFixture(t)
	if c == nil {
		return
	}
	j, _, s, err := c.Engine.Load(context.Background(), entry, id)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(s.Worktree.Path.Absolute, "untracked-local")
	if err = os.WriteFile(path, []byte("preserve me"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = c.Execute(context.Background(), entry, id, ExecuteOptions{Confirm: true}); Code(err) != "PREVIEW_CHANGED" {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil || string(raw) != "preserve me" {
		t.Fatal("local file lost", err)
	}
	op, err := j.Read(id)
	if err != nil || op.State != "INVALIDATED" {
		t.Fatal(op, err)
	}
	if _, err = c.Writes.ReadBackup(context.Background(), s.Repository, id); err == nil {
		t.Fatal("invalidated preview wrote Ref")
	}
}

type failingWrites struct {
	WritePort
	stage       string
	removeCalls int
	createCalls int
}

func (w *failingWrites) CreateBackup(ctx context.Context, r core.RepositoryIdentity, id string, oid core.CommitID) error {
	w.createCalls++
	if w.stage == "backup" {
		return &core.GitError{Kind: core.GitExecution, Stage: "injected_backup"}
	}
	return w.WritePort.CreateBackup(ctx, r, id, oid)
}
func (w *failingWrites) RemoveWorktree(ctx context.Context, r core.RepositoryIdentity, t core.WorktreeRecord) error {
	w.removeCalls++
	if w.stage == "remove" {
		return &core.GitError{Kind: core.GitExecution, Stage: "injected_remove"}
	}
	return w.WritePort.RemoveWorktree(ctx, r, t)
}
func TestCleanupMutationFailureNeverRetries(t *testing.T) {
	for _, stage := range []string{"backup", "remove"} {
		t.Run(stage, func(t *testing.T) {
			c, entry, id := cleanupFixture(t)
			if c == nil {
				return
			}
			j, _, s, err := c.Engine.Load(context.Background(), entry, id)
			if err != nil {
				t.Fatal(err)
			}
			w := &failingWrites{WritePort: c.Writes, stage: stage}
			c.Writes = w
			_, err = c.Execute(context.Background(), entry, id, ExecuteOptions{Confirm: true})
			if Code(err) != "RESULT_UNCERTAIN" {
				t.Fatal(err)
			}
			expected := 0
			if stage == "remove" {
				expected = 1
			}
			if w.removeCalls != expected {
				t.Fatal(w.removeCalls)
			}
			op, err := j.Read(id)
			if err != nil || op.State != "NEEDS_REVIEW" {
				t.Fatal(op, err)
			}
			if _, err = os.Stat(s.Worktree.Path.Absolute); err != nil {
				t.Fatal("source missing", err)
			}
			if _, err = c.Execute(context.Background(), entry, id, ExecuteOptions{Confirm: true}); Code(err) != "PREVIEW_CONSUMED" {
				t.Fatal(err)
			}
		})
	}
}

func TestCleanupJournalUnavailableBlocksMutation(t *testing.T) {
	r, e, path := previewFixture(t)
	writes := &failingWrites{WritePort: e.Port.(WritePort)}
	c := &CleanupManager{Engine: e, Writes: writes}
	if _, err := c.Execute(context.Background(), r.Root, strings.Repeat("f", 32), ExecuteOptions{Confirm: true}); Code(err) != "OPERATION_UNAVAILABLE" {
		t.Fatal(err)
	}
	d, err := e.Port.Discover(context.Background(), r.Root)
	if err != nil {
		t.Fatal(err)
	}
	j := storage.New(d.Repository.CommonGitDir.Absolute)
	op, err := j.Create([]byte(`{}`), "PREVIEWED")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = c.Execute(context.Background(), r.Root, op.ID, ExecuteOptions{Confirm: true}); Code(err) != "JOURNAL_CORRUPT" {
		t.Fatal(err)
	}
	if writes.createCalls != 0 || writes.removeCalls != 0 {
		t.Fatal("unreadable journal reached mutation", writes)
	}
	if _, err = os.Stat(path); err != nil {
		t.Fatal(err)
	}
}
