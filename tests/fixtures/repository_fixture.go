// Package fixtures creates owned, isolated Git repositories for integration tests.
// It is not imported by product code.
package fixtures

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

type Options struct {
	InitialBranch, ObjectFormat           string
	Bare, NoInitialCommit, SeparateGitDir bool
}

type Repo struct {
	Root, Base, Git string
	Env             []string
	hooks           string
}

func NewRepo(t testing.TB, options Options) *Repo {
	t.Helper()
	if options.Bare && options.SeparateGitDir {
		t.Fatal("Bare and SeparateGitDir cannot be combined")
	}
	// Version-matrix runs select one explicit executable for both fixture setup
	// and the adapter. An invalid override must fail, never fall back to PATH.
	gitInput := "git"
	if selected, ok := os.LookupEnv("WTG_TEST_GIT"); ok {
		if !filepath.IsAbs(selected) {
			t.Fatal("WTG_TEST_GIT must be an absolute Git executable path")
		}
		gitInput = selected
	}
	git, err := exec.LookPath(gitInput)
	if err != nil {
		t.Fatal("system Git required:", err)
	}
	git, err = filepath.Abs(git)
	if err != nil {
		t.Fatal(err)
	}
	base := t.TempDir()
	r := &Repo{Base: base, Root: filepath.Join(base, "repo 空间"), Git: git, hooks: filepath.Join(base, "empty-hooks")}
	for _, dir := range []string{r.hooks, filepath.Join(base, "home"), filepath.Join(base, "templates")} {
		if err = os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	for _, e := range os.Environ() {
		key, _, ok := strings.Cut(e, "=")
		if !ok || strings.HasPrefix(strings.ToUpper(key), "GIT_") || strings.EqualFold(key, "HOME") ||
			strings.EqualFold(key, "USERPROFILE") || strings.EqualFold(key, "XDG_CONFIG_HOME") {
			continue
		}
		r.Env = append(r.Env, e)
	}
	r.Env = append(r.Env, "HOME="+filepath.Join(base, "home"), "USERPROFILE="+filepath.Join(base, "home"),
		"XDG_CONFIG_HOME="+filepath.Join(base, "home"), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull,
		"GIT_TERMINAL_PROMPT=0", "GIT_AUTHOR_NAME=Fixture", "GIT_AUTHOR_EMAIL=fixture@example.invalid",
		"GIT_COMMITTER_NAME=Fixture", "GIT_COMMITTER_EMAIL=fixture@example.invalid",
		"GIT_AUTHOR_DATE=2026-01-01T00:00:00Z", "GIT_COMMITTER_DATE=2026-01-01T00:00:00Z")
	branch := options.InitialBranch
	if branch == "" {
		branch = "main"
	}
	format := options.ObjectFormat
	if format == "" {
		format = "sha1"
	}
	args := []string{"init", "--initial-branch=" + branch, "--object-format=" + format, "--template=" + filepath.Join(base, "templates")}
	if options.Bare {
		args = append(args, "--bare")
	}
	if options.SeparateGitDir {
		args = append(args, "--separate-git-dir="+filepath.Join(base, "separate metadata"))
	}
	r.runAt(t, base, append(args, r.Root)...)
	if !options.NoInitialCommit {
		if options.Bare {
			// A local seed supplies a commit; no remote or network transport.
			seed := filepath.Join(base, "seed")
			r.runAt(t, base, "init", "--initial-branch="+branch, "--object-format="+format, "--template="+filepath.Join(base, "templates"), seed)
			r.runAt(t, seed, "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", "fixture baseline")
			r.runAt(t, r.Root, "fetch", seed, branch+":"+branch)
		} else {
			r.runAt(t, r.Root, "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", "fixture baseline")
		}
	}
	return r
}

func (r *Repo) AddLinkedWorktree(t testing.TB, branch, relativePath string) string {
	t.Helper()
	if relativePath == "" {
		relativePath = "linked 空间"
	}
	path := filepath.Join(r.Base, relativePath)
	r.AssertOwned(t, path)
	r.Run(t, "worktree", "add", "-b", branch, path, "HEAD")
	return path
}

func (r *Repo) AssertOwned(t testing.TB, path string) {
	t.Helper()
	base, err := filepath.Abs(r.Base)
	if err != nil {
		t.Fatal(err)
	}
	target, err := filepath.Abs(path)
	if err != nil {
		t.Fatal(err)
	}
	check := func(root, value string) {
		rel, err := filepath.Rel(root, value)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
			t.Fatal("path escapes owned fixture:", value)
		}
	}
	check(base, target)
	// Resolve existing ancestors, including links, before any fixture write.
	existing := target
	for {
		if _, err := os.Lstat(existing); err == nil {
			break
		}
		parent := filepath.Dir(existing)
		if parent == existing {
			t.Fatal("no owned ancestor")
		}
		existing = parent
	}
	actualBase, err := filepath.EvalSymlinks(base)
	if err != nil {
		t.Fatal(err)
	}
	actual, err := filepath.EvalSymlinks(existing)
	if err != nil {
		t.Fatal(err)
	}
	check(actualBase, actual)
}

func (r *Repo) Run(t testing.TB, args ...string) []byte {
	t.Helper()
	return r.runAt(t, r.Root, args...)
}
func (r *Repo) runAt(t testing.TB, dir string, args ...string) []byte {
	t.Helper()
	r.AssertOwned(t, dir)
	for _, arg := range args {
		if arg == "--force" || arg == "-f" || arg == "-ff" {
			t.Fatal("force is forbidden in fixtures")
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	argv := append([]string{"--no-pager", "-c", "core.hooksPath=" + r.hooks, "-c", "gc.auto=0", "-c", "maintenance.auto=false"}, args...)
	cmd := exec.CommandContext(ctx, r.Git, argv...)
	cmd.Dir, cmd.Env = dir, r.Env
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("fixture Git %s failed: %v\n%s", args[0], err, out)
	}
	return out
}

// PathEqual is only a testing helper; product identity never relies on it.
func PathEqual(a, b string) bool {
	a, _ = filepath.EvalSymlinks(a)
	b, _ = filepath.EvalSymlinks(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}
