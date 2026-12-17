package gitcli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/tests/fixtures"
)

func TestFinishFastForwardGitArgumentsAndPolicy(t *testing.T) {
	for _, format := range []string{"sha1", "sha256"} {
		t.Run(format, func(t *testing.T) {
			r := fixtures.NewRepo(t, fixtures.Options{ObjectFormat: format})
			source := r.AddLinkedWorktree(t, "source", "")
			r.Run(t, "-C", source, "commit", "--allow-empty", "-m", "source change")
			a := wmAdapter(t, r)
			d, err := a.Discover(t.Context(), r.Root)
			if err != nil {
				t.Fatal(err)
			}
			list, err := core.NewWorktreeManager(a).Inspect(t.Context(), r.Root, r.Root)
			if err != nil {
				t.Fatal(err)
			}
			w := list.Records[0]
			hooks := filepath.Join(r.Root, ".git", "hooks")
			r.AssertOwned(t, hooks)
			if err := os.MkdirAll(hooks, 0700); err != nil {
				t.Fatal(err)
			}
			hook := filepath.Join(hooks, "post-merge")
			if err := os.WriteFile(hook, []byte("#!/bin/sh\nexit 1\n"), 0700); err != nil {
				t.Fatal(err)
			}
			policy, err := a.InspectFinishPolicy(t.Context(), w)
			if err != nil || !slices.Contains(policy.Reasons, "TARGET_ACTIVE_HOOKS") {
				t.Fatalf("policy=%+v err=%v", policy, err)
			}
			if err := os.Rename(hook, hook+".sample"); err != nil {
				t.Fatal(err)
			}
			r.Run(t, "config", "branch.main.mergeOptions", "--squash")
			policy, err = a.InspectFinishPolicy(t.Context(), w)
			if err != nil || !slices.Contains(policy.Reasons, "TARGET_BRANCH_MERGE_OPTIONS") {
				t.Fatalf("branch config policy=%+v err=%v", policy, err)
			}
			r.Run(t, "config", "--unset", "branch.main.mergeOptions")
			r.Run(t, "config", "rerere.enabled", "true")
			r.Run(t, "config", "rerere.autoupdate", "true")
			cache := filepath.Join(r.Root, ".git", "rr-cache")
			r.AssertOwned(t, cache)
			if err := os.MkdirAll(cache, 0700); err != nil {
				t.Fatal(err)
			}
			sentinel := filepath.Join(cache, "sentinel")
			if err := os.WriteFile(sentinel, []byte("preserve"), 0600); err != nil {
				t.Fatal(err)
			}
			policy, err = a.InspectFinishPolicy(t.Context(), w)
			if err != nil || len(policy.Reasons) != 0 {
				t.Fatalf("policy=%+v err=%v", policy, err)
			}
			sourceOID := core.CommitID(r.OID(t, "refs/heads/source"))
			original := a.run
			missing := true
			calls := 0
			a.run = func(ctx context.Context, in invocation) (core.GitCommandResult, error) {
				res, err := original(ctx, in)
				if in.kind == "finish_merge_options" && missing {
					res.Stdout = []byte(strings.ReplaceAll(string(res.Stdout), "--[no-]overwrite-ignore", ""))
					res.Stderr = []byte(strings.ReplaceAll(string(res.Stderr), "--[no-]overwrite-ignore", ""))
				}
				if in.kind == "finish_merge" {
					calls++
					for _, token := range []string{"--ff-only", "--no-squash", "--no-stat", "--no-autostash", "--no-overwrite-ignore", "--no-rerere-autoupdate", "rerere.enabled=false", "rerere.autoupdate=false", "--git-dir=" + w.GitDir.Absolute, "--work-tree=" + w.Path.Absolute} {
						if !slices.Contains(in.args, token) {
							t.Errorf("missing argument %q", token)
						}
					}
					if !slices.Equal(in.args[len(in.args)-2:], []string{"--", string(sourceOID)}) || !fixtures.PathEqual(in.directory, r.Root) {
						t.Errorf("wrong merge invocation %v", in.args)
					}
				}
				return res, err
			}
			if res, err := a.FastForwardFinish(t.Context(), d.Repository, w, sourceOID, policy); finishWriteErrorKind(err) != core.UnsupportedCapability || res.Started || calls != 0 {
				t.Fatalf("missing capability result=%+v err=%v calls=%d", res, err, calls)
			}
			missing = false
			if res, err := a.FastForwardFinish(t.Context(), d.Repository, w, sourceOID, policy); err != nil || !res.Started || calls != 1 {
				t.Fatalf("merge result=%+v err=%v calls=%d", res, err, calls)
			}
			if r.OID(t, "HEAD") != string(sourceOID) || r.OID(t, "refs/heads/main") != string(sourceOID) ||
				r.OID(t, "refs/heads/source") != string(sourceOID) || strings.TrimSpace(string(r.Run(t, "status", "--porcelain"))) != "" {
				t.Fatal("unexpected Git state after FF")
			}
			if got, err := os.ReadFile(sentinel); err != nil || string(got) != "preserve" {
				t.Fatalf("rr-cache changed: %q %v", got, err)
			}
		})
	}
}

func TestFinishFastForwardRejectsTargetDriftDuringPolicyCheck(t *testing.T) {
	for _, kind := range []string{"branch", "commit"} {
		t.Run(kind, func(t *testing.T) {
			r := fixtures.NewRepo(t, fixtures.Options{})
			before := r.OID(t, "HEAD")
			sourcePath := r.AddLinkedWorktree(t, "source", "")
			r.Run(t, "-C", sourcePath, "commit", "--allow-empty", "-m", "source parent")
			parent := r.OID(t, "refs/heads/source")
			r.Run(t, "-C", sourcePath, "commit", "--allow-empty", "-m", "source tip")
			source := r.OID(t, "refs/heads/source")
			r.Run(t, "branch", "other", before)

			a := wmAdapter(t, r)
			list, err := core.NewWorktreeManager(a).Inspect(t.Context(), r.Root, r.Root)
			if err != nil {
				t.Fatal(err)
			}
			target := list.Records[0]
			policy, err := a.InspectFinishPolicy(t.Context(), target)
			if err != nil || len(policy.Reasons) != 0 {
				t.Fatalf("policy=%+v err=%v", policy, err)
			}

			original := a.run
			injected := false
			mergeCalls := 0
			wantRef, wantMain := "refs/heads/main", before
			if kind == "branch" {
				wantRef = "refs/heads/other"
			} else {
				wantMain = parent
			}
			a.run = func(ctx context.Context, in invocation) (core.GitCommandResult, error) {
				if in.kind == "finish_merge" {
					mergeCalls++
				}
				result, err := original(ctx, in)
				if err == nil && in.kind == "finish_policy" && slices.Contains(in.args, "hooks") && !injected {
					injected = true
					if kind == "branch" {
						r.Run(t, "switch", "other")
					} else {
						r.Run(t, "update-ref", "refs/heads/main", parent, before)
					}
				}
				return result, err
			}

			result, err := a.FastForwardFinish(t.Context(), list.Repository, target, core.CommitID(source), policy)
			if !injected || finishWriteErrorKind(err) != core.StateChanged || result.Started || mergeCalls != 0 {
				t.Errorf("injected=%t result=%+v err=%v mergeCalls=%d", injected, result, err, mergeCalls)
			}
			if got := strings.TrimSpace(string(r.Run(t, "symbolic-ref", "HEAD"))); got != wantRef {
				t.Errorf("HEAD branch=%q want=%q", got, wantRef)
			}
			for ref, want := range map[string]string{"refs/heads/main": wantMain, "refs/heads/other": before, "refs/heads/source": source} {
				if got := r.OID(t, ref); got != want {
					t.Errorf("%s moved to %s, want %s", ref, got, want)
				}
			}
		})
	}
}

func finishWriteErrorKind(err error) string {
	var ge *core.GitError
	if errors.As(err, &ge) {
		return ge.Kind
	}
	return ""
}
