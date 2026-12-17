package gitcli

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
)

func TestFileStateMalformedFlagsFailClosed(t *testing.T) {
	_, a, repo, w := fileFixture(t)
	original := a.run
	for _, raw := range []string{"Z tracked\x00", "", "H tracked\x00H tracked\x00", "H unknown\x00"} {
		a.run = func(ctx context.Context, i invocation) (core.GitCommandResult, error) {
			r, err := original(ctx, i)
			if i.kind == "index_flags" && err == nil {
				r.Stdout = []byte(raw)
			}
			return r, err
		}
		_, err := a.InspectFiles(context.Background(), repo, w)
		assertKind(t, err, core.OutputParse)
	}
	a.run = original
}

func TestFileStateNormalGlobalIgnoresAndNoHelpers(t *testing.T) {
	r, a, repo, w := fileFixture(t)
	ignore := filepath.Join(r.Base, "global-ignore")
	if err := os.WriteFile(ignore, []byte("*.private\n"), 0600); err != nil {
		t.Fatal(err)
	}
	r.Run(t, "config", "core.excludesfile", ignore)
	if err := os.WriteFile(filepath.Join(w.Path.Absolute, "credentials.private"), []byte("LOCAL-SECRET"), 0600); err != nil {
		t.Fatal(err)
	}
	sentinel := filepath.Join(r.Base, "helper-called")
	helper := "echo invoked > '" + filepath.ToSlash(sentinel) + "'"
	r.Run(t, "config", "core.fsmonitor", helper)
	f, err := a.InspectFiles(context.Background(), repo, w)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Ignored) != 1 || f.Ignored[0] != "credentials.private" {
		t.Fatal(f.Ignored)
	}
	if _, err = os.Stat(sentinel); !os.IsNotExist(err) {
		t.Fatal("fsmonitor executed", err)
	}
	r.Run(t, "config", "filter.custom.clean", helper)
	f, err = a.InspectFiles(context.Background(), repo, w)
	if err != nil || len(f.Unsupported) == 0 {
		t.Fatal(f.Unsupported, err)
	}
	if _, err = os.Stat(sentinel); !os.IsNotExist(err) {
		t.Fatal("filter executed", err)
	}
}

func TestFileStateCancellationAndLimits(t *testing.T) {
	_, a, repo, w := fileFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := a.InspectFiles(ctx, repo, w)
	assertKind(t, err, core.Canceled)
	if err := os.WriteFile(filepath.Join(w.Path.Absolute, "large"), []byte("content"), 0600); err != nil {
		t.Fatal(err)
	}
	file, err := os.OpenFile(filepath.Join(w.Path.Absolute, "large"), os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if err = file.Truncate(65 << 20); err != nil {
		t.Fatal(err)
	}
	if err = file.Close(); err != nil {
		t.Fatal(err)
	}
	_, err = a.InspectFiles(context.Background(), repo, w)
	assertKind(t, err, core.OutputLimit)
}

func TestFileStateMetadataSpecialPaths(t *testing.T) {
	_, a, _, _ := fileFixture(t)
	if _, err := a.metadataDigest(t.TempDir()); err == nil {
		t.Fatal("directory accepted as metadata")
	}
	if runtime.GOOS != "windows" {
		dir := t.TempDir()
		target := filepath.Join(dir, "target")
		link := filepath.Join(dir, "link")
		if err := os.WriteFile(target, []byte("data"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
		if _, err := a.metadataDigest(link); err == nil {
			t.Fatal("metadata symlink followed")
		}
	}
}
