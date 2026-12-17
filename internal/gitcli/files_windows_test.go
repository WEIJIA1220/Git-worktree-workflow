//go:build windows

package gitcli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
)

func TestFileStateWindowsExclusiveHandle(t *testing.T) {
	_, a, repo, w := fileFixture(t)
	path, err := syscall.UTF16PtrFromString(filepath.Join(w.Path.Absolute, "tracked"))
	if err != nil {
		t.Fatal(err)
	}
	handle, err := syscall.CreateFile(path, syscall.GENERIC_READ, 0, nil, syscall.OPEN_EXISTING, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal("could not establish real exclusive handle", err)
	}
	closed := false
	defer func() {
		if !closed {
			syscall.CloseHandle(handle)
		}
	}()
	facts, scanErr := a.InspectFiles(context.Background(), repo, w)
	var ge *core.GitError
	if !errors.As(scanErr, &ge) || (ge.Kind != core.PermissionDenied && ge.Kind != core.UnsupportedCapability) || facts.Complete {
		t.Fatal("locked file was accepted or error classification lost", facts, scanErr)
	}
	if err = syscall.CloseHandle(handle); err != nil {
		t.Fatal(err)
	}
	closed = true
	facts, scanErr = a.InspectFiles(context.Background(), repo, w)
	if scanErr != nil || !facts.Complete {
		t.Fatal("file unreadable after releasing lock", facts, scanErr)
	}
}

func TestFileStateWindowsNamedStreams(t *testing.T) {
	for _, kind := range []string{"file", "directory", "root", "git-marker"} {
		t.Run(kind, func(t *testing.T) {
			_, a, repo, w := fileFixture(t)
			path := filepath.Join(w.Path.Absolute, "tracked")
			switch kind {
			case "directory":
				path = filepath.Join(w.Path.Absolute, "nested")
			case "root":
				path = w.Path.Absolute
			case "git-marker":
				path = filepath.Join(w.Path.Absolute, ".git")
			}
			stream := path + ":guardian-private-data"
			if err := os.WriteFile(stream, []byte("UNCOMMITTED-PRIVATE-STREAM"), 0600); err != nil {
				t.Fatal("unable to create real NTFS stream", err)
			}
			facts, err := a.InspectFiles(context.Background(), repo, w)
			if err != nil {
				t.Fatal(err)
			}
			if facts.Complete || len(facts.Unsupported) == 0 {
				t.Fatal("named data stream falsely clean", facts)
			}
			raw, err := os.ReadFile(stream)
			if err != nil || string(raw) != "UNCOMMITTED-PRIVATE-STREAM" {
				t.Fatal("stream changed", err)
			}
		})
	}
}
