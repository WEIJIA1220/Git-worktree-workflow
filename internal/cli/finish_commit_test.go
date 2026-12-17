package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/internal/gitcli"
	"github.com/WEIJIA1220/Git-worktree-workflow/internal/safety"
	"github.com/WEIJIA1220/Git-worktree-workflow/internal/storage"
	"github.com/WEIJIA1220/Git-worktree-workflow/tests/fixtures"
)

func runFinishFixtureCLI(t *testing.T, r *fixtures.Repo) func(int, string, string, ...string) Envelope {
	t.Helper()
	a, err := gitcli.New(gitcli.Options{ExecutablePath: r.Git, WorkingDirectory: r.Root, Environment: r.Env})
	if err != nil {
		t.Fatal(err)
	}
	return func(wantCode int, wantCommand, wantStatus string, args ...string) Envelope {
		t.Helper()
		var out, diag bytes.Buffer
		code := run(t.Context(), append(args, "--repo", r.Root, "--json"), &out, &diag, func() (core.WorktreePort, error) {
			return a, nil
		})
		e := finishEnvelope(t, &out)
		if code != wantCode || e.Command != wantCommand || e.Status != wantStatus {
			t.Fatalf("args=%v code=%d envelope=%+v diagnostics=%s", args, code, e, diag.String())
		}
		return e
	}
}

func commitFinishFixtureFile(t *testing.T, r *fixtures.Repo, dir, path, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, path), []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	r.Run(t, "-C", dir, "add", "--", path)
	r.Run(t, "-C", dir, "commit", "-m", content)
}

func requireFinishCLIError(t *testing.T, e Envelope, code string) {
	t.Helper()
	if len(e.Errors) != 1 || e.Errors[0].Code != code || e.Data != nil {
		t.Fatalf("expected %s, got %+v", code, e)
	}
}

func TestFinishCLIMergeCommit(t *testing.T) {
	r := fixtures.NewRepo(t, fixtures.Options{})
	r.Run(t, "config", "user.name", "Fixture")
	r.Run(t, "config", "user.email", "fixture@example.invalid")
	source := r.AddLinkedWorktree(t, "source", "")
	commitFinishFixtureFile(t, r, source, "source.txt", "source\n")
	commitFinishFixtureFile(t, r, r.Root, "target.txt", "target\n")
	beforeSource, beforeTarget := r.OID(t, "source"), r.OID(t, "main")
	r.Run(t, "config", "merge.ff", "false")
	invoke := runFinishFixtureCLI(t, r)
	args := []string{"finish", "preview", "--worktree", source, "--target", "main", "--merge-mode", "merge-commit"}
	if gate := safety.CheckWritePlatform(source, r.Root); gate != nil {
		requireFinishCLIError(t, invoke(3, "finish.preview", "ERROR", args...), safety.Code(gate))
		return
	}

	p := invoke(0, "finish.preview", "PREVIEWED", args...)
	preview := p.Data.(map[string]any)
	if !storage.ValidateID(p.OperationID) || preview["mode"] != "merge-commit" ||
		preview["merge_plan"] != "MERGE_COMMIT_REQUIRED" || preview["expected_target_after"] != nil ||
		preview["target_after"] != nil || preview["finish_eligible"] != true {
		t.Fatal(preview)
	}
	id := p.OperationID
	e := invoke(0, "finish.execute", "FINISHED", "finish", "execute", id, "--confirm", id)
	result := e.Data.(map[string]any)
	actualTarget := r.OID(t, "main")
	parents := strings.Fields(string(r.Run(t, "rev-list", "--parents", "-n", "1", "main")))
	if !slices.Equal(parents, []string{actualTarget, beforeTarget, beforeSource}) || r.OID(t, "source") != beforeSource {
		t.Fatalf("unexpected target parents or source movement: %v", parents)
	}
	child, ok := result["cleanup_operation_id"].(string)
	if !ok || !storage.ValidateID(child) || child == id || result["merge_outcome"] != "MERGE_COMMIT_CREATED" ||
		result["post_merge_status"] != "VERIFIED" || result["target_after"] != actualTarget ||
		result["cleanup_outcome"] != "REMOVED" {
		t.Fatal(result)
	}
	if _, err := os.Lstat(source); !os.IsNotExist(err) {
		t.Fatalf("source after finish: %v", err)
	}
	invoke(0, "operation", "REMOVED", "operation", child)
	invoke(0, "finish.operation", "FINISHED", "operation", id)
}

func TestFinishCLIConfirmedConflictEvidence(t *testing.T) {
	id := strings.Repeat("a", 32)
	result := safety.FinishResult{
		Operation: storage.Operation{ID: id, State: "CONFLICT", Reason: "MERGE_CONFLICT", Finish: &storage.FinishEvent{MergeOutcome: "CONFLICT"}},
		Facts:     safety.FinishFacts{Mode: "merge-commit"},
	}
	for _, tc := range []struct {
		name, reason, status, command string
		code                          int
		hideEvent                     bool
	}{
		{"verified", "MERGE_CONFLICT", "CONFLICT", "finish.execute", 8, false},
		{"query", "", "CONFLICT", "finish.operation", 0, false},
		{"uncertain-release", "RESULT_UNCERTAIN", "NEEDS_REVIEW", "finish.execute", 6, false},
		{"missing-event", "MERGE_CONFLICT", "ERROR", "finish.execute", 6, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, diag bytes.Buffer
			var err error
			if tc.reason != "" {
				err = &safety.Error{Code: tc.reason}
			}
			value := result
			if tc.hideEvent {
				value.Operation.Finish = nil
			}
			code := replyFinish(&out, &diag, true, tc.command, id, value, err)
			e := finishEnvelope(t, &out)
			wantDiagnostic := "MERGE_CONFLICT"
			if code == 6 {
				wantDiagnostic = "RESULT_UNCERTAIN"
			}
			if code != tc.code || e.Status != tc.status {
				t.Fatalf("exit=%d envelope=%+v stderr=%q", code, e, diag.String())
			}
			if tc.hideEvent {
				requireFinishCLIError(t, e, "RESULT_UNCERTAIN")
				return
			}
			if len(e.Errors) != 0 || len(e.Diagnostics) != 1 || e.Diagnostics[0].Code != wantDiagnostic {
				t.Fatalf("exit=%d envelope=%+v stderr=%q", code, e, diag.String())
			}
			data := e.Data.(map[string]any)
			if data["state"] != "CONFLICT" || data["merge_outcome"] != "CONFLICT" || data["target_after"] != nil ||
				data["cleanup_operation_id"] != nil || data["post_merge_status"] != nil || data["cleanup_outcome"] != "NOT_ATTEMPTED" {
				t.Fatal(data)
			}
		})
	}
}

func TestFinishCLIConflictReplayHasNoSnapshotInResult(t *testing.T) {
	id := strings.Repeat("a", 32)
	result := safety.FinishResult{
		Operation: storage.Operation{ID: id, State: "CONFLICT", Reason: "MERGE_CONFLICT", Finish: &storage.FinishEvent{MergeOutcome: "CONFLICT"}},
	}
	var out, diag bytes.Buffer
	code := replyFinish(&out, &diag, true, "finish.execute", id, result, &safety.Error{Code: "PREVIEW_CONSUMED"})
	if code != 4 {
		t.Fatalf("replay exit=%d stdout=%q stderr=%q", code, out.String(), diag.String())
	}
	requireFinishCLIError(t, finishEnvelope(t, &out), "PREVIEW_CONSUMED")
}

func TestFinishCLIConflictBlocksRepository(t *testing.T) {
	for _, tc := range []struct {
		name    string
		rebuild bool
	}{
		{"abort-reuse", false},
		{"manual-commit-rebuild", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := fixtures.NewRepo(t, fixtures.Options{})
			r.Run(t, "config", "user.name", "Fixture")
			r.Run(t, "config", "user.email", "fixture@example.invalid")
			const path = "conflict.txt"
			commitFinishFixtureFile(t, r, r.Root, path, "base\n")
			source := r.AddLinkedWorktree(t, "source", "")
			invoke := runFinishFixtureCLI(t, r)
			conflictArgs := []string{"finish", "preview", "--worktree", source, "--target", "main", "--merge-mode", "merge-commit"}
			if gate := safety.CheckWritePlatform(source, r.Root); gate != nil {
				requireFinishCLIError(t, invoke(3, "finish.preview", "ERROR", conflictArgs...), safety.Code(gate))
				return
			}

			const restoreBranch = "prior-cleanup"
			restorePath := r.AddLinkedWorktree(t, restoreBranch, "prior-cleanup")
			removal := invoke(0, "cleanup.preview", "PREVIEWED", "cleanup", "preview", "--worktree", restorePath, "--target", "main")
			restoreID := removal.OperationID
			invoke(0, "cleanup.execute", "REMOVED", "cleanup", "execute", restoreID, "--confirm", restoreID)
			restoreArgs := []string{"restore", restoreID, "--confirm", restoreID}
			if tc.rebuild {
				r.Run(t, "branch", "-d", restoreBranch)
				restoreArgs = append(restoreArgs, "--rebuild-branch")
			}
			backup := "refs/wtg/backup/" + restoreID
			backupOID := r.OID(t, backup)
			restoreRef := "refs/heads/" + restoreBranch
			restoreRefBefore := string(r.Run(t, "for-each-ref", "--format=%(objectname)", restoreRef))

			r.AddLinkedWorktree(t, "other-target", "other-target")
			other := r.AddLinkedWorktree(t, "other-source", "other-source")
			finishOther := []string{"finish", "preview", "--worktree", other, "--target", "other-target"}
			cleanupOther := []string{"cleanup", "preview", "--worktree", other, "--target", "other-target"}
			finishOtherID := invoke(0, "finish.preview", "PREVIEWED", finishOther...).OperationID
			cleanupOtherID := invoke(0, "cleanup.preview", "PREVIEWED", cleanupOther...).OperationID

			commitFinishFixtureFile(t, r, source, path, "source\n")
			commitFinishFixtureFile(t, r, r.Root, path, "target\n")
			sourceOID, targetBefore := r.OID(t, "source"), r.OID(t, "main")
			p := invoke(0, "finish.preview", "PREVIEWED", conflictArgs...)
			id := p.OperationID
			execute := []string{"finish", "execute", id, "--confirm", id}
			e := invoke(8, "finish.execute", "CONFLICT", execute...)
			query := invoke(0, "finish.operation", "CONFLICT", "operation", id)
			for _, envelope := range []Envelope{e, query} {
				f := envelope.Data.(map[string]any)
				if len(envelope.Errors) != 0 || len(envelope.Diagnostics) != 1 || envelope.Diagnostics[0].Code != "MERGE_CONFLICT" ||
					f["state"] != "CONFLICT" || f["merge_outcome"] != "CONFLICT" || f["cleanup_outcome"] != "NOT_ATTEMPTED" ||
					f["target_after"] != nil || f["post_merge_status"] != nil || f["cleanup_operation_id"] != nil ||
					!slices.Contains(f["reason_codes"].([]any), "MERGE_CONFLICT") {
					t.Fatalf("unexpected conflict envelope: %+v", envelope)
				}
			}
			if r.OID(t, "main") != targetBefore || r.OID(t, "MERGE_HEAD") != sourceOID ||
				len(r.Run(t, "ls-files", "--unmerged", "-z")) == 0 {
				t.Fatal("the exact merge conflict scene was not preserved")
			}
			if _, err := os.Stat(source); err != nil {
				t.Fatalf("source after conflict: %v", err)
			}
			common := filepath.Join(r.Root, ".git")
			children, err := os.ReadDir(filepath.Join(common, "wtg", "operations"))
			if err != nil || len(children) != 2 {
				t.Fatalf("unexpected child cleanup after conflict: %v %v", children, err)
			}
			if refs := strings.Fields(string(r.Run(t, "for-each-ref", "--format=%(refname)", "refs/wtg/backup/"))); !slices.Equal(refs, []string{backup}) {
				t.Fatalf("unexpected backup refs after conflict: %v", refs)
			}

			requireFinishCLIError(t, invoke(4, "finish.execute", "ERROR", execute...), "PREVIEW_CONSUMED")
			requireFinishCLIError(t, invoke(3, "restore", "ERROR", "restore", id, "--confirm", id), "OPERATION_KIND_MISMATCH")
			requireFinishCLIError(t, invoke(3, "finish.preview", "ERROR", finishOther...), "MERGE_IN_PROGRESS")
			requireFinishCLIError(t, invoke(3, "cleanup.preview", "ERROR", cleanupOther...), "MERGE_IN_PROGRESS")
			requireFinishCLIError(t, invoke(3, "finish.execute", "ERROR", "finish", "execute", finishOtherID, "--confirm", finishOtherID), "MERGE_IN_PROGRESS")
			requireFinishCLIError(t, invoke(3, "cleanup.execute", "ERROR", "cleanup", "execute", cleanupOtherID, "--confirm", cleanupOtherID), "MERGE_IN_PROGRESS")
			requireFinishCLIError(t, invoke(3, "restore", "ERROR", restoreArgs...), "MERGE_IN_PROGRESS")
			removalState, err := storage.New(common).Read(restoreID)
			if err != nil || removalState.State != "REMOVED" || r.OID(t, backup) != backupOID ||
				string(r.Run(t, "for-each-ref", "--format=%(objectname)", restoreRef)) != restoreRefBefore {
				t.Fatalf("conflict guard mutated recovery state: %+v %v", removalState, err)
			}
			if _, err := os.Lstat(restorePath); !os.IsNotExist(err) {
				t.Fatalf("blocked restoration created its path: %v", err)
			}

			if tc.rebuild {
				commitFinishFixtureFile(t, r, r.Root, path, "resolved\n")
				conflictArgs = conflictArgs[:len(conflictArgs)-2]
			} else {
				r.Run(t, "merge", "--abort")
			}
			invoke(0, "restore", "RESTORED", restoreArgs...)
			if r.OID(t, restoreRef) != backupOID || r.OID(t, backup) != backupOID {
				t.Fatal("restoration after conflict clearance did not use original backup")
			}
			if fresh := invoke(0, "finish.preview", "PREVIEWED", conflictArgs...); fresh.OperationID == id {
				t.Fatal("fresh preview reused terminal conflict ID")
			}
			requireFinishCLIError(t, invoke(4, "finish.execute", "ERROR", execute...), "PREVIEW_CONSUMED")
			invoke(0, "finish.operation", "CONFLICT", "operation", id)
		})
	}
}
