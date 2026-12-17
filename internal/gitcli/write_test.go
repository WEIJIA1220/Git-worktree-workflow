package gitcli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/tests/fixtures"
)

func TestBackupCASAndBranchLookup(t *testing.T) {
	for _, format := range []string{"sha1", "sha256"} {
		t.Run(format, func(t *testing.T) {
			r := fixtures.NewRepo(t, fixtures.Options{ObjectFormat: format})
			a := wmAdapter(t, r)
			d, err := a.Discover(context.Background(), r.Root)
			if err != nil {
				t.Fatal(err)
			}
			oid, exists, err := a.LookupBranch(context.Background(), d.Repository, "refs/heads/main")
			if err != nil || !exists || oid != d.Current.Head.Commit {
				t.Fatal(oid, exists, err)
			}
			if _, exists, err = a.LookupBranch(context.Background(), d.Repository, "refs/heads/missing"); err != nil || exists {
				t.Fatal(exists, err)
			}
			id := strings.Repeat("a", 32)
			if err = a.CreateBackup(context.Background(), d.Repository, id, oid); err != nil {
				t.Fatal(err)
			}
			if err = a.CreateBackup(context.Background(), d.Repository, id, oid); err == nil {
				t.Fatal("same-OID CAS replay accepted")
			}
			actual, err := a.ReadBackup(context.Background(), d.Repository, id)
			if err != nil || actual != oid {
				t.Fatal(actual, err)
			}
			if err = a.CreateBackup(context.Background(), d.Repository, "../unsafe", oid); err == nil {
				t.Fatal("invalid ID accepted")
			}
		})
	}
}

func TestWriteHooksAndFailures(t *testing.T) {
	r := fixtures.NewRepo(t, fixtures.Options{})
	a := wmAdapter(t, r)
	d, err := a.Discover(context.Background(), r.Root)
	if err != nil {
		t.Fatal(err)
	}
	hookDir := filepath.Join(r.Base, "actual-hooks")
	if err = os.Mkdir(hookDir, 0700); err != nil {
		t.Fatal(err)
	}
	sentinel := filepath.Join(r.Base, "reference-hook-called")
	hook := "#!/bin/sh\nprintf called > '" + filepath.ToSlash(sentinel) + "'\n"
	if err = os.WriteFile(filepath.Join(hookDir, "reference-transaction"), []byte(hook), 0700); err != nil {
		t.Fatal(err)
	}
	r.Run(t, "config", "core.hooksPath", hookDir)
	if err = a.CreateBackup(context.Background(), d.Repository, strings.Repeat("b", 32), d.Current.Head.Commit); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(sentinel); !os.IsNotExist(err) {
		t.Fatal("reference hook executed", err)
	}
	var writes int
	original := a.run
	a.run = func(ctx context.Context, i invocation) (core.GitCommandResult, error) {
		if i.kind == "worktree_remove" {
			writes++
			for _, arg := range i.args {
				if arg == "--force" || arg == "-f" {
					t.Fatal("force argument")
				}
			}
			code := 128
			return core.GitCommandResult{Started: true, ExitCode: &code}, &core.GitError{Kind: core.GitExecution, Stage: i.kind}
		}
		return original(ctx, i)
	}
	path := r.AddLinkedWorktree(t, "source", "linked")
	if err = a.RemoveWorktree(context.Background(), d.Repository, core.WorktreeRecord{Path: core.PathEvidence{Absolute: path}}); err == nil || writes != 1 {
		t.Fatal(writes, err)
	}
	if _, err = os.Stat(path); err != nil {
		t.Fatal("failure caused removal", err)
	}
}
