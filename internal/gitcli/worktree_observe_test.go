package gitcli

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/tests/fixtures"
)

func TestWorktreeListTenTreesUsesBoundedGitQueries(t *testing.T) {
	r := fixtures.NewRepo(t, fixtures.Options{})
	for i := 0; i < 1000; i++ {
		if err := os.WriteFile(filepath.Join(r.Root, fmt.Sprintf("file-%04d.txt", i)), []byte("fixture\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	r.Run(t, "add", ".")
	r.Run(t, "-c", "commit.gpgsign=false", "commit", "-m", "scale fixture")
	for i := 1; i < 10; i++ {
		r.AddLinkedWorktree(t, fmt.Sprintf("feature-%d", i), fmt.Sprintf("linked-%d", i))
	}
	a := wmAdapter(t, r)
	counts := make(map[string]int)
	original := a.run
	a.run = func(ctx context.Context, in invocation) (core.GitCommandResult, error) {
		counts[in.kind]++
		return original(ctx, in)
	}
	start := time.Now()
	list, err := core.NewWorktreeManager(a).List(context.Background(), r.Root)
	t.Logf("10 trees / 1,000 tracked files each: %v; command counts: %v", time.Since(start), counts)
	if err != nil || len(list.Records) != 10 {
		t.Fatal("ordinary scale list failed", list, err)
	}
	// These are behavioral bounds, not a machine-dependent 3-second assertion.
	if counts["version"] != 1 || counts["worktree_porcelain_z"] != 2 || counts["head_object"] != 2 || counts["absolute_git_dir"] != 1 || counts["discover_paths"] != 1 {
		t.Fatal("list repeated full discovery per entry", counts)
	}
	for _, record := range list.Records {
		if record.MetadataState != "PARTIAL" || record.Registration != core.RegistrationRegistered || record.IsMain == nil || record.IsLinked == nil || len(record.Diagnostics) != 0 {
			t.Fatal("light observation claimed full inspection or lost association", record)
		}
	}
}

func TestWorktreeObservationDetectsLocalChanges(t *testing.T) {
	for _, change := range []string{"head", "git_entry", "backlink", "commondir", "root", "gitdir"} {
		t.Run(change, func(t *testing.T) {
			r := fixtures.NewRepo(t, fixtures.Options{})
			linked := r.AddLinkedWorktree(t, "feature", "linked")
			a := wmAdapter(t, r)
			d, err := a.Discover(context.Background(), r.Root)
			if err != nil {
				t.Fatal(err)
			}
			records, err := a.ListWorktrees(context.Background(), d.Repository)
			if err != nil {
				t.Fatal(err)
			}
			calls := 0
			observe := func(ctx context.Context, repo core.RepositoryIdentity, current, record core.WorktreeRecord) (worktreeObservation, error) {
				o, err := a.observeWorktree(ctx, repo, current, record)
				calls++
				if calls == len(records) && err == nil {
					var path, value string
					switch change {
					case "head":
						path, value = filepath.Join(o.Record.GitDir.Absolute, "HEAD"), "ref: refs/heads/other\n"
					case "git_entry":
						path, value = filepath.Join(linked, ".git"), "gitdir: missing\n"
					case "backlink":
						path, value = filepath.Join(o.Record.GitDir.Absolute, "gitdir"), filepath.Join(r.Root, ".git")+"\n"
					case "commondir":
						path, value = filepath.Join(o.Record.GitDir.Absolute, "commondir"), "missing\n"
					case "root", "gitdir":
						path = linked
						if change == "gitdir" {
							path = o.Record.GitDir.Absolute
						}
						r.AssertOwned(t, path)
						if err := os.Rename(path, path+"-saved"); err != nil {
							t.Fatal(err)
						}
						if err := os.Mkdir(path, 0700); err != nil {
							t.Fatal(err)
						}
					}
					if value != "" {
						r.AssertOwned(t, path)
						if err := os.WriteFile(path, []byte(value), 0600); err != nil {
							t.Fatal(err)
						}
					}
				}
				return o, err
			}
			_, err = observeWorktrees(context.Background(), d.Repository, d.Current, records, observe)
			assertKind(t, err, core.StateChanged)
		})
	}
}

func TestInspectStillVerifiesCommitObjects(t *testing.T) {
	r := fixtures.NewRepo(t, fixtures.Options{})
	linked := r.AddLinkedWorktree(t, "feature", "linked")
	a := wmAdapter(t, r)
	m := core.NewWorktreeManager(a)
	// Point only the linked branch at a syntactically valid, absent object.
	ref := filepath.Join(r.Root, ".git", "refs", "heads", "feature")
	r.AssertOwned(t, ref)
	if err := os.WriteFile(ref, []byte("1111111111111111111111111111111111111111\n"), 0600); err != nil {
		t.Fatal(err)
	}
	list, err := m.List(context.Background(), r.Root)
	if err != nil || len(list.Records) != 2 || list.Records[1].MetadataState != "PARTIAL" {
		t.Fatal("list could not retain an unavailable object", list, err)
	}
	_, err = m.Inspect(context.Background(), r.Root, linked)
	assertKind(t, err, core.ObjectUnavailable)
}

func TestWorktreeUnbornChangesAfterDiscovery(t *testing.T) {
	for _, change := range []string{"commit", "branch"} {
		t.Run(change, func(t *testing.T) {
			r := fixtures.NewRepo(t, fixtures.Options{NoInitialCommit: true})
			a := wmAdapter(t, r)
			original := a.run
			changed := false
			a.run = func(ctx context.Context, in invocation) (core.GitCommandResult, error) {
				if in.kind == "worktree_porcelain_z" && !changed {
					changed = true
					if change == "commit" {
						r.Run(t, "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", "first commit after discovery")
					} else {
						r.Run(t, "symbolic-ref", "HEAD", "refs/heads/other")
					}
				}
				return original(ctx, in)
			}
			_, err := core.NewWorktreeManager(a).List(context.Background(), r.Root)
			assertKind(t, err, core.StateChanged)
		})
	}
}
