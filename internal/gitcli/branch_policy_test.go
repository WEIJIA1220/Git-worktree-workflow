package gitcli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/tests/fixtures"
)

func TestBranchReadOnlyPromisorAndHelpers(t *testing.T) {
	r := fixtures.NewRepo(t, fixtures.Options{})
	tracked := filepath.Join(r.Root, "tracked")
	if err := os.WriteFile(tracked, []byte("committed\n"), 0600); err != nil {
		t.Fatal(err)
	}
	r.Run(t, "add", "tracked")
	base := r.CommitEmpty(t, "tracked file")
	tip := r.CommitEmpty(t, "second")
	r.Run(t, "branch", "target", base)
	if err := os.WriteFile(tracked, []byte("pending\n"), 0600); err != nil {
		t.Fatal(err)
	}
	r.Run(t, "add", "tracked")
	if err := os.WriteFile(tracked, []byte("unstaged\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for name, contents := range map[string]string{".gitignore": "ignored\n", "ignored": "important ignored data", "untracked": "not committed"} {
		if err := os.WriteFile(filepath.Join(r.Root, name), []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
	sentinel := filepath.Join(r.Base, "helper-was-run")
	payload := "!echo triggered > '" + filepath.ToSlash(sentinel) + "'"
	for _, key := range []string{"core.pager", "core.editor", "credential.helper", "core.fsmonitor", "diff.external", "filter.poison.clean", "filter.poison.smudge", "alias.rev-list"} {
		r.Run(t, "config", key, payload)
	}
	r.Run(t, "config", "remote.origin.url", filepath.Join(r.Base, "missing-local-remote"))
	r.Run(t, "config", "remote.origin.promisor", "true")
	r.Run(t, "config", "remote.origin.partialclonefilter", "blob:none")
	a, repo, scope := branchScope(t, r)
	trace := filepath.Join(r.Base, "ba-process.trace")
	a.env = append(a.env, "GIT_TRACE2_EVENT="+filepath.ToSlash(trace))
	type commandTiming struct {
		count   int
		elapsed time.Duration
	}
	timings := map[string]commandTiming{}
	measuringAnalyze := false
	originalRunner := a.run
	a.run = func(ctx context.Context, in invocation) (core.GitCommandResult, error) {
		if !measuringAnalyze {
			return originalRunner(ctx, in)
		}
		start := time.Now()
		result, err := originalRunner(ctx, in)
		v := timings[in.kind]
		v.count++
		v.elapsed += time.Since(start)
		timings[in.kind] = v
		return result, err
	}
	beforeRefs := r.Run(t, "show-ref")
	beforeRegistrations := r.Run(t, "worktree", "list", "--porcelain", "-z")
	indexPath := filepath.Join(repo.CommonGitDir.Absolute, "index")
	beforeIndex, err := os.ReadFile(indexPath)
	if err != nil {
		t.Fatal(err)
	}
	analyzer := core.NewBranchAnalyzer(core.NewWorktreeManager(a), a)
	measuringAnalyze = true
	analyzeStart := time.Now()
	_, analyzeErr := analyzer.Analyze(context.Background(), r.Root, r.Root, core.RefInput{Kind: core.LocalBranch, Value: "target"}, core.BranchQuery{IncludeCounts: true})
	analyzeElapsed := time.Since(analyzeStart)
	measuringAnalyze = false
	// Freeze before later Ref/object error assertions and observer controls.
	var commandCount int
	var commandElapsed time.Duration
	for _, timing := range timings {
		commandCount += timing.count
		commandElapsed += timing.elapsed
	}
	t.Logf("read-only safety Analyze=%s budget=30s adapter=pre-inspected TRACE2=enabled calls=%d Runner=%s error=%v", analyzeElapsed, commandCount, commandElapsed, analyzeErr)
	t.Logf("Analyze-only BA command timing: %+v", timings)
	if analyzeErr != nil {
		t.Fatal(analyzeErr)
	}
	blob := r.OID(t, "HEAD:tracked")
	_, err = a.ResolveCommit(context.Background(), repo, scope, core.RefInput{Kind: core.FullCommit, Value: blob})
	assertKind(t, err, core.RefUnresolved)
	missing := strings.Repeat("3", 40)
	_, err = a.ResolveCommit(context.Background(), repo, scope, core.RefInput{Kind: core.FullCommit, Value: missing})
	assertKind(t, err, core.ObjectUnavailable)
	_, err = a.AheadBehind(context.Background(), repo, core.CommitID(tip), core.CommitID(missing))
	assertKind(t, err, core.ObjectUnavailable)
	if !bytes.Equal(beforeRefs, r.Run(t, "show-ref")) || !bytes.Equal(beforeRegistrations, r.Run(t, "worktree", "list", "--porcelain", "-z")) {
		t.Fatal("read-only BA changed refs/registration")
	}
	index, err := os.ReadFile(indexPath)
	if err != nil || !bytes.Equal(index, beforeIndex) {
		t.Fatal("BA refreshed index", err)
	}
	for name, want := range map[string]string{"tracked": "unstaged\n", "ignored": "important ignored data", "untracked": "not committed"} {
		got, e := os.ReadFile(filepath.Join(r.Root, name))
		if e != nil || string(got) != want {
			t.Fatal("working files changed", name, e)
		}
	}
	if _, err := os.Stat(sentinel); !os.IsNotExist(err) {
		t.Fatal("configured helper invoked", err)
	}
	data, err := os.ReadFile(trace)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(data, []byte(`"event":"child_start"`)) {
		t.Fatal("BA launched fetch or external helper")
	}
	if _, err := os.Stat(filepath.Join(repo.CommonGitDir.Absolute, "FETCH_HEAD")); !os.IsNotExist(err) {
		t.Fatal("lazy fetch wrote metadata")
	}
	t.Log("protected read-only assertions completed")
	// The owned negative control proves this promisor fixture actually can
	// trigger fetch when both suppression mechanisms are absent.
	control := []string{}
	for _, e := range a.env {
		if !strings.HasPrefix(e, "GIT_NO_LAZY_FETCH=") {
			control = append(control, e)
		}
	}
	_, _ = runProcess(context.Background(), invocation{executable: a.executable, directory: r.Root, kind: "fixture_lazy_control", args: []string{"--no-pager", "cat-file", "-t", missing}, env: control, timeout: a.commandTimeout, outputLimit: a.outputLimit})
	data, err = os.ReadFile(trace)
	if err != nil || !bytes.Contains(data, []byte(`"event":"child_start"`)) {
		t.Fatal("promisor observer control did not trigger", err)
	}
	r.Run(t, "config", "alias.fixture-sentinel", payload)
	r.Run(t, "fixture-sentinel")
	if _, err := os.Stat(sentinel); err != nil {
		t.Fatal("helper control did not trigger", err)
	}
	t.Log("fetch and helper observer controls completed")
}

func TestBranchActualRefChange(t *testing.T) {
	r := fixtures.NewRepo(t, fixtures.Options{})
	base := r.OID(t, "HEAD")
	tip := r.CommitEmpty(t, "tip")
	r.Run(t, "branch", "target", base)
	a := wmAdapter(t, r)
	original := a.run
	changed := false
	a.run = func(ctx context.Context, in invocation) (core.GitCommandResult, error) {
		result, err := original(ctx, in)
		if in.kind == "cat_file_type" && !changed && len(in.args) > 0 && in.args[len(in.args)-1] == base {
			changed = true
			r.Run(t, "update-ref", "refs/heads/target", tip)
		}
		return result, err
	}
	result, err := core.NewBranchAnalyzer(core.NewWorktreeManager(a), a).Analyze(context.Background(), r.Root, r.Root, core.RefInput{Kind: core.LocalBranch, Value: "target"}, core.BranchQuery{})
	assertKind(t, err, core.StateChanged)
	if !changed || result.Source.Commit != "" {
		t.Fatal("changed target published normal analysis")
	}
}
