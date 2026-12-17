package cli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/internal/gitcli"
	"github.com/WEIJIA1220/Git-worktree-workflow/internal/safety"
	"github.com/WEIJIA1220/Git-worktree-workflow/internal/storage"
	"github.com/WEIJIA1220/Git-worktree-workflow/tests/fixtures"
)

type finishJournalFault struct {
	*gitcli.Adapter
	afterFiles                func()
	afterRemoval              func()
	merges, backups, removals int
}

func (a *finishJournalFault) InspectFiles(ctx context.Context, repo core.RepositoryIdentity, w core.WorktreeRecord) (core.FileState, error) {
	state, err := a.Adapter.InspectFiles(ctx, repo, w)
	if err == nil && a.afterFiles != nil {
		a.afterFiles()
	}
	return state, err
}

func (a *finishJournalFault) ObserveRemoval(ctx context.Context, repo core.RepositoryIdentity, w core.WorktreeRecord) (core.RemovalFacts, error) {
	facts, err := a.Adapter.ObserveRemoval(ctx, repo, w)
	if err == nil && facts.PathAbsent && !facts.Registered && a.afterRemoval != nil {
		a.afterRemoval()
	}
	return facts, err
}

func (a *finishJournalFault) FastForwardFinish(ctx context.Context, repo core.RepositoryIdentity, w core.WorktreeRecord, oid core.CommitID, policy core.FinishPolicy) (core.GitCommandResult, error) {
	a.merges++
	return a.Adapter.FastForwardFinish(ctx, repo, w, oid, policy)
}

func (a *finishJournalFault) CreateBackup(ctx context.Context, repo core.RepositoryIdentity, id string, oid core.CommitID) error {
	a.backups++
	return a.Adapter.CreateBackup(ctx, repo, id, oid)
}

func (a *finishJournalFault) RemoveWorktree(ctx context.Context, repo core.RepositoryIdentity, w core.WorktreeRecord) error {
	a.removals++
	return a.Adapter.RemoveWorktree(ctx, repo, w)
}

// Deny new files only in the parent operation directory. Existing generations
// remain readable, and the independent cleanup journal can still advance.
func denyFinishJournalAppend(t *testing.T, parentDir string) {
	t.Helper()
	icacls := filepath.Join(os.Getenv("SystemRoot"), "System32", "icacls.exe")
	const everyone = "*S-1-1-0"
	if out, err := exec.CommandContext(t.Context(), icacls, parentDir, "/deny", everyone+":(WD)").CombinedOutput(); err != nil {
		t.Fatalf("deny parent append: %v: %s", err, out)
	}
	t.Cleanup(func() {
		if out, err := exec.Command(icacls, parentDir, "/remove:d", everyone).CombinedOutput(); err != nil {
			t.Errorf("restore fixture directory permissions: %v: %s", err, out)
		}
	})
	probe := filepath.Join(parentDir, "write-probe")
	if err := os.WriteFile(probe, nil, 0600); !errors.Is(err, os.ErrPermission) {
		t.Fatalf("expected the fixture ACL to deny append, got %v", err)
	}
}

func TestFinishCLIJournalWriteFailures(t *testing.T) {
	for _, stage := range []struct {
		name, parentState, childState, cleanup string
		writes                                 int
	}{
		{"binding", "MERGED", "PREVIEWED", "NOT_ATTEMPTED", 0},
		{"terminal", "CLEANING", "REMOVED", "REMOVED", 1},
	} {
		t.Run(stage.name, func(t *testing.T) {
			r := fixtures.NewRepo(t, fixtures.Options{})
			source := r.AddLinkedWorktree(t, "source", "")
			r.Run(t, "-C", source, "commit", "--allow-empty", "-m", "source")
			oid := r.OID(t, "source")
			a, err := gitcli.New(gitcli.Options{ExecutablePath: r.Git, WorkingDirectory: r.Root, Environment: r.Env})
			if err != nil {
				t.Fatal(err)
			}
			p := &finishJournalFault{Adapter: a}
			invoke := func(wantCode int, wantCommand, wantStatus string, args ...string) Envelope {
				t.Helper()
				var out, diag bytes.Buffer
				code := run(t.Context(), append(args, "--repo", r.Root, "--json"), &out, &diag, func() (core.WorktreePort, error) { return p, nil })
				e := finishEnvelope(t, &out)
				if code != wantCode || e.Command != wantCommand || e.Status != wantStatus {
					t.Fatalf("args=%v code=%d envelope=%+v diagnostics=%s", args, code, e, diag.String())
				}
				return e
			}
			previewArgs := []string{"finish", "preview", "--worktree", source, "--target", "main"}
			if gate := safety.CheckWritePlatform(source, r.Root); gate != nil {
				e := invoke(3, "finish.preview", "ERROR", previewArgs...)
				if len(e.Errors) != 1 || e.Errors[0].Code != safety.Code(gate) {
					t.Fatal(e)
				}
				return
			}
			id := invoke(0, "finish.preview", "PREVIEWED", previewArgs...).OperationID
			common := filepath.Join(r.Root, ".git")
			journal := storage.New(common)
			parentDir := filepath.Join(common, "wtg", "finish-operations", id)
			armed := false
			arm := func() {
				if armed {
					return
				}
				parent, err := journal.ReadFinish(id)
				if err != nil {
					t.Fatal(err)
				}
				if parent.State == stage.parentState {
					denyFinishJournalAppend(t, parentDir)
					armed = true
				}
			}
			if stage.name == "binding" {
				p.afterFiles = arm
			} else {
				p.afterRemoval = arm
			}
			execute := []string{"finish", "execute", id, "--confirm", id}
			e := invoke(6, "finish.execute", "NEEDS_REVIEW", execute...)
			data := e.Data.(map[string]any)
			if !armed || len(e.Errors) != 0 || len(e.Diagnostics) != 1 || e.Diagnostics[0].Code != "RESULT_UNCERTAIN" ||
				data["state"] != stage.parentState || data["merge_outcome"] != "FAST_FORWARDED" ||
				data["target_after"] != oid || data["post_merge_status"] != "VERIFIED" ||
				data["cleanup_outcome"] != stage.cleanup {
				t.Fatalf("armed=%v envelope=%+v", armed, e)
			}
			children, err := os.ReadDir(filepath.Join(common, "wtg", "operations"))
			if err != nil || len(children) != 1 || !children[0].IsDir() {
				t.Fatalf("cleanup journal entries=%v err=%v", children, err)
			}
			child := children[0].Name()
			if stage.writes == 0 {
				if data["cleanup_operation_id"] != nil {
					t.Fatal("unbound child appeared as a linked operation", data)
				}
				if _, err := os.Stat(source); err != nil {
					t.Fatal(err)
				}
				if refs := r.Run(t, "for-each-ref", "refs/wtg/backup/"); len(refs) != 0 {
					t.Fatalf("binding failure created backup refs: %s", refs)
				}
			} else {
				if data["cleanup_operation_id"] != child {
					t.Fatal("missing recovery ID", data)
				}
				if _, err := os.Lstat(source); !os.IsNotExist(err) {
					t.Fatalf("source after child removal: %v", err)
				}
				if r.OID(t, "refs/wtg/backup/"+child) != oid {
					t.Fatal("backup does not preserve the fixed source commit")
				}
			}
			retry := invoke(4, "finish.execute", "ERROR", execute...)
			if len(retry.Errors) != 1 || retry.Errors[0].Code != "PREVIEW_CONSUMED" || p.merges != 1 ||
				p.backups != stage.writes || p.removals != stage.writes {
				t.Fatalf("retry=%+v merges=%d backups=%d removals=%d", retry, p.merges, p.backups, p.removals)
			}
			invoke(0, "operation", stage.childState, "operation", child)
			parent := invoke(0, "finish.operation", stage.parentState, "operation", id)
			if parent.Data.(map[string]any)["cleanup_operation_id"] != data["cleanup_operation_id"] {
				t.Fatal(parent)
			}
			if stage.writes == 1 {
				invoke(0, "restore", "RESTORED", "restore", child, "--confirm", child)
				invoke(0, "operation", "RESTORED", "operation", child)
				if _, err := os.Stat(source); err != nil {
					t.Fatal(err)
				}
			}
			if r.OID(t, "main") != oid || r.OID(t, "source") != oid {
				t.Fatal("failure handling changed the confirmed merge or source branch")
			}
		})
	}
}
