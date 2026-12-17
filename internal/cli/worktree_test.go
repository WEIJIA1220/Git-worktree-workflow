package cli

import (
	"bytes"
	"context"
	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/internal/gitcli"
	"github.com/WEIJIA1220/Git-worktree-workflow/tests/fixtures"
	"path/filepath"
	"strings"
	"testing"
)

func TestWorktreeCommands(t *testing.T) {
	r := fixtures.NewRepo(t, fixtures.Options{})
	linked := r.AddLinkedWorktree(t, "feature", "linked 空间")
	// Author/committer values belong to fixture setup, not the read-only CLI.
	var cliEnv []string
	for _, entry := range r.Env {
		if !strings.HasPrefix(entry, "GIT_") || strings.HasPrefix(entry, "GIT_CONFIG_") {
			cliEnv = append(cliEnv, entry)
		}
	}
	factory := func() (core.WorktreePort, error) {
		return gitcli.New(gitcli.Options{ExecutablePath: r.Git, WorkingDirectory: r.Root, Environment: cliEnv})
	}
	for _, args := range [][]string{{"list", "--repo", r.Root}, {"inspect", linked, "--repo", r.Root}, {"inspect", "--repo=" + r.Root, linked}} {
		var out, diag bytes.Buffer
		if code := run(context.Background(), args, &out, &diag, factory); code != 0 {
			t.Fatal(code, out.String(), diag.String())
		}
		if !strings.Contains(out.String(), "文件状态未扫描；清理资格未评估") || !strings.Contains(out.String(), "refs/heads/feature") || diag.Len() != 0 {
			t.Fatal(out.String(), diag.String())
		}
		if args[0] == "inspect" && !strings.Contains(out.String(), "Admin backlink:") {
			t.Fatal("inspect metadata missing")
		}
	}
	for _, args := range [][]string{{"list", "--unknown"}, {"inspect", "--repo", r.Root}, {"inspect", linked, "extra"}, {"inspect", filepath.Join(r.Base, "absent"), "--repo", r.Root}, {"list", "--repo", ""}, {"list", "--repo"}, {"list", "--bad\ncontrol"}, {"verify"}, {"restore"}} {
		var out, diag bytes.Buffer
		if run(context.Background(), args, &out, &diag, factory) == 0 || diag.Len() == 0 || out.Len() != 0 {
			t.Fatal("bad arguments succeeded", args, out.String(), diag.String())
		}
		if strings.Contains(diag.String(), "bad\ncontrol") {
			t.Fatal("terminal control not escaped")
		}
	}
}

func TestWorktreeEnvironmentDiagnosticOutput(t *testing.T) {
	r := fixtures.NewRepo(t, fixtures.Options{})
	factory := func() (core.WorktreePort, error) {
		env := append(append([]string(nil), r.Env...), "GIT_WTG_TEST_UNKNOWN=private-test-value")
		return gitcli.New(gitcli.Options{ExecutablePath: r.Git, WorkingDirectory: r.Root, Environment: env})
	}
	for _, args := range [][]string{{"list", "--repo", r.Root}, {"inspect", r.Root, "--repo", r.Root}} {
		var out, diag bytes.Buffer
		if run(context.Background(), args, &out, &diag, factory) != 0 {
			t.Fatal(out.String(), diag.String())
		}
		if strings.Count(diag.String(), "GIT_WTG_TEST_UNKNOWN") != 1 || !strings.Contains(diag.String(), "ENV_STRIPPED") || strings.Contains(diag.String()+out.String(), "private-test-value") || strings.Contains(diag.String(), "registration, file state") {
			t.Fatal("missing, repeated or unsafe environment diagnostic", out.String(), diag.String())
		}
	}
}

func TestDisplayPreservesBytes(t *testing.T) {
	input := "空间\n\r\x1b[31m" + string([]byte{255})
	if got := display(input); strings.ContainsAny(got, "\n\r\x1b") || !strings.Contains(got, "空间") || !strings.Contains(got, `\xff`) {
		t.Fatal(got)
	}
}
