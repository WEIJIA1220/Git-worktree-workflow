package gitcli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/tests/fixtures"
)

func TestBrokenReferenceIsNotUnborn(t *testing.T) {
	r := fixtures.NewRepo(t, fixtures.Options{})
	ref := filepath.Join(r.Root, ".git", "refs", "heads", "main")
	if err := os.WriteFile(ref, []byte("this-is-not-an-oid\n"), 0600); err != nil {
		t.Fatal(err)
	}
	a, err := New(Options{ExecutablePath: r.Git, WorkingDirectory: r.Base, Environment: r.Env})
	if err != nil {
		t.Fatal(err)
	}
	result, err := a.Discover(context.Background(), r.Root)
	assertKind(t, err, core.RefUnresolved)
	if err == nil || result.Current.Head.Kind == "UNBORN" {
		t.Fatalf("broken ref reported unborn: %+v %v", result, err)
	}
}

func TestShowRefExitClassification(t *testing.T) {
	for _, code := range []int{1, 2, 129} {
		t.Run(fmt.Sprintf("exit_%d", code), func(t *testing.T) {
			r := fixtures.NewRepo(t, fixtures.Options{})
			a, err := New(Options{ExecutablePath: r.Git, WorkingDirectory: r.Base, Environment: r.Env})
			if err != nil {
				t.Fatal(err)
			}
			original := a.run
			a.run = func(ctx context.Context, in invocation) (core.GitCommandResult, error) {
				if in.kind == "ref_exists" {
					result := core.GitCommandResult{CommandKind: in.kind, Started: true, ExitCode: &code}
					return result, &core.GitError{Kind: core.GitExecution, Stage: in.kind, Result: &result}
				}
				return original(ctx, in)
			}
			result, err := a.Discover(context.Background(), r.Root)
			switch code {
			case 1:
				assertKind(t, err, core.RefUnresolved)
			case 2:
				if err != nil || result.Current.Head.Kind != "UNBORN" {
					t.Fatalf("exit 2 should identify unborn HEAD: %+v %v", result.Current.Head, err)
				}
			case 129:
				assertKind(t, err, core.UnsupportedCapability)
			}
		})
	}
}

func TestHeadReferenceErrorClassification(t *testing.T) {
	t.Run("invalid_syntax", func(t *testing.T) {
		r := fixtures.NewRepo(t, fixtures.Options{})
		if err := os.WriteFile(filepath.Join(r.Root, ".git", "HEAD"), []byte("ref: refs/heads/bad..name\n"), 0600); err != nil {
			t.Fatal(err)
		}
		a, err := New(Options{ExecutablePath: r.Git, WorkingDirectory: r.Base, Environment: r.Env})
		if err != nil {
			t.Fatal(err)
		}
		_, err = a.Discover(context.Background(), r.Root)
		assertKind(t, err, core.OutputParse)
	})
	t.Run("verify_failure", func(t *testing.T) {
		r := fixtures.NewRepo(t, fixtures.Options{})
		a, err := New(Options{ExecutablePath: r.Git, WorkingDirectory: r.Base, Environment: r.Env})
		if err != nil {
			t.Fatal(err)
		}
		original := a.run
		a.run = func(ctx context.Context, in invocation) (core.GitCommandResult, error) {
			if in.kind == "head_ref" && strings.Contains(strings.Join(in.args, "\x00"), "\x00--verify\x00") {
				code := 1
				result := core.GitCommandResult{CommandKind: in.kind, Started: true, ExitCode: &code}
				return result, &core.GitError{Kind: core.GitExecution, Stage: in.kind, Result: &result}
			}
			return original(ctx, in)
		}
		_, err = a.Discover(context.Background(), r.Root)
		assertKind(t, err, core.RefUnresolved)
	})
}

func TestDiscoveryMarkerPermissionClassification(t *testing.T) {
	permission := os.ErrPermission
	_, err := findGitMarker(t.TempDir(), func(string) (os.FileInfo, error) {
		return nil, permission
	})
	if !errors.Is(err, permission) {
		t.Fatalf("marker permission error lost: %v", err)
	}
	assertKind(t, metadataError(err), core.PermissionDenied)
	missing, err := findGitMarker(t.TempDir(), func(string) (os.FileInfo, error) {
		return nil, os.ErrNotExist
	})
	if missing != "" || err != nil {
		t.Fatalf("missing markers should continue to filesystem root: %q %v", missing, err)
	}
	other := fmt.Errorf("injected filesystem failure")
	_, err = findGitMarker(t.TempDir(), func(string) (os.FileInfo, error) {
		return nil, other
	})
	if !errors.Is(err, other) {
		t.Fatalf("non-permission filesystem error was replaced: %v", err)
	}
}

func TestVisibleObservationChanges(t *testing.T) {
	for _, mode := range []string{"branch commit", "gitdir", "top", "common"} {
		t.Run(mode, func(t *testing.T) {
			r := fixtures.NewRepo(t, fixtures.Options{})
			a, err := New(Options{ExecutablePath: r.Git, WorkingDirectory: r.Base, Environment: r.Env})
			if err != nil {
				t.Fatal(err)
			}
			original := a.run
			verifiedRefs := 0
			a.run = func(ctx context.Context, in invocation) (core.GitCommandResult, error) {
				result, err := original(ctx, in)
				if err != nil {
					return result, err
				}
				if in.kind == "head_ref" && strings.Contains(strings.Join(in.args, "\x00"), "\x00--verify\x00") {
					verifiedRefs++
				}
				change := mode == "branch commit" && in.kind == "head_ref" && verifiedRefs == 2
				if change {
					result.Stdout = []byte(strings.Repeat("2", 40) + "\n")
				}
				if in.kind == "discover_paths" && mode != "branch commit" {
					lines := strings.Split(string(result.Stdout), "\n")
					if len(lines) != 4 || lines[3] != "" {
						t.Fatalf("three distinct final path values required: %q", result.Stdout)
					}
					index := map[string]int{"gitdir": 0, "top": 1, "common": 2}[mode]
					lines[index] = filepath.Join(r.Base, "different")
					result.Stdout = []byte(strings.Join(lines, "\n"))
				}
				return result, nil
			}
			previous := a.run
			a.run = func(ctx context.Context, in invocation) (core.GitCommandResult, error) {
				if in.kind == "head_object" && len(in.args) > 0 && in.args[len(in.args)-1] == strings.Repeat("2", 40) {
					code := 0
					return core.GitCommandResult{Started: true, ExitCode: &code, Stdout: []byte("commit\n")}, nil
				}
				return previous(ctx, in)
			}
			_, err = a.Discover(context.Background(), r.Root)
			assertKind(t, err, core.StateChanged)
		})
	}
}
func TestNoLazyFetchPreservesFailures(t *testing.T) {
	r := fixtures.NewRepo(t, fixtures.Options{})
	for _, kind := range []string{core.Timeout, core.Canceled, core.OutputLimit, core.GitUnavailable} {
		t.Run(kind, func(t *testing.T) {
			a, err := New(Options{ExecutablePath: r.Git, WorkingDirectory: r.Base, Environment: r.Env})
			if err != nil {
				t.Fatal(err)
			}
			original := a.run
			a.run = func(ctx context.Context, in invocation) (core.GitCommandResult, error) {
				if in.kind == "no_lazy_fetch" {
					return core.GitCommandResult{}, &core.GitError{Kind: kind, Stage: in.kind}
				}
				return original(ctx, in)
			}
			_, err = a.Discover(context.Background(), r.Root)
			assertKind(t, err, kind)
		})
	}
}
func TestPromisorMissingObjectDoesNotFetch(t *testing.T) {
	r := fixtures.NewRepo(t, fixtures.Options{})
	missing := strings.Repeat("3", 40)
	r.Run(t, "config", "remote.origin.url", filepath.Join(r.Base, "not-a-remote"))
	r.Run(t, "config", "remote.origin.promisor", "true")
	r.Run(t, "config", "remote.origin.partialclonefilter", "blob:none")
	if err := os.WriteFile(filepath.Join(r.Root, ".git", "HEAD"), []byte(missing+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	a, err := New(Options{ExecutablePath: r.Git, WorkingDirectory: r.Base, Environment: r.Env})
	if err != nil {
		t.Fatal(err)
	}
	trace := filepath.Join(r.Base, "process.trace")
	// Test-only observation: product environment policy strips GIT_TRACE*.
	a.env = append(a.env, "GIT_TRACE2_EVENT="+filepath.ToSlash(trace))
	_, err = a.Discover(context.Background(), r.Root)
	assertKind(t, err, core.ObjectUnavailable)
	traceData, err := os.ReadFile(trace)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(traceData), "\n") {
		if strings.Contains(line, "\"event\":\"child_start\"") {
			t.Fatalf("unexpected child process: %s", line)
		}
	}
	if _, err = os.Stat(filepath.Join(r.Root, ".git", "FETCH_HEAD")); !os.IsNotExist(err) {
		t.Fatal("fetch wrote repository metadata")
	}
	// Negative control in the same fixture: show that this missing promisor
	// object really would try a fetch without the suppression. This tests the
	// observer, rather than passing because the fixture never attempted fetch.
	controlEnv := make([]string, 0, len(a.env))
	for _, e := range a.env {
		if !strings.HasPrefix(e, "GIT_NO_LAZY_FETCH=") {
			controlEnv = append(controlEnv, e)
		}
	}
	_, _ = runProcess(context.Background(), invocation{executable: a.executable, directory: r.Root, kind: "fixture_lazy_fetch_control",
		args: []string{"--no-pager", "cat-file", "-t", missing}, env: controlEnv, timeout: a.commandTimeout, outputLimit: a.outputLimit})
	controlTrace, err := os.ReadFile(trace)
	if err != nil || !strings.Contains(string(controlTrace), "\"event\":\"child_start\"") {
		t.Fatal("lazy-fetch negative control did not trigger the observer", err)
	}
}
func TestConfiguredHelpersAreNotInvoked(t *testing.T) {
	r := fixtures.NewRepo(t, fixtures.Options{})
	sentinel := filepath.Join(r.Base, "helper-was-run")
	payload := "!echo triggered > '" + filepath.ToSlash(sentinel) + "'"
	for _, key := range []string{"core.pager", "core.editor", "credential.helper", "core.fsmonitor", "diff.external", "filter.poison.clean", "filter.poison.smudge", "alias.rev-parse"} {
		r.Run(t, "config", key, payload)
	}
	a, err := New(Options{ExecutablePath: r.Git, WorkingDirectory: r.Base, Environment: r.Env})
	if err != nil {
		t.Fatal(err)
	}
	trace := filepath.Join(r.Base, "helpers.trace")
	a.env = append(a.env, "GIT_TRACE2_EVENT="+filepath.ToSlash(trace))
	if _, err = a.Discover(context.Background(), r.Root); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(trace)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "\"event\":\"child_start\"") {
		t.Fatal("discovery started an external helper")
	}
	if _, err = os.Stat(sentinel); !os.IsNotExist(err) {
		t.Fatal("configured helper was invoked")
	}
	// Positive control validates the fixture's shell sentinel independently of
	// the discovery code; the product never exposes alias execution.
	r.Run(t, "config", "alias.fixture-sentinel", payload)
	r.Run(t, "fixture-sentinel")
	if _, err = os.Stat(sentinel); err != nil {
		t.Fatal("helper sentinel did not work", err)
	}
}
func TestMetadataLimitAndDirectoryIdentity(t *testing.T) {
	root := t.TempDir()
	f := filepath.Join(root, "metadata")
	if err := os.WriteFile(f, []byte("123456"), 0600); err != nil {
		t.Fatal(err)
	}
	_, err := readLimited(f, 5)
	assertKind(t, err, core.OutputLimit)
	one, two := directoryIdentity(root), directoryIdentity(root)
	if one.State != "AVAILABLE" || one != two || one.FileID == "" {
		t.Fatal("local identity unavailable", one, two)
	}
}
