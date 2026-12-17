package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/internal/gitcli"
	"github.com/WEIJIA1220/Git-worktree-workflow/internal/safety"
	"github.com/WEIJIA1220/Git-worktree-workflow/tests/fixtures"
)

func TestCleanupCLIExplicitConfirmationAndNonemptyTree(t *testing.T) {
	r := fixtures.NewRepo(t, fixtures.Options{})
	r.Run(t, "config", "core.autocrlf", "false")
	payload := []byte("committed\x00binary\r\n")
	if err := os.WriteFile(filepath.Join(r.Root, "tracked-binary"), payload, 0600); err != nil {
		t.Fatal(err)
	}
	r.Run(t, "add", "tracked-binary")
	r.CommitEmpty(t, "committed file")
	path := r.AddLinkedWorktree(t, "feature", "linked 空间")
	a, err := gitcli.New(gitcli.Options{ExecutablePath: r.Git, WorkingDirectory: r.Root, Environment: r.Env})
	if err != nil {
		t.Fatal(err)
	}
	factory := func() (core.WorktreePort, error) { return a, nil }
	invoke := func(args []string) (Envelope, int) {
		t.Helper()
		var out, diag bytes.Buffer
		code := run(context.Background(), args, &out, &diag, factory)
		var e Envelope
		if err := json.Unmarshal(out.Bytes(), &e); err != nil {
			t.Fatal(code, out.String(), diag.String(), err)
		}
		return e, code
	}
	preview, code := invoke([]string{"cleanup", "preview", "--repo", r.Root, "--worktree", path, "--target", "main", "--json"})
	if safety.CheckWritePlatform(path, r.Root) != nil {
		if code != 3 || len(preview.Errors) != 1 || preview.Errors[0].Code != "PLATFORM_NOT_CERTIFIED" || preview.OperationID != "" {
			t.Fatal("uncertified preview response", code, preview)
		}
		actual, err := os.ReadFile(filepath.Join(path, "tracked-binary"))
		if err != nil || !bytes.Equal(actual, payload) {
			t.Fatal("refused platform changed worktree", err)
		}
		if _, err := os.Lstat(filepath.Join(r.Root, ".git", "wtg")); !os.IsNotExist(err) {
			t.Fatal("refused platform created Guardian metadata", err)
		}
		return
	}
	if code != 0 || preview.Status != "PREVIEWED" {
		t.Fatal(code, preview)
	}
	id := preview.OperationID
	denied, code := invoke([]string{"cleanup", "execute", id, "--repo", r.Root, "--json"})
	if code != 3 || denied.Errors[0].Code != "NOT_AUTHORIZED" {
		t.Fatal(code, denied)
	}
	dry, code := invoke([]string{"cleanup", "execute", id, "--dry-run", "--repo", r.Root, "--json"})
	if code != 0 || dry.Status != "DRY_RUN" {
		t.Fatal(code, dry)
	}
	result, code := invoke([]string{"cleanup", "execute", id, "--confirm", id, "--repo", r.Root, "--json"})
	if platformErr := safety.CheckWritePlatform(path, r.Root); platformErr != nil {
		if code != 3 || result.Errors[0].Code != "PLATFORM_NOT_CERTIFIED" {
			t.Fatal(code, result)
		}
		actual, err := os.ReadFile(filepath.Join(path, "tracked-binary"))
		if err != nil || !bytes.Equal(actual, payload) {
			t.Fatal("refused platform changed worktree", err)
		}
		return
	}
	if code != 0 || result.Status != "REMOVED" {
		t.Fatal(code, result)
	}
	if _, err = os.Lstat(path); !os.IsNotExist(err) {
		t.Fatal("worktree remains", err)
	}
	if got := r.OID(t, "feature"); got != r.OID(t, "main") {
		t.Fatal("branch moved", got)
	}
	if got := r.OID(t, "refs/wtg/backup/"+id); got != r.OID(t, "feature") {
		t.Fatal("backup mismatch", got)
	}
	restored, code := invoke([]string{"restore", id, "--confirm", id, "--repo", r.Root, "--json"})
	if code != 0 || restored.Status != "RESTORED" {
		t.Fatal(code, restored)
	}
	actual, err := os.ReadFile(filepath.Join(path, "tracked-binary"))
	if err != nil || !bytes.Equal(actual, payload) {
		t.Fatal("restored bytes differ", err)
	}
}
