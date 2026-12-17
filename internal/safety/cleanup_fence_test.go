package safety

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
)

type finalFileMutation struct {
	Port
	calls  int
	mutate func()
}

func (p *finalFileMutation) InspectFiles(ctx context.Context, r core.RepositoryIdentity, w core.WorktreeRecord) (core.FileState, error) {
	f, err := p.Port.InspectFiles(ctx, r, w)
	p.calls++
	if err == nil && p.calls == 3 {
		p.mutate()
	}
	return f, err
}
func TestCleanupFinalFileMetadataFence(t *testing.T) {
	for _, kind := range []string{"target", "lock", "shared-source"} {
		t.Run(kind, func(t *testing.T) {
			r, e, path := previewFixture(t)
			if !previewPlatformAvailable(t, e, r.Root, path) {
				return
			}
			preview, err := e.Preview(context.Background(), r.Root, path, "main")
			if err != nil {
				t.Fatal(err)
			}
			if platformErr := CheckWritePlatform(path, r.Root); platformErr != nil {
				writes := &failingWrites{WritePort: e.Port.(WritePort)}
				c := CleanupManager{Engine: e, Writes: writes}
				if _, err = c.Execute(context.Background(), r.Root, preview.Operation.ID, ExecuteOptions{Confirm: true}); Code(err) != "PLATFORM_NOT_CERTIFIED" || writes.createCalls+writes.removeCalls != 0 {
					t.Fatal(err)
				}
				return
			}
			writes := &failingWrites{WritePort: e.Port.(WritePort)}
			port := &finalFileMutation{Port: e.Port, mutate: func() {
				switch kind {
				case "target":
					r.CommitEmpty(t, "target moved during final scan")
				case "lock":
					r.Run(t, "worktree", "lock", path)
				case "shared-source":
					other := r.AddLinkedWorktree(t, "neighbor", "neighbor")
					raw := r.Run(t, "-C", other, "rev-parse", "--absolute-git-dir")
					dir := strings.TrimSuffix(string(raw), "\n")
					if err := os.WriteFile(filepath.Join(dir, "HEAD"), []byte("ref: refs/heads/source\n"), 0600); err != nil {
						t.Fatal(err)
					}
				}
			}}
			e.Port = port
			c := CleanupManager{Engine: e, Writes: writes}
			_, err = c.Execute(context.Background(), r.Root, preview.Operation.ID, ExecuteOptions{Confirm: true})
			if err == nil || writes.removeCalls != 0 {
				t.Fatal("changed final evidence reached removal", kind, err, writes.removeCalls)
			}
			if _, err = os.Stat(path); err != nil {
				t.Fatal("source lost", err)
			}
		})
	}
}

type postRemovalFailure struct {
	WritePort
	after func()
	fail  bool
}

func (w *postRemovalFailure) ObserveRemoval(ctx context.Context, r core.RepositoryIdentity, t core.WorktreeRecord) (core.RemovalFacts, error) {
	facts, err := w.WritePort.ObserveRemoval(ctx, r, t)
	if w.after != nil {
		w.after()
	}
	if w.fail {
		return facts, &core.GitError{Kind: core.GitExecution, Stage: "post_remove"}
	}
	return facts, err
}
func TestCleanupPostMutationFailuresRemainUncertain(t *testing.T) {
	for _, kind := range []string{"observation", "journal"} {
		t.Run(kind, func(t *testing.T) {
			c, entry, id := cleanupFixture(t)
			if c == nil {
				return
			}
			j, _, s, err := c.Engine.Load(context.Background(), entry, id)
			if err != nil {
				t.Fatal(err)
			}
			wrapper := &postRemovalFailure{WritePort: c.Writes, fail: kind == "observation"}
			if kind == "journal" {
				wrapper.after = func() {
					path := filepath.Join(s.Repository.CommonGitDir.Absolute, "wtg", "operations", id, "000003.json")
					if err := os.WriteFile(path, []byte(`{"partial":`), 0600); err != nil {
						t.Fatal(err)
					}
				}
			}
			c.Writes = wrapper
			if _, err = c.Execute(context.Background(), entry, id, ExecuteOptions{Confirm: true}); Code(err) != "RESULT_UNCERTAIN" {
				t.Fatal(err)
			}
			if _, err = os.Stat(s.Worktree.Path.Absolute); !os.IsNotExist(err) {
				t.Fatal("fixture mutation did not occur", err)
			}
			if backup, err := c.Writes.ReadBackup(context.Background(), s.Repository, id); err != nil || backup != s.Source.Commit {
				t.Fatal("recovery basis lost", backup, err)
			}
			if kind == "observation" {
				op, err := j.Read(id)
				if err != nil || op.State != "NEEDS_REVIEW" {
					t.Fatal(op, err)
				}
			} else {
				if _, err := j.Read(id); err == nil {
					t.Fatal("corrupt latest generation silently accepted")
				}
			}
		})
	}
}
