//go:build windows

package gitcli

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
)

func TestCheckoutObjectSubdirectoryJunctionIsExternal(t *testing.T) {
	r, a, repo, head, blob := checkoutFixture(t, "sha1")
	source := filepath.Join(repo.CommonGitDir.Absolute, "objects", blob[:2])
	external := filepath.Join(r.Base, "external-object-prefix")
	r.AssertOwned(t, source)
	r.AssertOwned(t, external)
	if err := os.Rename(source, external); err != nil {
		t.Fatal(err)
	}
	command := exec.Command("cmd.exe", "/c", "mklink", "/J", source, external)
	command.Dir = r.Base
	if out, err := command.CombinedOutput(); err != nil {
		t.Fatal("could not create fixture junction", err, string(out))
	}
	facts, err := a.InspectCheckoutObjects(context.Background(), repo, core.CommitID(head))
	if err != nil {
		t.Fatal(err)
	}
	if facts.StorageKind != "EXTERNAL" {
		t.Fatal("junction objects falsely local", facts.StorageKind)
	}
	if _, err = os.Stat(filepath.Join(external, blob[2:])); err != nil {
		t.Fatal("external fixture object changed", err)
	}
}
