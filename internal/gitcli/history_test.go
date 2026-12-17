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

func TestBranchHistoryLimitationsAndEvidence(t *testing.T) {
	for _, mode := range []string{"shallow", "replace", "grafts", "comments"} {
		t.Run(mode, func(t *testing.T) {
			r := fixtures.NewRepo(t, fixtures.Options{})
			base := r.OID(t, "HEAD")
			tip := r.CommitEmpty(t, "tip")
			a, repo, _ := branchScope(t, r)
			if err := os.MkdirAll(filepath.Join(repo.CommonGitDir.Absolute, "info"), 0700); err != nil {
				t.Fatal(err)
			}
			path := ""
			switch mode {
			case "shallow":
				path = filepath.Join(repo.CommonGitDir.Absolute, "shallow")
				if err := os.WriteFile(path, []byte(tip+"\n"), 0600); err != nil {
					t.Fatal(err)
				}
			case "replace":
				r.Run(t, "update-ref", "refs/replace/"+tip, base)
			case "grafts", "comments":
				path = filepath.Join(repo.CommonGitDir.Absolute, "info", "grafts")
				raw := "# comment\n"
				if mode == "grafts" {
					raw = tip + "\n"
				}
				if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
					t.Fatal(err)
				}
			}
			s, target := core.CommitID(tip), core.CommitID(base)
			h, err := a.InspectHistory(context.Background(), repo, s, target)
			if err != nil || !h.Checked || h.ObservationKey == "" || h.CommitClosure != "NOT_CHECKED" || h.Shallow != (mode == "shallow") || h.ReplaceRefsPresent != (mode == "replace") || h.GraftsPresent != (mode == "grafts") {
				t.Fatal(h, err)
			}
			counts, err := a.AheadBehind(context.Background(), repo, s, target)
			if err != nil || counts.Known == (mode != "comments") {
				t.Fatal("wrong limitation counts", counts, err)
			}
			if mode == "comments" {
				if err := os.WriteFile(path, []byte("# changed but still absent grafts\n"), 0600); err != nil {
					t.Fatal(err)
				}
				last, err := a.InspectHistory(context.Background(), repo, s, target)
				if err != nil || last.ObservationKey == h.ObservationKey || last.GraftsPresent {
					t.Fatal("content evidence lost", last, err)
				}
			}
		})
	}
}
func TestBranchHistoryChangesAndReadFailure(t *testing.T) {
	r := fixtures.NewRepo(t, fixtures.Options{})
	base := r.OID(t, "HEAD")
	tip := r.CommitEmpty(t, "tip")
	a, repo, _ := branchScope(t, r)
	if err := os.MkdirAll(filepath.Join(repo.CommonGitDir.Absolute, "info"), 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(repo.CommonGitDir.Absolute, "info", "grafts")
	if err := os.WriteFile(file, []byte("# before\n"), 0600); err != nil {
		t.Fatal(err)
	}
	original := a.run
	calls := 0
	a.run = func(ctx context.Context, in invocation) (core.GitCommandResult, error) {
		r, err := original(ctx, in)
		if in.kind == "replace_refs_read" {
			calls++
			if calls == 1 {
				if err := os.WriteFile(file, []byte("# after\n"), 0600); err != nil {
					t.Fatal(err)
				}
			}
		}
		return r, err
	}
	_, err := a.InspectHistory(context.Background(), repo, core.CommitID(tip), core.CommitID(base))
	assertKind(t, err, core.StateChanged)
	a.run = func(ctx context.Context, in invocation) (core.GitCommandResult, error) {
		if in.kind == "git_path_absolute" {
			r, e := original(ctx, in)
			if e == nil {
				r.Stdout = []byte(repo.CommonGitDir.Absolute + "\n")
			}
			return r, e
		}
		return original(ctx, in)
	}
	_, err = a.InspectHistory(context.Background(), repo, core.CommitID(tip), core.CommitID(base))
	if err == nil {
		t.Fatal("unreadable metadata became absence")
	}
}
func TestBranchCountsDoNotTrustCommitGraph(t *testing.T) {
	r := fixtures.NewRepo(t, fixtures.Options{})
	base := r.OID(t, "HEAD")
	r.CommitEmpty(t, "one")
	missing := r.CommitEmpty(t, "two")
	tip := r.CommitEmpty(t, "three")
	r.Run(t, "commit-graph", "write", "--reachable")
	a, repo, scope := branchScope(t, r)
	graph := filepath.Join(repo.CommonGitDir.Absolute, "objects", "info", "commit-graph")
	if _, err := os.Stat(graph); err != nil {
		t.Fatal("graph fixture absent", err)
	}
	object := filepath.Join(repo.CommonGitDir.Absolute, "objects", missing[:2], missing[2:])
	quarantine := filepath.Join(r.Base, "quarantined-parent")
	r.AssertOwned(t, object)
	r.AssertOwned(t, quarantine)
	if err := os.Rename(object, quarantine); err != nil {
		t.Fatal(err)
	}
	if _, err := a.ResolveCommit(context.Background(), repo, scope, core.RefInput{Kind: core.FullCommit, Value: tip}); err != nil {
		t.Fatal("endpoint required parent closure", err)
	}
	if _, err := a.InspectHistory(context.Background(), repo, core.CommitID(tip), core.CommitID(base)); err != nil {
		t.Fatal("restriction query required closure", err)
	}
	original := a.run
	seen := false
	a.run = func(ctx context.Context, in invocation) (core.GitCommandResult, error) {
		if in.kind == "rev_list_left_right_count" {
			seen = true
			joined := strings.Join(in.args, "\x00")
			if !strings.Contains(joined, "-c\x00core.commitGraph=false\x00rev-list\x00") {
				t.Fatal("count cache not disabled before subcommand", in.args)
			}
		}
		return original(ctx, in)
	}
	counts, err := a.AheadBehind(context.Background(), repo, core.CommitID(tip), core.CommitID(base))
	if err == nil || counts.Known || !seen {
		t.Fatal("missing parent was hidden by cache", counts, err, seen)
	}
}
func TestBranchCountsParsing(t *testing.T) {
	for _, raw := range []string{"", "0\t0", "0 0\n", "0\t0\r\n", "0\t0\n\n", "1\t2\t3\n", "-1\t0\n", "+1\t0\n", "18446744073709551616\t0\n", "\t0\n"} {
		_, err := parseCounts([]byte(raw))
		assertKind(t, err, core.OutputParse)
	}
	counts, err := parseCounts([]byte("18446744073709551615\t1\n"))
	if err != nil || !counts.Known || counts.Ahead != ^uint64(0) || counts.Behind != 1 {
		t.Fatal(counts, err)
	}
	for _, raw := range []string{"broken", "refs/replace/a\x00bad\x00\n", "refs/heads/a\x00" + strings.Repeat("1", 40) + "\x00\n"} {
		assertKind(t, validateReplaceRefs([]byte(raw), "sha1"), core.OutputParse)
	}
}
func TestBranchHistoryAndCountCommandFailures(t *testing.T) {
	r := fixtures.NewRepo(t, fixtures.Options{})
	base := r.OID(t, "HEAD")
	tip := r.CommitEmpty(t, "tip")
	_, repo, _ := branchScope(t, r)
	for _, stage := range []string{"shallow_detection", "git_path_absolute", "replace_refs_read", "rev_list_left_right_count"} {
		for _, kind := range []string{core.GitExecution, core.Timeout, core.Canceled, core.OutputLimit, core.PermissionDenied} {
			a := wmAdapter(t, r)
			original := a.run
			a.run = func(ctx context.Context, in invocation) (core.GitCommandResult, error) {
				if in.kind == stage {
					return commandFailure(kind, 129)
				}
				return original(ctx, in)
			}
			counts, err := a.AheadBehind(context.Background(), repo, core.CommitID(tip), core.CommitID(base))
			want := kind
			if kind == core.GitExecution {
				want = core.UnsupportedCapability
			}
			assertKind(t, err, want)
			if counts.Known {
				t.Fatal("failure returned counts")
			}
		}
		a := wmAdapter(t, r)
		original := a.run
		a.run = func(ctx context.Context, in invocation) (core.GitCommandResult, error) {
			if in.kind == stage {
				code := 0
				return core.GitCommandResult{Started: true, ExitCode: &code, Stdout: []byte("malformed\n")}, nil
			}
			return original(ctx, in)
		}
		_, err := a.AheadBehind(context.Background(), repo, core.CommitID(tip), core.CommitID(base))
		if stage == "git_path_absolute" {
			assertKind(t, err, core.UnsupportedCapability)
		} else {
			assertKind(t, err, core.OutputParse)
		}
	}
}

func TestBranchReplaceEnumerationCannotSilentlySkip(t *testing.T) {
	r := fixtures.NewRepo(t, fixtures.Options{})
	tip := r.OID(t, "HEAD")
	a, repo, _ := branchScope(t, r)
	original := a.run
	a.run = func(ctx context.Context, in invocation) (core.GitCommandResult, error) {
		result, err := original(ctx, in)
		if in.kind == "replace_refs_read" && err == nil {
			result.Stderr = []byte("diagnostic in any language")
		}
		return result, err
	}
	h, err := a.InspectHistory(context.Background(), repo, core.CommitID(tip), core.CommitID(tip))
	assertKind(t, err, core.GitExecution)
	if h.Checked {
		t.Fatal("incomplete listing published")
	}
	a.run = original
	dir := filepath.Join(repo.CommonGitDir.Absolute, "refs", "replace")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, tip), []byte("corrupt ref\n"), 0600); err != nil {
		t.Fatal(err)
	}
	h, err = a.InspectHistory(context.Background(), repo, core.CommitID(tip), core.CommitID(tip))
	if err == nil || h.Checked {
		t.Fatal("broken replace ref became absence", h, err)
	}
}

func TestBranchCountRechecksHistoryAndCapabilities(t *testing.T) {
	r := fixtures.NewRepo(t, fixtures.Options{})
	base := r.OID(t, "HEAD")
	tip := r.CommitEmpty(t, "tip")
	a, repo, _ := branchScope(t, r)
	original := a.run
	a.run = func(ctx context.Context, in invocation) (core.GitCommandResult, error) {
		if in.kind == "rev_list_left_right_count" {
			return commandFailure(core.GitExecution, 129)
		}
		return original(ctx, in)
	}
	_, err := a.AheadBehind(context.Background(), repo, core.CommitID(tip), core.CommitID(base))
	assertKind(t, err, core.UnsupportedCapability)
	caps, _ := a.Capabilities(context.Background())
	if caps.Features["rev_list_left_right_count"] != core.Unsupported {
		t.Fatal(caps)
	}
	a.run = original
	counts, err := a.AheadBehind(context.Background(), repo, core.CommitID(tip), core.CommitID(base))
	if err != nil || !counts.Known || counts.Ahead != 1 || counts.Behind != 0 {
		t.Fatal(counts, err)
	}
	caps, _ = a.Capabilities(context.Background())
	if caps.Features["rev_list_left_right_count"] != core.Supported {
		t.Fatal(caps)
	}
	if err := os.MkdirAll(filepath.Join(repo.CommonGitDir.Absolute, "info"), 0700); err != nil {
		t.Fatal(err)
	}
	a.run = func(ctx context.Context, in invocation) (core.GitCommandResult, error) {
		result, err := original(ctx, in)
		if in.kind == "rev_list_left_right_count" && err == nil {
			if e := os.WriteFile(filepath.Join(repo.CommonGitDir.Absolute, "info", "grafts"), []byte("# changed\n"), 0600); e != nil {
				t.Fatal(e)
			}
		}
		return result, err
	}
	counts, err = a.AheadBehind(context.Background(), repo, core.CommitID(tip), core.CommitID(base))
	assertKind(t, err, core.StateChanged)
	if counts.Known {
		t.Fatal("changed evidence returned count")
	}
}
