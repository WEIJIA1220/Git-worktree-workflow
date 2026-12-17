package gitcli

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/tests/fixtures"
)

func finishFork(t *testing.T, conflict bool) (*fixtures.Repo, *Adapter, core.RepositoryIdentity, core.WorktreeRecord, core.CommitID, core.CommitID) {
	t.Helper()
	r := fixtures.NewRepo(t, fixtures.Options{})
	r.Run(t, "config", "user.name", "Guardian fixture")
	r.Run(t, "config", "user.email", "guardian@example.test")
	path := r.AddLinkedWorktree(t, "source", "")
	if conflict {
		r.Run(t, "-C", path, "commit", "--allow-empty", "-m", "source")
		finishFixtureFile(t, r, path, "shared.txt", "source\n")
		finishFixtureFile(t, r, r.Root, "shared.txt", "target\n")
	} else {
		finishFixtureFile(t, r, path, "source.txt", "source\n")
		finishFixtureFile(t, r, r.Root, "target.txt", "target\n")
	}
	a := wmAdapter(t, r)
	d, err := a.Discover(t.Context(), r.Root)
	if err != nil {
		t.Fatal(err)
	}
	source := core.CommitID(r.OID(t, "refs/heads/source"))
	bases, err := a.FinishMergeBases(t.Context(), d.Repository, source, d.Current.Head.Commit)
	if err != nil || len(bases) != 1 {
		t.Fatalf("bases=%v err=%v", bases, err)
	}
	list, err := core.NewWorktreeManager(a).Inspect(t.Context(), r.Root, r.Root)
	if err != nil {
		t.Fatal(err)
	}
	return r, a, d.Repository, list.Records[0], source, bases[0]
}

func finishFixtureFile(t *testing.T, r *fixtures.Repo, root, name, content string) {
	t.Helper()
	path := filepath.Join(root, name)
	r.AssertOwned(t, path)
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	r.Run(t, "-C", root, "add", "--", name)
	r.Run(t, "-C", root, "commit", "-m", "write "+name)
}

func TestFinishCommitWritesAndObservesActualMerge(t *testing.T) {
	for _, scenario := range []struct {
		name, ff string
		conflict bool
	}{
		{name: "default"},
		{name: "ff-false", ff: "false"},
		{name: "ff-true", ff: "true"},
		{name: "conflict", ff: "false", conflict: true},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			r, a, repo, w, source, base := finishFork(t, scenario.conflict)
			if scenario.ff != "" {
				r.Run(t, "config", "merge.ff", scenario.ff)
			}
			r.Run(t, "config", "merge.autoStash", "true")
			r.Run(t, "config", "rerere.enabled", "true")
			r.Run(t, "config", "rerere.autoupdate", "true")
			before, err := a.InspectFinishMergeState(t.Context(), repo, w)
			if err != nil || before.GitDirIdentity.State != "AVAILABLE" || before.MergeHead != "" || before.Unmerged || before.Active {
				t.Fatalf("before=%+v err=%v", before, err)
			}
			policy, err := a.InspectFinishCommitPolicy(t.Context(), repo, w, source, base)
			if err != nil || len(policy.Reasons) > 0 || policy.Evidence == "" {
				t.Fatalf("policy=%+v err=%v", policy, err)
			}
			run := a.run
			a.run = func(ctx context.Context, in invocation) (core.GitCommandResult, error) {
				if in.kind == "finish_merge_commit" {
					tokens := []string{"ort", "--no-ff", "--commit", "--no-gpg-sign", "--no-verify-signatures", "--cleanup=verbatim",
						"merge.renormalize=false", "merge.autoStash=false", "--no-autostash", "rerere.enabled=false",
						"rerere.autoupdate=false", "--no-rerere-autoupdate", "user.useConfigOnly=true", "GIT_ALLOW_PROTOCOL="}
					for _, token := range tokens {
						if !slices.Contains(in.args, token) && !slices.Contains(in.env, token) {
							t.Errorf("missing protected merge token %q", token)
						}
					}
					if !slices.Equal(in.args[len(in.args)-4:], []string{"-m", "Merge " + string(source), "--", string(source)}) {
						t.Errorf("unexpected merge suffix %q", in.args[len(in.args)-4:])
					}
				}
				return run(ctx, in)
			}
			result, mergeErr := a.MergeCommitFinish(t.Context(), repo, w, source, policy)
			state, err := a.InspectFinishMergeState(t.Context(), repo, w)
			if err != nil {
				t.Fatal(err)
			}
			head := core.CommitID(r.OID(t, "HEAD"))
			if scenario.conflict {
				if !completedExit(mergeErr, result, 1) || head != w.Head.Commit || state.MergeHead != source || !state.Unmerged {
					t.Fatalf("exit=%v mergeErr=%v head=%v state=%+v", result.ExitCode, mergeErr, head, state)
				}

				// Populate a real rerere resolution for these same endpoints.
				// The next guarded merge must preserve the ordinary conflict.
				r.Run(t, "rerere")
				path := filepath.Join(r.Root, "shared.txt")
				r.AssertOwned(t, path)
				if err := os.WriteFile(path, []byte("manual resolution\n"), 0600); err != nil {
					t.Fatal(err)
				}
				r.Run(t, "rerere")
				matches, err := filepath.Glob(filepath.Join(w.GitDir.Absolute, "rr-cache", "*", "postimage"))
				if err != nil || len(matches) != 1 {
					t.Fatalf("rerere fixture was not populated: matches=%v err=%v", matches, err)
				}
				r.Run(t, "merge", "--abort")
				cache := matches[0]
				old, err := os.ReadFile(cache)
				if err != nil {
					t.Fatal(err)
				}
				retry, retryErr := a.MergeCommitFinish(t.Context(), repo, w, source, policy)
				state, err = a.InspectFinishMergeState(t.Context(), repo, w)
				if err != nil || !completedExit(retryErr, retry, 1) || state.MergeHead != source || !state.Unmerged || !state.Active {
					t.Fatalf("rerere bypassed conflict: mergeErr=%v state=%+v err=%v", retryErr, state, err)
				}
				got, err := os.ReadFile(cache)
				if err != nil || string(got) != string(old) {
					t.Fatalf("rr-cache changed: got=%q err=%v", got, err)
				}
				for _, marker := range []string{"MERGE_RR", "MERGE_AUTOSTASH"} {
					if _, err := os.Stat(filepath.Join(w.GitDir.Absolute, marker)); !os.IsNotExist(err) {
						t.Fatalf("unexpected %s evidence: %v", marker, err)
					}
				}
				return
			}
			if mergeErr != nil || !result.Started || state.GitDirIdentity != before.GitDirIdentity || state.MergeHead != "" || state.Unmerged || state.Active {
				t.Fatalf("exit=%v mergeErr=%v state=%+v", result.ExitCode, mergeErr, state)
			}
			parents, err := a.ReadFinishCommitParents(t.Context(), repo, head)
			if err != nil || !slices.Equal(parents, []core.CommitID{w.Head.Commit, source}) {
				t.Fatalf("parents=%v err=%v", parents, err)
			}
			if got := strings.TrimSpace(string(r.Run(t, "log", "-1", "--format=%B"))); got != "Merge "+string(source) {
				t.Fatalf("unexpected commit message %q", got)
			}
			identities := strings.Split(strings.TrimSuffix(string(r.Run(t, "log", "-1", "--format=%an%x00%ae%x00%cn%x00%ce", string(head))), "\n"), "\x00")
			wantIdentities := []string{"Guardian fixture", "guardian@example.test", "Guardian fixture", "guardian@example.test"}
			if !slices.Equal(identities, wantIdentities) {
				t.Fatalf("author name/email and committer name/email = %q, want %q", identities, wantIdentities)
			}
		})
	}
}

func TestFinishCommitPolicyRefusesConfigurationAndAttributes(t *testing.T) {
	r, a, repo, w, source, base := finishFork(t, false)
	for _, test := range []struct{ key, value, reason string }{
		{"merge.ff", "true", ""},
		{"merge.ff", "only", "TARGET_MERGE_CONFIGURATION"},
		{"merge.ff", "nonboolean", "ERROR"},
		{"branch.main.mergeOptions", "--squash", "TARGET_BRANCH_MERGE_OPTIONS"},
		{"branch.main.mergeOptions", "", "TARGET_BRANCH_MERGE_OPTIONS"},
		{"merge.default", "arbitrary", "TARGET_MERGE_DRIVER_OR_FILTER"},
		{"merge.custom.driver", "unused", "TARGET_MERGE_DRIVER_OR_FILTER"},
		{"merge.renormalize", "true", "TARGET_MERGE_CONFIGURATION"},
		{"submodule.recurse", "true", "TARGET_MERGE_CONFIGURATION"},
		{"commit.gpgSign", "true", "TARGET_MERGE_CONFIGURATION"},
		{"merge.verifySignatures", "true", "TARGET_MERGE_CONFIGURATION"},
		{"user.name", "", "TARGET_COMMIT_IDENTITY"},
		{"author.name", "Mismatch", "TARGET_COMMIT_IDENTITY"},
	} {
		t.Run(test.key+"="+test.value, func(t *testing.T) {
			if test.key == "user.name" {
				old := strings.TrimSuffix(string(r.Run(t, "config", "user.name")), "\n")
				t.Cleanup(func() { r.Run(t, "config", "user.name", old) })
			} else {
				t.Cleanup(func() { r.Run(t, "config", "--unset", test.key) })
			}
			r.Run(t, "config", test.key, test.value)
			policy, err := a.InspectFinishCommitPolicy(t.Context(), repo, w, source, base)
			switch {
			case test.reason == "ERROR":
				if err == nil {
					t.Fatal("unparseable configuration was accepted")
				}
			case err != nil:
				t.Fatal(err)
			case test.reason == "":
				if len(policy.Reasons) != 0 || policy.Evidence == "" {
					t.Fatalf("unexpected policy=%+v", policy)
				}
			case !slices.Contains(policy.Reasons, test.reason):
				t.Fatalf("policy=%+v, want reason %q", policy, test.reason)
			}
		})
	}
	info := filepath.Join(w.GitDir.Absolute, "info", "attributes")
	r.AssertOwned(t, info)
	if err := os.MkdirAll(filepath.Dir(info), 0700); err != nil {
		t.Fatal(err)
	}
	for _, attribute := range []string{"merge", "-merge", "binary", "merge=union", "merge=unspecified"} {
		t.Run(attribute, func(t *testing.T) {
			if err := os.WriteFile(info, []byte("source.txt "+attribute+"\n"), 0600); err != nil {
				t.Fatal(err)
			}
			policy, err := a.InspectFinishCommitPolicy(t.Context(), repo, w, source, base)
			if err != nil || !slices.Contains(policy.Reasons, "TARGET_MERGE_ATTRIBUTE") {
				t.Fatalf("policy=%+v err=%v", policy, err)
			}
		})
	}
}

func TestFinishCommitRefusesAllHooksAndIgnoresInjectedIdentity(t *testing.T) {
	r, _, repo, w, source, base := finishFork(t, false)
	env := append(append([]string(nil), r.Env...), "EMAIL=wrong@example.test", "GIT_CONFIG_COUNT=1",
		"GIT_CONFIG_KEY_0=user.name", "GIT_CONFIG_VALUE_0=Untrusted")
	a, err := New(Options{ExecutablePath: r.Git, WorkingDirectory: r.Root, Environment: env})
	if err != nil {
		t.Fatal(err)
	}
	seenIdentity := false
	run := a.run
	a.run = func(ctx context.Context, in invocation) (core.GitCommandResult, error) {
		if slices.Contains(in.args, "var") || in.kind == "finish_merge_commit" {
			seenIdentity = true
			for _, e := range in.env {
				key, _, _ := strings.Cut(e, "=")
				if strings.HasPrefix(key, "GIT_AUTHOR_") || strings.HasPrefix(key, "GIT_COMMITTER_") ||
					strings.EqualFold(key, "EMAIL") || key == "GIT_CONFIG_COUNT" || key == "GIT_CONFIG_KEY_0" || key == "GIT_CONFIG_VALUE_0" {
					t.Error("injected identity or configuration reached Git")
				}
			}
		}
		return run(ctx, in)
	}
	policy, err := a.InspectFinishCommitPolicy(t.Context(), repo, w, source, base)
	if err != nil || len(policy.Reasons) != 0 || !seenIdentity {
		t.Fatalf("policy=%+v err=%v", policy, err)
	}
	hooks := filepath.Join(w.GitDir.Absolute, "hooks")
	r.AssertOwned(t, hooks)
	if err := os.MkdirAll(hooks, 0700); err != nil {
		t.Fatal(err)
	}
	sentinel := filepath.Join(r.Root, "hook-ran")
	for _, name := range []string{"pre-merge-commit", "prepare-commit-msg", "commit-msg", "post-merge", "reference-transaction"} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(hooks, name)
			if err := os.WriteFile(path, []byte("#!/bin/sh\nprintf 'ran' > hook-ran\n"), 0700); err != nil {
				t.Fatal(err)
			}
			defer func() {
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
			}()
			checked, err := a.InspectFinishCommitPolicy(t.Context(), repo, w, source, base)
			if err != nil || !slices.Contains(checked.Reasons, "TARGET_ACTIVE_HOOKS") {
				t.Fatalf("policy=%+v err=%v", checked, err)
			}
			result, err := a.MergeCommitFinish(t.Context(), repo, w, source, policy)
			if finishWriteErrorKind(err) != core.StateChanged || result.Started {
				t.Fatalf("changed hook was not refused: result=%+v err=%v", result, err)
			}
			if _, err := os.Stat(sentinel); !os.IsNotExist(err) {
				t.Fatalf("unexpected hook side effect: %v", err)
			}
		})
	}
}

func TestFinishCommitAttributesCoverBaseOnlyPaths(t *testing.T) {
	r := fixtures.NewRepo(t, fixtures.Options{})
	r.Run(t, "config", "user.name", "Guardian fixture")
	r.Run(t, "config", "user.email", "guardian@example.test")
	finishFixtureFile(t, r, r.Root, "base.txt", "only in the base\n")
	finishFixtureFile(t, r, r.Root, ".gitattributes", "base.txt merge=union\n")
	base := core.CommitID(r.OID(t, "HEAD"))
	path := r.AddLinkedWorktree(t, "source", "")
	for _, branch := range []string{r.Root, path} {
		r.Run(t, "-C", branch, "rm", "--", "base.txt", ".gitattributes")
		r.Run(t, "-C", branch, "commit", "-m", "remove shared files")
	}
	finishFixtureFile(t, r, r.Root, "target.txt", "target\n")
	finishFixtureFile(t, r, path, "source.txt", "source\n")
	a := wmAdapter(t, r)
	view, err := core.NewWorktreeManager(a).Inspect(t.Context(), r.Root, r.Root)
	if err != nil {
		t.Fatal(err)
	}
	source := core.CommitID(r.OID(t, "refs/heads/source"))
	policy, err := a.InspectFinishCommitPolicy(t.Context(), view.Repository, view.Records[0], source, base)
	if err != nil || !slices.Contains(policy.Reasons, "TARGET_MERGE_ATTRIBUTE") {
		t.Fatalf("base-only attribute not rejected: policy=%+v err=%v", policy, err)
	}
}
