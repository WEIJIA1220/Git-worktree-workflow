package gitcli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/tests/fixtures"
)

func fileFixture(t *testing.T) (*fixtures.Repo, *Adapter, core.RepositoryIdentity, core.WorktreeRecord) {
	t.Helper()
	r, a, repo, _, _ := checkoutFixture(t, "sha1")
	path := r.AddLinkedWorktree(t, "source", "source")
	d, err := core.NewWorktreeManager(a).Inspect(context.Background(), r.Root, path)
	if err != nil {
		t.Fatal(err)
	}
	return r, a, repo, d.Records[0]
}

func TestFileStateCleanAndReadOnly(t *testing.T) {
	r, a, repo, w := fileFixture(t)
	index := filepath.Join(w.GitDir.Absolute, "index")
	before, err := os.ReadFile(index)
	if err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(index)
	f, err := a.InspectFiles(context.Background(), repo, w)
	if err != nil {
		t.Fatal(err)
	}
	if !f.Complete || len(f.Staged)+len(f.ContentMismatch)+len(f.Untracked)+len(f.Ignored)+len(f.HiddenIndex)+len(f.Submodules)+len(f.ActiveOperations) != 0 {
		t.Fatalf("unexpected facts: %+v", f)
	}
	after, _ := os.ReadFile(index)
	last, _ := os.Stat(index)
	if !bytes.Equal(before, after) || !info.ModTime().Equal(last.ModTime()) {
		t.Fatal("scan changed index")
	}
	if f.Files[0].Identity.State != "AVAILABLE" {
		t.Fatal(f.Files)
	}
	_ = r
}

func TestFileStateProtection(t *testing.T) {
	cases := []struct {
		name, field string
		change      func(*testing.T, *fixtures.Repo, core.WorktreeRecord)
	}{
		{"stat-cache", "ContentMismatch", func(t *testing.T, r *fixtures.Repo, w core.WorktreeRecord) {
			p := filepath.Join(w.Path.Absolute, "tracked")
			s, _ := os.Stat(p)
			if err := os.WriteFile(p, []byte("binary\x00fake\n"), 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.Chtimes(p, s.ModTime(), s.ModTime()); err != nil {
				t.Fatal(err)
			}
		}},
		{"staged", "Staged", func(t *testing.T, r *fixtures.Repo, w core.WorktreeRecord) {
			p := filepath.Join(w.Path.Absolute, "tracked")
			if err := os.WriteFile(p, []byte("staged\n"), 0600); err != nil {
				t.Fatal(err)
			}
			r.Run(t, "-C", w.Path.Absolute, "add", "tracked")
		}},
		{"untracked", "Untracked", func(t *testing.T, r *fixtures.Repo, w core.WorktreeRecord) {
			if err := os.WriteFile(filepath.Join(w.Path.Absolute, "new"), []byte("local"), 0600); err != nil {
				t.Fatal(err)
			}
		}},
		{"ignored", "Ignored", func(t *testing.T, r *fixtures.Repo, w core.WorktreeRecord) {
			p := filepath.Join(r.Root, ".git", "info", "exclude")
			if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte("secret/\n"), 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(filepath.Join(w.Path.Absolute, "secret"), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(w.Path.Absolute, "secret", "local"), []byte("private"), 0600); err != nil {
				t.Fatal(err)
			}
		}},
		{"assume-unchanged", "HiddenIndex", func(t *testing.T, r *fixtures.Repo, w core.WorktreeRecord) {
			r.Run(t, "-C", w.Path.Absolute, "update-index", "--assume-unchanged", "tracked")
		}},
		{"skip-worktree", "HiddenIndex", func(t *testing.T, r *fixtures.Repo, w core.WorktreeRecord) {
			r.Run(t, "-C", w.Path.Absolute, "update-index", "--skip-worktree", "tracked")
		}},
		{"submodule", "Submodules", func(t *testing.T, r *fixtures.Repo, w core.WorktreeRecord) {
			r.Run(t, "-C", w.Path.Absolute, "update-index", "--add", "--cacheinfo", "160000,"+string(w.Head.Commit)+",sub")
		}},
		{"operation", "ActiveOperations", func(t *testing.T, r *fixtures.Repo, w core.WorktreeRecord) {
			if err := os.WriteFile(filepath.Join(w.GitDir.Absolute, "MERGE_HEAD"), []byte(w.Head.Commit), 0600); err != nil {
				t.Fatal(err)
			}
		}},
		{"index-lock", "ActiveOperations", func(t *testing.T, r *fixtures.Repo, w core.WorktreeRecord) {
			if err := os.WriteFile(filepath.Join(w.GitDir.Absolute, "index.lock"), nil, 0600); err != nil {
				t.Fatal(err)
			}
		}},
		{"filter", "Unsupported", func(t *testing.T, r *fixtures.Repo, w core.WorktreeRecord) {
			r.Run(t, "config", "filter.never.clean", "nonexistent-helper")
		}},
		{"raw-crlf", "ContentMismatch", func(t *testing.T, r *fixtures.Repo, w core.WorktreeRecord) {
			if err := os.WriteFile(filepath.Join(w.Path.Absolute, "tracked"), []byte("binary\x00data\r\n"), 0600); err != nil {
				t.Fatal(err)
			}
		}},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			r, a, repo, w := fileFixture(t)
			tt.change(t, r, w)
			f, err := a.InspectFiles(context.Background(), repo, w)
			if err != nil {
				t.Fatal(err)
			}
			if reflect.ValueOf(f).FieldByName(tt.field).Len() == 0 {
				t.Fatalf("missing %s: %+v", tt.field, f)
			}
			if tt.name == "ignored" && !reflect.DeepEqual(f.Ignored, []string{"secret/local"}) {
				t.Fatal(f.Ignored)
			}
		})
	}
}

func TestFileStateMutationInvalidatesObservation(t *testing.T) {
	r, a, repo, w := fileFixture(t)
	_ = r
	original := a.run
	scans := 0
	a.run = func(ctx context.Context, i invocation) (core.GitCommandResult, error) {
		if i.kind == "index_entries" {
			scans++
			if scans == 2 {
				if err := os.WriteFile(filepath.Join(w.Path.Absolute, "raced"), []byte("new"), 0600); err != nil {
					t.Fatal(err)
				}
			}
		}
		return original(ctx, i)
	}
	_, err := a.InspectFiles(context.Background(), repo, w)
	var ge *core.GitError
	if !errors.As(err, &ge) || ge.Kind != core.StateChanged {
		t.Fatal(err)
	}
}

func TestFileScanParsers(t *testing.T) {
	if _, err := parseScanConfig([]byte("core.bare\nfalse\x00feature.enabled\x00")); err != nil {
		t.Fatal("valueless config is valid:", err)
	}
	for _, raw := range []string{"Z tracked\x00", "H tracked", "H ../escape\x00"} {
		if _, err := parseIndexFlags([]byte(raw), nil); err == nil {
			t.Fatal("accepted malformed flags", strings.ReplaceAll(raw, "\x00", "<NUL>"))
		}
	}
	if _, err := parsePathList([]byte("secret\x00")); err != nil {
		t.Fatal(err)
	}
	if _, err := parsePathList([]byte("../secret\x00")); err == nil {
		t.Fatal("accepted traversal")
	}
}
