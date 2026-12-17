package gitcli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/tests/fixtures"
)

func TestOrdinaryAddReusesAndRebuildsBranch(t *testing.T) {
	for _, rebuild := range []bool{false, true} {
		t.Run(map[bool]string{false: "reuse", true: "rebuild"}[rebuild], func(t *testing.T) {
			r := fixtures.NewRepo(t, fixtures.Options{})
			body := []byte("binary\x00original\r\n")
			r.Run(t, "config", "core.autocrlf", "false")
			if err := os.WriteFile(filepath.Join(r.Root, "file"), body, 0600); err != nil {
				t.Fatal(err)
			}
			r.Run(t, "add", "file")
			r.CommitEmpty(t, "file baseline")
			if !rebuild {
				r.Run(t, "branch", "source", "HEAD")
			}
			a := wmAdapter(t, r)
			d, err := a.Discover(context.Background(), r.Root)
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(r.Base, "restored 空间")
			if err = a.AddWorktree(context.Background(), d.Repository, path, "refs/heads/source", d.Current.Head.Commit, rebuild); err != nil {
				var ge *core.GitError
				if errors.As(err, &ge) && ge.Result != nil {
					t.Fatalf("%v: %s", err, ge.Result.Stderr)
				}
				t.Fatal(err)
			}
			actual, err := os.ReadFile(filepath.Join(path, "file"))
			if err != nil || !bytes.Equal(actual, body) {
				t.Fatal("recreated bytes differ", err)
			}
			if r.OID(t, "source") != string(d.Current.Head.Commit) {
				t.Fatal("wrong branch commit")
			}
			if got := strings.TrimSpace(string(r.Run(t, "-C", path, "symbolic-ref", "HEAD"))); got != "refs/heads/source" {
				t.Fatal("wrong branch association", got)
			}
			if err = a.AddWorktree(context.Background(), d.Repository, path, "refs/heads/source", d.Current.Head.Commit, false); err == nil {
				t.Fatal("occupied path accepted")
			}
		})
	}
}

func TestAddRejectsConcurrentBranchAndPathChanges(t *testing.T) {
	r := fixtures.NewRepo(t, fixtures.Options{})
	a := wmAdapter(t, r)
	d, err := a.Discover(context.Background(), r.Root)
	if err != nil {
		t.Fatal(err)
	}
	r.Run(t, "branch", "source", "HEAD")
	path := filepath.Join(r.Base, "occupied")
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	if err = a.AddWorktree(context.Background(), d.Repository, path, "refs/heads/source", d.Current.Head.Commit, false); err == nil {
		t.Fatal("even empty path must be refused")
	}
	missing := filepath.Join(r.Base, "missing")
	if err = a.AddWorktree(context.Background(), d.Repository, missing, "refs/heads/source", d.Current.Head.Commit, true); err == nil {
		t.Fatal("rebuild overwrote existing branch")
	}
	if err = a.AddWorktree(context.Background(), d.Repository, missing, "refs/heads/absent", d.Current.Head.Commit, false); err == nil {
		t.Fatal("reuse invented branch")
	}
	if _, err = os.Stat(missing); !os.IsNotExist(err) {
		t.Fatal("refusal created directory", err)
	}
}

func TestAddRaceAfterObservedPathDoesNotOverwrite(t *testing.T) {
	for _, kind := range []string{"path", "branch"} {
		t.Run(kind, func(t *testing.T) {
			r := fixtures.NewRepo(t, fixtures.Options{})
			r.Run(t, "branch", "source", "HEAD")
			a := wmAdapter(t, r)
			d, err := a.Discover(context.Background(), r.Root)
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(r.Base, "raced-target")
			original := a.run
			triggered := false
			a.run = func(ctx context.Context, i invocation) (core.GitCommandResult, error) {
				if i.kind == "branch_lookup" && !triggered {
					triggered = true
					if kind == "path" {
						if err := os.Mkdir(path, 0700); err != nil {
							t.Fatal(err)
						}
						if err := os.WriteFile(filepath.Join(path, "local"), []byte("preserve"), 0600); err != nil {
							t.Fatal(err)
						}
					} else {
						r.Run(t, "update-ref", "-d", "refs/heads/source", string(d.Current.Head.Commit))
					}
				}
				return original(ctx, i)
			}
			if err = a.AddWorktree(context.Background(), d.Repository, path, "refs/heads/source", d.Current.Head.Commit, false); err == nil {
				t.Fatal("race accepted")
			}
			if !triggered {
				t.Fatal("race was not exercised")
			}
			if kind == "path" {
				raw, err := os.ReadFile(filepath.Join(path, "local"))
				if err != nil || string(raw) != "preserve" {
					t.Fatal("occupied file changed", err)
				}
			} else {
				if _, err = os.Stat(path); !os.IsNotExist(err) {
					t.Fatal("branch failure created path", err)
				}
			}
		})
	}
}
