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

func TestMergeFinalEvidenceChanges(t *testing.T) {
	for _, mode := range []string{"target", "source", "history", "registration"} {
		t.Run(mode, func(t *testing.T) {
			r := fixtures.NewRepo(t, fixtures.Options{})
			base := r.OID(t, "HEAD")
			r.CommitEmpty(t, "tip")
			r.Run(t, "branch", "target", "HEAD")
			r.Run(t, "switch", "--detach", base)
			a := wmAdapter(t, r)
			d, err := a.Discover(context.Background(), r.Root)
			if err != nil {
				t.Fatal(err)
			}
			original := a.run
			changed := false
			a.run = func(ctx context.Context, in invocation) (core.GitCommandResult, error) {
				result, err := original(ctx, in)
				if (in.kind == "ancestry_query" || in.kind == "ancestor_batch") && !changed && err == nil {
					changed = true
					switch mode {
					case "target":
						r.Run(t, "update-ref", "refs/heads/target", base)
					case "source":
						r.Run(t, "update-ref", "--no-deref", "HEAD", r.OID(t, "target"))
					case "history":
						if err := os.MkdirAll(filepath.Join(d.Repository.CommonGitDir.Absolute, "info"), 0700); err != nil {
							t.Fatal(err)
						}
						if err := os.WriteFile(filepath.Join(d.Repository.CommonGitDir.Absolute, "info", "grafts"), []byte("# concurrent metadata\n"), 0600); err != nil {
							t.Fatal(err)
						}
					case "registration":
						r.AddLinkedWorktree(t, "neighbor", "new neighbor")
					}
				}
				return result, err
			}
			result, err := core.NewMergeVerifier(core.NewBranchAnalyzer(core.NewWorktreeManager(a), a), a).Verify(context.Background(), r.Root, r.Root, core.RefInput{Kind: core.LocalBranch, Value: "target"})
			assertKind(t, err, core.StateChanged)
			if !changed || result.Status != "" {
				t.Fatal(result, changed)
			}
		})
	}
}

func TestMergeClosureBatchAndScope(t *testing.T) {
	for _, format := range []string{"sha1", "sha256"} {
		t.Run(format, func(t *testing.T) {
			r := fixtures.NewRepo(t, fixtures.Options{ObjectFormat: format})
			base := r.OID(t, "HEAD")
			tip := r.CommitEmpty(t, "tip")
			a := wmAdapter(t, r)
			d, err := a.Discover(context.Background(), r.Root)
			if err != nil {
				t.Fatal(err)
			}
			original := a.run
			batchCalls := 0
			a.run = func(ctx context.Context, in invocation) (core.GitCommandResult, error) {
				if in.kind == "commit_batch" {
					batchCalls++
					argv := strings.Join(in.args, " ")
					if !strings.Contains(argv, "--no-lazy-fetch --no-replace-objects") || !strings.Contains(argv, "-c core.commitGraph=false") || !strings.HasSuffix(argv, "cat-file --batch") {
						t.Fatal(in.args)
					}
					for _, id := range strings.Split(strings.TrimSuffix(string(in.input), "\n"), "\n") {
						if _, err := parseOID(id, format); err != nil {
							t.Fatal("non-OID batch input")
						}
					}
				}
				return original(ctx, in)
			}
			if err = a.CheckCommitClosure(context.Background(), d.Repository, core.CommitID(tip), core.CommitID(base)); err != nil {
				t.Fatal(err)
			}
			if batchCalls != 1 {
				t.Fatal(batchCalls)
			}
			for _, mode := range []string{"missing", "corrupt", "truncated", "timeout", "overflow", "history"} {
				t.Run(mode, func(t *testing.T) {
					a.run = func(ctx context.Context, in invocation) (core.GitCommandResult, error) {
						result, err := original(ctx, in)
						if in.kind != "commit_batch" || err != nil {
							return result, err
						}
						switch mode {
						case "missing":
							id, _, _ := strings.Cut(string(in.input), "\n")
							result.Stdout = []byte(id + " missing\n")
						case "corrupt":
							result.Stdout = append([]byte(nil), result.Stdout...)
							pos := strings.IndexByte(string(result.Stdout), '\n')
							result.Stdout[pos+1] = 'X'
						case "truncated":
							result.Stdout = result.Stdout[:len(result.Stdout)-1]
						case "timeout":
							return result, &core.GitError{Kind: core.Timeout, Stage: in.kind}
						case "overflow":
							return result, &core.GitError{Kind: core.OutputLimit, Stage: in.kind}
						case "history":
							if err := os.WriteFile(filepath.Join(d.Repository.CommonGitDir.Absolute, "shallow"), []byte(tip+"\n"), 0600); err != nil {
								t.Fatal(err)
							}
						}
						return result, nil
					}
					err := a.CheckCommitClosure(context.Background(), d.Repository, core.CommitID(tip), core.CommitID(base))
					want := map[string]string{"missing": core.ObjectUnavailable, "corrupt": core.ObjectUnavailable, "truncated": core.OutputParse, "timeout": core.Timeout, "overflow": core.OutputLimit, "history": core.StateChanged}[mode]
					assertKind(t, err, want)
				})
			}
		})
	}
}

func TestMergeGraphParsingRejectsIncompleteEvidence(t *testing.T) {
	a, b := strings.Repeat("1", 40), strings.Repeat("2", 40)
	for _, raw := range []string{"", a + "\n", a + " " + b + "\n", a + "\n" + a + "\n" + b + "\n", a + "\n" + b + "\n" + strings.Repeat("3", 40) + "\n", a + " " + b + "\n" + b} {
		if _, err := parseCommitGraph([]byte(raw), "sha1", core.CommitID(a), core.CommitID(b)); err == nil {
			t.Fatalf("accepted %q", raw)
		}
	}
}
