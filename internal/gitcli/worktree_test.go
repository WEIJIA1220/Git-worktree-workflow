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

func wmAdapter(t *testing.T, r *fixtures.Repo) *Adapter {
	t.Helper()
	a, err := New(Options{ExecutablePath: r.Git, WorkingDirectory: r.Base, Environment: r.Env})
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestWorktreePorcelain(t *testing.T) {
	path := filepath.Join(t.TempDir(), "space 空间\nline")
	if runtime.GOOS == "windows" {
		path = filepath.Join(t.TempDir(), "space 空间")
	}
	oid := strings.Repeat("a", 40)
	valid := "worktree " + path + "\x00HEAD " + oid + "\x00branch refs/heads/topic\x00locked reason with\nnewline\x00prunable stale\x00extension raw data\x00\x00"
	r, err := parseWorktrees([]byte(valid), "sha1")
	if err != nil || len(r) != 1 {
		t.Fatalf("%+v %v", r, err)
	}
	if r[0].RegisteredPath != path || !*r[0].Locked || r[0].LockReason != "reason with\nnewline" || !*r[0].Prunable || r[0].Registration != core.RegistrationPrunable || len(r[0].Diagnostics) != 1 || r[0].IsMain != nil {
		t.Fatalf("lost facts: %+v", r[0])
	}
	for name, raw := range map[string]string{
		"empty": "", "truncated": valid[:len(valid)-1], "extra_boundary": valid + "\x00", "new_worktree_before_boundary": strings.Replace(valid, "extension raw data", "worktree "+path, 1),
		"duplicate_head": strings.Replace(valid, "extension raw data", "HEAD "+oid, 1),
		"conflict":       strings.Replace(valid, "extension raw data", "detached", 1),
		"missing_head":   strings.Replace(valid, "HEAD "+oid+"\x00", "", 1),
		"bad_ref":        strings.Replace(valid, "refs/heads/topic", "refs/heads/bad..name", 1),
		"bad_oid":        strings.Replace(valid, oid, "123", 1),
		"duplicate_path": valid + valid,
		"missing_mode":   strings.Replace(valid, "branch refs/heads/topic\x00", "", 1),
	} {
		t.Run(name, func(t *testing.T) {
			records, err := parseWorktrees([]byte(raw), "sha1")
			assertKind(t, err, core.OutputParse)
			if records != nil {
				t.Fatal("partial success")
			}
		})
	}
	zero := "worktree " + path + "\x00HEAD " + strings.Repeat("0", 40) + "\x00branch refs/heads/main\x00\x00"
	r, err = parseWorktrees([]byte(zero), "sha1")
	if err != nil || r[0].Head.Commit != "" || r[0].Head.Kind == "UNBORN" {
		t.Fatal("zero HEAD invented an unborn/commit fact", r, err)
	}
	zeroDetached := strings.Replace(zero, "branch refs/heads/main", "detached", 1)
	r, err = parseWorktrees([]byte(zeroDetached), "sha1")
	if err != nil || !r[0].Head.Detached || r[0].Head.Kind != "UNREADABLE" || r[0].Head.Commit != "" || len(r[0].Diagnostics) == 0 {
		t.Fatal("zero detached HEAD lost its registration", r, err)
	}
	detached := "worktree " + path + "\x00HEAD " + oid + "\x00detached\x00locked\x00\x00"
	r, err = parseWorktrees([]byte(detached), "sha1")
	if err != nil || !r[0].Head.Detached || r[0].Head.BranchRef != "" || !*r[0].Locked || r[0].LockReason != "" || r[0].Registration != core.RegistrationRegistered {
		t.Fatal("detached/bare lock lost", r, err)
	}
	sha256 := strings.ReplaceAll(detached, oid, strings.Repeat("b", 64))
	if records, err := parseWorktrees([]byte(sha256), "sha256"); err != nil || len(records[0].Head.Commit) != 64 {
		t.Fatal("SHA256 parse", err)
	}
	if runtime.GOOS != "windows" && r[0].RegisteredPath != path {
		t.Fatal("newline path was split")
	}
}

func TestWorktreeLayoutsAndReadOnly(t *testing.T) {
	for _, options := range []fixtures.Options{{}, {SeparateGitDir: true}, {NoInitialCommit: true}, {ObjectFormat: "sha256"}} {
		t.Run(strings.TrimSpace(strings.Join([]string{options.ObjectFormat, map[bool]string{true: "separate", false: "normal"}[options.SeparateGitDir], map[bool]string{true: "unborn", false: "commit"}[options.NoInitialCommit]}, "_")), func(t *testing.T) {
			r := fixtures.NewRepo(t, options)
			a := wmAdapter(t, r)
			if !options.NoInitialCommit {
				r.AddLinkedWorktree(t, "feature", "linked 空间")
			}
			before := r.Run(t, "worktree", "list", "--porcelain", "-z")
			beforeRefs := r.Run(t, "for-each-ref", "--format=%(refname) %(objectname)")
			result, err := core.NewWorktreeManager(a).List(context.Background(), r.Root)
			if err != nil {
				t.Fatal(err)
			}
			want := 2
			if options.NoInitialCommit {
				want = 1
			}
			if len(result.Records) != want {
				t.Fatal("lost registration", result)
			}
			main := result.Records[0]
			if main.MetadataState != "PARTIAL" || main.Registration != core.RegistrationRegistered || main.IsMain == nil || !*main.IsMain || main.IsLinked == nil || *main.IsLinked || main.IsCurrent == nil || !*main.IsCurrent || !fixtures.PathEqual(main.Path.Absolute, r.Root) || main.AdminBacklink.ReadState != "NOT_APPLICABLE" || main.AdminBacklink.Target.Absolute != "" {
				t.Fatalf("bad main %+v", main)
			}
			if options.NoInitialCommit && (main.Head.Kind != "UNBORN" || main.Head.Commit != "") {
				t.Fatal("invented unborn commit")
			}
			inspected, err := core.NewWorktreeManager(a).Inspect(context.Background(), r.Root, r.Root)
			if err != nil {
				t.Fatalf("inspect %q, registration %q, observed %q: %v", r.Root, main.RegisteredPath, main.Path.Absolute, err)
			}
			if inspected.Records[0].MetadataState != "COMPLETE" || inspected.Records[0].Registration != core.RegistrationRegistered || inspected.Records[0].AdminBacklink.ReadState != "NOT_APPLICABLE" {
				t.Fatal("main inspect state", inspected)
			}
			if !options.NoInitialCommit {
				linked := result.Records[1]
				if linked.IsLinked == nil || !*linked.IsLinked || linked.MetadataState != "PARTIAL" || linked.AdminBacklink.Target.AbsoluteState != "AVAILABLE" {
					t.Fatalf("bad Linked %+v", linked)
				}
				fromLinked, err := core.NewWorktreeManager(a).List(context.Background(), linked.Path.Absolute)
				if err != nil || len(fromLinked.Records) != 2 || fromLinked.Records[1].IsCurrent == nil || !*fromLinked.Records[1].IsCurrent {
					t.Fatal("Linked entry list", fromLinked, err)
				}
				if !options.SeparateGitDir && (fromLinked.Records[0].IsMain == nil || !*fromLinked.Records[0].IsMain) {
					t.Fatal("main inspection from Linked failed", fromLinked.Records[0])
				}
				if options.SeparateGitDir && (fromLinked.Records[0].Registration != core.RegistrationRegistered || fromLinked.Records[0].MetadataState != "PARTIAL") {
					t.Fatal("unknown separate main root was labeled inconsistent", fromLinked.Records[0])
				}
			}
			if !bytes.Equal(before, r.Run(t, "worktree", "list", "--porcelain", "-z")) || !bytes.Equal(beforeRefs, r.Run(t, "for-each-ref", "--format=%(refname) %(objectname)")) {
				t.Fatal("read operation changed registration/refs")
			}
		})
	}
}

func TestWorktreeLocksDetachedAndPrunable(t *testing.T) {
	r := fixtures.NewRepo(t, fixtures.Options{})
	linked := r.AddLinkedWorktree(t, "feature", "locked")
	r.Run(t, "worktree", "lock", "--reason", "review pending\nsecond line", linked)
	detached := filepath.Join(r.Base, "detached")
	r.Run(t, "worktree", "add", "--detach", detached, "HEAD")
	stale := r.AddLinkedWorktree(t, "stale", "stale")
	// Rename within the owned fixture; never force-remove or prune.
	if err := os.Rename(stale, stale+"-moved"); err != nil {
		t.Fatal(err)
	}
	m := core.NewWorktreeManager(wmAdapter(t, r))
	list, err := m.List(context.Background(), r.Root)
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Records) != 4 {
		t.Fatal("lost stale/locked/detached record")
	}
	found := 0
	var staleRegistration string
	for _, record := range list.Records {
		switch {
		case record.Head.BranchRef == "refs/heads/feature":
			found++
			if record.MetadataState != "PARTIAL" || !*record.Locked || record.LockReason != "review pending\nsecond line" {
				t.Fatalf("locked record %+v", record)
			}
		case record.Head.Detached:
			found++
			if !record.Head.Detached || record.Head.BranchRef != "" || record.MetadataState != "PARTIAL" {
				t.Fatalf("detached record %+v", record)
			}
		case record.Head.BranchRef == "refs/heads/stale":
			found++
			staleRegistration = record.RegisteredPath
			if !*record.Prunable || record.Registration != core.RegistrationPrunable || record.PrunableReason == "" || record.MetadataState != "PARTIAL" || record.DirectoryIdentity.State == "AVAILABLE" {
				t.Fatalf("prunable record %+v", record)
			}
		}
	}
	if found != 3 {
		t.Fatal("expected records were not checked", found)
	}
	// Use Git's actual spelling even when the directory no longer exists.
	_, err = m.Inspect(context.Background(), r.Root, staleRegistration)
	assertKind(t, err, core.PathUnavailable)
}

func TestWorktreeBareBoundary(t *testing.T) {
	r := fixtures.NewRepo(t, fixtures.Options{Bare: true})
	linked := r.AddLinkedWorktree(t, "feature", "bare-linked")
	a := wmAdapter(t, r)
	_, err := core.NewWorktreeManager(a).List(context.Background(), r.Root)
	assertKind(t, err, core.UnsupportedBare)
	d, err := a.Discover(context.Background(), linked)
	if err != nil || d.Repository.CommonRepositoryKind != "BARE_COMMON" {
		t.Fatal("RD regression", err)
	}
	_, err = core.NewWorktreeManager(a).List(context.Background(), linked)
	assertKind(t, err, core.UnsupportedLayout)
}

func TestWorktreeBacklinkConflict(t *testing.T) {
	r := fixtures.NewRepo(t, fixtures.Options{})
	linked := r.AddLinkedWorktree(t, "feature", "linked")
	a := wmAdapter(t, r)
	d, err := a.Discover(context.Background(), linked)
	if err != nil {
		t.Fatal(err)
	}
	back := filepath.Join(d.Current.GitDir.Absolute, "gitdir")
	verified, err := core.NewWorktreeManager(a).Inspect(context.Background(), r.Root, linked)
	if err != nil {
		t.Fatal(err)
	}
	r.AssertOwned(t, back)
	if err := os.WriteFile(back, []byte(filepath.Join(r.Root, ".git")+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	// Exercise backlink entity validation directly; changing a backlink also
	// changes Git's reported registration path and can fail earlier selection.
	record := verified.Records[0]
	err = a.checkAssociation(context.Background(), d.Repository, &record, false)
	assertKind(t, err, core.WorktreeRegistration)
	if record.Registration != core.RegistrationInconsistent {
		t.Fatal("proven backlink mismatch was not labeled inconsistent", record)
	}
	result, err := core.NewWorktreeManager(a).List(context.Background(), r.Root)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Records) != 2 || result.Records[1].MetadataState != "PARTIAL" {
		t.Fatal("bad backlink hidden", result)
	}
	_, err = core.NewWorktreeManager(a).Inspect(context.Background(), r.Root, linked)
	assertKind(t, err, core.WorktreeRegistration)
}
