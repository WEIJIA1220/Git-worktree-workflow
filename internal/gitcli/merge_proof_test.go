package gitcli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/tests/fixtures"
)

func TestMergePositiveProofDoesNotRequireUnrelatedClosure(t *testing.T) {
	for _, graph := range []bool{false, true} {
		t.Run(map[bool]string{false: "without graph", true: "with graph"}[graph], func(t *testing.T) {
			r := fixtures.NewRepo(t, fixtures.Options{})
			old := r.OID(t, "HEAD")
			s := r.CommitEmpty(t, "source")
			r.CommitEmpty(t, "after source")
			target := r.CommitEmpty(t, "target")
			r.Run(t, "branch", "target", target)
			r.Run(t, "switch", "--detach", s)
			a := wmAdapter(t, r)
			d, err := a.Discover(context.Background(), r.Root)
			if err != nil {
				t.Fatal(err)
			}
			if graph {
				r.Run(t, "commit-graph", "write", "--reachable")
			}
			path := filepath.Join(d.Repository.CommonGitDir.Absolute, "objects", old[:2], old[2:])
			r.AssertOwned(t, path)
			if err = os.Rename(path, filepath.Join(r.Base, "old-history-quarantine")); err != nil {
				t.Fatal(err)
			}
			result, err := core.NewMergeVerifier(core.NewBranchAnalyzer(core.NewWorktreeManager(a), a), a).Verify(context.Background(), r.Root, r.Root, core.RefInput{Kind: core.LocalBranch, Value: "target"})
			if err != nil || result.Status != core.Verified || result.CommitClosure != "NOT_CHECKED" {
				t.Fatal(result, err)
			}
		})
	}
}

func TestMergeNoFetchOrHelpers(t *testing.T) {
	r := fixtures.NewRepo(t, fixtures.Options{})
	base := r.OID(t, "HEAD")
	r.CommitEmpty(t, "tip")
	r.Run(t, "branch", "target", base)
	sentinel := filepath.Join(r.Base, "mv-helper-triggered")
	payload := "!echo triggered > '" + filepath.ToSlash(sentinel) + "'"
	for _, key := range []string{"core.pager", "core.editor", "credential.helper", "core.fsmonitor", "diff.external", "filter.poison.clean", "filter.poison.smudge", "alias.merge-base", "alias.cat-file"} {
		r.Run(t, "config", key, payload)
	}
	r.Run(t, "config", "remote.origin.url", filepath.Join(r.Base, "missing-remote"))
	r.Run(t, "config", "remote.origin.promisor", "true")
	r.Run(t, "config", "remote.origin.partialclonefilter", "blob:none")
	a := wmAdapter(t, r)
	trace := filepath.Join(r.Base, "mv.trace")
	a.env = append(a.env, "GIT_TRACE2_EVENT="+filepath.ToSlash(trace))
	seenGraph, seenBatch := false, false
	original := a.run
	a.run = func(ctx context.Context, in invocation) (core.GitCommandResult, error) {
		if in.kind == "ancestry_query" {
			seenGraph = true
		}
		if in.kind == "commit_batch" {
			seenBatch = true
		}
		return original(ctx, in)
	}
	before := r.Run(t, "show-ref")
	result, err := core.NewMergeVerifier(core.NewBranchAnalyzer(core.NewWorktreeManager(a), a), a).Verify(context.Background(), r.Root, r.Root, core.RefInput{Kind: core.LocalBranch, Value: "target"})
	if err != nil || result.Status != core.NotMerged || !seenGraph || !seenBatch {
		t.Fatal(result, err, seenGraph, seenBatch)
	}
	// The missing-object path must also avoid fetching; objects are never repaired.
	_, err = core.NewMergeVerifier(core.NewBranchAnalyzer(core.NewWorktreeManager(a), a), a).Verify(context.Background(), r.Root, r.Root, core.RefInput{Kind: core.FullCommit, Value: strings.Repeat("3", 40)})
	assertKind(t, err, core.ObjectUnavailable)
	data, err := os.ReadFile(trace)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(data, []byte(`"event":"child_start"`)) {
		t.Fatal("MV invoked a helper/fetch")
	}
	if _, err = os.Stat(sentinel); !os.IsNotExist(err) {
		t.Fatal("helper invoked", err)
	}
	if !bytes.Equal(before, r.Run(t, "show-ref")) {
		t.Fatal("MV changed refs")
	}
	// A real local negative control proves both observers detect side effects.
	env := []string{}
	for _, item := range a.env {
		if !strings.HasPrefix(item, "GIT_NO_LAZY_FETCH=") {
			env = append(env, item)
		}
	}
	_, _ = runProcess(context.Background(), invocation{executable: a.executable, directory: r.Root, kind: "fixture_fetch_control", args: []string{"cat-file", "-t", strings.Repeat("3", 40)}, env: env, timeout: a.commandTimeout, outputLimit: a.outputLimit})
	data, err = os.ReadFile(trace)
	if err != nil || !bytes.Contains(data, []byte(`"event":"child_start"`)) {
		t.Fatal("fetch observer failed", err)
	}
	r.Run(t, "config", "alias.mv-sentinel", payload)
	r.Run(t, "mv-sentinel")
	if _, err = os.Stat(sentinel); err != nil {
		t.Fatal("helper observer failed", err)
	}
}
