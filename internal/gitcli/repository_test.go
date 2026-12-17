package gitcli_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/internal/gitcli"
	"github.com/WEIJIA1220/Git-worktree-workflow/tests/fixtures"
)

func adapter(t *testing.T, r *fixtures.Repo) *gitcli.Adapter {
	t.Helper()
	a, err := gitcli.New(gitcli.Options{ExecutablePath: r.Git, WorkingDirectory: r.Base, Environment: r.Env})
	if err != nil {
		t.Fatal(err)
	}
	return a
}
func discover(t *testing.T, a *gitcli.Adapter, path string) core.DiscoveryResult {
	t.Helper()
	result, err := core.NewRepositoryDiscovery(a).Discover(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	return result
}
func wantError(t *testing.T, err error, kind string) {
	t.Helper()
	var ge *core.GitError
	if !errors.As(err, &ge) || ge.Kind != kind {
		t.Fatalf("got %v want %s", err, kind)
	}
}
func TestDiscoveryLayouts(t *testing.T) {
	for _, tt := range []struct {
		name    string
		options fixtures.Options
	}{
		{"normal", fixtures.Options{}}, {"separate", fixtures.Options{SeparateGitDir: true}},
		{"unborn", fixtures.Options{NoInitialCommit: true}}, {"sha256", fixtures.Options{ObjectFormat: "sha256"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := fixtures.NewRepo(t, tt.options)
			a := adapter(t, r)
			before, err := a.Capabilities(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if before.Features["path_format_absolute"] != core.Unverified {
				t.Fatal("unprobed capability claimed")
			}
			base := discover(t, a, r.Root)
			sub := filepath.Join(r.Root, "子目录 with spaces")
			if err = os.Mkdir(sub, 0700); err != nil {
				t.Fatal(err)
			}
			child := discover(t, a, sub)
			for _, result := range []core.DiscoveryResult{base, child} {
				if !filepath.IsAbs(result.Current.GitDir.Absolute) || !filepath.IsAbs(result.Repository.CommonGitDir.Absolute) {
					t.Fatal("relative Git path")
				}
				if result.Current.MetadataState != "PARTIAL" || result.Current.Registration != "NOT_CHECKED" ||
					result.Current.Locked != nil || result.Current.Prunable != nil || result.Current.IsMain != nil || result.Current.IsLinked != nil {
					t.Fatal("unexamined fields were asserted")
				}
				if result.Repository.CommonRepositoryKind != "NORMAL" {
					t.Fatal("incorrect common kind")
				}
			}
			if core.SameRepository(base.Repository, child.Repository) != core.IdentityMatchMatch {
				t.Fatal("root and child identity differ")
			}
			if tt.options.NoInitialCommit {
				if base.Current.Head.Kind != "UNBORN" || base.Current.Head.Commit != "" {
					t.Fatal("unborn invented commit")
				}
			} else {
				if base.Current.Head.Kind != "COMMIT" || base.Current.Head.BranchRef != "refs/heads/main" {
					t.Fatal("incorrect HEAD")
				}
				if tt.options.ObjectFormat == "sha256" && len(base.Current.Head.Commit) != 64 {
					t.Fatal("SHA256 truncated")
				}
			}
			after, err := a.Capabilities(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			for _, key := range []string{"rev_parse", "absolute_git_dir", "path_format_absolute", "show_object_format", "bare_detection"} {
				if after.Features[key] != core.Supported {
					t.Fatal("capability not verified", key)
				}
			}
			if tt.options.SeparateGitDir {
				if base.Current.GitEntry.Kind != "REGULAR_FILE" || base.Current.GitEntry.Target.AbsoluteState != "AVAILABLE" ||
					!fixtures.PathEqual(base.Current.GitEntry.Target.Absolute, base.Current.GitDir.Absolute) {
					t.Fatal("separate git entry target not retained", base.Current.GitEntry)
				}
			} else if base.Current.GitEntry.Kind != "DIRECTORY" || base.Current.GitEntry.ReadState != "NOT_APPLICABLE" ||
				base.Current.GitEntry.Target.AbsoluteState != "NOT_CHECKED" || base.Current.GitEntry.Target.ResolveState != "NOT_CHECKED" ||
				base.Current.GitEntry.Target.Absolute != "" {
				t.Fatal("directory git entry invented a redirect target", base.Current.GitEntry)
			}
		})
	}
}
func TestLinkedAndBareCommon(t *testing.T) {
	for _, bare := range []bool{false, true} {
		t.Run(map[bool]string{false: "normal", true: "bare"}[bare], func(t *testing.T) {
			r := fixtures.NewRepo(t, fixtures.Options{Bare: bare})
			a := adapter(t, r)
			if bare {
				_, err := a.Discover(context.Background(), r.Root)
				wantError(t, err, core.UnsupportedBare)
			}
			linked := r.AddLinkedWorktree(t, "feature", "linked 开发")
			result := discover(t, a, linked)
			want := "NORMAL"
			if bare {
				want = "BARE_COMMON"
			}
			if result.Repository.CommonRepositoryKind != want || result.Current.RecordKind != "WORKTREE" ||
				result.Current.Head.BranchRef != "refs/heads/feature" {
				t.Fatalf("wrong Linked result: %+v", result)
			}
			if !fixtures.PathEqual(result.Current.Path.Absolute, linked) {
				t.Fatal("wrong current path")
			}
			if result.Current.GitEntry.Kind != "REGULAR_FILE" || result.Current.GitEntry.Target.AbsoluteState != "AVAILABLE" ||
				!fixtures.PathEqual(result.Current.GitEntry.Target.Absolute, result.Current.GitDir.Absolute) {
				t.Fatal("Linked git entry target not retained", result.Current.GitEntry)
			}
			if !bare {
				main := discover(t, a, r.Root)
				if main.Current.GitEntry.Kind != "DIRECTORY" || main.Current.GitEntry.Target.AbsoluteState != "NOT_CHECKED" ||
					main.Current.GitEntry.Target.Absolute != "" {
					t.Fatal("main git entry invented a redirect target", main.Current.GitEntry)
				}
				if core.SameRepository(main.Repository, result.Repository) != core.IdentityMatchMatch {
					t.Fatal("Linked common identity mismatch")
				}
				// Lock is not a reason to refuse metadata discovery, and is not
				// reported false before WM has actually read registrations.
				r.Run(t, "worktree", "lock", linked)
				locked := discover(t, a, linked)
				if locked.Current.Locked != nil {
					t.Fatal("RD claimed lock was scanned")
				}
			}
		})
	}
}
func TestInvalidPathsAndDetached(t *testing.T) {
	r := fixtures.NewRepo(t, fixtures.Options{})
	a := adapter(t, r)
	for _, path := range []string{"", string([]byte{'x', 0})} {
		_, err := a.Discover(context.Background(), path)
		wantError(t, err, core.InvalidArgument)
	}
	_, err := a.Discover(context.Background(), filepath.Join(r.Base, "absent"))
	wantError(t, err, core.PathUnavailable)
	file := filepath.Join(r.Base, "file")
	if err = os.WriteFile(file, []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	_, err = a.Discover(context.Background(), file)
	wantError(t, err, core.PathUnavailable)
	outside := filepath.Join(r.Base, "outside")
	if err = os.Mkdir(outside, 0700); err != nil {
		t.Fatal(err)
	}
	_, err = a.Discover(context.Background(), outside)
	wantError(t, err, core.NotRepository)
	r.Run(t, "checkout", "--detach", "HEAD")
	result := discover(t, a, r.Root)
	if !result.Current.Head.Detached || result.Current.Head.BranchRef != "" {
		t.Fatal("detached misclassified")
	}
}
func TestBrokenMetadata(t *testing.T) {
	for _, mode := range []string{"head", "object", "branch object"} {
		t.Run(mode, func(t *testing.T) {
			r := fixtures.NewRepo(t, fixtures.Options{})
			a := adapter(t, r)
			if mode == "head" {
				if err := os.WriteFile(filepath.Join(r.Root, ".git", "HEAD"), []byte("broken\n"), 0600); err != nil {
					t.Fatal(err)
				}
				_, err := a.Discover(context.Background(), r.Root)
				wantError(t, err, core.OutputParse)
			} else {
				// Set a valid but absent OID on disk inside this owned fixture only.
				missing := strings.Repeat("1", 40)
				path := filepath.Join(r.Root, ".git", "HEAD")
				if mode == "branch object" {
					path = filepath.Join(r.Root, ".git", "refs", "heads", "main")
				}
				if err := os.WriteFile(path, []byte(missing+"\n"), 0600); err != nil {
					t.Fatal(err)
				}
				_, err := a.Discover(context.Background(), r.Root)
				wantError(t, err, core.ObjectUnavailable)
			}
		})
	}
}
func TestReadOnlyWithDirtyFiles(t *testing.T) {
	r := fixtures.NewRepo(t, fixtures.Options{})
	a := adapter(t, r)
	tracked := filepath.Join(r.Root, "tracked.txt")
	if err := os.WriteFile(tracked, []byte("baseline"), 0600); err != nil {
		t.Fatal(err)
	}
	r.Run(t, "add", "tracked.txt")
	r.Run(t, "-c", "commit.gpgsign=false", "commit", "-m", "tracked")
	if err := os.WriteFile(tracked, []byte("staged"), 0600); err != nil {
		t.Fatal(err)
	}
	r.Run(t, "add", "tracked.txt")
	if err := os.WriteFile(tracked, []byte("modified"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(r.Root, "untracked.txt"), []byte("private"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(r.Root, ".gitignore"), []byte("ignored.txt\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(r.Root, "ignored.txt"), []byte("ignored private"), 0600); err != nil {
		t.Fatal(err)
	}
	indexPath := filepath.Join(r.Root, ".git", "index")
	indexBefore, err := os.ReadFile(indexPath)
	if err != nil {
		t.Fatal(err)
	}
	headBefore := r.Run(t, "rev-parse", "HEAD")
	refsBefore := r.Run(t, "show-ref")
	worktreesBefore := r.Run(t, "worktree", "list", "--porcelain")
	files := map[string][]byte{}
	for _, name := range []string{"tracked.txt", "untracked.txt", ".gitignore", "ignored.txt"} {
		data, err := os.ReadFile(filepath.Join(r.Root, name))
		if err != nil {
			t.Fatal(err)
		}
		files[name] = data
	}
	result := discover(t, a, r.Root)
	indexAfter, err := os.ReadFile(indexPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(indexBefore, indexAfter) || !bytes.Equal(headBefore, r.Run(t, "rev-parse", "HEAD")) ||
		!bytes.Equal(refsBefore, r.Run(t, "show-ref")) || !bytes.Equal(worktreesBefore, r.Run(t, "worktree", "list", "--porcelain")) {
		t.Fatal("Git state changed")
	}
	for name, before := range files {
		after, err := os.ReadFile(filepath.Join(r.Root, name))
		if err != nil || !bytes.Equal(before, after) {
			t.Fatal("working file changed", name)
		}
	}
	if len(result.Current.Diagnostics) == 0 {
		t.Fatal("missing explicit unexamined-state diagnostic")
	}
}
func TestNormalConfigurationAndEnvironment(t *testing.T) {
	r := fixtures.NewRepo(t, fixtures.Options{})
	other := fixtures.NewRepo(t, fixtures.Options{})
	env := append(append([]string{}, r.Env...), "GIT_DIR="+filepath.Join(other.Root, ".git"), "GIT_FUTURE_SECRET=do-not-log")
	a, err := gitcli.New(gitcli.Options{ExecutablePath: r.Git, WorkingDirectory: r.Base, Environment: env})
	if err != nil {
		t.Fatal(err)
	}
	result := discover(t, a, r.Root)
	if !fixtures.PathEqual(result.Current.Path.Absolute, r.Root) {
		t.Fatal("inherited GIT_DIR redirected discovery")
	}
	for _, d := range result.Current.Diagnostics {
		if strings.Contains(d.Message, "do-not-log") {
			t.Fatal("environment value leaked")
		}
	}
	_, err = gitcli.New(gitcli.Options{ExecutablePath: r.Git, WorkingDirectory: r.Base, Environment: env, StrictEnvironment: true})
	wantError(t, err, core.EnvironmentPolicy)
	// Preserve normal global/include discovery. A negative control below makes
	// the include malformed to prove that Git really reads it.
	config := filepath.Join(r.Base, "global.config")
	included := filepath.Join(r.Base, "included.config")
	if err = os.WriteFile(included, []byte("[user]\n\tname = Preserved\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(config, []byte("[include]\n\tpath = \""+filepath.ToSlash(included)+"\"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	normal := []string{}
	for _, e := range r.Env {
		if !strings.HasPrefix(e, "GIT_CONFIG_GLOBAL=") {
			normal = append(normal, e)
		}
	}
	normal = append(normal, "GIT_CONFIG_GLOBAL="+config)
	a, err = gitcli.New(gitcli.Options{ExecutablePath: r.Git, WorkingDirectory: r.Base, Environment: normal})
	if err != nil {
		t.Fatal(err)
	}
	discover(t, a, r.Root)
	if err = os.WriteFile(included, []byte("[malformed\n"), 0600); err != nil {
		t.Fatal(err)
	}
	_, err = a.Discover(context.Background(), r.Root)
	wantError(t, err, core.GitExecution)
}
