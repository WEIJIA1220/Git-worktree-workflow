package gitcli

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/tests/fixtures"
)

func TestMergePositivePathWithMissingSibling(t *testing.T) {
	for _, order := range []string{"missing first", "missing second"} {
		t.Run(order, func(t *testing.T) {
			r := fixtures.NewRepo(t, fixtures.Options{})
			source := r.OID(t, "HEAD")
			tree := r.OID(t, "HEAD^{tree}")
			good := r.CommitEmpty(t, "good parent")
			missing := r.CommitEmpty(t, "missing sibling")
			p1, p2 := missing, good
			if order == "missing second" {
				p1, p2 = good, missing
			}
			target := strings.TrimSuffix(string(r.Run(t, "-c", "commit.gpgsign=false", "commit-tree", tree, "-p", p1, "-p", p2, "-m", "merge parents")), "\n")
			r.Run(t, "branch", "target", target)
			r.Run(t, "switch", "--detach", source)
			a := wmAdapter(t, r)
			d, err := a.Discover(context.Background(), r.Root)
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(d.Repository.CommonGitDir.Absolute, "objects", missing[:2], missing[2:])
			r.AssertOwned(t, path)
			if err = os.Rename(path, filepath.Join(r.Base, "quarantined-sibling")); err != nil {
				t.Fatal(err)
			}
			result, err := core.NewMergeVerifier(core.NewBranchAnalyzer(core.NewWorktreeManager(a), a), a).Verify(context.Background(), r.Root, r.Root, core.RefInput{Kind: core.LocalBranch, Value: "target"})
			if err != nil || result.Status != core.Verified || result.CommitClosure != "NOT_CHECKED" {
				t.Fatal(result, err)
			}
		})
	}
}

func TestMergeShallowBoundaryExcludesReadableParents(t *testing.T) {
	r := fixtures.NewRepo(t, fixtures.Options{})
	source := r.OID(t, "HEAD")
	target := r.CommitEmpty(t, "boundary")
	r.Run(t, "branch", "target", target)
	r.Run(t, "switch", "--detach", source)
	a := wmAdapter(t, r)
	d, err := a.Discover(context.Background(), r.Root)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(d.Repository.CommonGitDir.Absolute, "shallow"), []byte(target+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	result, err := core.NewMergeVerifier(core.NewBranchAnalyzer(core.NewWorktreeManager(a), a), a).Verify(context.Background(), r.Root, r.Root, core.RefInput{Kind: core.LocalBranch, Value: "target"})
	if err != nil || result.Status != core.Inconclusive {
		t.Fatal(result, err)
	}
}

func rawPathCommit(parents []string, nonce int) (string, []byte) {
	body := "tree " + strings.Repeat("1", 40) + "\n"
	for _, p := range parents {
		body += "parent " + p + "\n"
	}
	body += fmt.Sprintf("author Fixture <f@example.invalid> 1 +0000\ncommitter Fixture <f@example.invalid> 1 +0000\n\nnode %d\n", nonce)
	sum := sha1.Sum(append([]byte(fmt.Sprintf("commit %d\x00", len(body))), []byte(body)...))
	id := hex.EncodeToString(sum[:])
	return id, []byte(fmt.Sprintf("%s commit %d\n%s\n", id, len(body), body))
}

func TestMergePathUniqueQueueAndCancellation(t *testing.T) {
	for _, mode := range []string{"diamond", "bounded", "canceled"} {
		t.Run(mode, func(t *testing.T) {
			objects := map[string][]byte{}
			root, raw := rawPathCommit(nil, 0)
			objects[root] = raw
			tip := root
			if mode == "diamond" {
				a, body := rawPathCommit([]string{root, root}, 1)
				objects[a] = body
				b, body := rawPathCommit([]string{root}, 2)
				objects[b] = body
				tip, body = rawPathCommit([]string{a, b}, 3)
				objects[tip] = body
			} else {
				count := 10002
				if mode == "canceled" {
					count = 8
				}
				for i := 1; i < count; i++ {
					id, body := rawPathCommit([]string{tip, tip, tip, tip}, i)
					objects[id] = body
					tip = id
				}
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			seen := map[string]bool{}
			batches := 0
			common := t.TempDir()
			a := &Adapter{outputLimit: DefaultOutputLimit, features: make(map[string]core.CapabilityState)}
			a.run = func(_ context.Context, in invocation) (core.GitCommandResult, error) {
				code := 0
				result := core.GitCommandResult{Started: true, ExitCode: &code}
				if in.kind == "git_path_absolute" {
					result.Stdout = []byte(filepath.Join(common, "shallow") + "\n")
					return result, nil
				}
				if in.kind != "ancestor_batch" {
					t.Fatal(in.kind)
				}
				batches++
				for _, id := range strings.Split(strings.TrimSuffix(string(in.input), "\n"), "\n") {
					if seen[id] {
						t.Fatal("OID was queued twice", id)
					}
					seen[id] = true
					body, ok := objects[id]
					if !ok {
						t.Fatal("unexpected node", id)
					}
					result.Stdout = append(result.Stdout, body...)
				}
				if mode == "canceled" && batches == 2 {
					cancel()
				}
				return result, nil
			}
			yes, err := a.positiveCommitPath(ctx, common, "sha1", core.CommitID(strings.Repeat("3", 40)), core.CommitID(tip))
			if yes {
				t.Fatal("invented ancestry")
			}
			switch mode {
			case "diamond":
				if err != nil || len(seen) != 4 {
					t.Fatal(len(seen), err)
				}
			case "bounded":
				assertKind(t, err, core.OutputLimit)
				if len(seen) > 10000 {
					t.Fatal(len(seen))
				}
			case "canceled":
				assertKind(t, err, core.Canceled)
				if batches != 2 {
					t.Fatal(batches)
				}
			}
		})
	}
}
