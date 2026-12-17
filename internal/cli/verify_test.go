package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/internal/gitcli"
	"github.com/WEIJIA1220/Git-worktree-workflow/tests/fixtures"
)

func TestVerifyArgumentsAndHelp(t *testing.T) {
	for _, args := range [][]string{{"verify"}, {"verify", "--worktree", "."}, {"verify", "--worktree", ".", "--target", "main", "--target-commit", "x"}, {"verify", "--repo", "a", "--repo", "b"}, {"verify", "--unknown\ncontrol"}, {"verify", "--worktree="}, {"verify", "--json"}} {
		var out, diag bytes.Buffer
		called := false
		code := run(context.Background(), args, &out, &diag, func() (core.WorktreePort, error) { called = true; return nil, nil })
		jsonError := len(args) == 2 && args[1] == "--json"
		if code == 0 || diag.Len() == 0 || (!jsonError && out.Len() != 0) || (jsonError && (!json.Valid(out.Bytes()) || !strings.Contains(out.String(), "INVALID_ARGUMENT"))) || called {
			t.Fatal(args, code, out.String(), diag.String(), called)
		}
	}
	var out, diag bytes.Buffer
	if Run([]string{"verify", "--help"}, &out, &diag) != 0 || !strings.Contains(out.String(), scopeNotice) || diag.Len() != 0 {
		t.Fatal(out.String(), diag.String())
	}
}

func TestVerifyCLIHistoryAndScope(t *testing.T) {
	r := fixtures.NewRepo(t, fixtures.Options{})
	r.Run(t, "branch", "target", "HEAD")
	a, err := gitcli.New(gitcli.Options{ExecutablePath: r.Git, WorkingDirectory: r.Root, Environment: r.Env})
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range [][]string{{"--target", "target"}, {"--target-commit", r.OID(t, "HEAD")}} {
		var out, diag bytes.Buffer
		args := append([]string{"verify", "--worktree", r.Root, "--repo", r.Root}, target...)
		code := run(context.Background(), args, &out, &diag, func() (core.WorktreePort, error) { return a, nil })
		if code != 0 || diag.Len() != 0 || !strings.Contains(out.String(), "History result: VERIFIED") || !strings.Contains(out.String(), "NOT_EVALUATED") || !strings.Contains(out.String(), scopeNotice) {
			t.Fatal(code, out.String(), diag.String())
		}
	}
}
