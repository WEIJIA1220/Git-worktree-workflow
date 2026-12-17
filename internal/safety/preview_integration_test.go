package safety

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/internal/gitcli"
	"github.com/WEIJIA1220/Git-worktree-workflow/tests/fixtures"
)

func previewFixture(t *testing.T) (*fixtures.Repo, *Engine, string) {
	t.Helper()
	r := fixtures.NewRepo(t, fixtures.Options{})
	path := r.AddLinkedWorktree(t, "source", "linked")
	a, err := gitcli.New(gitcli.Options{ExecutablePath: r.Git, WorkingDirectory: r.Root, Environment: r.Env})
	if err != nil {
		t.Fatal(err)
	}
	return r, New(a), path
}

// Uncertified platforms exercise refusal without treating it as a cleanup run.
func previewPlatformAvailable(t *testing.T, engine *Engine, entry, path string) bool {
	t.Helper()
	if CheckWritePlatform(path, entry) == nil {
		return true
	}
	preview, err := engine.Preview(context.Background(), entry, path, "main")
	if Code(err) != "PLATFORM_NOT_CERTIFIED" || preview.Operation.ID != "" {
		t.Fatal("uncertified preview was not refused", preview, err)
	}
	discovery, err := engine.Port.Discover(context.Background(), entry)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(discovery.Repository.CommonGitDir.Absolute, "wtg")); !os.IsNotExist(err) {
		t.Fatal("uncertified preview created Guardian metadata", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal("uncertified preview changed the worktree", err)
	}
	return false
}

func TestPersistedPreviewRevalidation(t *testing.T) {
	r, e, path := previewFixture(t)
	if !previewPlatformAvailable(t, e, r.Root, path) {
		return
	}
	ctx := context.Background()
	p, err := e.Preview(ctx, r.Root, path, "main")
	if err != nil || !p.Eligible {
		t.Fatal(p, err)
	}
	j, op, s, err := e.Load(ctx, r.Root, p.Operation.ID)
	if err != nil {
		t.Fatal(err)
	}
	release, err := j.Acquire()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := release(); err != nil {
			t.Error(err)
		}
	}()
	fresh, err := e.ValidatePreview(ctx, j, op)
	if err != nil || !Equal(s, fresh) {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(path, "after-preview"), []byte("do not delete"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = e.ValidatePreview(ctx, j, op); Code(err) != "PREVIEW_CHANGED" {
		t.Fatal(err)
	}
	latest, err := j.Read(op.ID)
	if err != nil || latest.State != "INVALIDATED" {
		t.Fatal(latest, err)
	}
	if _, err = e.ValidatePreview(ctx, j, latest); Code(err) != "PREVIEW_CONSUMED" {
		t.Fatal(err)
	}
	if _, err = os.Stat(path); err != nil {
		t.Fatal("preview removed worktree", err)
	}
}

func TestExpiredPreviewIsConsumed(t *testing.T) {
	r, e, path := previewFixture(t)
	if !previewPlatformAvailable(t, e, r.Root, path) {
		return
	}
	p, err := e.Preview(context.Background(), r.Root, path, "main")
	if err != nil {
		t.Fatal(err)
	}
	j, op, _, err := e.Load(context.Background(), r.Root, p.Operation.ID)
	if err != nil {
		t.Fatal(err)
	}
	op.CreatedAt = time.Now().Add(-PreviewTTL - time.Minute)
	if _, err = e.ValidatePreview(context.Background(), j, op); Code(err) != "PREVIEW_EXPIRED" {
		t.Fatal(err)
	}
	latest, err := j.Read(op.ID)
	if err != nil || latest.State != "INVALIDATED" {
		t.Fatal(latest, err)
	}
}

type scanMutationPort struct {
	Port
	mutate func()
}

func (p *scanMutationPort) InspectFiles(ctx context.Context, r core.RepositoryIdentity, w core.WorktreeRecord) (core.FileState, error) {
	f, err := p.Port.InspectFiles(ctx, r, w)
	if err == nil {
		p.mutate()
	}
	return f, err
}
func TestScanSideRegistrationChangesAreRejected(t *testing.T) {
	r, e, path := previewFixture(t)
	wrapped := &scanMutationPort{Port: e.Port, mutate: func() { r.Run(t, "worktree", "lock", path) }}
	_, err := New(wrapped).Observe(context.Background(), r.Root, path, "main")
	if Code(err) != "PREVIEW_CHANGED" {
		t.Fatal(err)
	}
}
