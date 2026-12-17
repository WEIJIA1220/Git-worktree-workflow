package gitcli

import (
	"bytes"
	"compress/zlib"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/tests/fixtures"
)

func checkoutFixture(t *testing.T, format string) (*fixtures.Repo, *Adapter, core.RepositoryIdentity, string, string) {
	t.Helper()
	r := fixtures.NewRepo(t, fixtures.Options{ObjectFormat: format})
	if err := os.Mkdir(filepath.Join(r.Root, "nested"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"tracked", "nested/duplicate"} {
		path := filepath.Join(r.Root, filepath.FromSlash(name))
		r.AssertOwned(t, path)
		if err := os.WriteFile(path, []byte("binary\x00data\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	r.Run(t, "add", "--all")
	head := r.CommitEmpty(t, "files")
	blob := r.OID(t, "HEAD:tracked")
	a := wmAdapter(t, r)
	d, err := a.Discover(context.Background(), r.Root)
	if err != nil {
		t.Fatal(err)
	}
	return r, a, d.Repository, head, blob
}

func TestCheckoutObjectProofs(t *testing.T) {
	for _, format := range []string{"sha1", "sha256"} {
		t.Run(format, func(t *testing.T) {
			r, a, repo, head, blob := checkoutFixture(t, format)
			facts, err := a.InspectCheckoutObjects(context.Background(), repo, core.CommitID(head))
			if err != nil || !facts.Checked || facts.Commit != core.CommitID(head) || facts.RootTree != core.CommitID(r.OID(t, "HEAD^{tree}")) || facts.StorageKind != "LOCAL" || len(facts.Entries) != 3 || len(facts.Objects) != 3 {
				t.Fatal(facts, err)
			}
			found := 0
			for _, o := range facts.Objects {
				if o.OID == core.CommitID(blob) {
					found++
					if o.Kind != "blob" || o.Size != 12 {
						t.Fatal(o)
					}
				}
			}
			if found != 1 {
				t.Fatal("duplicate blob not deduplicated", facts.Objects)
			}
			r.Run(t, "repack", "-a", "-d")
			path := filepath.Join(repo.CommonGitDir.Absolute, "objects", blob[:2], blob[2:])
			r.AssertOwned(t, path)
			if _, err := os.Stat(path); err == nil {
				if err = os.Rename(path, filepath.Join(r.Base, "packed-blob-quarantine")); err != nil {
					t.Fatal(err)
				}
			}
			facts, err = a.InspectCheckoutObjects(context.Background(), repo, core.CommitID(head))
			if err != nil || !facts.Checked {
				t.Fatal(facts, err)
			}
		})
	}
}

func TestCheckoutMissingAndCorruptObjects(t *testing.T) {
	for _, mode := range []string{"blob missing", "root missing", "subtree missing", "valid wrong hash", "compressed corrupt"} {
		t.Run(mode, func(t *testing.T) {
			r, a, repo, head, blob := checkoutFixture(t, "sha1")
			id := blob
			if mode == "root missing" {
				id = r.OID(t, "HEAD^{tree}")
			}
			if mode == "subtree missing" {
				id = r.OID(t, "HEAD:nested")
			}
			path := filepath.Join(repo.CommonGitDir.Absolute, "objects", id[:2], id[2:])
			r.AssertOwned(t, path)
			if err := os.Rename(path, filepath.Join(r.Base, "object-quarantine")); err != nil {
				t.Fatal(err)
			}
			if mode == "valid wrong hash" {
				var compressed bytes.Buffer
				z := zlib.NewWriter(&compressed)
				body := []byte("another blob\n")
				fmt.Fprintf(z, "blob %d\x00", len(body))
				z.Write(body)
				if err := z.Close(); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, compressed.Bytes(), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if mode == "compressed corrupt" {
				if err := os.WriteFile(path, []byte("not zlib"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			facts, err := a.InspectCheckoutObjects(context.Background(), repo, core.CommitID(head))
			assertKind(t, err, core.ObjectUnavailable)
			if facts.Checked {
				t.Fatal("corruption became checked")
			}
		})
	}
}

func TestCheckoutExternalStorageFacts(t *testing.T) {
	r, a, repo, head, _ := checkoutFixture(t, "sha1")
	info := filepath.Join(repo.CommonGitDir.Absolute, "objects", "info")
	if err := os.MkdirAll(info, 0700); err != nil {
		t.Fatal(err)
	}
	// A real owned second object directory; no remote and no lazy fetch.
	other := fixtures.NewRepo(t, fixtures.Options{})
	if err := os.WriteFile(filepath.Join(info, "alternates"), []byte(filepath.ToSlash(filepath.Join(other.Root, ".git", "objects"))+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	facts, err := a.InspectCheckoutObjects(context.Background(), repo, core.CommitID(head))
	if err != nil || facts.StorageKind != "EXTERNAL" || !facts.Checked {
		t.Fatal(facts, err)
	}
	_ = r
}

func TestCheckoutObjectBatchErrors(t *testing.T) {
	_, a, repo, head, _ := checkoutFixture(t, "sha1")
	original := a.run
	for _, mode := range []string{"missing", "wrong type", "overflow size", "missing newline", "truncated body", "extra bytes", "timeout", "output limit"} {
		t.Run(mode, func(t *testing.T) {
			a.run = func(ctx context.Context, in invocation) (core.GitCommandResult, error) {
				r, err := original(ctx, in)
				if err != nil {
					return r, err
				}
				if in.kind == "object_sizes" {
					id, _, _ := strings.Cut(string(in.input), "\n")
					switch mode {
					case "missing":
						r.Stdout = []byte(id + " missing\n")
					case "wrong type":
						r.Stdout = bytes.Replace(r.Stdout, []byte(" tree "), []byte(" blob "), 1)
					case "overflow size":
						r.Stdout = bytes.Replace(r.Stdout, []byte("\n"), []byte("999999999999999999999999\n"), 1)
					case "missing newline":
						r.Stdout = r.Stdout[:len(r.Stdout)-1]
					}
				}
				if in.kind == "checkout_objects" {
					switch mode {
					case "truncated body":
						r.Stdout = r.Stdout[:len(r.Stdout)-1]
					case "extra bytes":
						r.Stdout = append(r.Stdout, 'x')
					case "timeout":
						return r, &core.GitError{Kind: core.Timeout, Stage: in.kind}
					case "output limit":
						return r, &core.GitError{Kind: core.OutputLimit, Stage: in.kind}
					}
				}
				return r, nil
			}
			_, err := a.InspectCheckoutObjects(context.Background(), repo, core.CommitID(head))
			want := core.OutputParse
			switch mode {
			case "missing":
				want = core.OutputParse
			case "timeout":
				want = core.Timeout
			case "output limit":
				want = core.OutputLimit
			}
			// A shortened response is malformed enumeration; a full missing record
			// is OBJECT_UNAVAILABLE and is covered by real missing-blob fixtures.
			assertKind(t, err, want)
		})
	}
}
