package gitcli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/tests/fixtures"
)

func TestWorktreeCommandFailures(t *testing.T) {
	r := fixtures.NewRepo(t, fixtures.Options{})
	a := wmAdapter(t, r)
	initial, err := a.Capabilities(context.Background())
	if err != nil || initial.Features["worktree_porcelain_z"] != core.Unverified {
		t.Fatal("unprobed worktree capability", initial, err)
	}
	d, err := a.Discover(context.Background(), r.Root)
	if err != nil {
		t.Fatal(err)
	}
	original := a.run
	for _, kind := range []string{core.Timeout, core.Canceled, core.OutputLimit, core.GitExecution} {
		t.Run(kind, func(t *testing.T) {
			a.run = func(ctx context.Context, in invocation) (core.GitCommandResult, error) {
				if in.kind == "worktree_porcelain_z" {
					result := core.GitCommandResult{Started: true, Stdout: []byte("truncated")}
					return result, &core.GitError{Kind: kind, Result: &result}
				}
				return original(ctx, in)
			}
			records, err := a.ListWorktrees(context.Background(), d.Repository)
			assertKind(t, err, kind)
			if records != nil {
				t.Fatal("failed query returned a list")
			}
		})
	}
	a.run = func(ctx context.Context, in invocation) (core.GitCommandResult, error) {
		if in.kind == "worktree_porcelain_z" {
			code := 129
			result := core.GitCommandResult{Started: true, ExitCode: &code}
			return result, &core.GitError{Kind: core.GitExecution, Result: &result}
		}
		return original(ctx, in)
	}
	_, err = a.ListWorktrees(context.Background(), d.Repository)
	assertKind(t, err, core.UnsupportedCapability)
	unsupported, err := a.Capabilities(context.Background())
	if err != nil || unsupported.Features["worktree_porcelain_z"] != core.Unsupported {
		t.Fatal("unsupported behavior missing from snapshot", unsupported, err)
	}
	// A later successful observation replaces this capability's old snapshot.
	a.run = original
	if _, err := a.ListWorktrees(context.Background(), d.Repository); err != nil {
		t.Fatal(err)
	}
	supported, err := a.Capabilities(context.Background())
	if err != nil || supported.Features["worktree_porcelain_z"] != core.Supported {
		t.Fatal("successful behavior missing from snapshot", supported, err)
	}
	supported.Features["worktree_porcelain_z"] = core.Unsupported
	again, err := a.Capabilities(context.Background())
	if err != nil || again.Features["worktree_porcelain_z"] != core.Supported {
		t.Fatal("capability map escaped by alias", again, err)
	}
	a.run = func(ctx context.Context, in invocation) (core.GitCommandResult, error) {
		result, err := original(ctx, in)
		if in.kind == "worktree_porcelain_z" && err == nil {
			result.Stdout = result.Stdout[:len(result.Stdout)-1]
		}
		return result, err
	}
	_, err = a.ListWorktrees(context.Background(), d.Repository)
	assertKind(t, err, core.OutputParse)
}

func TestZeroDetachedHeadDoesNotHideHealthyWorktrees(t *testing.T) {
	r := fixtures.NewRepo(t, fixtures.Options{})
	linked := filepath.Join(r.Base, "zero detached")
	r.Run(t, "worktree", "add", "--detach", linked, "HEAD")
	a := wmAdapter(t, r)
	d, err := a.Discover(context.Background(), linked)
	if err != nil {
		t.Fatal(err)
	}
	head := filepath.Join(d.Current.GitDir.Absolute, "HEAD")
	r.AssertOwned(t, head)
	if err := os.WriteFile(head, []byte(strings.Repeat("0", 40)+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	m := core.NewWorktreeManager(a)
	list, err := m.List(context.Background(), r.Root)
	if err != nil || len(list.Records) != 2 {
		t.Fatal("damaged detached HEAD blocked list", list, err)
	}
	if list.Records[1].Head.Kind != "UNREADABLE" || list.Records[1].Head.Commit != "" || list.Records[1].MetadataState != "PARTIAL" || len(list.Records[1].Diagnostics) == 0 {
		t.Fatal("damaged HEAD was accepted", list.Records[1])
	}
	if _, err := m.Inspect(context.Background(), r.Root, r.Root); err != nil {
		t.Fatal("damaged neighbor blocked healthy inspect", err)
	}
	_, err = m.Inspect(context.Background(), r.Root, linked)
	assertKind(t, err, core.OutputParse)
}

func TestWorktreeVisibleChange(t *testing.T) {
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
	var target core.WorktreeRecord
	for _, item := range records {
		if fixtures.PathEqual(item.Path.Absolute, linked) {
			target = item
		}
	}
	r.Run(t, "worktree", "lock", "--reason", "after preview", linked)
	_, err = a.InspectWorktree(context.Background(), d.Repository, target)
	assertKind(t, err, core.StateChanged)
}

func TestWorktreeUnavailableMainIdentity(t *testing.T) {
	r := fixtures.NewRepo(t, fixtures.Options{})
	a := wmAdapter(t, r)
	d, err := a.Discover(context.Background(), r.Root)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []core.DirectoryIdentity{{State: "UNAVAILABLE"}, {State: "AVAILABLE", Scheme: "incomplete"}} {
		record := d.Current
		record.DirectoryIdentity = id
		err := a.checkAssociation(context.Background(), d.Repository, &record, true)
		assertKind(t, err, core.WorktreeRegistration)
		if record.Registration == core.RegistrationInconsistent {
			t.Fatal("missing identity does not prove a conflicting association", record)
		}
	}
}

func TestWorktreeBrokenHeadAndUnrelatedInspect(t *testing.T) {
	r := fixtures.NewRepo(t, fixtures.Options{})
	linked := r.AddLinkedWorktree(t, "feature", "broken")
	a := wmAdapter(t, r)
	d, err := a.Discover(context.Background(), linked)
	if err != nil {
		t.Fatal(err)
	}
	head := filepath.Join(d.Current.GitDir.Absolute, "HEAD")
	r.AssertOwned(t, head)
	if err := os.WriteFile(head, []byte("invalid-head\n"), 0600); err != nil {
		t.Fatal(err)
	}
	m := core.NewWorktreeManager(a)
	list, err := m.List(context.Background(), r.Root)
	if err != nil || len(list.Records) != 2 {
		t.Fatal("broken HEAD dropped or hid entire list", list, err)
	}
	if list.Records[1].MetadataState != "PARTIAL" || list.Records[1].Head.Commit != "" {
		t.Fatal("broken HEAD accepted", list.Records[1])
	}
	_, err = m.Inspect(context.Background(), r.Root, linked)
	assertKind(t, err, core.OutputParse)
	_, err = m.Inspect(context.Background(), r.Root, r.Root)
	if err != nil {
		t.Fatal("unrelated broken record blocked target", err)
	}
}

func TestWorktreeWorkingFilesAndIndexUnchanged(t *testing.T) {
	r := fixtures.NewRepo(t, fixtures.Options{})
	tracked := filepath.Join(r.Root, "tracked.txt")
	if err := os.WriteFile(tracked, []byte("baseline"), 0600); err != nil {
		t.Fatal(err)
	}
	r.Run(t, "add", "--", "tracked.txt")
	r.Run(t, "-c", "commit.gpgsign=false", "commit", "-m", "tracked baseline")
	if err := os.WriteFile(tracked, []byte("staged"), 0600); err != nil {
		t.Fatal(err)
	}
	r.Run(t, "add", "--", "tracked.txt")
	if err := os.WriteFile(tracked, []byte("modified"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"untracked", "ignored", ".gitignore"} {
		if err := os.WriteFile(filepath.Join(r.Root, file), []byte("ignored\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	a := wmAdapter(t, r)
	d, err := a.Discover(context.Background(), r.Root)
	if err != nil {
		t.Fatal(err)
	}
	paths := []string{tracked, filepath.Join(r.Root, "untracked"), filepath.Join(r.Root, "ignored"), filepath.Join(r.Root, ".gitignore"), filepath.Join(d.Current.GitDir.Absolute, "index")}
	before := make(map[string][]byte)
	for _, path := range paths {
		before[path], err = os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
	}
	original := a.run
	a.run = func(ctx context.Context, in invocation) (core.GitCommandResult, error) {
		for _, arg := range in.args {
			if arg == "status" || arg == "diff" || arg == "ls-files" || arg == "submodule" || arg == "prune" || arg == "repair" {
				t.Fatalf("out-of-scope command %q", in.args)
			}
		}
		return original(ctx, in)
	}
	if _, err := core.NewWorktreeManager(a).List(context.Background(), r.Root); err != nil {
		t.Fatal(err)
	}
	for _, path := range paths {
		after, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(before[path], after) {
			t.Fatal("read operation changed working files/index", path, err)
		}
	}
}

func TestWorktreeDirectoryReplacement(t *testing.T) {
	r := fixtures.NewRepo(t, fixtures.Options{})
	a := wmAdapter(t, r)
	d, err := a.Discover(context.Background(), r.Root)
	if err != nil {
		t.Fatal(err)
	}
	common := d.Repository.CommonGitDir.Absolute
	r.AssertOwned(t, common)
	if err := os.Rename(common, common+"-old"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(common, 0700); err != nil {
		t.Fatal(err)
	}
	_, err = a.ListWorktrees(context.Background(), d.Repository)
	assertKind(t, err, core.StateChanged)
}

func TestWorktreeNonUTF8Parser(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bytes-"+string([]byte{255}))
	raw := []byte("worktree " + path + "\x00HEAD " + strings.Repeat("a", 40) + "\x00detached\x00\x00")
	records, err := parseWorktrees(raw, "sha1")
	if runtime.GOOS == "windows" {
		assertKind(t, err, core.OutputParse)
		return
	}
	if err != nil || records[0].RegisteredPath != path {
		t.Fatal("path bytes lost", err)
	}
}
