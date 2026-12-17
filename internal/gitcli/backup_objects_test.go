package gitcli

import (
	"bytes"
	"compress/zlib"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/tests/fixtures"
)

func TestBackupRequiresReadableCommitObject(t *testing.T) {
	for _, format := range []string{"sha1", "sha256"} {
		t.Run(format, func(t *testing.T) {
			r := fixtures.NewRepo(t, fixtures.Options{ObjectFormat: format})
			a := wmAdapter(t, r)
			d, err := a.Discover(context.Background(), r.Root)
			if err != nil {
				t.Fatal(err)
			}
			blobPath := filepath.Join(r.Root, "backup-blob")
			if err = os.WriteFile(blobPath, []byte("not a commit"), 0600); err != nil {
				t.Fatal(err)
			}
			blob := strings.TrimSpace(string(r.Run(t, "hash-object", "-w", blobPath)))
			tree := strings.TrimSpace(string(r.Run(t, "rev-parse", "HEAD^{tree}")))
			r.Run(t, "-c", "tag.gpgSign=false", "tag", "-a", "backup-tag", "-m", "annotated backup target", "HEAD")
			tag := strings.TrimSpace(string(r.Run(t, "rev-parse", "refs/tags/backup-tag")))
			width := len(d.Current.Head.Commit)
			missing := strings.Repeat("f", width)
			corrupt := strings.Repeat("e", width)
			mismatch := strings.Repeat("d", width)
			objects := filepath.Join(d.Repository.CommonGitDir.Absolute, "objects")
			writeObject := func(oid string, raw []byte) {
				t.Helper()
				path := filepath.Join(objects, oid[:2], oid[2:])
				if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, raw, 0600); err != nil {
					t.Fatal(err)
				}
			}
			writeObject(corrupt, []byte("invalid compressed object"))
			body := r.Run(t, "cat-file", "commit", string(d.Current.Head.Commit))
			body = append(body, []byte("\nchanged backup body\n")...)
			if objectID("commit", body, format) == core.CommitID(mismatch) {
				t.Fatal("fixture must have a mismatched content hash")
			}
			var compressed bytes.Buffer
			writer := zlib.NewWriter(&compressed)
			if _, err = fmt.Fprintf(writer, "commit %d%c", len(body), byte(0)); err != nil {
				t.Fatal(err)
			}
			if _, err = writer.Write(body); err != nil {
				t.Fatal(err)
			}
			if err = writer.Close(); err != nil {
				t.Fatal(err)
			}
			writeObject(mismatch, compressed.Bytes())
			cases := []struct{ name, oid, kind string }{
				{"missing", missing, core.ObjectUnavailable},
				{"blob", blob, core.RefUnresolved},
				{"tree", tree, core.RefUnresolved},
				{"tag", tag, core.RefUnresolved},
				{"corrupt", corrupt, core.ObjectUnavailable},
				{"hash-mismatch", mismatch, core.ObjectUnavailable},
			}
			for i, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					id := fmt.Sprintf("%032x", i+1)
					refPath := filepath.Join(d.Repository.CommonGitDir.Absolute, "refs", "wtg", "backup", id)
					createErr := a.CreateBackup(context.Background(), d.Repository, id, core.CommitID(tc.oid))
					var gitErr *core.GitError
					if !errors.As(createErr, &gitErr) || gitErr.Kind != tc.kind {
						t.Errorf("CreateBackup returned %v, want %s", createErr, tc.kind)
					}
					if _, err := os.Lstat(refPath); !os.IsNotExist(err) {
						t.Errorf("invalid object produced a Backup Ref: %v", err)
					}
					if err := os.MkdirAll(filepath.Dir(refPath), 0700); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(refPath, []byte(tc.oid+"\n"), 0600); err != nil {
						t.Fatal(err)
					}
					actual, readErr := a.ReadBackup(context.Background(), d.Repository, id)
					gitErr = nil
					if actual != "" || !errors.As(readErr, &gitErr) || gitErr.Kind != tc.kind {
						t.Errorf("ReadBackup returned %q, %v, want empty OID and %s", actual, readErr, tc.kind)
					}
					if raw, err := os.ReadFile(refPath); err != nil || string(raw) != tc.oid+"\n" {
						t.Fatal("failed validation modified the Backup Ref", err)
					}
				})
			}
		})
	}
}

func TestBackupCommitFailuresPreserveErrors(t *testing.T) {
	r := fixtures.NewRepo(t, fixtures.Options{})
	a := wmAdapter(t, r)
	d, err := a.Discover(context.Background(), r.Root)
	if err != nil {
		t.Fatal(err)
	}
	readID, createID := strings.Repeat("a", 32), strings.Repeat("b", 32)
	if err = a.CreateBackup(context.Background(), d.Repository, readID, d.Current.Head.Commit); err != nil {
		t.Fatal(err)
	}
	original := a.run
	cases := []struct {
		name, injected, expected string
		exit                     int
	}{
		{"missing-body", core.GitExecution, core.ObjectUnavailable, 128},
		{"unsupported", core.GitExecution, core.UnsupportedCapability, 129},
		{"timeout", core.Timeout, core.Timeout, 0},
		{"canceled", core.Canceled, core.Canceled, 0},
		{"output-limit", core.OutputLimit, core.OutputLimit, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reads, writes := 0, 0
			a.run = func(ctx context.Context, i invocation) (core.GitCommandResult, error) {
				if i.kind == "backup_create" {
					writes++
				}
				if i.kind == "backup_commit" {
					reads++
					if !slices.Contains(i.args, "--no-lazy-fetch") || !slices.Contains(i.args, "--no-replace-objects") {
						t.Fatal("backup object validation lost its Git protections", i.args)
					}
					code := tc.exit
					return core.GitCommandResult{Started: true, ExitCode: &code, TimedOut: tc.injected == core.Timeout, Canceled: tc.injected == core.Canceled, OutputLimit: tc.injected == core.OutputLimit}, &core.GitError{Kind: tc.injected, Stage: i.kind}
				}
				return original(ctx, i)
			}
			createErr := a.CreateBackup(context.Background(), d.Repository, createID, d.Current.Head.Commit)
			oid, readErr := a.ReadBackup(context.Background(), d.Repository, readID)
			for _, err := range []error{createErr, readErr} {
				var gitErr *core.GitError
				if !errors.As(err, &gitErr) || gitErr.Kind != tc.expected {
					t.Errorf("backup object error was reclassified: %v, want %s", err, tc.expected)
				}
			}
			if oid != "" || reads != 2 || writes != 0 {
				t.Fatal("failed object verification retried, wrote a Ref, or returned an OID", oid, reads, writes)
			}
		})
	}
}
