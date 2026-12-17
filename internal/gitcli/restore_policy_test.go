package gitcli

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/tests/fixtures"
)

func TestAddHooksDisabledAndNoForcedArguments(t *testing.T) {
	r := fixtures.NewRepo(t, fixtures.Options{})
	r.Run(t, "branch", "source", "HEAD")
	hooks := filepath.Join(r.Base, "user-hooks")
	if err := os.Mkdir(hooks, 0700); err != nil {
		t.Fatal(err)
	}
	sentinel := filepath.Join(r.Base, "post-checkout-called")
	raw := []byte("#!/bin/sh\nprintf invoked > '" + filepath.ToSlash(sentinel) + "'\n")
	if err := os.WriteFile(filepath.Join(hooks, "post-checkout"), raw, 0700); err != nil {
		t.Fatal(err)
	}
	r.Run(t, "config", "core.hooksPath", hooks)
	a := wmAdapter(t, r)
	d, err := a.Discover(context.Background(), r.Root)
	if err != nil {
		t.Fatal(err)
	}
	original := a.run
	calls := 0
	a.run = func(ctx context.Context, i invocation) (core.GitCommandResult, error) {
		if i.kind == "worktree_add" {
			calls++
			for _, arg := range i.args {
				if arg == "--force" || arg == "-f" || arg == "-B" {
					t.Fatal("unsafe add argument", arg)
				}
			}
		}
		return original(ctx, i)
	}
	if err = a.AddWorktree(context.Background(), d.Repository, filepath.Join(r.Base, "restored"), "refs/heads/source", d.Current.Head.Commit, false); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatal(calls)
	}
	if _, err = os.Stat(sentinel); !os.IsNotExist(err) {
		t.Fatal("checkout hook ran", err)
	}
}
