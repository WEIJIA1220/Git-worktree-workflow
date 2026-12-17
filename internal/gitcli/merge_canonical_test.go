package gitcli

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/tests/fixtures"
)

func TestMergeRejectsNonCanonicalParentHeaders(t *testing.T) {
	r := fixtures.NewRepo(t, fixtures.Options{})
	source := r.OID(t, "HEAD")
	tree := r.OID(t, "HEAD^{tree}")
	body := fmt.Sprintf("tree %s\nauthor Fixture <f@example.invalid> 1 +0000\ncommitter Fixture <f@example.invalid> 1 +0000\nparent %s\n\nnot a Git parent edge\n", tree, source)
	result, err := runProcess(context.Background(), invocation{executable: r.Git, directory: r.Root, kind: "fixture_literal_commit", args: []string{"hash-object", "--literally", "-t", "commit", "-w", "--stdin"}, env: r.Env, input: []byte(body), timeout: DefaultCommandTimeout, outputLimit: DefaultOutputLimit})
	if err != nil {
		t.Fatal(err)
	}
	target := strings.TrimSuffix(string(result.Stdout), "\n")
	actual, actualErr := runProcess(context.Background(), invocation{executable: r.Git, directory: r.Root, kind: "fixture_git_parent_control", args: []string{"-c", "core.commitGraph=false", "merge-base", "--is-ancestor", source, target}, env: r.Env, timeout: DefaultCommandTimeout, outputLimit: DefaultOutputLimit})
	if actualErr == nil || actual.ExitCode == nil || *actual.ExitCode != 1 {
		t.Fatal("fixture does not exhibit a non-parent header", actual, actualErr)
	}
	a := wmAdapter(t, r)
	verdict, err := core.NewMergeVerifier(core.NewBranchAnalyzer(core.NewWorktreeManager(a), a), a).Verify(context.Background(), r.Root, r.Root, core.RefInput{Kind: core.FullCommit, Value: target})
	assertKind(t, err, core.OutputParse)
	if verdict.Status != "" {
		t.Fatal("noncanonical extra header became a history verdict", verdict)
	}
}
